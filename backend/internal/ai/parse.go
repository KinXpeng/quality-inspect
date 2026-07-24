package ai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"strings"
)

// parseAIResponse extracts JSON from AI response (may be wrapped in markdown).
func parseAIResponse(raw string) ([]AIViolation, error) {
	original := raw

	// 1. Strip markdown code blocks if present
	if idx := strings.Index(raw, "```"); idx >= 0 {
		start := idx + 3
		if nl := strings.Index(raw[start:], "\n"); nl >= 0 {
			start += nl + 1
		}
		if end := strings.Index(raw[start:], "```"); end >= 0 {
			raw = raw[start : start+end]
		} else {
			raw = raw[start:]
		}
	}

	// 2. Extract the outermost JSON object boundaries
	startIdx := strings.Index(raw, "{")
	if startIdx < 0 {
		log.Printf("[AI] No JSON object found in response (likely reasoning/think text, len=%d), treating as 0 violations", len(original))
		return []AIViolation{}, nil
	}
	raw = raw[startIdx:]

	endIdx := findBalancedBrace(raw)
	if endIdx > 0 {
		raw = raw[:endIdx+1]
	}

	if len(raw) == 0 {
		return nil, fmt.Errorf("empty AI response after extraction")
	}

	// 3. Try to parse as-is
	var result aiResult
	if err := json.Unmarshal([]byte(raw), &result); err == nil {
		return result.Violations, nil
	}

	// 4. Try to repair truncated JSON
	repaired := tryRepairJSON(raw)
	if repaired != raw {
		if err := json.Unmarshal([]byte(repaired), &result); err == nil {
			log.Printf("[AI] JSON repaired and parsed successfully")
			return result.Violations, nil
		}
	}

	// 5. Fallback: extract individual violation objects
	violations := extractViolationsFallback(raw)
	if len(violations) > 0 {
		log.Printf("[AI] fallback extraction: %d violations", len(violations))
		return violations, nil
	}

	// 6. AI returned non-JSON text — not an error, just no structured results
	log.Printf("[AI] AI returned non-JSON response (likely text explanation), treating as 0 violations. raw (first 200): %s", truncate(original, 200))
	return []AIViolation{}, nil
}

// extractStreamContent handles SSE streaming responses.
func extractStreamContent(body []byte) string {
	var parts []string
	var reasoningParts []string
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			content := strings.TrimPrefix(line, "data: ")
			if content == "[DONE]" {
				continue
			}
			var streamChunk struct {
				Choices []struct {
					Delta struct {
						Content          string `json:"content"`
						ReasoningContent string `json:"reasoning_content"`
					} `json:"delta"`
					Message struct {
						Content          string `json:"content"`
						ReasoningContent string `json:"reasoning_content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if json.Unmarshal([]byte(content), &streamChunk) == nil {
				for _, c := range streamChunk.Choices {
					if c.Delta.Content != "" {
						parts = append(parts, c.Delta.Content)
					} else if c.Message.Content != "" {
						parts = append(parts, c.Message.Content)
					}
					if c.Delta.ReasoningContent != "" {
						reasoningParts = append(reasoningParts, c.Delta.ReasoningContent)
					} else if c.Message.ReasoningContent != "" {
						reasoningParts = append(reasoningParts, c.Message.ReasoningContent)
					}
				}
			}
		}
	}
	joined := strings.Join(parts, "")
	if strings.TrimSpace(joined) == "" {
		return strings.Join(reasoningParts, "")
	}
	return joined
}

// extractViolationsFallback tries to parse individual violation objects from a broken JSON response.
func extractViolationsFallback(raw string) []AIViolation {
	var violations []AIViolation
	start := strings.Index(raw, `"violations"`)
	if start < 0 {
		start = strings.Index(raw, "[")
		if start < 0 {
			return nil
		}
	} else {
		arrStart := strings.Index(raw[start:], "[")
		if arrStart < 0 {
			return nil
		}
		arrStart += start
		raw = raw[arrStart:]
		start = 0
	}

	scanFrom := start
	skippedBroken := 0
	for {
		objStart := strings.Index(raw[scanFrom:], "{")
		if objStart < 0 {
			break
		}
		objStart += scanFrom

		objEnd := findBalancedBrace(raw[objStart:])
		if objEnd < 0 {
			candidate := raw[objStart:]
			if repaired := tryRepairJSON(candidate); repaired != candidate {
				var v AIViolation
				if err := json.Unmarshal([]byte(repaired), &v); err == nil && v.RuleID != "" {
					violations = append(violations, v)
					log.Printf("[AI] fallback: 修复截断对象成功 (ruleId=%s)", v.RuleID)
					break
				}
			}
			skippedBroken++
			scanFrom = objStart + 1
			continue
		}

		objStr := raw[objStart : objStart+objEnd+1]
		var v AIViolation
		if err := json.Unmarshal([]byte(objStr), &v); err == nil {
			if v.RuleID != "" {
				violations = append(violations, v)
			}
		} else {
			if repaired := tryRepairJSON(objStr); repaired != objStr {
				var v2 AIViolation
				if err2 := json.Unmarshal([]byte(repaired), &v2); err2 == nil && v2.RuleID != "" {
					violations = append(violations, v2)
				}
			}
		}
		scanFrom = objStart + objEnd + 1
	}

	if skippedBroken > 0 {
		log.Printf("[AI] fallback: 跳过 %d 个破损对象, 最终恢复 %d 条规则", skippedBroken, len(violations))
	}
	return violations
}
