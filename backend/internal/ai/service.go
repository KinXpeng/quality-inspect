package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"quality-inspect/internal/models"
)

// Service wraps an OpenAI-compatible API for code analysis
type Service struct {
	config models.AIConfig
	client *http.Client

	// Circuit breaker state
	consecutiveFailures int
	circuitOpen         bool
	circuitOpenedAt     time.Time
	mu                  sync.Mutex
}

// NewService creates a new AI service with the given config
func NewService(config models.AIConfig) *Service {
	return &Service{
		config: config,
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   10 * time.Second, // 连接超时 10s（之前无限制）
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 30 * time.Second,
				IdleConnTimeout:       90 * time.Second,
			},
		},
	}
}

// CircuitOpen returns true if the circuit breaker is tripped (service considered down).
func (s *Service) CircuitOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.circuitOpen {
		return false
	}
	// 熔断 30s 后自动半开，允许探测请求
	if time.Since(s.circuitOpenedAt) > 30*time.Second {
		s.circuitOpen = false
		s.consecutiveFailures = 0
		return false
	}
	return true
}

// recordSuccess resets the circuit breaker on a successful call.
func (s *Service) recordSuccess() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consecutiveFailures = 0
	s.circuitOpen = false
}

// recordFailure increments the failure counter and trips the circuit if threshold reached.
func (s *Service) recordFailure() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consecutiveFailures++
	if s.consecutiveFailures >= 3 {
		s.circuitOpen = true
		s.circuitOpenedAt = time.Now()
	}
}

// isRetryableStatus determines whether an HTTP status code is worth retrying.
// 429 (rate limit), 502/503/504 (gateway/timeout) are transient and retryable.
// 500 (internal server error) is NOT retryable — it means the provider is broken,
// not temporarily overloaded. Retrying 500 just wastes time.
func isRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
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

type AIViolation struct {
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
	Violations []AIViolation `json:"violations"`
}

// ---- batch triage types ----

// CodeSection represents a focused region of code around a regex match.
type CodeSection struct {
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Code      string `json:"code"`
}

// TriageFileResult is a single file recommendation from the AI triage pass.
type TriageFileResult struct {
	Path     string `json:"path"`
	Priority int    `json:"priority"` // 1 = highest
	Reason   string `json:"reason"`
}

type triageResponse struct {
	Files []TriageFileResult `json:"files"`
}

// FileSummaryInput is the input format for batch triage (mirrors checker.FileSummary
// but defined here to avoid a circular import).
type FileSummaryInput struct {
	Path        string   `json:"path"`
	IssuesFound int      `json:"issuesFound"`
	TopRules    []string `json:"topRules"`
	Errors      int      `json:"errors"`
	Warnings    int      `json:"warnings"`
	Info        int      `json:"info"`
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
) ([]AIViolation, error) {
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

// AnalyzeWithSystemPrompt uses a pre-built system prompt (from BuildSystemPrompt)
// to avoid rebuilding the static rules+principles section for every file.
// This allows the AI model to reuse its KV cache for the system prompt across
// multiple file reviews, reducing per-file processing overhead significantly.
func (s *Service) AnalyzeWithSystemPrompt(
	ctx context.Context,
	systemPrompt string, filePath string, language string, code string,
	resultCh chan<- []AIViolation,
) {
	userPrompt := BuildUserPrompt(filePath, language, code)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens: 4000,
	}
	body, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		log.Printf("[AI FAST] AI call failed for %s: %v", filePath, err)
		resultCh <- nil
		return
	}
	violations, err := parseAIResponse(body)
	if err != nil {
		log.Printf("[AI FAST] parse failed for %s: %v", filePath, err)
		resultCh <- nil
		return
	}
	resultCh <- violations
}

// AnalyzeFast uses a pre-built system prompt (from BuildSystemPrompt) and
// returns violations directly. This is the synchronous version of
// AnalyzeWithSystemPrompt, convenient for goroutine-based parallel processing.
func (s *Service) AnalyzeFast(
	ctx context.Context,
	systemPrompt string, filePath string, language string, code string,
) ([]AIViolation, error) {
	userPrompt := BuildUserPrompt(filePath, language, code)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens: 4000,
	}
	body, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		return nil, err
	}
	return parseAIResponse(body)
}

