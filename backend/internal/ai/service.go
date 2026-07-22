package ai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"quality-inspect/internal/models"
)

// Service wraps an OpenAI-compatible API for code analysis
type Service struct {
	config models.AIConfig
	client *http.Client
}

// NewService creates a new AI service with the given config
func NewService(config models.AIConfig) *Service {
	return &Service{
		config: config,
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

// ---- request/response types ----

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model     string        `json:"model"`
	Messages  []chatMessage `json:"messages"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
}

type aiViolation struct {
	RuleID     string  `json:"ruleId"`
	RuleName   string  `json:"ruleName,omitempty"`
	Line       int     `json:"line"`
	Severity   string  `json:"severity"`
	Message    string  `json:"message"`
	Suggestion string  `json:"suggestion"`
	Confidence float64 `json:"confidence"`
	Code       string  `json:"code,omitempty"`
	Pattern    string  `json:"pattern,omitempty"`
}

type aiResult struct {
	Violations []aiViolation `json:"violations"`
}

// ---- public API ----

// TestConnection validates the AI config by sending a simple request
func (s *Service) TestConnection() error {
	req := chatRequest{
		Model:    s.config.Model,
		Messages: []chatMessage{{Role: "user", Content: "Hi"}},
		MaxTokens: 5,
	}
	_, err := s.callAPI(req)
	return err
}

// AnalyzeWithRules sends code + rules to AI and returns structured violations
func (s *Service) AnalyzeWithRules(
	filePath string, language string, code string, rules []models.CheckRule, maxLines int,
) ([]aiViolation, error) {
	if len(code) > maxLines*200 {
		code = code[:maxLines*200]
	}

	// Build the prompt
	prompt := buildAnalysisPrompt(filePath, language, code, rules)

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role: "system",
				Content: `You are a professional code quality reviewer. Analyze code against specific rules.
For each violation, return precise, actionable feedback.
IMPORTANT: Only report REAL violations — do NOT guess or invent issues.
If the code follows a rule correctly, do not report it.`,
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		MaxTokens: 4000,
	}

	body, err := s.callAPI(req)
	if err != nil {
		return nil, err
	}

	return parseAIResponse(body)
}

// GetConfig returns the current config
func (s *Service) GetConfig() models.AIConfig {
	return s.config
}

// CallAPI is a public wrapper for the internal callAPI method.
// Returns the raw response body string from the AI provider.
func (s *Service) CallAPI(req chatRequest) (string, error) {
	return s.callAPI(req)
}

// extractJSONArray extracts the first balanced JSON array from a string.
func extractJSONArray(s string) string {
	start := strings.Index(s, "[")
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		switch ch {
		case '\\':
			if inString {
				escaped = !escaped
			}
		case '"':
			if !escaped {
				inString = !inString
			}
			escaped = false
		case '[':
			if !inString {
				depth++
			}
			escaped = false
		case ']':
			if !inString {
				depth--
				if depth == 0 {
					return s[start : i+1]
				}
			}
			escaped = false
		default:
			escaped = false
		}
	}
	return s[start:]
}

// parsePatternsArray parses a JSON array of {id, pattern} from AI output,
// with multiple layers of tolerance: balanced bracket detection, repair, fallback.
func parsePatternsArray(raw string, target *[]struct {
	ID      string `json:"id"`
	Pattern string `json:"pattern"`
}) error {
	// 1. Try to extract the first balanced JSON array
	jsonStr := extractJSONArray(raw)
	if jsonStr == "" {
		return fmt.Errorf("no JSON array found in response (raw len=%d)", len(raw))
	}

	// 2. Direct parse
	if err := json.Unmarshal([]byte(jsonStr), target); err == nil {
		return nil
	} else {
		log.Printf("[AI] parsePatternsArray direct parse failed: %v", err)
	}

	// 3. Try repair (close truncated brackets/strings)
	repaired := tryRepairJSON(jsonStr)
	if err := json.Unmarshal([]byte(repaired), target); err == nil {
		log.Printf("[AI] parsePatternsArray repaired and parsed")
		return nil
	}

	// 4. Fallback: extract individual {id, pattern} objects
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

// GeneratePatternsForRules asks AI to generate regex patterns for given rules
// (typically used to fill in empty patterns for MD-derived custom rules).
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
		MaxTokens: 4000,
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
	// 对于 AI 没有返回或编译失败的 pattern，使用 inferPattern 兜底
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
// Used as a last-resort fallback when AI generates invalid patterns.
func inferPatternFallback(text string) string {
	t := strings.ToLower(text)
	if t == "" {
		return ""
	}
	// Common safe patterns that work in Go's regexp engine
	checks := []struct {
		keyword string
		pattern string
	}{
		{"function", `\bfunction\s+\w+\s*\(`},
		{"const",    `\bconst\s+\w+\s*=`},
		{"let",      `\blet\s+\w+\s*=`},
		{"var",      `\bvar\s+\w+\s*=`},
		{"class",    `\bclass\s+\w+`},
		{"arrow",    `=>`},
		{"async",    `\basync\s+\w+\s*\(`},
		{"await",    `\bawait\s+`},
		{"debugger", `\bdebugger\b`},
		{"eval",     `\beval\s*\(`},
		{"alert",    `\balert\s*\(`},
		{"console",  `console\.(log|warn|error|debug|info)\s*\(`},
		{"innerhtml", `\.innerHTML\s*=`},
		{"todo",     `(?i)\bTODO\b`},
		{"fixme",    `(?i)\bFIXME\b`},
		{"deprecated", `(?i)@deprecated`},
		{"handle",   `\bon[A-Z]\w+\s*=\s*(?:\([^)]*\)\s*=>|function)`},
		{"onclick",  `\bon[A-Z]\w+\s*=\s*(?:\([^)]*\)\s*=>|function)`},
		{"isloading", `\b(?:loading|submitting|pending|disabled)\b`},
		{"boolean",  `\b(?:is|has|should)\w+\s*=`},
		{"camel",    `\b\w+_\w+\s*=`},
		{"snake",    `\b[a-z]+(?:_[a-z]+)+\b`},
		{"upper",    `\bconst\s+[a-z]\w+\s*=`},
		{"pascal",   `\bclass\s+[a-z]\w*\b`},
		{"jsdoc",    `(?m)^\s*//[^/]`},
		{"注释",      `(?m)^\s*//[^/ ]`},
		{"命名",     `\b\w+\s*=`},
		{"方法",     `\bfunction\s+\w+\s*\(`},
	}
	for _, c := range checks {
		if strings.Contains(t, c.keyword) {
			return c.pattern
		}
	}
	return ""
}

// OptimizeRules sends raw MD documentation to AI and returns structured CheckRules
func (s *Service) OptimizeRules(mdContent string, docName string) ([]aiViolation, error) {
	// 限制 MD 长度避免 prompt 过大
	if len(mdContent) > 6000 {
		mdContent = mdContent[:6000] + "\n\n...(truncated)"
	}

	prompt := buildRuleOptimizerPrompt(mdContent, docName)

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role: "system",
				Content: `You are a code quality rule optimizer. Extract structured detection rules from raw documentation. Output ONLY valid JSON.`,
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		MaxTokens: 8192,
	}

	log.Printf("[AI OPTIMIZE] start: doc=%s model=%s endpoint=%s md_len=%d", docName, s.config.Model, s.config.Endpoint, len(mdContent))

	body, err := s.callAPI(req)
	if err != nil {
		log.Printf("[AI OPTIMIZE] callAPI error: %v", err)
		return nil, err
	}
	log.Printf("[AI OPTIMIZE] raw response (first 200): %s", truncate(body, 200))

	violations, err := parseAIResponse(body)
	if err != nil {
		log.Printf("[AI OPTIMIZE] parse error: %v", err)
		return nil, err
	}
	log.Printf("[AI OPTIMIZE] success: extracted %d rules", len(violations))
	return violations, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(truncated)"
}

// buildRuleOptimizerPrompt constructs the prompt for AI rule optimization
func buildRuleOptimizerPrompt(mdContent string, docName string) string {
	return fmt.Sprintf(`从以下规则文档中提取结构化的代码质量检查规则。

文档: %s

内容:
"""
%s
"""

输出一个 JSON 对象。只输出 JSON,不要 markdown 代码块,不要任何额外文字:

{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "规则的标题（必须使用文档中原本的标题）",
      "line": 0,
      "severity": "warning",
      "message": "清晰地描述这条规则检查什么",
      "suggestion": "如何修复违规",
      "confidence": 0.9,
      "code": "违反此规则的代码示例",
      "pattern": "用于快速定位违规代码的正则表达式"
    }
  ]
}

重要说明:
- 每个 violation 对应文档中的一条规则
- ruleId 格式: "CUSTOM-001", "CUSTOM-002", ... (从 001 开始)
- severity: "error" 用于 bug/安全, "warning" 用于风格, "info" 用于提示

- **关键 - ruleName 字段命名规范**:
  - **必须使用文档中该规则原本的标题**（保持原文语言,中文规则就用中文标题,英文规则就用英文标题）
  - **不要翻译**、**不要简化**、**不要用英文 kebab-case 替代**
  - 例如文档写的是 "1.1 方法定义必须使用 const 箭头函数",ruleName 应该是 "1.1 方法定义必须使用 const 箭头函数" 或 "方法定义必须使用 const 箭头函数"
  - 如果文档是中文的,ruleName、message、suggestion、code 注释都必须用中文
  - 如果文档是英文的,则用英文

- **关键 - message 字段**:
  - 用中文(如果文档是中文)清晰描述规则内容
  - 描述应该让开发者一眼明白问题是什么

- **关键 - suggestion 字段**:
  - 用中文给出具体的修复建议
  - 最好附带正确做法的代码示例

- **关键 - pattern 字段** (正则):
  - 必须为每条规则生成 JavaScript 兼容的 REGEX 模式
  - pattern 用于快速预筛违规代码
  - 应该匹配违规代码,不是正确代码
  - 对于命名规范类规则,匹配错误的命名(如 snake_case 用于 camelCase 规则)
  - 对于风格规则,匹配具体的反模式标记(如 "function \w+\s*\(" 用于 "禁止 function 声明" 规则)
  - 使用 \b 单词边界,正确转义特殊字符
  - 如果无法生成精确 pattern,提供一个宽松的 pattern 匹配相关代码区域(宁可过度匹配也不要漏掉)

- "code" 字段可选,如果示例太长可以省略
- 必须返回有效、完整的 JSON。不要截断输出。如果需要,减少规则数量或缩短描述。
- 不要用 markdown 代码块包裹输出。
`, docName, mdContent)
}

// ListModels fetches the list of available models from the AI provider (OpenAI /v1/models)
func (s *Service) ListModels() ([]string, error) {
	modelsURL := buildModelsURL(s.config.Endpoint, s.config.UseFullPath)
	if modelsURL == "" {
		return nil, fmt.Errorf("endpoint 未配置")
	}

	httpReq, err := http.NewRequest("GET", modelsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+s.config.APIKey)
	httpReq.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("拉取模型列表失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 300 {
			snippet = snippet[:300] + "..."
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return nil, fmt.Errorf("API 鉴权失败（HTTP 401）：API Key 无效或已过期")
		case http.StatusNotFound:
			return nil, fmt.Errorf("API 路径无效（HTTP 404）：当前 endpoint 不支持 /models 列表接口，请手动输入模型名")
		default:
			return nil, fmt.Errorf("API 错误（HTTP %d）：%s", resp.StatusCode, snippet)
		}
	}

	var listResp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Object string `json:"object"`
	}
	if err := json.Unmarshal(body, &listResp); err != nil {
		return nil, fmt.Errorf("解析模型列表失败: %w", err)
	}

	ids := make([]string, 0, len(listResp.Data))
	for _, m := range listResp.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// ---- internal ----

func (s *Service) callAPI(req chatRequest) (string, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	endpoint := buildChatURL(s.config.Endpoint, s.config.UseFullPath)
	if endpoint == "" {
		return "", fmt.Errorf("endpoint 未配置")
	}
	httpReq, err := http.NewRequest("POST", endpoint, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+s.config.APIKey)

	resp, err := s.client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("API request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		// 限制错误信息长度并清理换行，避免前端展示一大坨 JSON
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 300 {
			snippet = snippet[:300] + "..."
		}
		// 友好化常见错误码
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return "", fmt.Errorf("API 鉴权失败（HTTP 401）：API Key 无效或已过期。请到供应商平台确认 Key 状态")
		case http.StatusForbidden:
			return "", fmt.Errorf("API 拒绝访问（HTTP 403）：可能是余额不足或权限受限")
		case http.StatusNotFound:
			return "", fmt.Errorf("API 地址无效（HTTP 404）：请检查 endpoint 路径。请求地址：%s", endpoint)
		case http.StatusTooManyRequests:
			return "", fmt.Errorf("API 限流（HTTP 429）：请稍后重试")
		default:
			return "", fmt.Errorf("API 错误（HTTP %d）：%s", resp.StatusCode, snippet)
		}
	}

	var chatResp chatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		// Try streaming response
		return extractStreamContent(body), nil
	}

	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("empty response from AI")
	}

	content := chatResp.Choices[0].Message.Content
	// Some reasoning models (e.g. deepseek-v4-flash) emit a separate reasoning_content
	// field. If the visible content is empty but reasoning exists, surface the reasoning
	// so callers still get a parseable response.
	if strings.TrimSpace(content) == "" && strings.TrimSpace(chatResp.Choices[0].Message.ReasoningContent) != "" {
		log.Printf("[AI] content empty; falling back to reasoning_content (len=%d)", len(chatResp.Choices[0].Message.ReasoningContent))
		content = chatResp.Choices[0].Message.ReasoningContent
	}
	return content, nil
}

