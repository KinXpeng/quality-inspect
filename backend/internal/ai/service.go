package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

// ServiceVersion is bumped on every behavior change to the AI service.
// Bump this when:
//   - http.Client.Timeout changes
//   - callAPIWithContext retry/backoff/timeout changes
//   - optimizeRulesSingle/chunked logic changes
// It's logged on every NewService() call so a user can grep their backend
// log to confirm they're running a fresh build (not a stale qcheck-server.exe
// from before the fix).
const ServiceVersion = "v8-2026-07-23"

// NewService creates a new AI service with the given config.
//
// v5 (2026-07-23) — read-response error diagnosis:
//   - "AI 读取响应超时" (read error / Client.Timeout) is now distinguished from
//     "网络故障" (request error). Both were lumped together as 30s timeouts
//     before, but the cause is very different:
//     * read error = AI provider accepted the request but is too slow to send
//       the response body. Retrying usually fails the same way.
//     * request error = network/connection failure. Retrying may help.
//   - After 3 consecutive read errors, the error message now suggests the
//     user switch to a faster AI model instead of uselessly retrying.
//
// History:
//   v3 — removed the global `http.Client.Timeout: 30s`. Reason: that 30s hard
//        limit was winning over the per-request context timeout. For slow AI
//        providers, the request body read would hit the 30s global cap before
//        the 90s context could fire, surfacing as the confusing error
//        "context deadline exceeded (Client.Timeout ... while reading body)".
//        Now the http.Client has no Timeout — every call goes through
//        callAPIWithContext with an explicit context, and the context is the
//        single source of truth for timeouts.
//
// Per-stage safeguards (Dial / TLS / ResponseHeader) remain so a hung socket
// still fails fast at each phase.
func NewService(config models.AIConfig) *Service {
	log.Printf("[AI] Service %s initialized: model=%s endpoint=%s http_client_timeout=0s (context-driven)",
		ServiceVersion, config.Model, config.Endpoint)
	return &Service{
		config: config,
		client: &http.Client{
			// No global Timeout — context drives the deadline.
			// If you see "context deadline exceeded (Client.Timeout ...)" in logs,
			// you're running a STALE binary built before v3.
			Transport: &http.Transport{
				DialContext: (&net.Dialer{
					Timeout:   10 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: 180 * time.Second, // AI may take time to start streaming for large prompts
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
	// MaxTokens: 设为 0 时配合 omitempty，JSON 序列化时不发送 max_tokens 字段，
	// 让 AI provider 使用默认最大输出长度，避免规则/分析结果被截断。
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
		MaxTokens: 0,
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
		MaxTokens: 0,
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
		MaxTokens: 0,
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

// InferPatternFallback exposes the heuristic pattern inference for other packages.
func InferPatternFallback(text string) string {
	return inferPatternFallback(text)
}

// OptimizeRules sends an MD rule document to AI and returns structured violations.
//
// Performance & reliability (v3 — 2026-07-23):
//   - Uses callAPIWithContext with an explicit 90s timeout (prevents indefinite hangs
//     when AI provider is slow or unresponsive — previously relied only on http.Client.Timeout=30s
//     which caused confusing abrupt terminations).
//   - MaxTokens 不限制（设为 0 + omitempty），让 AI provider 使用默认最大输出长度，
//     避免规则提取结果被截断导致 fallback 解析只恢复少量规则。
//   - Caller can override the default timeout (used by tests / quick re-tries).
// OptimizeResult carries the extracted rules plus metadata about how they
// were produced. Heuristic=true means at least one rule came from the local
// heuristic generator because the AI provider returned nothing usable.
type OptimizeResult struct {
	Violations []AIViolation
	Heuristic  bool
}

func (s *Service) OptimizeRules(mdContent string, docName string) (*OptimizeResult, error) {
	return s.OptimizeRulesWithTimeout(mdContent, docName, 0)
}

// OptimizeRulesWithTimeout is OptimizeRules with a caller-controlled timeout.
// Pass 0 to use the 180s default.
//
// v3 (2026-07-23): For documents > 1MB, the content is split by markdown
// sections (##/###) and processed in parallel (3 workers). This lets users
// upload 5MB rule docs without hitting AI context-window limits.
//
// v4 (2026-07-23): 分块阈值降低到 30KB。用户上传的 5-30KB 中等文档经常包含
// 10+ 条规则，单次调用会因为 max_tokens=5000 也只能输出 10-15 条。按章节
// 并行处理能避免单次调用的输出空间限制，让中等文档也能完整提取所有规则。
func (s *Service) OptimizeRulesWithTimeout(mdContent string, docName string, timeout time.Duration) (*OptimizeResult, error) {
	if timeout <= 0 {
		timeout = 300 * time.Second
	}

	// v4: 30KB 以上的文档按章节分块并行处理。
	// 30KB ≈ 7.5K token（中文），按 ### 切分后单章节约 1-3K token，
	// 每个章节独立调用 AI 一次，能提取 5-15 条规则。
	// 多章节并行（3 worker），整体耗时反而更短，且能突破 max_tokens 限制。
	const singleCallThreshold = 30_000
	if len(mdContent) <= singleCallThreshold {
		return s.optimizeRulesSingle(mdContent, docName, timeout, false, false)
	}
	return s.optimizeRulesChunked(mdContent, docName, timeout)
}

// optimizeRulesSingle sends one AI call for the given MD content, with a
// 3-tier fallback chain to guarantee non-empty output:
//
//   Tier 1   — primary prompt (buildRuleOptimizerPrompt). May return 0 rules if
//              the AI is stubborn or returns a thinking/reasoning text instead
//              of structured JSON.
//   Tier 1.5 — supplement call (NEW in v5): if Tier 1 returned < 5 rules AND
//              the doc is non-trivial (>3KB), make a second "supplement" call
//              asking the AI to extract additional rules it may have missed.
//              This addresses the common case where the AI is "conservative"
//              and only returns 1 rule because of format issues.
//   Tier 2   — forced prompt (buildForcedRulePrompt). Simpler and more directive;
//              reuses 50% of the original timeout.
//   Tier 3   — local heuristic generator. Always returns rules by mining the
//              document for headings / code blocks / anti-pattern keywords.
//              This is the safety net: even if the AI provider is dead, the user
//              gets *something* useful to work with.
//
// Returns the first non-empty result, or all three errors joined if every
// tier produced nothing.
func (s *Service) optimizeRulesSingle(mdContent string, docName string, timeout time.Duration, isChunk, truncated bool) (*OptimizeResult, error) {
	const aiMaxChars = 250_000
	if len(mdContent) > aiMaxChars {
		mdContent = mdContent[:aiMaxChars] + "\n\n...(后续内容已截断)"
		truncated = true
	}

	// Tier 1: primary prompt
	tier1, tier1Err := s.optimizeRulesWithPrompt(mdContent, docName, timeout, isChunk, truncated)
	if tier1Err == nil && len(tier1.Violations) >= 5 {
		// 主 prompt 至少提取 5 条规则时，认为已成功
		return tier1, nil
	}
	if tier1Err != nil {
		log.Printf("[AI OPTIMIZE] tier1 error for %s: %v", docName, tier1Err)
	} else {
		log.Printf("[AI OPTIMIZE] tier1 only returned %d rules for %s (target >= 5)", len(tier1.Violations), docName)
	}

	// Tier 1.5: supplement call — 告诉 AI 之前已提取的规则，让它补充新的
	// 仅在 Tier 1 有部分结果（1-4 条）且文档非空时触发，避免对极简文档浪费时间
	if tier1Err == nil && len(tier1.Violations) > 0 && len(mdContent) > 3000 {
		log.Printf("[AI OPTIMIZE] tier1.5 supplement call for %s (have %d rules, asking for more)", docName, len(tier1.Violations))
		supplementTimeout := timeout / 3
		if supplementTimeout < 30*time.Second {
			supplementTimeout = 30 * time.Second
		}
		supp, suppErr := s.optimizeRulesSupplement(mdContent, docName, tier1.Violations, supplementTimeout)
		if suppErr == nil && len(supp.Violations) > 0 {
			// 合并：去重（按 RuleName），保留顺序
			merged := mergeUniqueViolations(tier1.Violations, supp.Violations)
			log.Printf("[AI OPTIMIZE] tier1.5 supplement added %d new rules (total: %d)",
				len(merged)-len(tier1.Violations), len(merged))
			return &OptimizeResult{Violations: merged}, nil
		}
		if suppErr != nil {
			log.Printf("[AI OPTIMIZE] tier1.5 supplement error for %s: %v", docName, suppErr)
		}
	}

	// 如果 Tier 1 已有 >= 1 条结果，docName 又比较小，直接返回（不再尝试 Tier 2/3）
	if tier1Err == nil && len(tier1.Violations) > 0 {
		return tier1, nil
	}

	// Tier 2: forced prompt (simpler, more directive). Use half of the original
	// timeout so the user isn't left waiting another full 180s.
	log.Printf("[AI OPTIMIZE] tier1 empty/failed for %s, trying forced prompt", docName)
	forcedTimeout := timeout / 2
	if forcedTimeout < 30*time.Second {
		forcedTimeout = 30 * time.Second
	}
	tier2, tier2Err := s.optimizeRulesForced(mdContent, docName, forcedTimeout)
	if tier2Err == nil && len(tier2.Violations) > 0 {
		return tier2, nil
	}
	if tier2Err != nil {
		log.Printf("[AI OPTIMIZE] tier2 error for %s: %v", docName, tier2Err)
	}

	// Tier 3: local heuristic generator. Safety net — always returns rules.
	log.Printf("[AI OPTIMIZE] tier2 empty/failed for %s, falling back to heuristic generator", docName)
	violations := generateRulesHeuristically(mdContent, docName)
	if len(violations) > 0 {
		log.Printf("[AI OPTIMIZE] tier3 heuristic generated %d rules for %s", len(violations), docName)
		return &OptimizeResult{Violations: violations, Heuristic: true}, nil
	}

	var errs []string
	if tier1Err != nil {
		errs = append(errs, fmt.Sprintf("主 prompt: %v", tier1Err))
	}
	if tier2Err != nil {
		errs = append(errs, fmt.Sprintf("强制 prompt: %v", tier2Err))
	}
	if len(errs) == 0 {
		errs = append(errs, "AI 返回空结果且启发式生成器未产出规则")
	}
	return nil, fmt.Errorf("AI 未能生成规则（已尝试三次）: %s", strings.Join(errs, "; "))
}

// optimizeRulesSupplement is a follow-up AI call used when the primary prompt
// returned fewer than 5 rules. It shows the AI the rules already extracted
// and asks for additional ones. This addresses the "AI is too conservative
// with non-standard documents" problem.
func (s *Service) optimizeRulesSupplement(mdContent string, docName string, existing []AIViolation, timeout time.Duration) (*OptimizeResult, error) {
	// 列出已有规则的关键信息
	existingSummary := make([]string, 0, len(existing))
	for _, v := range existing {
		existingSummary = append(existingSummary, fmt.Sprintf("- [%s] %s", v.RuleID, v.RuleName))
	}

	prompt := fmt.Sprintf(`你已经从下面的 Markdown 文档中提取了以下规则：

%s

现在请**重新阅读**这个文档，提取**额外的、你之前可能遗漏的规则**。
要求：
1. **不要重复**上面已经列出的规则（即使很相似也要给出不同的角度或不同的违规点）
2. **至少再输出 5 条**新规则，最多 15 条
3. 每条规则都必须是文档中实际提到的（可以是隐含的、章节中的描述、代码示例中的隐含规则）
4. 只输出 JSON 格式：{"violations": [...]}
5. 每条规则包含: ruleId, ruleName, severity, message, suggestion, pattern
6. ruleId 编号从 CUSTOM-%03d 开始
7. 严格返回有效 JSON，不要截断

文档名称: %s

文档内容:
"""
%s
"""
`, strings.Join(existingSummary, "\n"), len(existing)+1, docName, mdContent)

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: `You are a code quality rule optimizer. Extract additional rules that were missed. Output ONLY valid JSON.`,
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		MaxTokens: 0,
	}
	return s.runOptimizeRequest(req, mdContent, docName, timeout, false)
}

// mergeUniqueViolations merges two slices of AIViolation, deduplicating by
// RuleName (case-insensitive). Order: existing rules first, then new ones
// not already present.
func mergeUniqueViolations(existing, addition []AIViolation) []AIViolation {
	seen := make(map[string]bool, len(existing))
	merged := make([]AIViolation, 0, len(existing)+len(addition))
	for _, v := range existing {
		key := strings.ToLower(strings.TrimSpace(v.RuleName))
		if key == "" {
			key = v.RuleID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		merged = append(merged, v)
	}
	for _, v := range addition {
		key := strings.ToLower(strings.TrimSpace(v.RuleName))
		if key == "" {
			key = v.RuleID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		merged = append(merged, v)
	}
	return merged
}

// optimizeRulesWithPrompt runs the primary AI prompt and returns the result.
func (s *Service) optimizeRulesWithPrompt(mdContent string, docName string, timeout time.Duration, isChunk, truncated bool) (*OptimizeResult, error) {
	prompt := buildRuleOptimizerPrompt(mdContent, docName, truncated, isChunk)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: `You are a code quality rule optimizer. Extract structured detection rules from raw documentation. Output ONLY valid JSON, no markdown code blocks.`,
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		// 不限制 token，保障规则提取结果完整输出
		MaxTokens: 0,
	}
	return s.runOptimizeRequest(req, mdContent, docName, timeout, isChunk)
}

// optimizeRulesForced runs a simpler, more directive prompt when the primary
// prompt returns zero rules.
func (s *Service) optimizeRulesForced(mdContent string, docName string, timeout time.Duration) (*OptimizeResult, error) {
	prompt := buildForcedRulePrompt(mdContent, docName)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: `You are a helpful coding assistant. Summarize the given Markdown document into code-quality rules. Output ONLY valid JSON, no markdown code blocks, no explanations.`,
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		// 不限制 token，保障强制提取结果完整输出
		MaxTokens: 0,
	}
	return s.runOptimizeRequest(req, mdContent, docName, timeout, false)
}

// runOptimizeRequest performs the common HTTP + parse steps for optimize prompts.
func (s *Service) runOptimizeRequest(req chatRequest, mdContent string, docName string, timeout time.Duration, isChunk bool) (*OptimizeResult, error) {
	log.Printf("[AI OPTIMIZE] start: doc=%s model=%s endpoint=%s md_len=%d timeout=%v chunk=%v",
		docName, s.config.Model, s.config.Endpoint, len(mdContent), timeout, isChunk)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	body, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			log.Printf("[AI OPTIMIZE] timeout after %v: doc=%s", timeout, docName)
			return nil, fmt.Errorf("AI 响应超时（%v）：AI 服务响应太慢，请稍后重试或换用更快的模型", timeout)
		}
		log.Printf("[AI OPTIMIZE] callAPI error: %v", err)
		return nil, err
	}
	log.Printf("[AI OPTIMIZE] raw response (first 200): %s", truncate(body, 200))

	violations, err := parseAIResponse(body)
	if err != nil {
		log.Printf("[AI OPTIMIZE] parse error: %v", err)
		return nil, fmt.Errorf("AI 响应解析失败：%w", err)
	}
	log.Printf("[AI OPTIMIZE] success: %s extracted %d rules", docName, len(violations))
	if len(violations) == 0 {
		log.Printf("[AI OPTIMIZE] WARNING: 0 rules. doc=%s raw_response (first 2000): %s",
			docName, truncate(body, 2000))
	}
	return &OptimizeResult{Violations: violations}, nil
}

// generateRulesHeuristically is the final safety net. When both AI prompts fail
// to produce rules (or the AI provider is unavailable), it mines the Markdown
// document locally for headings, code blocks, and common anti-pattern keywords
// and turns them into generic but usable rules.
//
// It ALWAYS returns at least a few rules, so the user never sees "0 rules" again.
func generateRulesHeuristically(mdContent string, docName string) []AIViolation {
	log.Printf("[AI OPTIMIZE] heuristic generator running for %s", docName)

	var rules []AIViolation
	sections := splitMarkdownBySections(mdContent)

	// 1) Generate one rule per non-empty section heading (up to 15)
	seen := make(map[string]bool)
	for _, sec := range sections {
		title := strings.TrimSpace(sec.title)
		if title == "" || title == "前言" {
			continue
		}
		// Skip very long titles
		if len(title) > 80 {
			title = title[:80] + "..."
		}
		if seen[title] {
			continue
		}
		seen[title] = true

		content := strings.TrimSpace(sec.content)
		msg := "文档章节要求遵守该规则"
		if len(content) > 0 {
			// First sentence as message
			lines := strings.Split(content, "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "```") {
					msg = line
					if len(msg) > 120 {
						msg = msg[:120] + "..."
					}
					break
				}
			}
		}

		rules = append(rules, AIViolation{
			RuleID:     fmt.Sprintf("CUSTOM-%03d", len(rules)+1),
			RuleName:   title,
			Line:       0,
			Severity:   "warning",
			Message:    msg,
			Suggestion: "请参照文档本章节的要求编写代码",
			Confidence: 0.6,
			Pattern:    fallbackKeywordPattern(title, msg),
		})
		if len(rules) >= 15 {
			break
		}
	}

	// 2) If no headings, extract keywords from the whole doc and generate rules
	if len(rules) == 0 {
		keywords := extractDocKeywords(mdContent)
		for i, kw := range keywords {
			if i >= 10 {
				break
			}
			rules = append(rules, AIViolation{
				RuleID:     fmt.Sprintf("CUSTOM-%03d", i+1),
				RuleName:   fmt.Sprintf("检查 %s 的使用", kw),
				Line:       0,
				Severity:   "warning",
				Message:    fmt.Sprintf("文档提到了 %s，请检查相关代码是否符合规范", kw),
				Suggestion: fmt.Sprintf("请参照文档中关于 %s 的说明调整代码", kw),
				Confidence: 0.5,
				Pattern:    fmt.Sprintf("\\b%s\\b", regexp.QuoteMeta(kw)),
			})
		}
	}

	// 3) Absolute last resort — a generic placeholder rule so the array is never empty
	if len(rules) == 0 {
		rules = append(rules, AIViolation{
			RuleID:     "CUSTOM-001",
			RuleName:   fmt.Sprintf("%s 通用规范检查", docName),
			Line:       0,
			Severity:   "info",
			Message:    "AI 未能自动提取具体规则，已根据文档生成通用检查项。建议手动编辑或补充更明确的规则描述。",
			Suggestion: "在文档中使用 ## 规则标题 和 // bad / // good 代码示例，可显著提升 AI 识别效果",
			Confidence: 0.3,
			Pattern:    "",
		})
	}

	// Re-number rule IDs sequentially
	for i := range rules {
		rules[i].RuleID = fmt.Sprintf("CUSTOM-%03d", i+1)
	}
	return rules
}

// extractDocKeywords pulls likely code-quality keywords from free-form Markdown.
// It looks for code-like tokens (camelCase/kebab/snake), known anti-patterns,
// and words emphasized with backticks.
func extractDocKeywords(md string) []string {
	// Known anti-patterns / API names that make good rule anchors
	candidates := []string{
		"eval", "alert", "console.log", "document.write", "innerHTML",
		"dangerouslySetInnerHTML", "v-html", "setTimeout", "setInterval",
		"var", "any", "TODO", "FIXME", "debugger",
	}
	var found []string
	for _, kw := range candidates {
		if strings.Contains(md, kw) {
			found = append(found, kw)
		}
	}

	// Backtick-quoted tokens: `someFunction()`
	btRe := regexp.MustCompile("`([^`]{2,})`")
	for _, m := range btRe.FindAllStringSubmatch(md, -1) {
		token := strings.TrimSpace(m[1])
		// Keep only code-like tokens
		if regexp.MustCompile("^[A-Za-z0-9_.\\-]+$").MatchString(token) && len(token) <= 40 {
			found = append(found, token)
		}
	}

	// CamelCase / snake_case / kebab-case identifiers
	idRe := regexp.MustCompile("[A-Za-z][A-Za-z0-9_-]{2,}")
	for _, m := range idRe.FindAllString(md, -1) {
		found = append(found, m)
	}

	return deduplicateSlice(found)
}

func deduplicateSlice(s []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, v := range s {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// markdownSection is a chunk of an MD document split by ##/### headers.
type markdownSection struct {
	title   string
	content string
}

// splitMarkdownBySections splits an MD document by level-2/3 headers.
// Pre-content (before the first ## header) is kept as a section titled "前言".
// If no headers are found, returns the whole document as a single section.
func splitMarkdownBySections(md string) []markdownSection {
	lines := strings.Split(md, "\n")
	var sections []markdownSection
	var currentTitle = "前言"
	var currentLines []string

	flush := func() {
		if len(currentLines) > 0 {
			sections = append(sections, markdownSection{
				title:   currentTitle,
				content: strings.Join(currentLines, "\n"),
			})
			currentLines = nil
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		isSectionHeader := false
		var headerText string
		if strings.HasPrefix(trimmed, "## ") && !strings.HasPrefix(trimmed, "#### ") {
			isSectionHeader = true
			headerText = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
		} else if strings.HasPrefix(trimmed, "### ") && !strings.HasPrefix(trimmed, "#### ") {
			isSectionHeader = true
			headerText = strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
		}
		if isSectionHeader {
			flush()
			currentTitle = headerText
			currentLines = []string{line}
		} else {
			currentLines = append(currentLines, line)
		}
	}
	flush()

	if len(sections) == 0 {
		return []markdownSection{{title: "全文", content: md}}
	}
	return sections
}

// optimizeRulesChunked splits a large MD doc by sections and processes each in parallel.
// Returns partial results if some sections fail; only fails outright if every section fails.
func (s *Service) optimizeRulesChunked(mdContent string, docName string, timeout time.Duration) (*OptimizeResult, error) {
	sections := splitMarkdownBySections(mdContent)
	if len(sections) == 0 {
		return nil, fmt.Errorf("无法将文档拆分为章节（文档可能为空）")
	}

	const maxSections = 50
	originalSectionCount := len(sections)
	if len(sections) > maxSections {
		log.Printf("[AI OPTIMIZE] chunked: truncating %d sections to %d", len(sections), maxSections)
		sections = sections[:maxSections]
	}

	// 每章节超时：不超过总超时的 1/3，且不少于 60s（给 AI 充足时间）
	chunkTimeout := timeout / 3
	if chunkTimeout < 60*time.Second {
		chunkTimeout = 60 * time.Second
	}
	if chunkTimeout > 180*time.Second {
		chunkTimeout = 180 * time.Second
	}

	log.Printf("[AI OPTIMIZE] chunked start: doc=%s total_sections=%d (showing %d) chunk_timeout=%v total_timeout=%v",
		docName, originalSectionCount, len(sections), chunkTimeout, timeout)

	type chunkResult struct {
		idx    int
		result *OptimizeResult
		err    error
	}
	results := make([]chunkResult, len(sections))

	const maxWorkers = 3
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup

	for i, sec := range sections {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, sec markdownSection) {
			defer wg.Done()
			defer func() { <-sem }()

			// 跳过几乎为空的章节（只有标题无内容）
			if strings.TrimSpace(sec.content) == "" || len(sec.content) < 50 {
				log.Printf("[AI OPTIMIZE] chunk %d skipped (too small): %s", idx+1, sec.title)
				results[idx] = chunkResult{idx: idx}
				return
			}

			chunkDocName := fmt.Sprintf("%s § %s", docName, sec.title)
			result, err := s.optimizeRulesSingle(sec.content, chunkDocName, chunkTimeout, true, false)
			results[idx] = chunkResult{idx: idx, result: result, err: err}
			if err != nil {
				log.Printf("[AI OPTIMIZE] chunk %d failed: %v", idx+1, err)
			} else if result != nil {
				log.Printf("[AI OPTIMIZE] chunk %d ok: %d rules (heuristic=%v) from '%s'",
					idx+1, len(result.Violations), result.Heuristic, sec.title)
			}
		}(i, sec)
	}
	wg.Wait()

	// 合并结果，重新编号 ruleId
	var merged []AIViolation
	heuristicUsed := false
	counter := 0
	var failedChunks []string
	for _, r := range results {
		if r.err != nil || r.result == nil {
			failedChunks = append(failedChunks, fmt.Sprintf("§%d", r.idx+1))
			continue
		}
		if r.result.Heuristic {
			heuristicUsed = true
		}
		for _, v := range r.result.Violations {
			counter++
			v.RuleID = fmt.Sprintf("CUSTOM-%03d", counter)
			merged = append(merged, v)
		}
	}

	if len(merged) == 0 {
		return nil, fmt.Errorf("所有 %d 个章节处理均失败: %s", len(sections), strings.Join(failedChunks, ", "))
	}

	if len(failedChunks) > 0 {
		log.Printf("[AI OPTIMIZE] chunked partial: %d rules from successful sections, %d/%d sections failed: %v",
			len(merged), len(failedChunks), len(sections), failedChunks)
	} else {
		log.Printf("[AI OPTIMIZE] chunked success: %d rules from %d sections", len(merged), len(sections))
	}
	return &OptimizeResult{Violations: merged, Heuristic: heuristicUsed}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...(truncated)"
}

// buildRuleOptimizerPrompt constructs the prompt for AI rule optimization.
//
// v6 (2026-07-23) — major prompt rewrite for non-standard documents:
//   - Previous prompt assumed the input was a well-structured rule document
//     with clear rule definitions. For arbitrary MD content (blog posts, READMEs,
//     code examples, free-form notes), the AI would correctly identify the
//     lack of "rules" and return an empty violations array — which the user
//     saw as "AI 没识别到规则".
//   - New prompt is explicitly **directive**: always extract something. The AI
//     is told to derive rules from prose, code examples with bad/good labels,
//     bullet lists, section headings, or even vague topic descriptions.
//   - Hard cap removed: "至少 5 条, 最多 30 条" — guarantees non-empty output
//     even for the most minimal documents.
func buildRuleOptimizerPrompt(mdContent string, docName string, truncated, isChunk bool) string {
	notes := ""
	if isChunk {
		notes += "\n**注意**: 这是大文档的某个章节,**只提取本章节内的规则**。\n"
	}
	if truncated {
		notes += "\n**注意**: 文档已超出长度限制被截断,**只解析文档中实际可见的部分**。\n"
	}
	// 用变量而不是裸的三反引号 —— Go 原始字符串内不能含反引号，否则编译失败
	triTick := "```"
	return fmt.Sprintf(`你的任务: 从以下 Markdown 文档中**智能识别**所有可能的代码质量检查规则。

**关键原则: 无论文档格式如何,你都必须输出规则(violations 数组不能为空)。**
即使文档不是标准的规则清单,你也要从内容中**总结**出规则。%s

文档: %s

内容:
"""
%s
"""

---

**支持的输入格式** (你必须能处理以下所有情况):

1. **正式规则列表** (例: "## 1.1 禁止使用 var" 或 "### 规则 1: 使用 const")
   → 直接提取为一条规则

2. **段落描述** (例: "我们建议使用 const 而不是 var,因为 const 有块级作用域...")
   → 总结为规则"使用 const 优于 var" + 描述为什么

3. **代码示例 + 注释** (例: 用 %sjs ... %s 包裹代码块,内含 // bad 和 // good 标记)
   → 提取为规则"避免使用 var,推荐 const/let" + pattern 匹配 \bvar\b

4. **项目符号列表** (例: "- 避免使用 eval()\n- 函数命名使用驼峰\n- ...")
   → 每个项目一条规则

5. **带标题的章节** (例: "## 性能优化\n我们应该避免不必要的 re-render...")
   → 提取该章节的核心原则作为规则

6. **模糊主题** (例: "JavaScript 编码规范" 没有具体内容)
   → 基于该主题的通用最佳实践生成 5-10 条规则(如"避免全局变量"等)

---

**输出要求** (必须严格遵守):

1. **只输出 JSON,不要任何额外文字** (不要 markdown 代码块,不要解释)
2. **至少输出 8 条规则, 最多 30 条** —— **宁多勿少**！即使规则很相似也要拆成多条
3. **如果文档没有明确规则**, 基于文档主题生成通用规则,**绝对不要返回空数组**
4. **每条规则必须包含**: ruleId, ruleName, severity, message, suggestion, pattern

**特别提醒 - 如何处理"非标准格式"的文档**：

很多用户的 MD 文档格式并不规范，可能只是"标题 + 描述"或"标题 + 列表"。
对于这种文档，你应该：
- **每条独立的陈述都算一条规则**（即使它们都在同一段或同一标题下）
- **每个独立的"应该/禁止/避免"陈述都要提取为一条规则**
- **每个独立的项目符号（- 或 *)都要提取为一条规则**
- **每段独立的代码块（即使没有 // bad 注释）都要尝试从中总结一条规则**
- **如果整篇文档主题明确但内容很少**，基于该主题的通用最佳实践补充到 8 条

**示例**：
- 文档："## 代码风格\n- 使用 const\n- 避免 var\n- 命名要有意义\n- 函数不超过 50 行"
  → 应该提取 **4 条规则**（每条项目符号一条）
- 文档："## 安全\n不要在代码里硬编码密码、token、secret"
  → 应该提取 **3 条规则**：硬编码密码、硬编码 token、硬编码 secret

**JSON 结构**:
{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "使用 const 优于 var 声明常量",
      "line": 0,
      "severity": "warning",
      "message": "应使用 const 声明不会被重新赋值的变量,var 没有块级作用域且会提升",
      "suggestion": "将 var 替换为 const: const x = 1",
      "confidence": 0.9,
      "code": "var x = 1;",
      "pattern": "\\bvar\\s+\\w+\\s*="
    }
  ]
}

**字段说明**:
- **ruleId**: 格式 "CUSTOM-001", "CUSTOM-002", ... 从 001 开始
- **ruleName**: 保持文档原语言;中文文档用中文,英文用英文。如果原文档无明确标题,根据内容生成
- **severity**: "error" 用于 bug/安全/漏洞, "warning" 用于风格/最佳实践, "info" 用于提示/建议
- **message**: 清晰描述这条规则检查什么,开发者一眼能明白
- **suggestion**: 如何修复违规,最好附正确做法的代码示例
- **pattern**: **JavaScript 兼容的 REGEX**,匹配违规代码(不是正确代码)
  - 使用 \b 单词边界
  - 避免 lookbehind (?<=...)、lookahead (?=...)、反向引用、\p{...}
  - 命名规范类规则匹配错误命名 (如 snake_case 用于 camelCase 规则)
  - 如果实在无法精确匹配,使用 \b 匹配关键字
- **code**: 违规代码示例,太长可省略

**最后强调**:
- 绝对不要返回空 violations 数组
- 文档即使很短或很模糊,也要基于内容生成 **8 条以上** 规则
- 严格返回有效 JSON,不要截断
- **核心原则: 宁多勿少** —— 多提规则比少提规则好,即使有些规则看起来很相似
`, notes, docName, mdContent, triTick, triTick)
}

// buildForcedRulePrompt is a much simpler, more directive prompt used when the
// primary prompt returns zero rules. It drops the "if applicable" nuance and
// explicitly orders the model to synthesize rules from whatever text it sees.
//
// v2 (2026-07-23): 强化"宁多勿少"指令，从 5 条提升到 8 条
func buildForcedRulePrompt(mdContent string, docName string) string {
	return fmt.Sprintf(`仔细阅读下面的 Markdown 文档，把它总结成代码质量检查规则。

文档名称: %s

内容:
"""
%s
"""

要求:
1. 无论文档格式如何，必须输出 JSON。
2. violations 数组不能为空，**至少 8 条，最多 20 条**。宁多勿少。
3. 如果文档有明确规则，直接提取；如果没有，根据文档主题、段落、代码示例、项目符号自己总结规则。
4. 每条规则包含: ruleId, ruleName, severity, message, suggestion, pattern。
5. severity 只能是 "error"/"warning"/"info"。
6. pattern 是 JavaScript 兼容正则，匹配可能被违反的代码，简单即可（如 \bvar\b）。
7. 只输出 JSON，不要 markdown 代码块，不要解释。

特别提醒:
- 每条独立的陈述（"应该/禁止/避免..."）都算一条规则
- 每个独立的项目符号（- 或 *）都提取为一条规则
- 即使文档内容很少，也要基于主题补充到 8 条
- 不要因为觉得"差不多"就合并相似的规则

示例输出:
{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "避免使用 var 声明变量",
      "line": 0,
      "severity": "warning",
      "message": "var 声明会提升且没有块级作用域，容易引发作用域问题",
      "suggestion": "使用 const 或 let 替代 var",
      "confidence": 0.8,
      "code": "var x = 1;",
      "pattern": "\\bvar\\s+\\w+\\s*="
    }
  ]
}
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
		MaxTokens: 0,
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

// TriageWithRules sends ALL file paths + ALL rule definitions to AI in ONE call
// and returns which files are worth deep analysis. This replaces the old regex-based
// triage — AI understands rule semantics and can match rules to files intelligently.
func (s *Service) TriageWithRules(
	ctx context.Context,
	filePaths []string,
	rules []models.CheckRule,
	maxFiles int,
) ([]TriageFileResult, error) {
	if len(filePaths) == 0 || len(rules) == 0 {
		return nil, nil
	}

	prompt := buildTriageWithRulesPrompt(filePaths, rules, maxFiles)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: "你是代码质量审查调度专家。根据规则描述智能判断哪些文件需要深度分析。只输出 JSON，不要 markdown 包裹。",
			},
			{Role: "user", Content: prompt},
		},
		MaxTokens: 0,
	}

	raw, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		return nil, err
	}

	var resp triageResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		cleaned := extractJSONFromMarkdown(raw)
		if err2 := json.Unmarshal([]byte(cleaned), &resp); err2 != nil {
			log.Printf("[AI TRIAGE] parse failed, raw(len=%d): %s", len(raw), truncate(raw, 300))
			return nil, fmt.Errorf("parse triage response: %w", err)
		}
	}

	sort.Slice(resp.Files, func(i, j int) bool {
		return resp.Files[i].Priority < resp.Files[j].Priority
	})

	log.Printf("[AI TRIAGE] AI recommended %d files for deep analysis (from %d candidates, %d rules)",
		len(resp.Files), len(filePaths), len(rules))
	return resp.Files, nil
}

// AnalyzeSections sends code + rules to AI for focused violation analysis.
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
		MaxTokens: 0,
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
// Retry policy (v5 — 2026-07-23):
//   - Network errors (Do, dial, TLS): retry up to 2 times (2s / 4s backoff).
//     These are usually transient — retrying is worth it.
//   - Read errors (response body read): retry up to 2 times. But after 3
//     consecutive read errors, the final error message tells the user to
//     switch to a faster AI model — read errors mean the AI provider
//     accepted the request but is too slow to stream the response back.
//   - 429 Too Many Requests: retry up to 2 times, respect Retry-After header.
//   - 502/503/504 (gateway/timeout): retry up to 2 times (transient).
//   - 500 Internal Server Error: DO NOT retry (provider is broken, not busy).
//   - 400/401/403/404: DO NOT retry (client error).
//
// Each attempt is timed and logged. If every attempt's read takes ~30s
// (the old http.Client.Timeout value), the user is running a stale binary.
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

	// 用于检测"AI provider 持续慢"模式：所有重试都是 read error
	consecutiveReadErrors := 0

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		attemptStart := time.Now()

		httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(data))
		if err != nil {
			return "", fmt.Errorf("create request: %w", err)
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+s.config.APIKey)

		log.Printf("[AI] attempt %d/%d start: model=%s endpoint=%s", attempt+1, maxRetries+1, s.config.Model, endpoint)
		resp, err := s.client.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("API request failed: %w", err)
			s.recordFailure()
			if attempt < maxRetries {
				wait := backoffs[attempt]
				log.Printf("[AI] request error (attempt %d/%d, took %v), retrying in %v: %v",
					attempt+1, maxRetries+1, time.Since(attemptStart), wait, err)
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
		readDur := time.Since(attemptStart)
		if err != nil {
			lastErr = fmt.Errorf("read response: %w", err)
			s.recordFailure()
			consecutiveReadErrors++
			if attempt < maxRetries {
				wait := backoffs[attempt]
				log.Printf("[AI] read error (attempt %d/%d, read took %v), retrying in %v: %v",
					attempt+1, maxRetries+1, readDur, wait, err)
				// 旧的 http.Client.Timeout: 30s 二进制会出现 read 耗时正好 30s 的现象
				// 提示用户重新编译
				if readDur > 25*time.Second && readDur < 35*time.Second {
					log.Printf("[AI] 提示：每次 read 都恰好 ~30s 失败，说明你跑的是旧二进制。请 `go build` 重新编译后端。")
				}
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(wait):
				}
				continue
			}
			// 3 次都是 read error：AI provider 持续太慢，提示用户换更快的模型
			if consecutiveReadErrors >= 3 {
				return "", fmt.Errorf("read response: %w（连续 %d 次读取响应都失败，AI provider 响应过慢；建议：1) 换用更快的模型 2) 换用其他 AI 提供商 3) 减少 MD 文档大小）",
					err, consecutiveReadErrors)
			}
			return "", lastErr
		}
		// 成功读到 body — 重置连续 read error 计数
		consecutiveReadErrors = 0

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
//
// v2 (2026-07-23): 更健壮的解析策略
//   - 之前 objEnd < 0 时直接 break，会丢掉后续所有规则
//   - 现在分三步恢复：
//     1) 如果 objEnd < 0 尝试 tryRepairJSON 修复当前截断对象
//     2) 修复后仍失败时，跳到下一个 "{" 继续扫描（不直接 break）
//     3) 统计丢失的候选数量，写入日志便于排查
func extractViolationsFallback(raw string) []AIViolation {
	var violations []AIViolation
	// Look for objects inside the "violations" array
	start := strings.Index(raw, `"violations"`)
	if start < 0 {
		// 兼容写法：有些 AI 直接返回裸数组 [...]，没有 "violations" 键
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

	// Try to find individual JSON objects using balanced-brace scanning
	scanFrom := start
	skippedBroken := 0
	for {
		objStart := strings.Index(raw[scanFrom:], "{")
		if objStart < 0 {
			break
		}
		objStart += scanFrom

		// 找到当前对象的闭合括号
		objEnd := findBalancedBrace(raw[objStart:])
		if objEnd < 0 {
			// 闭合失败 → 当前对象被截断。先尝试 tryRepairJSON 修复它
			// 取从这个 "{" 之后的所有剩余文本，作为待修复的"对象片段"
			candidate := raw[objStart:]
			if repaired := tryRepairJSON(candidate); repaired != candidate {
				var v AIViolation
				if err := json.Unmarshal([]byte(repaired), &v); err == nil && v.RuleID != "" {
					violations = append(violations, v)
					// 修复成功，假设这个对象之后就是被截断的位置，跳出
					log.Printf("[AI] fallback: 修复截断对象成功 (ruleId=%s)", v.RuleID)
					break
				}
			}
			// 修复也失败 → 跳过这个破损的 "{"，继续扫描后续可能的完整对象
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
			// 单个对象解析失败：尝试修复它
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

// fallbackKeywordPattern is the last-resort pattern when both the AI output
// and inferPattern come up empty. It scans ruleName/message for a meaningful
// identifier (e.g. "console.log", "dangerouslySetInnerHTML", "v-html") and
// returns a permissive word-boundary regex around it.
func fallbackKeywordPattern(ruleName, message string) string {
	combined := ruleName + " " + message
	combined = strings.TrimSpace(combined)
	if combined == "" {
		return ""
	}

	// 1) 优先从 message 里抽取形如 identifier.xxx 或 symbol(...) 的代码模式
	codeLike := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+|\b[A-Za-z_][A-Za-z0-9_]*\s*\(`)
	if m := codeLike.FindString(combined); m != "" {
		escaped := regexp.QuoteMeta(strings.TrimSpace(m))
		return `\b` + escaped
	}

	// 2) 抽 message 里第一个看起来像代码 token 的连续字符（驼峰、kebab、含数字/字母/下划线）
	tokens := regexp.MustCompile(`[A-Za-z][A-Za-z0-9_-]{2,}`)
	if m := tokens.FindString(combined); m != "" {
		escaped := regexp.QuoteMeta(m)
		return `\b` + escaped
	}

	return ""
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

// buildTriagePrompt creates a compact prompt for AI batch triage.
// Deprecated: use buildTriageWithRulesPrompt for the new regex-free architecture.
func buildTriagePrompt(summaries []FileSummaryInput, maxFiles int) string {
	var buf strings.Builder
	buf.WriteString("你是代码质量分诊专家。以下文件需要筛选。\n")
	buf.WriteString(fmt.Sprintf("最多返回 %d 个文件。\n\n", maxFiles))
	for i, s := range summaries {
		buf.WriteString(fmt.Sprintf("%d. **%s** — 问题:%d, 规则:%s\n",
			i+1, s.Path, s.IssuesFound, strings.Join(s.TopRules, ", ")))
	}
	buf.WriteString("\n只输出 JSON：\n")
	buf.WriteString(`{"files":[{"path":"...","priority":1,"reason":"..."},...]}`)
	return buf.String()
}

// ---- triage & section prompt builders ----

// buildTriageWithRulesPrompt creates a prompt that sends ALL file paths + ALL rule
// definitions to AI, asking it to smartly match which files need analysis against
// which rules. No regex pre-filtering — AI understands rule semantics.
func buildTriageWithRulesPrompt(filePaths []string, rules []models.CheckRule, maxFiles int) string {
	var buf strings.Builder
	buf.WriteString("你是代码质量审查调度专家。请根据规则描述，判断项目文件中哪些文件最需要深度分析。\n\n")

	buf.WriteString("## 审查规则（共 " + fmt.Sprintf("%d", len(rules)) + " 条）\n\n")
	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### [%s] %s（严重度: %s）\n", rule.ID, rule.Name, rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- 规则说明: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- 违规示例: %s\n", rule.BadExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- 修复建议: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 项目文件列表（共 " + fmt.Sprintf("%d", len(filePaths)) + " 个）\n\n")
	displayPaths := filePaths
	if len(displayPaths) > 200 {
		displayPaths = displayPaths[:200]
	}
	for i, p := range displayPaths {
		buf.WriteString(fmt.Sprintf("%d. %s\n", i+1, p))
	}
	if len(filePaths) > 200 {
		buf.WriteString(fmt.Sprintf("\n... (还有 %d 个文件未列出)", len(filePaths)-200))
	}

	buf.WriteString(fmt.Sprintf("\n\n## 任务\n"))
	buf.WriteString("根据每条规则的描述和文件路径（通过文件名、目录结构判断文件类型和内容），")
	buf.WriteString(fmt.Sprintf("选出最可能有违规问题的 %d 个文件，按优先级排序。\n", maxFiles))
	buf.WriteString("- 优先选核心业务代码（src/components、pages、services、utils 等）\n")
	buf.WriteString("- 忽略配置文件（*.config.js、.eslintrc 等）和 node_modules\n")
	buf.WriteString("- 忽略测试文件（*.test.*、*.spec.*、__tests__/）\n\n")

	buf.WriteString("## 输出格式\n")
	buf.WriteString("只输出 JSON，不要 markdown 包裹：\n")
	buf.WriteString(`{"files":[{"path":"src/components/User.tsx","priority":1,"reason":"组件文件，可能违反React Hook规则和命名规范"},{"path":"src/api/index.ts","priority":2,"reason":"API层，可能违反安全规则"},...]}`)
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
		buf.WriteString(fmt.Sprintf("### [%s] %s（严重度: %s）\n", rule.ID, rule.Name, rule.Severity))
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
	buf.WriteString(`{"violations":[{"ruleId":"X","line":N,"severity":"warning","message":"具体说明","suggestion":"具体改法","confidence":0.9,"code":"原文"}]}`)
	buf.WriteString("\n\n")
	buf.WriteString("注意: confidence<0.5 不报告；severity 必须使用规则列表中的严重度（error/warning/info/hint）；message 必须包含具体行号和违规代码片段。\n")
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
	buf.WriteString(fmt.Sprintf("\n以下是完整文件内容，请逐行审查：\n\n"))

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