// AnalyzeWithRulesCtx is AnalyzeWithRules with context support for timeout/cancellation.
// Internally runs AnalyzeWithRules in a goroutine, returns ctx.Err() if context times out.
func (s *Service) AnalyzeWithRulesCtx(
	ctx context.Context,
	filePath string, language string, code string, rules []models.CheckRule, maxLines int,
) ([]AIViolation, error) {
	type result struct {
		violations []AIViolation
		err        error
	}
	resCh := make(chan result, 1)
	go func() {
		v, err := s.AnalyzeWithRules(filePath, language, code, rules, maxLines)
		resCh <- result{v, err}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-resCh:
		return r.violations, r.err
	}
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
func (s *Service) OptimizeRules(mdContent string, docName string) ([]AIViolation, error) {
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

// BatchTriage sends file summaries to AI in ONE call and returns which files
// are most likely to have REAL issues (not regex false positives).
// This replaces N per-file API calls with 1 triage call.
func (s *Service) BatchTriage(ctx context.Context, summaries []FileSummaryInput, maxFiles int) ([]TriageFileResult, error) {
	if len(summaries) == 0 {
		return nil, nil
	}

	prompt := buildTriagePrompt(summaries, maxFiles)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: "You are a code quality triage expert. Output ONLY valid JSON, no markdown wrapping.",
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		MaxTokens: 2000,
	}

	raw, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		return nil, err
	}

	var resp triageResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		// Try to extract JSON from markdown wrapping
		cleaned := extractJSONFromMarkdown(raw)
		if err2 := json.Unmarshal([]byte(cleaned), &resp); err2 != nil {
			log.Printf("[AI TRIAGE] parse failed, raw(len=%d): %s", len(raw), truncate(raw, 300))
			return nil, fmt.Errorf("parse triage response: %w", err)
		}
	}

	// Sort by priority
	sort.Slice(resp.Files, func(i, j int) bool {
		return resp.Files[i].Priority < resp.Files[j].Priority
	})

	log.Printf("[AI TRIAGE] AI recommended %d files for deep analysis (from %d candidates)", len(resp.Files), len(summaries))
	return resp.Files, nil
}

// AnalyzeSections sends focused code regions + only matched rules to AI.
// This is much cheaper than sending the entire file + all rules.
// sections: code regions around regex-matched lines (±context lines)
// matchedRules: only rules that actually matched in regex for this file
func (s *Service) AnalyzeSections(
	ctx context.Context,
	systemPrompt string,
	filePath string,
	language string,
	sections []CodeSection,
	matchedRules []models.CheckRule,
) ([]AIViolation, error) {
	if len(sections) == 0 {
		return nil, nil
	}

	// Build a focused system prompt with only the relevant rules
	focusedSystem := buildFocusedSystemPrompt(matchedRules)

	// Build user prompt with code sections instead of full file
	userPrompt := buildSectionsPrompt(filePath, language, sections)

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: focusedSystem},
			{Role: "user", Content: userPrompt},
		},
		MaxTokens: 3000,
	}

	body, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		return nil, err
	}
	return parseAIResponse(body)
}

// ---- internal ----

func (s *Service) callAPI(req chatRequest) (string, error) {
	return s.callAPIWithContext(context.Background(), req)
}

