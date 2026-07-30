package models

import "time"

// Severity 严重级别
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityInfo    Severity = "info"
	SeverityHint    Severity = "hint"
)

// RuleCategory 规则分类（六大质量维度）
type RuleCategory string

const (
	CategoryCodeStandard    RuleCategory = "code-standard"     // 代码规范
	CategoryPotentialDefect RuleCategory = "potential-defect"  // 潜在缺陷
	CategoryPerformance     RuleCategory = "performance"       // 性能
	CategorySecurity        RuleCategory = "security"          // 安全
	CategoryMaintainability RuleCategory = "maintainability"   // 可维护性
	CategoryEngineering     RuleCategory = "engineering"       // 工程化
)

// QualityGrade 质量等级
type QualityGrade string

const (
	GradeS QualityGrade = "S"
	GradeA QualityGrade = "A"
	GradeB QualityGrade = "B"
	GradeC QualityGrade = "C"
	GradeD QualityGrade = "D"
)

// Priority 改进优先级
type Priority string

const (
	PriorityImmediate    Priority = "immediate"
	PriorityThisWeek     Priority = "this-week"
	PriorityThisIteration Priority = "this-iteration"
)

// Effort 改进工作量
type Effort string

const (
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
)

// Impact 改进影响力
type Impact string

const (
	ImpactLow    Impact = "low"
	ImpactMedium Impact = "medium"
	ImpactHigh   Impact = "high"
)

// Framework 框架类型
type Framework string

const (
	FrameworkReact       Framework = "react"
	FrameworkVue         Framework = "vue"
	FrameworkAngular     Framework = "angular"
	FrameworkSvelte      Framework = "svelte"
	FrameworkMiniprogram Framework = "miniprogram"
	FrameworkUnknown     Framework = "unknown"

	// Backend languages (基础语言识别，不绑死到具体框架时使用)
	FrameworkGo      Framework = "go"
	FrameworkPython  Framework = "python"
	FrameworkJava    Framework = "java"
	FrameworkKotlin  Framework = "kotlin"
	FrameworkRust    Framework = "rust"
	FrameworkRuby    Framework = "ruby"
	FrameworkPhp     Framework = "php"
	FrameworkDotNet  Framework = "dotnet"

	// Backend frameworks（具体框架优先级高于语言）
	FrameworkDjango     Framework = "django"
	FrameworkFlask      Framework = "flask"
	FrameworkFastapi    Framework = "fastapi"
	FrameworkSpringBoot Framework = "spring-boot"
	FrameworkRails      Framework = "rails"
	FrameworkLaravel    Framework = "laravel"
	FrameworkExpress    Framework = "express"
	FrameworkNestjs     Framework = "nestjs"
	FrameworkGin        Framework = "gin"
)

// ProjectType 项目类型（前端/后端/全栈）
type ProjectType string

const (
	ProjectFrontend  ProjectType = "frontend"
	ProjectBackend   ProjectType = "backend"
	ProjectFullstack ProjectType = "fullstack"
	ProjectUnknown   ProjectType = "unknown"
)

// RuleSource 规则来源
type RuleSource string

const (
	SourceBuiltin  RuleSource = "builtin"
	SourceCustomMd RuleSource = "custom-md"
)

// ---- 检查规则 ----

// CheckRule 检查规则
type CheckRule struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Category    RuleCategory `json:"category"`
	ProjectType ProjectType  `json:"projectType"` // 适用项目类型: frontend | backend | both
	Severity    Severity     `json:"severity"`
	Description string       `json:"description"`
	Files       []string     `json:"files"`
	Pattern     string       `json:"pattern"`
	Message     string       `json:"message"`
	Suggestion  string       `json:"suggestion,omitempty"`
	BadExample  string       `json:"badExample,omitempty"`
	GoodExample string       `json:"goodExample,omitempty"`
	Enabled     bool         `json:"enabled"`
	Source      RuleSource   `json:"source"`
	SourceDoc   string       `json:"sourceDoc,omitempty"`
	CreatedAt   string       `json:"createdAt,omitempty"`
	UpdatedAt   string       `json:"updatedAt,omitempty"`
}

// ---- 扫描结果 ----