// extractStreamContent handles SSE streaming responses
func extractStreamContent(body []byte) string {
	var parts []string
	var reasoningParts []string
	scanner := bufio.NewScanner(bytes.NewReader(body))
	// Increase buffer size to 10MB to handle very long single lines (e.g. full JSON in one chunk)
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

// parseAIResponse extracts JSON from AI response (may be wrapped in markdown).
// It also attempts to repair truncated JSON by adding missing closing brackets.
func parseAIResponse(raw string) ([]aiViolation, error) {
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
			// No closing ```, take everything after opening ```
			raw = raw[start:]
		}
	}

	// 2. Extract the outermost JSON object boundaries
	startIdx := strings.Index(raw, "{")
	if startIdx < 0 {
		return nil, fmt.Errorf("no JSON object found in AI response")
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

	// 5. Fallback: try to extract individual violation objects if the outer wrapper is broken
	violations := extractViolationsFallback(raw)
	if len(violations) > 0 {
		log.Printf("[AI] fallback extraction: %d violations", len(violations))
		return violations, nil
	}

	return nil, fmt.Errorf("parse AI response: invalid JSON (tried repair and fallback)\nraw (first 800): %s", truncate(original, 800))
}

// findBalancedBrace finds the index of the closing brace that balances the first opening brace.
func findBalancedBrace(s string) int {
	depth := 0
	inString := false
	escaped := false
	for i, ch := range s {
		switch ch {
		case '\\':
			if inString {
				escaped = !escaped
			}
		case '"':
			if !escaped {
				inString = !inString
			}
			escaped = false
		case '{':
			if !inString {
				depth++
			}
			escaped = false
		case '}':
			if !inString {
				depth--
				if depth == 0 {
					return i
				}
			}
			escaped = false
		default:
			escaped = false
		}
	}
	return -1
}