// callAPIWithContext is callAPI with context support for timeout/cancellation.
//
// Retry policy (v2 — 2026-07-22):
//   - Network errors: retry up to 2 times (2s / 4s backoff)
//   - 429 Too Many Requests: retry up to 2 times, respect Retry-After header
//   - 502/503/504 (gateway/timeout): retry up to 2 times (transient)
//   - 500 Internal Server Error: DO NOT retry (provider is broken, not busy)
//   - 400/401/403/404: DO NOT retry (client error)
//
// Circuit breaker:
//   - After 3 consecutive failures, the circuit opens for 30s
//   - While open, all calls fail fast without touching the network
func (s *Service) callAPIWithContext(ctx context.Context, req chatRequest) (string, error) {
	// 熔断器检查：如果熔断器打开，直接快速失败
	if s.CircuitOpen() {
		return "", fmt.Errorf("AI 服务已熔断（连续 3 次调用失败），30 秒内跳过所有 AI 请求")
	}

	data, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	endpoint := buildChatURL(s.config.Endpoint, s.config.UseFullPath)
	if endpoint == "" {
		return "", fmt.Errorf("endpoint 未配置")
	}

	// 最多重试 2 次（总共 3 次尝试: attempt 0, 1, 2）
	maxRetries := 2
	backoffs := []time.Duration{2 * time.Second, 4 * time.Second}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(data))
		if err != nil {
			return "", fmt.Errorf("create request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+s.config.APIKey)

		resp, err := s.client.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("API request failed: %w", err)
			s.recordFailure()
			if attempt < maxRetries {
				wait := backoffs[attempt]
				log.Printf("[AI] request error (attempt %d/%d), retrying in %v: %v", attempt+1, maxRetries+1, wait, err)
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(wait):
				}
				continue
			}
			return "", lastErr
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("read response: %w", err)
			s.recordFailure()
			if attempt < maxRetries {
				wait := backoffs[attempt]
				log.Printf("[AI] read error (attempt %d/%d), retrying in %v", attempt+1, maxRetries+1, wait)
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(wait):
				}
				continue
			}
			return "", lastErr
		}

		// ---- Status-based routing ----

		// 成功
		if resp.StatusCode == http.StatusOK {
			s.recordSuccess()
			var chatResp chatResponse
			if err := json.Unmarshal(body, &chatResp); err != nil {
				return extractStreamContent(body), nil
			}
			if len(chatResp.Choices) == 0 {
				log.Printf("[AI] empty choices in response, returning empty")
				return "", nil
			}
			content := chatResp.Choices[0].Message.Content
			if strings.TrimSpace(content) == "" && strings.TrimSpace(chatResp.Choices[0].Message.ReasoningContent) != "" {
				log.Printf("[AI] content empty; falling back to reasoning_content (len=%d)", len(chatResp.Choices[0].Message.ReasoningContent))
				content = chatResp.Choices[0].Message.ReasoningContent
			}
			return content, nil
		}

		// 可重试状态码: 429 / 502 / 503 / 504
		if isRetryableStatus(resp.StatusCode) {
			s.recordFailure()
			snippet := strings.TrimSpace(string(body))
			if len(snippet) > 200 {
				snippet = snippet[:200] + "..."
			}
			lastErr = fmt.Errorf("API 服务暂时不可用（HTTP %d）：%s", resp.StatusCode, snippet)

			if attempt < maxRetries {
				wait := backoffs[attempt]
				if ra := resp.Header.Get("Retry-After"); ra != "" {
					if secs, err := strconv.Atoi(ra); err == nil && secs > 0 && secs < 60 {
						wait = time.Duration(secs) * time.Second
					}
				}
				log.Printf("[AI] HTTP %d (retryable, attempt %d/%d), retrying in %v: %s",
					resp.StatusCode, attempt+1, maxRetries+1, wait, snippet)
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(wait):
				}
				continue
			}
			log.Printf("[AI] HTTP %d retries exhausted after %d attempts", resp.StatusCode, maxRetries+1)
			return "", lastErr
		}

		// 不可重试状态码: 400/401/403/404/500 等 — 直接失败，不重试
		s.recordFailure()
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 300 {
			snippet = snippet[:300] + "..."
		}
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return "", fmt.Errorf("API 鉴权失败（HTTP 401）：API Key 无效或已过期。请到供应商平台确认 Key 状态")
		case http.StatusForbidden:
			return "", fmt.Errorf("API 拒绝访问（HTTP 403）：可能是余额不足或权限受限")
		case http.StatusNotFound:
			return "", fmt.Errorf("API 地址无效（HTTP 404）：请检查 endpoint 路径。请求地址：%s", endpoint)
		case http.StatusInternalServerError:
			return "", fmt.Errorf("AI 服务内部错误（HTTP 500）：模型服务异常，已跳过。响应片段：%s", snippet)
		default:
			return "", fmt.Errorf("API 错误（HTTP %d）：%s", resp.StatusCode, snippet)
		}
	}

	return "", lastErr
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
			// No closing ```, take everything after opening ```
			raw = raw[start:]
		}
	}

	// 2. Extract the outermost JSON object boundaries
	startIdx := strings.Index(raw, "{")
	if startIdx < 0 {
		// 没找到 JSON — AI 可能返回了纯文本（如思考过程、解释、规则描述等）。
		// 这种情况不视为错误，按"无违规"处理，scan 继续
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

	// 5. Fallback: try to extract individual violation objects if the outer wrapper is broken
	violations := extractViolationsFallback(raw)
	if len(violations) > 0 {
		log.Printf("[AI] fallback extraction: %d violations", len(violations))
		return violations, nil
	}

	// 6. AI 返回了纯文本（不是 JSON 格式）。这不算"错误"，
	// 只是 AI 没有返回结构化结果。按"未发现违规"处理，scan 继续
	log.Printf("[AI] AI returned non-JSON response (likely text explanation), treating as 0 violations. raw (first 200): %s", truncate(original, 200))
	return []AIViolation{}, nil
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
func extractViolationsFallback(raw string) []AIViolation {
	var violations []AIViolation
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
		var v AIViolation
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
// BuildSystemPrompt generates the static part of the analysis prompt that
// remains identical for every file in a scan: rules list + anti-false-positive principles.
// This can be used as the AI system prompt, allowing the model to cache
// (KV cache) this static context across multiple file reviews — dramatically
// reducing token processing overhead per file.
func BuildSystemPrompt(rules []models.CheckRule) string {
	var buf strings.Builder

	buf.WriteString("你是一位严谨的代码质量审查工程师。核心职责：只报告真实违规，宁可漏报也不要误报。\n")
	buf.WriteString("绝对禁止套用规则模板答案。每条违规必须基于实际代码分析。\n\n")

	buf.WriteString("## 审查规则（以下规则对所有待审查文件生效）\n\n")
	buf.WriteString("重要：上面列出的【违规特征】【正确做法】【修复建议】仅供参考，严禁直接复制为违规报告。\n\n")

	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### 规则 [%s] — %s\n", rule.ID, rule.Name))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("检查目标: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("违规特征(参考): %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("正确做法(参考): %s\n", rule.GoodExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("修复建议: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 关键审查原则\n\n")
	buf.WriteString("### 00. 严禁套用模板答案\n")
	buf.WriteString("- 禁止直接复制规则描述作为 message\n")
	buf.WriteString("- 禁止直接复制规则的【违规特征】【正确做法】作为 suggestion\n")
	buf.WriteString("- 必须说明具体行号 + 代码片段 + 具体违规字符\n\n")

	buf.WriteString("### 01. 命名规范类规则判定标准\n")
	buf.WriteString("第1步: 找拼音(yonghu,shijian,mima,denglu,zhuce等)或中文(用户,时间,密码等)\n")
	buf.WriteString("第2步: 找中英混合(userName中文等)\n")
	buf.WriteString("第3步: 纯英文(route,ref,useRoute,onMounted等) -> 不是违规,不报告\n\n")

	buf.WriteString("### 02. 绝对安全名单(不要报违规)\n")
	buf.WriteString("- 英文单词: route,router,ref,user,name,list,data,error,info,request,response,next,tick,mounted,computed,watch,props,state\n")
	buf.WriteString("- Vue API: onMounted,onUnmounted,useRoute,useRouter,defineProps,defineEmits,createApp,provide,inject,nextTick\n")
	buf.WriteString("- 路由: createRouter,createWebHistory,push,replace,go,back\n")
	buf.WriteString("- React: useState,useEffect,useMemo,useCallback,useRef,useContext,useNavigate\n")
	buf.WriteString("- 框架关键字: import,export,default,function,return,const,let,var,class,extends,new,this\n\n")

	buf.WriteString("### 03. 报告格式\n")
	buf.WriteString("- ruleId: 从规则列表精确选取\n")
	buf.WriteString("- line: 实际行号(从1开始)\n")
	buf.WriteString("- message: 必须包含 行号+代码片段+违规字符\n")
	buf.WriteString("- suggestion: 针对本次违规的具体改法\n")
	buf.WriteString("- code: 该行完整原文\n")
	buf.WriteString("- confidence: <0.6不报告, 0.9+明确违规\n\n")

	buf.WriteString("### 04. 输出格式\n")
	buf.WriteString(`{"violations":[{"ruleId":"x","line":N,"severity":"w","message":"...","suggestion":"...","confidence":0.95,"code":"..."}]}`)
	buf.WriteString("\n\n")

	buf.WriteString("### 05. 输出前自检\n")
	buf.WriteString("1.我引用的违规字符真的存在于代码中?\n")
	buf.WriteString("2.我是否对纯英文标识符(router,ref,onMounted)误报?\n")
	buf.WriteString("3.我是否对框架/库合法调用(import,export)误报?\n")
	buf.WriteString("4.suggestion是否针对本次违规而非通用模板?\n\n")

	return buf.String()
}

// BuildUserPrompt generates only the variable part of the analysis prompt:
// the file name and code to review. Used together with BuildSystemPrompt.
func BuildUserPrompt(filePath string, language string, code string) string {
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("审查文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}
	buf.WriteString("\n代码:\n")
	buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
	buf.WriteString(code)
	buf.WriteString("\n```\n")
	return buf.String()
}

// buildAnalysisPrompt constructs the prompt for AI code analysis.
// Uses Chinese, requires specific evidence for each violation, and includes
// anti-false-positive guidelines to prevent the AI from misclassifying clean code.
func buildAnalysisPrompt(filePath string, language string, code string, rules []models.CheckRule) string {
	var buf strings.Builder

	buf.WriteString("你是一位严谨的代码质量审查工程师。你的核心职责是：\n")
	buf.WriteString("**只报告真实存在的违规，宁可漏报也不要误报**。\n")
	buf.WriteString("每一次误报都会浪费开发者的时间，损害工具的可信度。\n\n")

	buf.WriteString(fmt.Sprintf("待审查文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}

	buf.WriteString("\n## 审查规则\n\n")
	buf.WriteString("以下是本次扫描要应用的规则，每条规则都有明确的检查目标和违规特征：\n\n")

	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### 规则 [%s] — %s\n", rule.ID, rule.Name))
		buf.WriteString(fmt.Sprintf("严重度: %s\n", rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("检查目标: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("**违规特征**: %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("**正确做法**: %s\n", rule.GoodExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("修复建议: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 待审查的代码\n\n")
	buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
	buf.WriteString(code)
	buf.WriteString("\n```\n\n")

	buf.WriteString(`## 关键审查原则（务必严格遵守，避免误判）

### 1. 证据要求（最重要）
**对每条违规，你必须能回答以下问题**：
- 这一行具体哪段代码（变量名 / 函数名 / 行号）违反了规则？
- 规则描述中的"违规特征"是什么？这段代码如何匹配该特征？
- 为什么你认为这是违规而不是正确做法？

如果不能给出具体答案，**不要报告**。

### 2. 误报高发区（务必小心）

**【命名规范类规则】**
- "禁止拼音/中文/中英混合"类规则：
  - 常见英文单词（route, ref, user, name, list, data, error, info, request, response, next, tick, computed, watch, props, state, ref, mounted, unmounted）**不是拼音**，是标准英文
  - 框架 API 名（useRoute, useRouter, ref, onMounted, nextTick, createRouter, push, replace）**不是违规**
  - 第三方库名（import, export, defineProps, defineEmits, createApp）**不是违规**
  - **只有** 看起来像拼音（yonghu, shijian, mima）或中文（用户, 时间, 密码）的命名才算违规
  - 驼峰命名（userName, getUserList, handleClick, isLoading）**是标准英文命名**，不要报违规
  - 下划线命名（user_name, max_page_size）**虽然不规范但不是"中文/拼音"**，如果规则只是禁止中文/拼音，不要报

**【注释规范类规则】**
- 注释**存在**即可，不要因为风格（如 // 还是 /** */）判断为违规除非规则明确要求
- "缺少注释"类规则：检查函数/类等**确实没有**任何注释才算违规

**【方法定义类规则】**
- "禁止 function 声明"：检查的是 function 关键字声明的函数（function foo() {}），不是箭头函数（const foo = () => {}）
- 库/框架调用（如 v-for、v-if）**不是 function 声明**

**【代码风格类规则】**
- "使用 const 替代 let"：let 用于变量会改变的情况（如循环计数器、状态变量）**不算违规**
- "使用 === 替代 =="：检查严格相等时，== 确实是违规

### 3. 报告格式要求

- **ruleId**: 必须从上面规则列表中**精确选取**，不要编造
- **line**: 必须是代码中违规所在的实际行号（从 1 开始）
- **severity**: 使用规则列表中标注的严重度
- **message**: 用中文，**具体说明**："哪个变量/函数/类、为什么是违规"
- **suggestion**: 用中文，**给出具体改法**（最好附上正确代码示例）
- **code**: 必须是该行的**完整原文**，不要省略
- **confidence**: 你对该违规的把握程度
  - **0.9-1.0**: 非常确定（必须报告）
  - **0.7-0.9**: 较确定（报告）
  - **0.6-0.7**: 可能（**谨慎报告**，给出具体理由）
  - **<0.6**: 不确定（**不报告**）

### 4. 输出格式

只输出 JSON，不要任何 markdown 包装或解释文字：

{
  "violations": [
    {
      "ruleId": "从规则列表精确选取",
      "line": 实际行号,
      "severity": "error|warning|info|hint",
      "message": "中文，具体说明：哪个变量/函数、为什么违规",
      "suggestion": "中文，给出具体改法，最好附正确代码",
      "confidence": 0.95,
      "code": "该行代码原文"
    }
  ]
}

### 5. 最终自检

输出前请自检：
- 我列出的每条违规，是否能用一句话清楚说明"代码 X 处 Y 违反了 Z 规则"？
- 我是否给 framework/库的合法用法判了违规？
- 我是否对正确的英文命名判了拼音违规？

如果有任何不肯定的，**降低 confidence 或删除该项**。
`)

	// 追加：严禁套用模板答案（独立写，避免 raw string 反引号问题）
	buf.WriteString("\n\n## ⚠️ 严禁套用模板答案（AI 最常犯的错误！）\n\n")
	buf.WriteString("### 错误示范（绝对禁止这样输出）\n")
	buf.WriteString("- ❌ 直接复制规则描述作为 message\n")
	buf.WriteString("- ❌ 直接复制规则中的【违规特征】【正确做法】作为 suggestion\n")
	buf.WriteString("- ❌ message 中没有具体说明哪个变量名包含什么具体违规字符\n\n")
	buf.WriteString("### 正确示范（必须这样输出）\n")
	buf.WriteString("- ✅ 第 31 行代码 const yonghuList = [] 中，变量名 'yonghuList' 包含拼音 'yonghu'（意为用户）\n")
	buf.WriteString("- ✅ 第 45 行代码 const mima = '123' 中，变量名 'mima' 是拼音（=密码），建议改为 password\n\n")
	buf.WriteString("### 绝对安全名单（识别为英文，不要报违规）\n")
	buf.WriteString("- 常见英文单词：route, router, ref, user, name, list, data, error, info, request, response, next, tick, mounted, computed, watch, props, state, page, app, view, form, input, button, modal, table, item, value, key, index, count, size, type, status, code, msg, text, label, title, content, desc, url, src, href, id, total, limit, offset, sort, order, filter, group, mode, flag, time, date\n")
	buf.WriteString("- Vue 组合式 API：ref, reactive, computed, watch, onMounted, onUnmounted, useRoute, useRouter, useStore, nextTick, defineProps, defineEmits, createApp, provide, inject\n")
	buf.WriteString("- 路由：createRouter, createWebHistory, push, replace, go, back\n")
	buf.WriteString("- React Hooks：useState, useEffect, useMemo, useCallback, useRef, useContext, useNavigate\n")
	buf.WriteString("- 框架关键字：import, export, default, function, return, const, let, var, class, extends, new, this, void, null, undefined, true, false\n\n")
	buf.WriteString("### 命名类违规的判定步骤\n")
	buf.WriteString("1. 在代码中查找含有拼音特征的标识符（yonghu, shijian, mima, denglu, zhuce 等）或中文字符（用户, 时间, 密码 等）\n")
	buf.WriteString("2. 查找中英混合（如 userName中文）\n")
	buf.WriteString("3. 如果只是纯英文（userName, route, ref 等）→ 不是违规，不要报告\n\n")
	buf.WriteString("### 强制证据要求\n")
	buf.WriteString("对每条违规，message 字段必须包含 3 项：\n")
	buf.WriteString("- (a) 具体行号（如 第 31 行）\n")
	buf.WriteString("- (b) 具体代码片段（用反引号包起来）\n")
	buf.WriteString("- (c) 具体违规字符（具体的拼音片段或中文字符）\n\n")
	buf.WriteString("**如果 message 缺少这 3 项中的任何一项，不要报告这条违规。**\n\n")
	buf.WriteString("### 输出前必做的自检\n")
	buf.WriteString("1. 我引用的违规字符（拼音片段或中文字符）是否真的存在于代码中？\n")
	buf.WriteString("2. 我是否对纯英文标识符（router, useRoute, ref, onMounted, defineProps）误报？\n")
	buf.WriteString("3. 我是否对框架/库合法调用（import, export, v-for, defineProps）误报？\n")
	buf.WriteString("4. suggestion 是否针对本次违规的具体改法，而不是通用模板？\n\n")
	buf.WriteString("**任何一条不能通过自检，降低 confidence 或删除该项。**\n")

	return buf.String()
}

// ---- triage & section prompt builders ----

// buildTriagePrompt creates a compact prompt for AI batch triage.
// It sends file summaries and asks AI to pick the top candidates for deep analysis.
func buildTriagePrompt(summaries []FileSummaryInput, maxFiles int) string {
	var buf strings.Builder
	buf.WriteString("你是代码质量分诊专家。以下是 regex 扫描发现的候选文件摘要。\n")
	buf.WriteString("请选出最可能有**真实代码质量问题**（非 regex 误报）的文件，按优先级排序。\n")
	buf.WriteString(fmt.Sprintf("最多返回 %d 个文件。如果候选文件不足 %d 个，返回全部有效文件。\n\n", maxFiles, maxFiles))
	buf.WriteString("## 判断标准\n")
	buf.WriteString("- error 级别问题权重最高（可能是 bug 或安全漏洞）\n")
	buf.WriteString("- 多个不同规则同时命中 → 更可能是真问题\n")
	buf.WriteString("- 命名规范类规则容易误报，谨慎评估\n\n")
	buf.WriteString("## 候选文件\n\n")

	for i, s := range summaries {
		buf.WriteString(fmt.Sprintf("%d. **%s** — %d 个问题 (error:%d, warning:%d, info:%d), 命中规则: %s\n",
			i+1, s.Path, s.IssuesFound, s.Errors, s.Warnings, s.Info,
			strings.Join(s.TopRules, ", ")))
	}

	buf.WriteString("\n## 输出格式\n")
	buf.WriteString("只输出 JSON，不要 markdown 包裹：\n")
	buf.WriteString(`{"files":[{"path":"src/foo.ts","priority":1,"reason":"3个error级别安全问题"},...]}`)
	buf.WriteString("\n")
	return buf.String()
}

// buildFocusedSystemPrompt creates a compact system prompt containing only
// the rules that actually matched in the regex scan for a specific file.
// This is much smaller than the full BuildSystemPrompt output.
func buildFocusedSystemPrompt(matchedRules []models.CheckRule) string {
	var buf strings.Builder
	buf.WriteString("你是一位严谨的代码质量审查工程师。只报告真实违规，不要猜测。\n\n")
	buf.WriteString("## 适用规则\n\n")

	for _, rule := range matchedRules {
		buf.WriteString(fmt.Sprintf("### [%s] %s\n", rule.ID, rule.Name))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- 检查: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- 违规特征: %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("- 正确做法: %s\n", rule.GoodExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- 修复: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 输出格式\n")
	buf.WriteString(`{"violations":[{"ruleId":"X","line":N,"severity":"w","message":"具体说明","suggestion":"具体改法","confidence":0.9,"code":"原文"}]}`)
	buf.WriteString("\n\n")
	buf.WriteString("注意: confidence<0.6 不报告，message 必须包含具体行号和违规代码片段。\n")
	return buf.String()
}

// buildSectionsPrompt creates a user prompt containing only the code regions
// around regex-matched lines, not the entire file.
func buildSectionsPrompt(filePath string, language string, sections []CodeSection) string {
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("审查文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}
	buf.WriteString(fmt.Sprintf("\n以下代码区域被 regex 预扫命中，请逐段审查：\n\n"))

	for i, sec := range sections {
		buf.WriteString(fmt.Sprintf("--- 区域 %d (行 %d-%d) ---\n", i+1, sec.StartLine, sec.EndLine))
		buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
		buf.WriteString(sec.Code)
		buf.WriteString("\n```\n\n")
	}
	return buf.String()
}

// extractJSONFromMarkdown tries to extract JSON content from markdown code blocks.
func extractJSONFromMarkdown(raw string) string {
	// Try to find content between ```json and ```
	if idx := strings.Index(raw, "```json"); idx >= 0 {
		start := idx + 7
		if end := strings.Index(raw[start:], "```"); end >= 0 {
			return raw[start : start+end]
		}
		return raw[start:]
	}
	if idx := strings.Index(raw, "```"); idx >= 0 {
		start := idx + 3
		if nl := strings.Index(raw[start:], "\n"); nl >= 0 {
			start += nl + 1
		}
		if end := strings.Index(raw[start:], "```"); end >= 0 {
			return raw[start : start+end]
		}
		return raw[start:]
	}
	// Try to find first { and last }
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		return raw[start : end+1]
	}
	return raw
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
