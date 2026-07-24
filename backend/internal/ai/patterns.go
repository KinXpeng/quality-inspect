package ai

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"

	"quality-inspect/internal/models"
)

// GeneratePatternsForRules asks AI to generate regex patterns for given rules.
// Returns a map of rule ID -> pattern string.
func (s *Service) GeneratePatternsForRules(rules []models.CheckRule) (map[string]string, error) {
	if len(rules) == 0 {
		return map[string]string{}, nil
	}

	var buf strings.Builder
	buf.WriteString("为以下代码质量检查规则生成对应的 JavaScript 兼容正则表达式（pattern），用于在扫描代码时快速定位违规代码行。\n\n")
	buf.WriteString("要求：\n")
	buf.WriteString("1. 匹配的是违规代码，不是正确代码\n")
	buf.WriteString("2. 使用 \\b 单词边界，转义特殊字符\n")
	buf.WriteString("3. 输出 JSON 数组，每条规则一个对象，包含 id 和 pattern 字段\n")
	buf.WriteString("4. 只输出 JSON，不要任何其他文字\n\n")
	buf.WriteString("规则列表：\n")
	for i, r := range rules {
		buf.WriteString(fmt.Sprintf("%d. ID: %s\n   名称: %s\n   描述: %s\n   违规示例: %s\n",
			i+1, r.ID, r.Name, r.Message, r.BadExample))
	}
	buf.WriteString("\n输出格式：\n[{\"id\": \"CUSTOM-001\", \"pattern\": \"...\"}, ...]\n")

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: "You are a code quality expert. Generate precise regex patterns for the given rules. Output ONLY valid JSON array."},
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
		if _, err := regexp.Compile(p.Pattern); err == nil {
			result[p.ID] = p.Pattern
		} else {
			log.Printf("[AI] 生成的 pattern 编译失败: id=%s err=%v", p.ID, err)
		}
	}
	for _, r := range rules {
		if _, ok := result[r.ID]; ok {
			continue
		}
		if fb := inferPatternFallback(r.Message + r.BadExample); fb != "" {
			result[r.ID] = fb
			log.Printf("[AI] pattern 兜底: id=%s pattern=%s", r.ID, fb)
		}
	}
	return result, nil
}

// inferPatternFallback tries a simple keyword-based pattern inference.
func inferPatternFallback(text string) string {
	t := strings.ToLower(text)
	if t == "" {
		return ""
	}
	checks := []struct {
		keyword string
		pattern string
	}{
		{"function", `\bfunction\s+\w+\s*\(`},
		{"const", `\bconst\s+\w+\s*=`},
		{"let", `\blet\s+\w+\s*=`},
		{"var", `\bvar\s+\w+\s*=`},
		{"class", `\bclass\s+\w+`},
		{"arrow", `=>`},
		{"async", `\basync\s+\w+\s*\(`},
		{"await", `\bawait\s+`},
		{"debugger", `\bdebugger\b`},
		{"eval", `\beval\s*\(`},
		{"alert", `\balert\s*\(`},
		{"console", `console\.(log|warn|error|debug|info)\s*\(`},
		{"innerhtml", `\.innerHTML\s*=`},
		{"todo", `(?i)\bTODO\b`},
		{"fixme", `(?i)\bFIXME\b`},
		{"deprecated", `(?i)@deprecated`},
		{"handle", `\bon[A-Z]\w+\s*=\s*(?:\([^)]*\)\s*=>|function)`},
		{"onclick", `\bon[A-Z]\w+\s*=\s*(?:\([^)]*\)\s*=>|function)`},
		{"isloading", `\b(?:loading|submitting|pending|disabled)\b`},
		{"boolean", `\b(?:is|has|should)\w+\s*=`},
		{"camel", `\b\w+_\w+\s*=`},
		{"snake", `\b[a-z]+(?:_[a-z]+)+\b`},
		{"upper", `\bconst\s+[a-z]\w+\s*=`},
		{"pascal", `\bclass\s+[a-z]\w*\b`},
		{"jsdoc", `(?m)^\s*//[^/]`},
		{"注释", `(?m)^\s*//[^/ ]`},
		{"命名", `\b\w+\s*=`},
		{"方法", `\bfunction\s+\w+\s*\(`},
	}
	for _, c := range checks {
		if strings.Contains(t, c.keyword) {
			return c.pattern
		}
	}
	return ""
}

// InferPatternFallback exposes the heuristic pattern inference for other packages.
func InferPatternFallback(text string) string {
	return inferPatternFallback(text)
}

// fallbackKeywordPattern is the last-resort pattern when both AI output
// and inferPattern come up empty.
func fallbackKeywordPattern(ruleName, message string) string {
	combined := ruleName + " " + message
	combined = strings.TrimSpace(combined)
	if combined == "" {
		return ""
	}
	codeLike := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+|\b[A-Za-z_][A-Za-z0-9_]*\s*\(`)
	if m := codeLike.FindString(combined); m != "" {
		escaped := regexp.QuoteMeta(strings.TrimSpace(m))
		return `\b` + escaped
	}
	tokens := regexp.MustCompile(`[A-Za-z][A-Za-z0-9_-]{2,}`)
	if m := tokens.FindString(combined); m != "" {
		escaped := regexp.QuoteMeta(m)
		return `\b` + escaped
	}
	return ""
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