// tryRepairJSON attempts to fix common truncation issues in AI-generated JSON.
func tryRepairJSON(s string) string {
	// Count unclosed braces, brackets, and strings
	depthBrace := 0
	depthBracket := 0
	inString := false
	escaped := false
	lastNonSpace := len(s) - 1
	for lastNonSpace >= 0 && (s[lastNonSpace] == ' ' || s[lastNonSpace] == '\n' || s[lastNonSpace] == '\t' || s[lastNonSpace] == '\r') {
		lastNonSpace--
	}

	for i := 0; i <= lastNonSpace; i++ {
		ch := s[i]
		switch ch {
		case '\\':
			if inString {
				escaped = !escaped
			}
		case '"':
			if !escaped {
				inString = !inString
			}
			escaped = false
		case '{':
			if !inString {
				depthBrace++
			}
			escaped = false
		case '}':
			if !inString {
				depthBrace--
			}
			escaped = false
		case '[':
			if !inString {
				depthBracket++
			}
			escaped = false
		case ']':
			if !inString {
				depthBracket--
			}
			escaped = false
		default:
			escaped = false
		}
	}

	repaired := s[:lastNonSpace+1]

	// Close unclosed objects/arrays
	if inString {
		repaired += `"`
	}
	for depthBracket > 0 {
		repaired += `]`
		depthBracket--
	}
	for depthBrace > 0 {
		repaired += `}`
		depthBrace--
	}

	// Trim trailing comma before closing braces/brackets
	repaired = strings.TrimRight(repaired, ", \t\n\r")
	// If we added closing chars, ensure no trailing comma before them
	for strings.HasSuffix(repaired, ",}") || strings.HasSuffix(repaired, ",]") {
		repaired = repaired[:len(repaired)-2] + repaired[len(repaired)-1:]
	}

	return repaired
}

