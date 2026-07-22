package ai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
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
		Message chatMessage `json:"message"`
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
	return fmt.Sprintf(`Extract structured detection rules from this rule documentation.

Document: %s

Content:
"""
%s
"""

Output a JSON object with this structure. Respond with ONLY the JSON, no markdown code blocks, no extra text:

{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "short rule name",
      "line": 0,
      "severity": "warning",
      "message": "clear description of what the rule checks",
      "suggestion": "how to fix violations",
      "confidence": 0.9,
      "code": "example of code that would violate this rule"
    }
  ]
}

IMPORTANT instructions:
- Each violation corresponds to ONE rule extracted from the doc
- ruleId format: "CUSTOM-001", "CUSTOM-002", ... (start at 001)
- severity: "error" for bugs/security, "warning" for style, "info" for hints
- If the doc describes many rules, extract the most important ones (up to 10)
- If the output would be too long, prioritize the most critical rules and keep descriptions concise
- The "code" field is OPTIONAL — omit it if the example would be very long
- You MUST return valid, complete JSON. Do NOT truncate the output. If needed, reduce the number of rules or shorten descriptions instead of producing incomplete JSON.
- Do NOT wrap the output in markdown code blocks.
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

	return chatResp.Choices[0].Message.Content, nil
}

// extractStreamContent handles SSE streaming responses
func extractStreamContent(body []byte) string {
	var parts []string
	scanner := bufio.NewScanner(bytes.NewReader(body))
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
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if json.Unmarshal([]byte(content), &streamChunk) == nil {
				for _, c := range streamChunk.Choices {
					parts = append(parts, c.Delta.Content)
				}
			}
		}
	}
	return strings.Join(parts, "")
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
func buildAnalysisPrompt(filePath string, language string, code string, rules []models.CheckRule) string {
	var buf strings.Builder

	buf.WriteString("Analyze the following code file for quality issues.\n\n")
	buf.WriteString(fmt.Sprintf("File: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("Language: %s\n", language))
	}
	buf.WriteString("\n## Rules to Check\n\n")

	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### %s (severity: %s)\n", rule.Name, rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- Description: %s\n", rule.Description))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- Suggestion: %s\n", rule.Suggestion))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- Bad example: %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("- Good example: %s\n", rule.GoodExample))
		}
		if rule.Pattern != "" {
			buf.WriteString(fmt.Sprintf("- Pattern hint: %s\n", rule.Pattern))
		}
		buf.WriteString(fmt.Sprintf("- Rule ID (for response): %s\n\n", rule.ID))
	}

	buf.WriteString("## Code\n\n")
	buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
	buf.WriteString(code)
	buf.WriteString("\n```\n\n")

	buf.WriteString(`Return ONLY a JSON object with this exact structure (no markdown, no explanation):
{
  "violations": [
    {
      "ruleId": "MD-001",
      "line": 42,
      "severity": "error",
      "message": "Specific description of the violation found",
      "suggestion": "How to fix the issue",
      "confidence": 0.95,
      "code": "the violating code line"
    }
  ]
}

Rules for analysis:
1. Only report REAL violations you can see in the code
2. Do NOT report a violation unless you are confident it exists in the provided code
3. For each rule, check if the code violates it — if not, do not include it in violations
4. Be specific about line numbers and code snippets
5. Confidence should be 0.0-1.0: 0.9+ for clear violations, 0.5-0.8 for possible issues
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
