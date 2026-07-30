package ai

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"quality-inspect/internal/models"
)

// GeneratePatternsForRules asks AI to generate detection hints for given rules.
// Returns a map of rule ID -> hint string (not regex; informational only).
func (s *Service) GeneratePatternsForRules(rules []models.CheckRule) (map[string]string, error) {
	if len(rules) == 0 {
		return map[string]string{}, nil
	}

	var buf strings.Builder
	buf.WriteString("为以下代码质量检查规则生成简洁的检测关键词/模式（无需正则，语义关键词即可），用于在扫描时辅助 AI 快速定位违规代码。\n\n")
	buf.WriteString("要求：\n")
	buf.WriteString("1. 提取每条规则的关键搜索词（如函数名、关键字、常见违规模式）\n")
	buf.WriteString("2. 输出 JSON 数组，每条规则一个对象，包含 id 和 pattern 字段\n")
	buf.WriteString("3. 只输出 JSON，不要任何其他文字\n\n")
	buf.WriteString("规则列表：\n")
	for i, r := range rules {
		buf.WriteString(fmt.Sprintf("%d. ID: %s\n   名称: %s\n   描述: %s\n   违规示例: %s\n",
			i+1, r.ID, r.Name, r.Message, r.BadExample))
	}
	buf.WriteString("\n输出格式：\n[{\"id\": \"CUSTOM-001\", \"pattern\": \"...\"}, ...]\n")

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: "You are a code quality expert. Generate concise detection hints for the given rules. Output ONLY valid JSON array."},
			{Role: "user", Content: buf.String()},
		},
		MaxTokens: 0,
	}

	raw, err := s.callAPI(req)
	if err != nil {
		return nil, fmt.Errorf("AI 调用失败: %w", err)
	}

	var patterns []struct {
		ID      string `json:"id"`
		Pattern string `json:"pattern"`
	}
	if err := parsePatternsArray(raw, &patterns); err != nil {
		return nil, fmt.Errorf("解析 AI 返回的 pattern 失败: %w", err)
	}

	result := make(map[string]string)
	for _, p := range patterns {
		if p.Pattern != "" {
			result[p.ID] = p.Pattern
		}
	}
	log.Printf("[AI] patterns generated: %d rules got pattern hints", len(result))
	return result, nil
}

// parsePatternsArray parses a JSON array of {id, pattern} from AI output.
func parsePatternsArray(raw string, target *[]struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern"`
}) error {
	jsonStr := extractJSONArray(raw)
	if jsonStr == "" {
		return fmt.Errorf("no JSON array found in response (raw len=%d)", len(raw))
	}
	if err := json.Unmarshal([]byte(jsonStr), target); err == nil {
		return nil
	} else {
		log.Printf("[AI] parsePatternsArray direct parse failed: %v", err)
	}
	repaired := tryRepairJSON(jsonStr)
	if err := json.Unmarshal([]byte(repaired), target); err == nil {
		log.Printf("[AI] parsePatternsArray repaired and parsed")
		return nil
	}
	type pair struct {
		ID      string `json:"id"`
		Pattern string `json:"pattern"`
	}
	var pairs []pair
	objStart := strings.Index(jsonStr, "{")
	for objStart >= 0 {
		objEnd := findBalancedBrace(jsonStr[objStart:])
		if objEnd < 0 {
			break
		}
		objStr := jsonStr[objStart : objStart+objEnd+1]
		var p pair
		if err := json.Unmarshal([]byte(objStr), &p); err == nil && p.ID != "" {
			pairs = append(pairs, p)
		}
		next := strings.Index(jsonStr[objStart+objEnd+1:], "{")
		if next < 0 {
			break
		}
		objStart = objStart + objEnd + 1 + next
	}
	if len(pairs) > 0 {
		for _, p := range pairs {
			*target = append(*target, struct {
				ID      string `json:"id"`
				Pattern string `json:"pattern"`
			}{ID: p.ID, Pattern: p.Pattern})
		}
		log.Printf("[AI] parsePatternsArray fallback: %d patterns", len(pairs))
		return nil
	}
	return fmt.Errorf("unable to parse patterns array after all attempts")
}