// extractViolationsFallback tries to parse individual violation objects from a broken JSON response.
func extractViolationsFallback(raw string) []aiViolation {
	var violations []aiViolation
	// Look for objects inside the "violations" array
	start := strings.Index(raw, `"violations"`)
	if start < 0 {
		return nil
	}
	arrStart := strings.Index(raw[start:], "[")
	if arrStart < 0 {
		return nil
	}
	arrStart += start

	// Try to find individual JSON objects using regex-like scanning
	objStart := strings.Index(raw[arrStart:], "{")
	for objStart >= 0 {
		objStart += arrStart
		objEnd := findBalancedBrace(raw[objStart:])
		if objEnd < 0 {
			break
		}
		objStr := raw[objStart : objStart+objEnd+1]
		var v aiViolation
		if err := json.Unmarshal([]byte(objStr), &v); err == nil {
			if v.RuleID != "" {
				violations = append(violations, v)
			}
		}
		// Search for next object
		next := strings.Index(raw[objStart+objEnd+1:], "{")
		if next < 0 {
			break
		}
		objStart = objStart + objEnd + 1 + next
	}
	return violations
}

// buildAnalysisPrompt constructs the prompt for AI code analysis
// buildAnalysisPrompt constructs the prompt for AI code analysis.
// Uses Chinese to ask for clear, detailed explanations.
func buildAnalysisPrompt(filePath string, language string, code string, rules []models.CheckRule) string {
	var buf strings.Builder

	buf.WriteString("你是一位资深的代码质量审查工程师。请仔细阅读以下代码文件，依据给出的规则检查违规情况。\n\n")
	buf.WriteString(fmt.Sprintf("文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}
	buf.WriteString("\n## 待检查的规则\n\n")
	buf.WriteString("以下是本次扫描要检查的所有规则（按规则 ID 列出）：\n\n")

	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### [%s] %s (严重度: %s)\n", rule.ID, rule.Name, rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- 规则说明: %s\n", rule.Description))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- 修复建议: %s\n", rule.Suggestion))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- 违规示例: %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("- 正确示例: %s\n", rule.GoodExample))
		}
		if rule.Pattern != "" {
			buf.WriteString(fmt.Sprintf("- 正则模式提示: %s\n", rule.Pattern))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 待检查的代码\n\n")
	buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
	buf.WriteString(code)
	buf.WriteString("\n```\n\n")

	buf.WriteString(`## 审查要求

1. **逐条对照检查**：对上面列出的每条规则，仔细检查代码中是否存在违反
2. **只报告真实违规**：只报告你在代码中能实际看到的违规，不要猜测
3. **完整理解上下文**：不要被代码表面模式迷惑，要理解其语义和上下文
4. **可执行的具体建议**：每个违规必须给出具体可执行的修复建议
5. **行号必须准确**：line 字段必须是代码中违规所在行的实际行号

## 输出格式

只输出 JSON，不要任何 markdown 包装或解释文字：

{
  "violations": [
    {
      "ruleId": "对应规则的 ID（必须从上面的规则列表中选取）",
      "line": 违规所在行号（从 1 开始）,
      "severity": "error|warning|info|hint（根据规则严重度）",
      "message": "中文清晰描述：明确指出这条违规是什么、为什么是违规",
      "suggestion": "中文具体修复建议：开发者可以直接照着改，最好附上正确代码示例",
      "confidence": 0.95,
      "code": "违规的那行代码原文（用于前端展示）"
    }
  ]
}

## 注意事项

- **message 字段必须用中文**，清晰说明"这条规则是什么"+"代码哪里违反了"
- **suggestion 字段必须用中文**，给出可操作的修复步骤，最好附正确代码示例
- **confidence 字段**: 0.9+ 表示明确违规，0.5-0.8 表示可能违规
- 如果代码完全符合所有规则，输出空数组: {"violations": []}
- 不要包含任何代码中没有的违规，不要重复报告同一违规
`)

	return buf.String()
}

func safeLanguage(lang string) string {
	if lang == "" {
		return ""
	}
	// Map common extensions to language names for syntax highlighting
	m := map[string]string{
		"ts": "typescript", "tsx": "typescript",
		"js": "javascript", "jsx": "javascript",
		"vue": "html", "css": "css", "scss": "scss",
		"html": "html", "go": "go", "py": "python",
		"java": "java", "rs": "rust",
	}
	if v, ok := m[lang]; ok {
		return v
	}
	return lang
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// buildChatURL 根据用户配置的 endpoint 拼接 chat completions 路径。
//
// 模式 1（UseFullPath=true）：用户填写的就是完整请求 URL（含 chat/completions 或 messages 等），
//   后端直接用，不做任何追加。适合自定义代理/Anthropic 兼容端点等场景。
//
// 模式 2（UseFullPath=false，默认）：用户填写的是 base URL，系统智能追加。
//   - DeepSeek: https://api.deepseek.com             → /v1/chat/completions
//   - OpenAI:   https://api.openai.com/v1            → /chat/completions (本身已含 /v1)
//   - GLM:      https://open.bigmodel.cn/api/paas/v4 → /chat/completions (用 /v4，不是 /v1)
//   - 已含 /chat/completions: 直接用
func buildChatURL(endpoint string, useFullPath bool) string {
	endpoint = strings.TrimRight(endpoint, "/")
	if endpoint == "" {
		return ""
	}

	// 完整路径模式：直接用
	if useFullPath {
		return endpoint
	}

	// 用户已填了完整路径
	if strings.HasSuffix(endpoint, "/chat/completions") {
		return endpoint
	}

	// 检测是否以 /vN 结尾（N 是数字，如 v1 / v4 / v2024）
	parts := strings.Split(endpoint, "/")
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		if isVersionSegment(last) {
			return endpoint + "/chat/completions"
		}
	}

	// 默认按 OpenAI 风格追加
	return endpoint + "/v1/chat/completions"
}

// buildModelsURL 类似 buildChatURL，但用于拉取模型列表（GET {endpoint}/models）
func buildModelsURL(endpoint string, useFullPath bool) string {
	endpoint = strings.TrimRight(endpoint, "/")
	if endpoint == "" {
		return ""
	}

	// 完整路径模式下不做任何处理
	if useFullPath {
		return endpoint
	}

	// 检测是否以 /vN 结尾
	parts := strings.Split(endpoint, "/")
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		if isVersionSegment(last) {
			return endpoint + "/models"
		}
	}

	return endpoint + "/v1/models"
}

// isVersionSegment 判断 "v1" / "v4" / "v2024" 这类版本号路径片段
func isVersionSegment(s string) bool {
	if len(s) < 2 || s[0] != 'v' && s[0] != 'V' {
		return false
	}
	for _, c := range s[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