// ScanIssue 扫描问题
type ScanIssue struct {
	ID         string       `json:"id"`
	RuleID     string       `json:"ruleId"`
	RuleName   string       `json:"ruleName"`
	Category   RuleCategory `json:"category"`
	Severity   Severity     `json:"severity"`
	File       string       `json:"file"`
	Line       int          `json:"line"`
	Column     int          `json:"column"`
	Message    string       `json:"message"`
	Snippet    string       `json:"snippet"`
	Suggestion string       `json:"suggestion,omitempty"`
}

// ---- 项目信息 ----

// ProjectInfo 项目信息
type ProjectInfo struct {
	Name         string      `json:"name"`
	Path         string      `json:"path"`
	Framework    Framework   `json:"framework"`
	ProjectType  ProjectType `json:"projectType"`
	Languages    []string    `json:"languages"`
	BuildTool    string      `json:"buildTool"`
	TotalFiles   int         `json:"totalFiles"`
	ScannedFiles int         `json:"scannedFiles"`
}

// ---- 扫描结果 ----

// ScanResult 扫描结果
type ScanResult struct {
	ID           string        `json:"id"`
	ProjectPath  string        `json:"projectPath"`
	Timestamp    string        `json:"timestamp"`
	Duration     int64         `json:"duration"`
	TotalFiles   int           `json:"totalFiles"`
	ScannedFiles int           `json:"scannedFiles"`
	AppliedRules int           `json:"appliedRules"`
	Issues       []ScanIssue   `json:"issues"`
	FileReports  []FileReport  `json:"fileReports"`
	Summary      IssueSummary  `json:"summary"`
	AIStatus     string        `json:"aiStatus"` // "success" | "partial" | "unavailable" — AI 审查状态
	AIFiles      int           `json:"aiFiles"`  // AI 实际审查的文件数
	AIFailed     int           `json:"aiFailed"` // AI 审查失败的文件数
}

// FileReport 文件级检查报告
type FileReport struct {
	Path         string            `json:"path"`
	RulesApplied int               `json:"rulesApplied"`
	IssuesFound  int               `json:"issuesFound"`
	BySeverity   map[Severity]int  `json:"bySeverity"`
	SkippedRules []string          `json:"skippedRules,omitempty"`
	Error        string            `json:"error,omitempty"`
}

// IssueSummary 问题汇总
type IssueSummary struct {
	Total      int                `json:"total"`
	BySeverity map[Severity]int   `json:"bySeverity"`
	ByCategory map[string]int     `json:"byCategory"`
}

// ---- 质量分析 ----

// QualityDimension 质量维度
type QualityDimension struct {
	Name    string  `json:"name"`
	Score   float64 `json:"score"`
	Weight  float64 `json:"weight"`
	Details string  `json:"details"`
}

// QualityReport 质量报告
type QualityReport struct {
	OverallScore  float64            `json:"overallScore"`
	Grade         QualityGrade       `json:"grade"`
	Dimensions    []QualityDimension `json:"dimensions"`
	TechDebtHours float64            `json:"techDebtHours"`
	PreviousScore float64            `json:"previousScore,omitempty"`
	ScoreChange   float64            `json:"scoreChange,omitempty"`
}

// ---- 检查方案 ----

// CheckProfile 检查方案
type CheckProfile struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	RuleIDs        []string       `json:"ruleIds"`
	CategoryFilter []RuleCategory `json:"categoryFilter"`
	SeverityFilter []Severity     `json:"severityFilter"`
	CreatedAt      string         `json:"createdAt"`
}

// ---- MD 规则文档 ----

// RuleDocument MD 规则文档
type RuleDocument struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Content  string      `json:"content"`
	Rules    []CheckRule `json:"rules"`
	ParsedAt string      `json:"parsedAt"`
	Version  int         `json:"version"`
}

// ---- 改进建议 ----

