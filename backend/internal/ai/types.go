package ai

import (
	"net/http"
	"sync"
	"time"

	"quality-inspect/internal/models"
)

// ---- request/response types ----

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	// MaxTokens: 设为 0 时配合 omitempty，JSON 序列化时不发送 max_tokens 字段，
	// 让 AI provider 使用默认最大输出长度，避免规则/分析结果被截断。
	MaxTokens int `json:"max_tokens,omitempty"`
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

// ---- rule optimization types ----

// OptimizeResult carries the extracted rules plus metadata about how they
// were produced. Heuristic=true means at least one rule came from the local
// heuristic generator because the AI provider returned nothing usable.
type OptimizeResult struct {
	Violations []AIViolation
	Heuristic  bool
}

// markdownSection is a chunk of an MD document split by ##/### headers.
type markdownSection struct {
	title   string
	content string
}

// ---- service types ----

// Service wraps an OpenAI-compatible API for code analysis.
type Service struct {
	config models.AIConfig
	client *http.Client

	// Circuit breaker state
	consecutiveFailures int
	circuitOpen         bool
	circuitOpenedAt     time.Time
	mu                  sync.Mutex
}