// ImprovementItem 改进项
type ImprovementItem struct {
	ID            string   `json:"id"`
	Priority      Priority `json:"priority"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Effort        Effort   `json:"effort"`
	Impact        Impact   `json:"impact"`
	AffectedFiles int      `json:"affectedFiles"`
	QuickWin      bool     `json:"quickWin"`
}

// ---- SSE 进度事件 ----

// ProgressEvent 描述扫描过程中的一个进度点
type ProgressEvent struct {
	Type          string `json:"type"`                     // phase | file | rule | issue | done | ai-start | ai-file | complete
	Phase         string `json:"phase,omitempty"`           // regex | triage | ai
	File          string `json:"file,omitempty"`            // 当前处理的文件路径
	Current       int    `json:"current"`
	Total         int    `json:"total"`
	RuleID        string `json:"ruleId,omitempty"`
	IssuesFound   int    `json:"issuesFound,omitempty"`
	RulesApplied  int    `json:"rulesApplied,omitempty"`
	SkippedReason string `json:"skippedReason,omitempty"`
	Message       string `json:"message,omitempty"`
	Timestamp     int64  `json:"timestamp"`
	CurrentFile   string `json:"currentFile,omitempty"`     // 当前正在分析的源文件名（仅 AI 阶段）
	AIStatus      string `json:"aiStatus,omitempty"`        // AI 调用状态: calling | parsing | success | failed
}

// ---- API 请求/响应 ----

// ScanRequest 扫描请求
type ScanRequest struct {
	ProjectPath string   `json:"projectPath"`
	FileFilter  []string `json:"fileFilter,omitempty"`
	RuleIDs     []string `json:"ruleIds,omitempty"`
	ProfileID   string   `json:"profileId,omitempty"`
}

// ParseMdRulesRequest MD 规则解析请求
type ParseMdRulesRequest struct {
	Content string `json:"content"`
	Name    string `json:"name"`
}

// ParseMdRulesResponse MD 规则解析响应
type ParseMdRulesResponse struct {
	Success   bool        `json:"success"`
	Rules     []CheckRule `json:"rules"`
	Errors    []string    `json:"errors"`
	Heuristic bool        `json:"heuristic"` // true if rules were generated locally because AI returned nothing usable
}

// ---- AI 配置 ----

// AIConfig AI 模型配置
type AIConfig struct {
	Provider        string `json:"provider"`                  // openai | deepseek | glm | custom
	Endpoint        string `json:"endpoint"`                  // 基础 URL（如 https://api.deepseek.com）或完整 URL
	APIKey          string `json:"apiKey"`
	Model           string `json:"model"`                     // 模型名
	UseFullPath     bool   `json:"useFullPath,omitempty"`     // endpoint 是否是完整 URL（含 /v1/chat/completions 或 /v1/messages 等）
	MaxDeepFiles    int    `json:"maxDeepFiles,omitempty"`    // AI 深度审查最多处理的文件数，默认 100
	TimeoutEnabled  bool   `json:"timeoutEnabled,omitempty"`  // 是否启用 AI 单文件超时，默认关闭
	TimeoutSeconds  int    `json:"timeoutSeconds,omitempty"`  // AI 单文件超时秒数，启用后默认 60
}

// ---- 历史记录 ----

// ScanHistory 扫描历史（轻量摘要，用于列表展示）
type ScanHistory struct {
	ID           string       `json:"id"`
	ProjectPath  string       `json:"projectPath"`
	ProjectName  string       `json:"projectName"`
	Timestamp    string       `json:"timestamp"`
	Duration     int64        `json:"duration"`
	TotalIssues  int          `json:"totalIssues"`
	OverallScore float64      `json:"overallScore"`
	Grade        QualityGrade `json:"grade"`
	AIStatus     string       `json:"aiStatus"`
	AppliedRules int          `json:"appliedRules"`
}

// ScanRecord 扫描记录（完整数据，DB 持久化用）
type ScanRecord struct {
	ID           string     `json:"id"`
	ProjectPath  string     `json:"projectPath"`
	ProjectName  string     `json:"projectName"`
	Timestamp    string     `json:"timestamp"`
	Duration     int64      `json:"duration"`
	TotalFiles   int        `json:"totalFiles"`
	ScannedFiles int        `json:"scannedFiles"`
	AppliedRules int        `json:"appliedRules"`
	TotalIssues  int        `json:"totalIssues"`
	OverallScore float64    `json:"overallScore"`
	Grade        string     `json:"grade"`
	AIStatus     string     `json:"aiStatus"`
	AIFiles      int        `json:"aiFiles"`
	ResultJSON   string     `json:"resultJson"`
	CreatedAt    string     `json:"createdAt"`
}

// ---- 报告导出 ----

// ExportRequest 导出请求
type ExportRequest struct {
	ScanID string `json:"scanId"`
	Format string `json:"format"`
}

// ExportResponse 导出响应
type ExportResponse struct {
	URL string `json:"url"`
}

// helper function to get current timestamp string
func NowTimestamp() string {
	return time.Now().Format(time.RFC3339)
}
