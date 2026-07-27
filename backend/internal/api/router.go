package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"context"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"quality-inspect/internal/ai"
	"quality-inspect/internal/checker"
	"quality-inspect/internal/models"
	"quality-inspect/internal/quality"
	"quality-inspect/internal/report"
	"quality-inspect/internal/rules"
	"quality-inspect/internal/scanner"
	"quality-inspect/internal/store"
)

// Router handles HTTP API routing
type Router struct {
	mux          *http.ServeMux
	scanStore    map[string]*models.ScanResult
	profileStore map[string]*models.CheckProfile
	store        *store.Store
	mu           sync.RWMutex
	// progressBus 广播扫描进度给 SSE 订阅者
	progressBus *ProgressBus
}

// NewRouter creates a new API router backed by SQLite store.
func NewRouter(s *store.Store) *Router {
	r := &Router{
		mux:          http.NewServeMux(),
		scanStore:    make(map[string]*models.ScanResult),
		profileStore: make(map[string]*models.CheckProfile),
		store:        s,
		progressBus:  NewProgressBus(),
	}

	// seed builtin rules into sqlite (idempotent)
	if err := s.SeedBuiltinRules(rules.GetBuiltinRules()); err != nil {
		log.Println("[Router] WARN: seed builtin rules:", err)
	}
	// After seeding, ensure all rules default to disabled for a controlled UX:
	// users must explicitly opt in to each rule they want to apply.
	if err := s.ResetAllRulesEnabled(false); err != nil {
		log.Println("[Router] WARN: reset rules enabled:", err)
	}

	r.setupRoutes()
	return r
}

// ============================================================
// ProgressBus — 进度广播，给 SSE 订阅者用
// ============================================================

type ProgressBus struct {
	mu          sync.RWMutex
	subscribers map[chan checker.ProgressEvent]bool
}

func NewProgressBus() *ProgressBus {
	return &ProgressBus{subscribers: make(map[chan checker.ProgressEvent]bool)}
}

// Subscribe 返回一个新的事件 channel。调用方必须在不需要时 Unsubscribe。
func (pb *ProgressBus) Subscribe() chan checker.ProgressEvent {
	ch := make(chan checker.ProgressEvent, 200)
	pb.mu.Lock()
	pb.subscribers[ch] = true
	pb.mu.Unlock()
	return ch
}

func (pb *ProgressBus) Unsubscribe(ch chan checker.ProgressEvent) {
	pb.mu.Lock()
	if _, ok := pb.subscribers[ch]; ok {
		delete(pb.subscribers, ch)
		close(ch)
	}
	pb.mu.Unlock()
}

// Publish 非阻塞广播（丢弃没人接的事件）
func (pb *ProgressBus) Publish(ev checker.ProgressEvent) {
	pb.mu.RLock()
	defer pb.mu.RUnlock()
	for ch := range pb.subscribers {
		select {
		case ch <- ev:
		default:
			// 订阅者太慢，丢弃这条
		}
	}
}

// ---- Handlers ----
func (r *Router) setupRoutes() {
	r.mux.HandleFunc("/api/rules/builtin", r.handleBuiltinRules)
	r.mux.HandleFunc("/api/rules/parse-md", r.handleParseMdRules)
	r.mux.HandleFunc("/api/rules/optimize-md", r.handleOptimizeMdRules)
	r.mux.HandleFunc("/api/rules/custom", r.handleCustomRules)
	r.mux.HandleFunc("/api/rules/custom/", r.handleCustomRuleByID)
	r.mux.HandleFunc("/api/rules/update", r.handleUpdateRule)
	r.mux.HandleFunc("/api/rules/rename-doc", r.handleRenameDoc)
	r.mux.HandleFunc("/api/rules/regenerate-patterns", r.handleRegeneratePatterns)
	r.mux.HandleFunc("/api/config/ai", r.handleAIConfig)
	r.mux.HandleFunc("/api/config/ai/test", r.handleAIConfigTest)
	r.mux.HandleFunc("/api/config/ai/models", r.handleAIConfigModels)
	r.mux.HandleFunc("/api/config/ai/providers", r.handleAIConfigProviders)
	r.mux.HandleFunc("/api/config/ai/provider/", r.handleAIConfigProviderByID)
	r.mux.HandleFunc("/api/scan", r.handleScan)
	r.mux.HandleFunc("/api/scan/ai", r.handleAIScan)
	r.mux.HandleFunc("/api/scan/progress", r.handleScanProgress)
	r.mux.HandleFunc("/api/scan/record", r.handleScanRecord)
	r.mux.HandleFunc("/api/scan/records", r.handleAllScanRecords)
	r.mux.HandleFunc("/api/project/detect", r.handleDetectProject)
	r.mux.HandleFunc("/api/quality/report", r.handleQualityReport)
	r.mux.HandleFunc("/api/quality/improvements", r.handleImprovements)
	r.mux.HandleFunc("/api/history", r.handleHistory)
	r.mux.HandleFunc("/api/report/export", r.handleExportReport)
	r.mux.HandleFunc("/api/profiles", r.handleProfiles)
	r.mux.HandleFunc("/api/profiles/", r.handleProfileByID)
	r.mux.HandleFunc("/api/fs/list", r.handleFsList)
	r.mux.HandleFunc("/api/fs/read", r.handleFsRead)
	r.mux.HandleFunc("/api/fs/cwd", r.handleFsCwd)
	r.mux.HandleFunc("/api/fs/roots", r.handleFsRoots)
	r.mux.HandleFunc("/api/fs/locate", r.handleFsLocate)
	r.mux.HandleFunc("/api/fs/common", r.handleFsCommonPaths)
	r.mux.HandleFunc("/api/db/reset", r.handleDBReset)
}

// ServeHTTP implements http.Handler — with panic recovery to prevent crashing the server
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[PANIC] %s %s: %v\n%s", req.Method, req.URL.Path, rec, debug.Stack())
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("服务器内部错误: %v", rec))
		}
	}()

	// CORS headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
	w.Header().Set("Access-Control-Max-Age", "86400")

	// Handle OPTIONS preflight
	if req.Method == "OPTIONS" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	r.mux.ServeHTTP(w, req)
}

// ---- Helper functions ----

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if data != nil {
		json.NewEncoder(w).Encode(data)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func readJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// ---- Handlers ----

// GET /api/rules/builtin
func (r *Router) handleBuiltinRules(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	builtinRules, err := r.store.GetBuiltinRules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load rules: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, builtinRules)
}

// POST /api/rules/parse-md — 解析 MD 文档并持久化存储规则
func (r *Router) handleParseMdRules(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var request models.ParseMdRulesRequest
	if err := readJSON(req, &request); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	if request.Content == "" {
		writeError(w, http.StatusBadRequest, "Content is required")
		return
	}

	result := rules.ParseMdRules(request.Content, request.Name)

	// 持久化存储解析出的规则到 sqlite
	if result.Success && len(result.Rules) > 0 {
		if err := r.store.SaveCustomRules(result.Rules); err != nil {
			log.Println("[Router] save md rules:", err)
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// POST /api/rules/optimize-md — 通过 AI 优化 MD 文档中的规则定义
func (r *Router) handleOptimizeMdRules(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var request models.ParseMdRulesRequest
	if err := readJSON(req, &request); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	if request.Content == "" {
		writeError(w, http.StatusBadRequest, "Content is required")
		return
	}

	// 获取 AI 配置：优先从供应商配置表读取，兜底旧版全局表
	aiCfg, err := r.store.GetAnyValidProviderConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load AI config: "+err.Error())
		return
	}
	if aiCfg == nil {
		aiCfg, err = r.store.GetAIConfig()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load AI config: "+err.Error())
			return
		}
	}
	if aiCfg == nil || aiCfg.APIKey == "" || aiCfg.Endpoint == "" {
		writeError(w, http.StatusBadRequest, "AI 配置未完成，无法优化规则。请先在设置页面配置 AI 模型。")
		return
	}

	// 兜底 endpoint
	// AI 配置从数据库读取，不再有内置默认值
		// 如果 endpoint 或 model 缺失，应由前端在保存前校验
		// 后端不假设任何特定 provider 的默认值

	svc := ai.NewService(*aiCfg)
	result, err := svc.OptimizeRules(request.Content, request.Name)
	if err != nil {
		// 分类错误，HTTP 状态码和文案匹配具体原因
		msg := err.Error()
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		lowMsg := strings.ToLower(msg)
		status := http.StatusBadGateway
		switch {
		case strings.Contains(msg, "超时") || strings.Contains(lowMsg, "deadline") || strings.Contains(lowMsg, "timeout"):
			status = http.StatusGatewayTimeout
		case strings.Contains(msg, "解析失败") || strings.Contains(msg, "JSON"):
			status = http.StatusUnprocessableEntity
		case strings.Contains(msg, "鉴权") || strings.Contains(msg, "API Key"):
			status = http.StatusUnauthorized
		case strings.Contains(msg, "熔断"):
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, "AI 优化规则失败: "+msg)
		return
	}

	if result == nil || len(result.Violations) == 0 {
		// AI 成功响应但 0 条规则（理论上不会再发生，因为 service 有三层兜底）
		writeJSON(w, http.StatusOK, models.ParseMdRulesResponse{
			Success: true,
			Rules:   []models.CheckRule{},
			Errors: []string{
				"AI 未能从该 MD 文档中识别出规则",
				"建议: 1) 文档添加更明确的规则标题(如 ## 规则 1: xxx) 2) 文档加上 bad/good 代码示例 3) 关闭 AI 优化使用普通解析",
			},
		})
		return
	}

	violations := result.Violations
	heuristicUsed := result.Heuristic
	optimized := make([]models.CheckRule, 0, len(violations))
	counter := 0
	for _, v := range violations {
		counter++
		ruleID := v.RuleID
		if ruleID == "" {
			ruleID = fmt.Sprintf("CUSTOM-AI-%03d", counter)
		}

		category := models.CategoryQuality
		lowerName := strings.ToLower(v.RuleName + v.Message)
		switch {
		case strings.Contains(lowerName, "security") || strings.Contains(lowerName, "password") || strings.Contains(lowerName, "token") || strings.Contains(lowerName, "secret"):
			category = models.CategorySecurity
		case strings.Contains(lowerName, "css") || strings.Contains(lowerName, "style"):
			category = models.CategoryCssStyle
		case strings.Contains(lowerName, "js") || strings.Contains(lowerName, "typescript") || strings.Contains(lowerName, "javascript"):
			category = models.CategoryJsTs
		case strings.Contains(lowerName, "react"):
			category = models.CategoryReact
		case strings.Contains(lowerName, "vue"):
			category = models.CategoryVue
		case strings.Contains(lowerName, "html") || strings.Contains(lowerName, "semantic"):
			category = models.CategoryHtmlSemantic
		case strings.Contains(lowerName, "accessibility") || strings.Contains(lowerName, "a11y") || strings.Contains(lowerName, "可访问"):
			category = models.CategoryHtmlA11y
		case strings.Contains(lowerName, "performance") || strings.Contains(lowerName, "性能"):
			category = models.CategoryCssPerformance
		}

		files := []string{"**/*.{js,jsx,ts,tsx,vue,css,html}"}
		switch {
		case strings.Contains(lowerName, "css"):
			files = []string{"**/*.css", "**/*.scss", "**/*.less"}
		case strings.Contains(lowerName, "vue"):
			files = []string{"**/*.vue"}
		case strings.Contains(lowerName, "react") || strings.Contains(lowerName, "jsx"):
			files = []string{"**/*.{jsx,tsx}"}
		}

		severity := models.SeverityWarning
		lowerSev := strings.ToLower(v.Severity)
		switch {
		case lowerSev == "error" || strings.Contains(lowerName, "漏洞") || strings.Contains(lowerName, "bug"):
			severity = models.SeverityError
		case lowerSev == "info" || lowerSev == "hint":
			severity = models.SeverityInfo
		}

		// Pattern 优先使用 AI 生成的，没有时用 inferPattern 兜底
		pattern := strings.TrimSpace(v.Pattern)
		if pattern == "" {
			pattern = inferPattern(v.Message + v.Code)
		}
		// 验证 Pattern 是否能编译，避免保存无效正则
		if pattern != "" {
			if _, err := regexpCompileCheck(pattern); err != nil {
				log.Printf("[Router] AI 生成的 pattern 无效 (%s): %v, 丢弃该 pattern", ruleID, err)
				pattern = ""
			}
		}
		// 语义/命名类规则不生成 fallback regex pattern，留空交给 AI 语义分析。
		// 否则 fallbackKeywordPattern 会将 "KnowledgeColumn""Legal" 等普通单词
		// 生硬匹配为"中英混合命名""kebab-case 命名""拼音命名"等假阳性。
		if pattern == "" {
			if isSemanticRule(v.RuleName, v.Message, v.Suggestion) {
				log.Printf("[Router] Rule %s (%s) is semantic/naming — leaving pattern empty for AI-only analysis", ruleID, v.RuleName)
			} else {
				pattern = fallbackKeywordPattern(v.RuleName, v.Message)
			}
		}

		ruleName := v.RuleName
		if ruleName == "" && v.Message != "" {
			ruleName = v.Message
			if len(ruleName) > 40 {
				ruleName = ruleName[:40] + "..."
			}
		}

		rule := models.CheckRule{
			ID:          ruleID,
			Name:        fmt.Sprintf("[AI] %s", ruleName),
			Category:    category,
			Severity:    severity,
			Description: v.Message,
			Files:       files,
			Pattern:     pattern,
			Message:     v.Message,
			Suggestion:  v.Suggestion,
			BadExample:  v.Code,
			GoodExample: "",
			Enabled:     true,
			Source:      models.SourceCustomMd,
			SourceDoc:   request.Name,
		}

		optimized = append(optimized, rule)
	}

	if len(optimized) > 0 {
		// Replace semantics: delete old rules from the same source document first
		// so re-uploading the same MD doesn't accumulate old (potentially English) rules.
		if err := r.store.DeleteCustomRulesByDoc(request.Name); err != nil {
			log.Println("[Router] delete old rules for doc:", err)
		}
		if err := r.store.SaveCustomRules(optimized); err != nil {
			log.Println("[Router] save ai-optimized rules:", err)
		}
	}

	writeJSON(w, http.StatusOK, models.ParseMdRulesResponse{
		Success:   true,
		Rules:     optimized,
		Errors:    nil,
		Heuristic: heuristicUsed,
	})
}

// inferPattern tries to infer a regex pattern from rule description text.
func inferPattern(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return ""
	}
	patterns := map[string]string{
		// Console / Debug
		"console.log":     `console\.(log|warn|error|debug|info|dir|table|trace)\s*\(`,
		"console":         `console\.(log|warn|error|debug|info|dir|table|trace)\s*\(`,
		// Variables
		"var ":            `\bvar\s+\w+\s*=`,
		"let ":            `\blet\s+\w+\s*=`,
		"const ":          `\bconst\s+\w+\s*=`,
		// Comments / Markers
		"todo":            `(?i)\bTODO\b`,
		"fixme":           `(?i)\bFIXME\b`,
		"hack":            `(?i)\bHACK\b`,
		"xxx":             `(?i)\bXXX\b`,
		// Dangerous APIs
		"debugger":        `\bdebugger\b`,
		"eval":            `\beval\s*\(`,
		"innerhtml":       `\.innerHTML\s*=`,
		"document.write":  `document\.write\s*\(`,
		"settimeout":      `setTimeout\s*\(`,
		"setinterval":     `setInterval\s*\(`,
		"alert":           `\balert\s*\(`,
		"confirm":         `\bconfirm\s*\(`,
		"prompt":          `\bprompt\s*\(`,
		// Security
		"password":        `(?i)(password|api[_-]?key|secret|token|auth)\w*\s*[:=]\s*['"""][^'"""]+['"""]`,
		"hardcode":        `(?i)(password|api[_-]?key|secret|token|auth)\w*\s*[:=]\s*['"""][^'"""]+['"""]`,
		"http://":         `http://(?!localhost|127\.0\.0\.1)`,
		"innerhtml +":     `\.innerHTML\s*\+?\s*=`,
		// React / Vue
		"dangerouslysetinnerhtml": `dangerouslySetInnerHTML`,
		"v-html":          `v-html\s*=`,
		"ref":             `\bref\s*\(`,
		"useeffect":       `\buseEffect\s*\(`,
		"usestate":        `\buseState\s*\(`,
		// Performance
		"for loop":        `\bfor\s*\(`,
		"while loop":      `\bwhile\s*\(`,
		"foreach":         `\.forEach\s*\(`,
		"map ":            `\.map\s*\(`,
		// DOM
		"getelementbyid":  `getElementById\s*\(`,
		"queryselector":   `querySelector\s*\(`,
		"addeventlistener": `addEventListener\s*\(`,
		"removeevent":     `removeEventListener\s*\(`,
		// CSS
		"!important":      `!important`,
		"px":              `:\s*\d+px`,
		// Functions
		"function":        `\bfunction\s*\w+\s*\(`,
		"arrow function":  `=>`,
		// Async
		"async":           `\basync\b`,
		"await":           `\bawait\b`,
		// Deprecated
		"deprecated":      `(?i)@deprecated|deprecated`,
	}
	for keyword, re := range patterns {
		if strings.Contains(text, keyword) {
			return re
		}
	}
	return ""
}


// regexpCompileCheck validates a regex pattern by attempting to compile it.
// Returns nil on success, or the compile error.
func regexpCompileCheck(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile(pattern)
}

// fallbackKeywordPattern is the last-resort pattern when both the AI output
// and inferPattern come up empty. It scans ruleName/message for a meaningful
// identifier (e.g. "console.log", "dangerouslySetInnerHTML", "v-html") and
// returns a permissive word-boundary regex around it.
//
// The resulting pattern is intentionally broad — better to over-match (which
// the checker already caps via MaxMatchesPerRulePerFile) than to skip the rule
// entirely, which would leave the user with a rule that does nothing.
func fallbackKeywordPattern(ruleName, message string) string {
	combined := ruleName + " " + message
	combined = strings.TrimSpace(combined)
	if combined == "" {
		return ""
	}

	// 1) 优先从 message 里抽取形如 identifier.xxx 或 symbol(...) 的代码模式
	codeLike := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+|\b[A-Za-z_][A-Za-z0-9_]*\s*\(`)
	if m := codeLike.FindString(combined); m != "" {
		// 转义后包成单词边界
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

// isSemanticRule detects naming/semantic rules that should NOT be enforced
// via regex patterns. These rules require AI-level semantic understanding —
// e.g. "禁止中英混合命名" would flag name:'KnowledgeColumn' as a false positive
// if enforced by a naive regex like \bKnowledgeColumn\b.
func isSemanticRule(ruleName, message, suggestion string) bool {
	combined := strings.ToLower(ruleName + " " + message + " " + suggestion)
	semanticKeywords := []string{
		"命名", "命名规范", "变量名", "函数名", "类名", "组件名", "参数名",
		"拼音", "pinyin",
		"中英混合", "中英混排", "chinese english", "mixed language",
		"kebab", "kebab-case", "连字符",
		"camel", "驼峰", "camelcase", "pascal", "pascalcase",
		"snake", "snake_case", "下划线",
		"文件夹", "folder", "directory", "文件命名",
		"语义", "semantic", "可读", "readability",
		"命名风格", "naming style", "naming convention",
		"禁止数字", "数字开头", "number prefix",
	}
	for _, kw := range semanticKeywords {
		if strings.Contains(combined, kw) {
			return true
		}
	}
	return false
}


// DELETE /api/rules/custom — 删除所有自定义规则
func (r *Router) handleCustomRules(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case "GET":
		rules, err := r.store.GetCustomRules()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load custom rules: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rules)

	case "DELETE":
		if err := r.store.DeleteAllCustomRules(); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to delete custom rules: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "All custom rules deleted"})

	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// GET    /api/rules/custom/{id} — 获取单条自定义规则
// DELETE /api/rules/custom/{id} — 删除单条自定义规则
func (r *Router) handleCustomRuleByID(w http.ResponseWriter, req *http.Request) {
	id := strings.TrimPrefix(req.URL.Path, "/api/rules/custom/")
	if id == "" {
		writeError(w, http.StatusBadRequest, "Rule ID is required")
		return
	}

	switch req.Method {
	case "GET":
		rule, err := r.store.GetCustomRuleByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load rule: "+err.Error())
			return
		}
		if rule == nil {
			writeError(w, http.StatusNotFound, "Rule not found: "+id)
			return
		}
		writeJSON(w, http.StatusOK, rule)

	case "DELETE":
		if err := r.store.DeleteCustomRule(id); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to delete rule: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "Rule deleted: " + id})

	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// POST /api/rules/regenerate-patterns — 调用 AI 为所有空 Pattern 的自定义规则生成 Pattern
func (r *Router) handleRegeneratePatterns(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// 加载 AI 配置
	aiCfg, err := r.store.GetAnyValidProviderConfig()
	if err != nil || aiCfg == nil || aiCfg.APIKey == "" {
		aiCfg, err = r.store.GetAIConfig()
		if err != nil || aiCfg == nil || aiCfg.APIKey == "" {
			writeError(w, http.StatusBadRequest, "AI 配置未完成，请先在设置页面配置 AI 模型")
			return
		}
	}
	// AI 配置从数据库读取，不再有内置默认值
		// 如果 endpoint 或 model 缺失，应由前端在保存前校验
		// 后端不假设任何特定 provider 的默认值

	// 找出所有 Pattern 为空的自定义规则
	customRules, err := r.store.GetCustomRules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load custom rules: "+err.Error())
		return
	}

	var empty []models.CheckRule
	for _, rule := range customRules {
		if strings.TrimSpace(rule.Pattern) == "" {
			empty = append(empty, rule)
		}
	}
	if len(empty) == 0 {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"updated": 0,
			"total":   0,
			"message": "所有自定义规则都已有 Pattern，无需重新生成",
		})
		return
	}

	aiSvc := ai.NewService(*aiCfg)
	patternMap, genErr := aiSvc.GeneratePatternsForRules(empty)
	if genErr != nil {
		writeError(w, http.StatusBadGateway, "AI 生成 Pattern 失败: "+genErr.Error())
		return
	}

	// 更新规则
	updated := 0
	for i := range empty {
		if p, ok := patternMap[empty[i].ID]; ok {
			empty[i].Pattern = p
			updated++
		}
	}
	if updated > 0 {
		if err := r.store.SaveCustomRules(empty); err != nil {
			writeError(w, http.StatusInternalServerError, "保存规则失败: "+err.Error())
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"updated":  updated,
		"total":    len(empty),
		"patterns": patternMap,
	})
}

// PUT /api/rules/update
func (r *Router) handleUpdateRule(w http.ResponseWriter, req *http.Request) {
	if req.Method != "PUT" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var ruleUpdate map[string]interface{}
	if err := readJSON(req, &ruleUpdate); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	// In a real implementation, we'd update a persistent rule store
	// For now, just acknowledge the update
	ruleID, ok := ruleUpdate["id"].(string)
	if !ok || ruleID == "" {
		writeError(w, http.StatusBadRequest, "Rule ID is required")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Rule %s updated successfully", ruleID),
	})
}

// POST /api/scan — AI 智能扫描（统一入口，移除普通正则模式，全部走 AI 智能判断）
func (r *Router) handleScan(w http.ResponseWriter, req *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[PANIC] handleScan: %v\n%s", rec, debug.Stack())
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("扫描过程中发生内部错误: %v", rec))
		}
	}()

	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var scanReq models.ScanRequest
	if err := readJSON(req, &scanReq); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	if scanReq.ProjectPath == "" {
		writeError(w, http.StatusBadRequest, "projectPath is required")
		return
	}

	// 加载所有可用的 AI provider，按 enabled 优先 + provider 名排序
	allCfgs, err := r.store.GetAllProviderConfigs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load AI configs: "+err.Error())
		return
	}
	// 把已配置的 provider 名称按优先级排序
	providerNames := make([]string, 0, len(allCfgs))
	for name, c := range allCfgs {
		if c != nil && c.Endpoint != "" {
			providerNames = append(providerNames, name)
		}
	}
	sort.Slice(providerNames, func(i, j int) bool {
		ci, cj := allCfgs[providerNames[i]], allCfgs[providerNames[j]]
		if ci.Enabled != cj.Enabled {
			return ci.Enabled
		}
		return providerNames[i] < providerNames[j]
	})
	// 拿未脱敏的真实 key（GetAllProviderConfigs 返回的 key 是 **** 形式）
	unmaskedCfgs := make([]*models.AIConfig, 0, len(providerNames))
	for _, name := range providerNames {
		full, err := r.store.GetProviderConfig(name)
		if err == nil && full != nil && full.APIKey != "" {
			unmaskedCfgs = append(unmaskedCfgs, full)
		}
	}
	if len(unmaskedCfgs) == 0 {
		// 兜底：尝试旧版 ai_config
		aiCfg, err := r.store.GetAIConfig()
		if err != nil || aiCfg == nil || aiCfg.APIKey == "" {
			writeError(w, http.StatusBadRequest, "AI 配置未完成，请先在设置页面配置 AI 模型")
			return
		}
		unmaskedCfgs = append(unmaskedCfgs, aiCfg)
	}

	// 首个 provider 作为初始 config（同时也校验）
	aiCfg := unmaskedCfgs[0]
	if msg := detectAnthropicEndpoint(aiCfg.Endpoint); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	absPath, err := filepath.Abs(scanReq.ProjectPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid project path: "+err.Error())
		return
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("项目路径不存在或不是目录: %s", absPath))
		return
	}

	startTime := time.Now()

	// 加载规则
	var applicableRules []models.CheckRule
	builtinRules, err := r.store.GetBuiltinRules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load rules: "+err.Error())
		return
	}
	customRules, err := r.store.GetCustomRules()
	if err != nil {
		customRules = nil
	}

	ruleIDSet := make(map[string]bool)
	for _, id := range scanReq.RuleIDs {
		ruleIDSet[id] = true
	}
	hasFilter := len(ruleIDSet) > 0

	for _, rule := range builtinRules {
		if !hasFilter || ruleIDSet[rule.ID] {
			applicableRules = append(applicableRules, rule)
		}
	}
	for _, rule := range customRules {
		if !hasFilter || ruleIDSet[rule.ID] {
			applicableRules = append(applicableRules, rule)
		}
	}

	if len(applicableRules) == 0 {
		writeError(w, http.StatusBadRequest, "未选择任何规则")
		return
	}

	// 建立规则映射，用于 AI 返回结果中补全/校准 ruleName/category/severity
	ruleMap := make(map[string]models.CheckRule, len(applicableRules))
	for _, rule := range applicableRules {
		ruleMap[rule.ID] = rule
	}

	// 扫描文件
	fileList, err := scanner.ScanFiles(absPath, scanReq.FileFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to scan files: "+err.Error())
		return
	}

	// AI 服务实例：保留多个 provider，第一个失败时 fallback 到下一个
	type providerEntry struct {
		name string
		svc  *ai.Service
	}
	providers := make([]providerEntry, 0, len(unmaskedCfgs))
	for _, c := range unmaskedCfgs {
		cp := *c
		providers = append(providers, providerEntry{
			name: c.Provider,
			svc:  ai.NewService(cp),
		})
	}
	if len(providers) == 0 {
		writeError(w, http.StatusInternalServerError, "未找到可用的 AI provider 配置")
		return
	}

	// ============================================================
	// 纯 AI 驱动扫描架构：不依赖正则，全部通过 AI 智能分析
	// 阶段 1: AI 分诊（文件+规则 → 选出候选文件）
	// 阶段 2: AI 深析（文件内容+全部规则 → 找出违规）
	// ============================================================

	// 构建 fileReports（每个文件一条记录，不涉及正则预扫）
	fileReports := make([]models.FileReport, 0, len(fileList.Files))
	for _, f := range fileList.Files {
		fileReports = append(fileReports, models.FileReport{
			Path:         f,
			RulesApplied: len(applicableRules),
			IssuesFound:  0,
			BySeverity:   make(map[models.Severity]int),
		})
	}

	// 初始化结果集
	allIssues := make([]models.ScanIssue, 0)
	issueOffset := 0

	// AI 状态默认值
	aiStatus := "success"
	aiFilesDone := 0
	aiFilesFailed := 0

	if len(fileList.Files) == 0 {
		log.Printf("[AI SCAN] No files to scan")
		r.progressBus.Publish(checker.ProgressEvent{Type: "done", Phase: "ai", Message: "没有可扫描的文件"})
	} else {
		// ============================================================
		// 阶段 1: AI 智能分诊
		// 将全部文件路径 + 全部规则定义发给 AI，由 AI 根据规则语义
		// 智能选出最需要深度分析的文件。不再依赖正则匹配。
		// ============================================================
		maxDeepFiles := aiCfg.MaxDeepFiles
		if maxDeepFiles <= 0 {
			maxDeepFiles = 40 // 兜底默认值
		}
		if len(fileList.Files) < maxDeepFiles {
			maxDeepFiles = len(fileList.Files)
		}
		const minConfidence = 0.5 // AI 置信度门槛：低于此值的疑似问题不进入结果

		var triageFiles []ai.TriageFileResult
		triageOK := false

		// 如果文件数本来就不多，直接全部分析，跳过分诊 AI 调用，提速
		if len(fileList.Files) <= maxDeepFiles {
			triageFiles = make([]ai.TriageFileResult, 0, len(fileList.Files))
			for i, f := range fileList.Files {
				triageFiles = append(triageFiles, ai.TriageFileResult{
					Path: f, Priority: i + 1, Reason: "文件数较少，直接全部分析",
				})
			}
			triageOK = true
			log.Printf("[AI TRIAGE] Skip triage: %d files <= maxDeepFiles %d, analyze all", len(fileList.Files), maxDeepFiles)
		} else {
			r.progressBus.Publish(checker.ProgressEvent{
				Type: "ai-start", Phase: "triage",
				Current: 0, Total: 1,
				Message: fmt.Sprintf("AI 智能分诊：%d 条规则 × %d 个文件，正在匹配...", len(applicableRules), len(fileList.Files)),
			})

			for _, p := range providers {
				if p.svc.CircuitOpen() {
					continue
				}
				// 分诊不限制超时，AI 需要足够时间判断规则与文件的匹配关系
				ctx := context.Background()
				files, err := p.svc.TriageWithRules(ctx, fileList.Files, applicableRules, maxDeepFiles)
				if err == nil {
					triageFiles = files
					triageOK = true
					log.Printf("[AI TRIAGE] Success: %d files selected from %d candidates", len(files), len(fileList.Files))
					break
				}
				log.Printf("[AI TRIAGE] Failed on provider %s: %v", p.name, err)
			}
		}

		if !triageOK {
			// Fallback: 按文件大小选 top N 个（优先 .tsx/.vue/.js 等源码文件）
			log.Printf("[AI TRIAGE] All providers failed, selecting top %d files by path priority", maxDeepFiles)
			priorityExts := map[string]int{
				".tsx": 1, ".jsx": 2, ".vue": 3, ".ts": 4, ".js": 5,
				".css": 6, ".scss": 7, ".html": 8, ".py": 9, ".go": 10,
			}
			type fileRank struct {
				path     string
				priority int
			}
			ranked := make([]fileRank, 0, len(fileList.Files))
			for _, f := range fileList.Files {
				ext := strings.ToLower(filepath.Ext(f))
				p := priorityExts[ext]
				if p == 0 {
					p = 100
				}
				ranked = append(ranked, fileRank{f, p})
			}
			sort.Slice(ranked, func(i, j int) bool { return ranked[i].priority < ranked[j].priority })
			for i := 0; i < maxDeepFiles && i < len(ranked); i++ {
				triageFiles = append(triageFiles, ai.TriageFileResult{
					Path: ranked[i].path, Priority: i + 1,
					Reason: "fallback：源码文件优先级",
				})
			}
		}

		// 构建待审查文件列表
		triagePathSet := make(map[string]bool, len(triageFiles))
		for _, tf := range triageFiles {
			triagePathSet[tf.Path] = true
		}
		filesToReview := make([]models.FileReport, 0, len(triageFiles))
		for _, fr := range fileReports {
			if triagePathSet[fr.Path] {
				filesToReview = append(filesToReview, fr)
			}
		}
		log.Printf("[AI SCAN] Triage: %d files for AI deep analysis (from %d candidates)",
			len(filesToReview), len(fileList.Files))

		// ============================================================
		// 阶段 2: AI 聚焦深析
		// 对每个选中文件：发送完整文件 + 全部规则给 AI，让 AI 在
		// 全局上下文中智能判断每条规则是否被违反。
		// 不使用超时限制，只通过并发和进度反馈控制扫查节奏。
		// ============================================================
		type reviewResult struct {
			path       string
			violations []ai.AIViolation
			err        error
			aiTime     time.Duration
			lines      []string
		}
		results := make(chan reviewResult, len(filesToReview))
		maxWorkers := 6
		if len(filesToReview) < maxWorkers {
			maxWorkers = len(filesToReview)
		}
		if maxWorkers < 1 {
			maxWorkers = 1
		}
		sem := make(chan struct{}, maxWorkers)
		aiStart := time.Now()

		r.progressBus.Publish(checker.ProgressEvent{
			Type: "ai-start", Phase: "ai",
			Current: 0, Total: len(filesToReview),
			Message: fmt.Sprintf("AI 深度分析 %d 个文件（%d 并发，不限超时）", len(filesToReview), maxWorkers),
		})

		atomicDone := int32(0)
		atomicStarted := int32(0)
		aiFailedCount := int32(0)
		const maxConsecutiveAIFailures = 3

		// per-provider 速率控制
		type providerLimiter struct {
			mu       sync.Mutex
			lastCall time.Time
		}
		providerLimiters := make([]*providerLimiter, len(providers))
		for i := range providers {
			providerLimiters[i] = &providerLimiter{}
		}
		throttleProvider := func(idx int) {
			if idx < 0 || idx >= len(providerLimiters) {
				return
			}
			pl := providerLimiters[idx]
			pl.mu.Lock()
			defer pl.mu.Unlock()
			elapsed := time.Since(pl.lastCall)
			minInterval := 100 * time.Millisecond
			if elapsed < minInterval {
				time.Sleep(minInterval - elapsed)
			}
			pl.lastCall = time.Now()
		}

		for _, fr := range filesToReview {
			if atomic.LoadInt32(&aiFailedCount) >= maxConsecutiveAIFailures {
				go func(path string) {
					defer func() { <-sem }()
					atomic.AddInt32(&atomicDone, 1)
					results <- reviewResult{path: path, err: fmt.Errorf("skipped: circuit breaker")}
				}(fr.Path)
				continue
			}

			sem <- struct{}{}
			go func(fr models.FileReport) {
				defer func() { <-sem }()
				defer func() {
					if rec := recover(); rec != nil {
						log.Printf("[AI SCAN] PANIC in deep analysis for %s: %v", fr.Path, rec)
						completed := atomic.AddInt32(&atomicDone, 1)
						r.progressBus.Publish(checker.ProgressEvent{
							Type: "ai-file-error", Phase: "ai",
							File: fr.Path, Current: int(completed), Total: len(filesToReview),
							Message: fmt.Sprintf("审查 %s 时发生内部错误", fr.Path),
						})
						select {
						case results <- reviewResult{path: fr.Path, err: fmt.Errorf("panic: %v", rec)}:
						default:
						}
					}
				}()

				// 读取文件
				fullPath := filepath.Join(absPath, fr.Path)
				codeBytes, err := os.ReadFile(fullPath)
				if err != nil {
					atomic.AddInt32(&atomicDone, 1)
					results <- reviewResult{path: fr.Path, err: err}
					return
				}
				code := string(codeBytes)
				lines := strings.Split(code, "\n")
				if len(strings.TrimSpace(code)) < 50 {
					atomic.AddInt32(&atomicDone, 1)
					results <- reviewResult{path: fr.Path, lines: lines}
					return
				}

				// 文件截断：单文件最大 1MB，超过则按行分成两段发送，保持行号与原始文件一致
				const maxFileBytes = 1 * 1024 * 1024
				var sections []ai.CodeSection
				if len(code) > maxFileBytes {
					half := maxFileBytes / 2
					splitIdx := 0
					accumulated := 0
					for i, line := range lines {
						if accumulated < half {
							accumulated += len(line) + 1
							splitIdx = i + 1
						} else {
							break
						}
					}
					if splitIdx == 0 || splitIdx >= len(lines) {
						splitIdx = len(lines) / 2
					}
					sections = []ai.CodeSection{
						{StartLine: 1, EndLine: splitIdx, Code: strings.Join(lines[:splitIdx], "\n")},
						{StartLine: splitIdx + 1, EndLine: len(lines), Code: strings.Join(lines[splitIdx:], "\n")},
					}
					log.Printf("[AI SCAN] File %s: split %d lines into 2 sections for AI (%d→%d bytes)", fr.Path, len(lines), len(code), len(sections[0].Code)+len(sections[1].Code))
				} else {
					sections = []ai.CodeSection{{
						StartLine: 1,
						EndLine:   len(lines),
						Code:      code,
					}}
				}

				started := atomic.AddInt32(&atomicStarted, 1)
				r.progressBus.Publish(checker.ProgressEvent{
					Type: "ai-file-start", Phase: "ai",
					File: fr.Path, Current: int(started), Total: len(filesToReview),
					Message: fmt.Sprintf("AI 分析中 (%d/%d): %s", started, len(filesToReview), fr.Path),
				})

				start := time.Now()
				lang := strings.TrimPrefix(filepath.Ext(fr.Path), ".")
				var violations []ai.AIViolation
				var lastErr error

				for pi, p := range providers {
					if p.svc.CircuitOpen() {
						continue
					}
					throttleProvider(pi)
					// 不设超时：AI 需要足够时间逐条规则检查完整文件
					ctx := context.Background()
					vs, err := p.svc.AnalyzeSections(ctx, "", fr.Path, lang, sections, applicableRules)
					if err == nil {
						violations = vs
						lastErr = nil
						break
					}
					lastErr = err
					log.Printf("[AI SCAN] Deep analysis failed on %s for %s: %v", p.name, fr.Path, err)
				}

				completed := atomic.AddInt32(&atomicDone, 1)
				if lastErr != nil {
					failures := atomic.AddInt32(&aiFailedCount, 1)
					errMsg := lastErr.Error()
					if len(errMsg) > 100 {
						errMsg = errMsg[:100] + "..."
					}
					r.progressBus.Publish(checker.ProgressEvent{
						Type: "ai-file-error", Phase: "ai",
						File: fr.Path, Current: int(completed), Total: len(filesToReview),
						Message: fmt.Sprintf("✗ %s (%d/%d) — 失败(连续%d/%d): %s",
							fr.Path, completed, len(filesToReview), failures, maxConsecutiveAIFailures, errMsg),
					})
				} else {
					atomic.StoreInt32(&aiFailedCount, 0)
				validCount := 0
				for _, v := range violations {
					if v.Confidence >= minConfidence {
						validCount++
					}
				}
					r.progressBus.Publish(checker.ProgressEvent{
						Type: "ai-file-done", Phase: "ai",
						File: fr.Path, Current: int(completed), Total: len(filesToReview),
						IssuesFound: validCount,
						Message: fmt.Sprintf("✓ %s (%d/%d) — 发现 %d 个问题", fr.Path, completed, len(filesToReview), validCount),
					})
				}
				results <- reviewResult{
					path: fr.Path, violations: violations, err: lastErr, aiTime: time.Since(start), lines: lines,
				}
			}(fr)
		}

		// 收集结果
		aiFilesDone = 0
		aiFilesFailed = 0
		defer close(results)
		aiFileErrors := make(map[string]string)
		for i := 0; i < len(filesToReview); i++ {
			rr := <-results
			if rr.err != nil {
				aiFilesFailed++
				aiFileErrors[rr.path] = rr.err.Error()
				log.Printf("[AI SCAN] Deep analysis FAILED for %s: %v (%s)", rr.path, rr.err, rr.aiTime)
				continue
			}
			aiFilesDone++
			log.Printf("[AI SCAN] Deep analysis DONE for %s: %d violations (%s)", rr.path, len(rr.violations), rr.aiTime)
			for _, v := range rr.violations {
				issueOffset++
				if v.Confidence < minConfidence {
					continue
				}
				rule := ruleMap[v.RuleID]
				if rule.ID == "" {
					log.Printf("[AI SCAN] Unknown ruleId %s, skip violation", v.RuleID)
					continue
				}

				// 校验/修正 AI 返回的行号与代码片段，过滤掉行号/代码对不上的幻觉
				line, snippet, verified := resolveAIViolationLine(rr.lines, v)
				if line < 1 || line > len(rr.lines) {
					log.Printf("[AI SCAN] Skip %s: invalid line %d (file has %d lines)", rr.path, line, len(rr.lines))
					continue
				}
				actualLine := strings.TrimSpace(rr.lines[line-1])
				if rule.Pattern != "" {
					if re, err := regexp.Compile(rule.Pattern); err == nil && !re.MatchString(actualLine) {
						log.Printf("[AI SCAN] Skip %s line %d: actual line does not match rule pattern %s", rr.path, line, rule.Pattern)
						continue
					}
				} else if pattern := ai.InferPatternFallback(rule.Message + rule.BadExample); pattern != "" {
					if re, err := regexp.Compile(pattern); err == nil && !re.MatchString(actualLine) {
						log.Printf("[AI SCAN] Skip %s line %d: actual line does not match inferred pattern %s", rr.path, line, pattern)
						continue
					}
				}
				if !verified && strings.TrimSpace(v.Code) != "" {
					log.Printf("[AI SCAN] Skip %s line %d: reported code not found in file", rr.path, line)
					continue
				}

				severity := normalizeAISeverity(v.Severity, rule)
				ruleName := v.RuleName
				if ruleName == "" {
					ruleName = rule.Name
				}
				category := rule.Category
				if category == "" {
					category = models.CategoryQuality
				}
				allIssues = append(allIssues, models.ScanIssue{
					ID:         fmt.Sprintf("AI-%d", issueOffset),
					RuleID:     v.RuleID,
					RuleName:   ruleName,
					Category:   category,
					Severity:   severity,
					File:       rr.path,
					Line:       line,
					Message:    v.Message,
					Suggestion: v.Suggestion,
					Snippet:    snippet,
				})
			}
		}

		// 根据最终 AI 问题重新统计每个文件的问题数（fileReports 初始化时全为 0）
		fileReportMap := make(map[string]*models.FileReport, len(fileReports))
		for i := range fileReports {
			fileReportMap[fileReports[i].Path] = &fileReports[i]
		}
		for _, issue := range allIssues {
			fr := fileReportMap[issue.File]
			if fr == nil {
				continue
			}
			fr.IssuesFound++
			if fr.BySeverity == nil {
				fr.BySeverity = make(map[models.Severity]int)
			}
			fr.BySeverity[issue.Severity]++
		}
		for path, errMsg := range aiFileErrors {
			if fr := fileReportMap[path]; fr != nil {
				fr.Error = errMsg
			}
		}
		log.Printf("[AI SCAN] Deep analysis done: %d files in %s — %d ok, %d failed",
			len(filesToReview), time.Since(aiStart).Round(time.Millisecond), aiFilesDone, aiFilesFailed)

		// 计算 AI 最终状态
		aiStatus = "success"
		if aiFilesFailed > 0 && aiFilesDone > 0 {
			aiStatus = "partial"
		} else if aiFilesDone == 0 {
			aiStatus = "unavailable"
		}
		log.Printf("[AI SCAN] AI status: %s (done=%d, failed=%d, total=%d)", aiStatus, aiFilesDone, aiFilesFailed, len(filesToReview))
	} // end if len(fileList.Files) > 0

	log.Printf("[AI SCAN] Total AI-confirmed violations: %d", len(allIssues))
	r.progressBus.Publish(checker.ProgressEvent{Type: "done", Phase: "ai", Message: fmt.Sprintf("AI 智能扫描完成，发现 %d 个问题", len(allIssues))})

	// Build summary
	summary := models.IssueSummary{
		Total:      len(allIssues),
		BySeverity: make(map[models.Severity]int),
		ByCategory: make(map[string]int),
	}
	for _, issue := range allIssues {
		summary.BySeverity[issue.Severity]++
		summary.ByCategory[string(issue.Category)]++
	}

	duration := time.Since(startTime).Milliseconds()
	scanID := generateID()

	result := &models.ScanResult{
		ID:           scanID,
		ProjectPath:  absPath,
		Timestamp:    models.NowTimestamp(),
		Duration:     duration,
		TotalFiles:   fileList.TotalFiles,
		ScannedFiles: len(fileList.Files),
		AppliedRules: len(applicableRules),
		Issues:       allIssues,
		FileReports:  fileReports,
		Summary:      summary,
		AIStatus:     aiStatus,
		AIFiles:      aiFilesDone,
		AIFailed:     aiFilesFailed,
	}

	r.mu.Lock()
	r.scanStore[scanID] = result
	r.mu.Unlock()

	// 持久化扫描记录到 SQLite
	r.saveScanRecord(result)

	r.progressBus.Publish(checker.ProgressEvent{Type: "complete", Message: "扫描完成", Current: 1, Total: 1})

	writeJSON(w, http.StatusOK, result)
}

// saveScanRecord 将扫描结果异步写入 SQLite（非阻塞，写失败只记日志）
func (r *Router) saveScanRecord(result *models.ScanResult) {
	scorer := quality.NewScorer()
	score, grade := scorer.CalculateScore(result.Issues, result.TotalFiles)

	// 序列化完整结果到 JSON
	resultBytes, err := json.Marshal(result)
	if err != nil {
		log.Printf("[Router] WARN: failed to marshal scan result for persistence: %v", err)
		return
	}

	record := models.ScanRecord{
		ID:           result.ID,
		ProjectPath:  result.ProjectPath,
		ProjectName:  filepath.Base(result.ProjectPath),
		Timestamp:    result.Timestamp,
		Duration:     result.Duration,
		TotalFiles:   result.TotalFiles,
		ScannedFiles: result.ScannedFiles,
		AppliedRules: result.AppliedRules,
		TotalIssues:  result.Summary.Total,
		OverallScore: score,
		Grade:        string(grade),
		AIStatus:     result.AIStatus,
		AIFiles:      result.AIFiles,
		ResultJSON:   string(resultBytes),
		CreatedAt:    result.Timestamp,
	}

	if err := r.store.SaveScanRecord(record); err != nil {
		log.Printf("[Router] WARN: failed to persist scan record %s: %v", result.ID, err)
	}
}

// normalizeAISeverity 把 AI 返回的 severity 字符串标准化为模型枚举。
// 如果 AI 返回空/非法/单字母（如 "w"），优先回退到规则本身定义的严重度。
func normalizeAISeverity(raw string, rule models.CheckRule) models.Severity {
	switch strings.ToLower(raw) {
	case "error", "err", "e", "严重":
		return models.SeverityError
	case "warning", "warn", "w", "警告":
		return models.SeverityWarning
	case "info", "i", "提示", "information":
		return models.SeverityInfo
	case "hint", "suggestion", "h", "建议":
		return models.SeverityHint
	}
	if rule.Severity != "" {
		return rule.Severity
	}
	return models.SeverityWarning
}

// resolveAIViolationLine 把 AI 返回的 line/code 与真实文件内容对齐。
// 如果 AI 给出的代码能在文件中找到，就修正行号为实际所在行；
// 如果代码完全对不上，返回 verified=false，供上层过滤幻觉。
func resolveAIViolationLine(fileLines []string, v ai.AIViolation) (line int, snippet string, verified bool) {
	n := len(fileLines)
	if n == 0 {
		return v.Line, strings.TrimSpace(v.Code), false
	}

	line = v.Line
	if line < 1 || line > n {
		line = 1
	}
	snippet = strings.TrimSpace(fileLines[line-1])

	code := strings.TrimSpace(v.Code)
	if code == "" {
		if v.Line >= 1 && v.Line <= n {
			return v.Line, snippet, false
		}
		return line, snippet, false
	}

	normCode := collapseWhitespace(code)
	normSnippet := collapseWhitespace(snippet)
	if strings.Contains(normSnippet, normCode) || strings.Contains(normCode, normSnippet) {
		if v.Line >= 1 && v.Line <= n {
			return v.Line, snippet, true
		}
		return line, snippet, true
	}

	for i, l := range fileLines {
		if strings.Contains(collapseWhitespace(l), normCode) {
			return i + 1, strings.TrimSpace(l), true
		}
	}

	if v.Line >= 1 && v.Line <= n {
		return v.Line, snippet, false
	}
	return 1, snippet, false
}

func collapseWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (r *Router) handleDetectProject(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	projectPath := req.URL.Query().Get("path")
	if projectPath == "" {
		writeError(w, http.StatusBadRequest, "path parameter is required")
		return
	}

	projectInfo, err := scanner.DetectProject(projectPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to detect project: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, projectInfo)
}

// GET /api/quality/report?scanId=xxx
func (r *Router) handleQualityReport(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	scanID := req.URL.Query().Get("scanId")
	if scanID == "" {
		writeError(w, http.StatusBadRequest, "scanId parameter is required")
		return
	}

	result, err := r.loadScanResult(scanID)
	if err != nil || result == nil {
		writeError(w, http.StatusNotFound, "Scan result not found")
		return
	}

	scorer := quality.NewScorer()
	qualityReport := scorer.GenerateReport(result.Issues, result.TotalFiles)

	writeJSON(w, http.StatusOK, qualityReport)
}

// GET /api/quality/improvements?scanId=xxx
func (r *Router) handleImprovements(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	scanID := req.URL.Query().Get("scanId")
	if scanID == "" {
		writeError(w, http.StatusBadRequest, "scanId parameter is required")
		return
	}

	result, err := r.loadScanResult(scanID)
	if err != nil || result == nil {
		writeError(w, http.StatusNotFound, "Scan result not found")
		return
	}

	scorer := quality.NewScorer()
	improvements := scorer.GetImprovements(result.Issues)

	writeJSON(w, http.StatusOK, improvements)
}

// loadScanResult 先查内存 scanStore，再尝试从 SQLite 反序列化
func (r *Router) loadScanResult(scanID string) (*models.ScanResult, error) {
	// 1. 内存优先
	r.mu.RLock()
	result, exists := r.scanStore[scanID]
	r.mu.RUnlock()
	if exists {
		return result, nil
	}

	// 2. 回退到 SQLite
	record, err := r.store.GetScanRecord(scanID)
	if err != nil || record == nil {
		return nil, err
	}

	// 从 JSON 反序列化
	var sr models.ScanResult
	if err := json.Unmarshal([]byte(record.ResultJSON), &sr); err != nil {
		return nil, err
	}

	// 缓存到内存（后续访问更快）
	r.mu.Lock()
	r.scanStore[scanID] = &sr
	r.mu.Unlock()

	return &sr, nil
}

// GET /api/history?projectPath=xxx
func (r *Router) handleHistory(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	projectPath := req.URL.Query().Get("projectPath")
	if projectPath == "" {
		writeError(w, http.StatusBadRequest, "projectPath parameter is required")
		return
	}

	// 从 SQLite 读取持久化的历史记录
	history, err := r.store.GetScanRecords(projectPath)
	if err != nil {
		log.Printf("[Router] WARN: failed to load scan history from DB: %v", err)
		writeJSON(w, http.StatusOK, []models.ScanHistory{})
		return
	}
	if history == nil {
		history = []models.ScanHistory{}
	}

	// 合并内存中但可能还没刷新到 DB 的最新记录（例如当前会话的扫描）
	r.mu.RLock()
	for _, result := range r.scanStore {
		if result.ProjectPath == projectPath {
			found := false
			for _, h := range history {
				if h.ID == result.ID {
					found = true
					break
				}
			}
			if !found {
				scorer := quality.NewScorer()
				score, grade := scorer.CalculateScore(result.Issues, result.TotalFiles)
				history = append([]models.ScanHistory{{
					ID:           result.ID,
					ProjectPath:  result.ProjectPath,
					ProjectName:  filepath.Base(result.ProjectPath),
					Timestamp:    result.Timestamp,
					Duration:     result.Duration,
					TotalIssues:  result.Summary.Total,
					OverallScore: score,
					Grade:        grade,
					AIStatus:     result.AIStatus,
					AppliedRules: result.AppliedRules,
				}}, history...)
			}
		}
	}
	r.mu.RUnlock()

	writeJSON(w, http.StatusOK, history)
}

// POST /api/report/export?scanId=xxx&format=xxx
func (r *Router) handleExportReport(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	scanID := req.URL.Query().Get("scanId")
	format := req.URL.Query().Get("format")

	if scanID == "" {
		writeError(w, http.StatusBadRequest, "scanId parameter is required")
		return
	}
	if format == "" {
		format = "html"
	}

	result, err := r.loadScanResult(scanID)
	if err != nil || result == nil {
		writeError(w, http.StatusNotFound, "Scan result not found")
		return
	}

	scorer := quality.NewScorer()
	qualityReport := scorer.GenerateReport(result.Issues, result.TotalFiles)

	gen := report.NewGenerator()
	data, contentType, err := gen.Generate(result, qualityReport, format)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Failed to generate report: "+err.Error())
		return
	}

	// Generate filename
	ext := report.FileExtension(format)
	filename := fmt.Sprintf("qcheck-report-%s-%s%s",
		sanitizeFilename(scanID),
		time.Now().Format("20060102-150405"),
		ext)

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// GET /api/profiles, POST /api/profiles
func (r *Router) handleProfiles(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case "GET":
		r.handleGetProfiles(w, req)
	case "POST":
		r.handleSaveProfile(w, req)
	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func (r *Router) handleGetProfiles(w http.ResponseWriter, req *http.Request) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	profiles := make([]models.CheckProfile, 0, len(r.profileStore))
	for _, p := range r.profileStore {
		profiles = append(profiles, *p)
	}

	writeJSON(w, http.StatusOK, profiles)
}

func (r *Router) handleSaveProfile(w http.ResponseWriter, req *http.Request) {
	var profile models.CheckProfile
	if err := readJSON(req, &profile); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body: "+err.Error())
		return
	}

	if profile.ID == "" {
		profile.ID = generateID()
	}
	if profile.CreatedAt == "" {
		profile.CreatedAt = models.NowTimestamp()
	}

	r.mu.Lock()
	r.profileStore[profile.ID] = &profile
	r.mu.Unlock()

	writeJSON(w, http.StatusOK, profile)
}

// DELETE /api/profiles/:id
func (r *Router) handleProfileByID(w http.ResponseWriter, req *http.Request) {
	// Extract ID from path
	path := req.URL.Path
	// Path format: /api/profiles/{id}
	prefix := "/api/profiles/"
	if !strings.HasPrefix(path, prefix) {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	id := strings.TrimPrefix(path, prefix)
	if id == "" {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}

	if req.Method == "DELETE" {
		r.mu.Lock()
		delete(r.profileStore, id)
		r.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success": true,
			"message": "Profile deleted",
		})
	} else {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// ---- 文件系统浏览（替代浏览器原生文件选择器） ----

type FsEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size,omitempty"`
	ModTime string `json:"modTime,omitempty"`
}

type FsListResponse struct {
	Path    string    `json:"path"`
	Parent  string    `json:"parent"`
	Entries []FsEntry `json:"entries"`
}

// GET /api/fs/read?project=xxx&file=xxx&line=N&context=M
//   - project: 项目根目录（绝对路径）
//   - file: 相对项目的文件路径
//   - line: 目标行号
//   - context: 上下文行数（默认 5）
func (r *Router) handleFsRead(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	q := req.URL.Query()
	projectPath := q.Get("project")
	filePath := q.Get("file")
	if projectPath == "" || filePath == "" {
		writeError(w, http.StatusBadRequest, "project and file parameters are required")
		return
	}

	line := 0
	if v := q.Get("line"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			line = n
		}
	}
	context := 5
	if v := q.Get("context"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			context = n
		}
	}
	if context < 1 {
		context = 5
	}
	if context > 50 {
		context = 50
	}

	// 安全：禁止 ../ 跳出项目目录
	absProject, _ := filepath.Abs(projectPath)
	cleanFile := filepath.Clean(filePath)
	if strings.HasPrefix(cleanFile, "..") || filepath.IsAbs(cleanFile) {
		writeError(w, http.StatusBadRequest, "非法文件路径")
		return
	}
	absPath := filepath.Join(absProject, cleanFile)

	content, err := os.ReadFile(absPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "无法读取文件: "+err.Error())
		return
	}

	lines := strings.Split(string(content), "\n")
	if line <= 0 {
		line = 1
	}
	start := line - context
	if start < 0 {
		start = 0
	}
	end := line + context + 1
	if end > len(lines) {
		end = len(lines)
	}

	type LineEntry struct {
		Num   int    `json:"num"`
		Text  string `json:"text"`
		Focus bool   `json:"focus"`
	}
	entries := make([]LineEntry, 0, end-start)
	for i := start; i < end; i++ {
		entries = append(entries, LineEntry{
			Num:   i + 1,
			Text:  lines[i],
			Focus: i+1 == line,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project": absProject,
		"file":    filePath,
		"line":    line,
		"entries": entries,
	})
}

// GET /api/fs/list?path=xxx
func (r *Router) handleFsList(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	requestedPath := req.URL.Query().Get("path")
	if requestedPath == "" {
		writeError(w, http.StatusBadRequest, "path parameter is required")
		return
	}

	// Resolve to absolute
	absPath, err := filepath.Abs(requestedPath)
	if err != nil {
		absPath = requestedPath
	}

	info, err := os.Stat(absPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "目录不存在: "+absPath)
		return
	}
	if !info.IsDir() {
		writeError(w, http.StatusBadRequest, "不是一个目录: "+absPath)
		return
	}

	entries, err := os.ReadDir(absPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "无法读取目录: "+err.Error())
		return
	}

	items := make([]FsEntry, 0, len(entries))
	for _, e := range entries {
		// 跳过隐藏目录（.git、.vscode 等）
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		// 跳过常见的依赖/构建产物目录
		lower := strings.ToLower(e.Name())
		if lower == "node_modules" || lower == "dist" || lower == "build" ||
			lower == ".next" || lower == "coverage" || lower == "vendor" ||
			lower == "__pycache__" || lower == "target" {
			continue
		}

		entryPath := filepath.Join(absPath, e.Name())
		entry := FsEntry{
			Name:  e.Name(),
			Path:  entryPath,
			IsDir: e.IsDir(),
		}

		if !e.IsDir() {
			if fileInfo, err := os.Stat(entryPath); err == nil {
				entry.Size = fileInfo.Size()
				entry.ModTime = fileInfo.ModTime().Format(time.RFC3339)
			}
		}

		items = append(items, entry)
	}

	// 排序：目录优先，然后按名称
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})

	parent := filepath.Dir(absPath)
	if parent == absPath {
		parent = ""
	}

	writeJSON(w, http.StatusOK, FsListResponse{
		Path:    absPath,
		Parent:  parent,
		Entries: items,
	})
}

// GET /api/fs/cwd
func (r *Router) handleFsCwd(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	cwd, err := os.Getwd()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "无法获取当前目录")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"cwd": cwd})
}

// GET /api/fs/roots - 列出可访问的根目录（Windows 驱动器、Unix /）
func (r *Router) handleFsRoots(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	roots := make([]FsEntry, 0)
	if runtime.GOOS == "windows" {
		// 列出 Windows 驱动器
		for _, drive := range "CDEFGHIJKLMNOPQRSTUVWXYZ" {
			drivePath := string(drive) + ":\\"
			if _, err := os.Stat(drivePath); err == nil {
				roots = append(roots, FsEntry{
					Name:  string(drive) + ":",
					Path:  drivePath,
					IsDir: true,
				})
			}
		}
	} else {
		// Unix 系统
		roots = append(roots, FsEntry{
			Name:  "/",
			Path:  "/",
			IsDir: true,
		})
		// 添加用户主目录
		if home, err := os.UserHomeDir(); err == nil {
			roots = append(roots, FsEntry{
				Name:  "主目录",
				Path:  home,
				IsDir: true,
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"roots": roots})
}

// GET /api/fs/common - 返回常用目录（桌面、下载、文档、CWD 等）
func (r *Router) handleFsCommonPaths(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	common := make([]FsEntry, 0)

	// 后端 CWD
	if cwd, err := os.Getwd(); err == nil {
		common = append(common, FsEntry{Name: "当前工作目录", Path: cwd, IsDir: true})
	}

	// 用户 Home
	if home, err := os.UserHomeDir(); err == nil {
		common = append(common, FsEntry{Name: "用户目录", Path: home, IsDir: true})
		// Downloads, Desktop, Documents
		for _, sub := range []string{"Downloads", "Desktop", "Documents"} {
			subPath := filepath.Join(home, sub)
			if info, err := os.Stat(subPath); err == nil && info.IsDir() {
				common = append(common, FsEntry{Name: sub, Path: subPath, IsDir: true})
			}
		}
	}

	// D:\ drive common project locations (Windows)
	if runtime.GOOS == "windows" {
		// Check common project directories
		for _, dir := range []string{"D:\\Projects", "D:\\Code", "D:\\Workspace", "D:\\Downloads"} {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				common = append(common, FsEntry{Name: filepath.Base(dir), Path: dir, IsDir: true})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"common": common})
}

// GET /api/fs/locate?name=xxx — 按名称搜索目录位置
func (r *Router) handleFsLocate(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	name := req.URL.Query().Get("name")
	if name == "" {
		writeError(w, http.StatusBadRequest, "name parameter is required")
		return
	}

	// 搜索候选目录
	candidates := make([]string, 0)

	// 1. 后端 CWD 的父目录
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd)
	}

	// 2. 用户 Home 下的常见子目录
	if home, err := os.UserHomeDir(); err == nil {
		for _, sub := range []string{"Downloads", "Desktop", "Documents", "projects", "Projects", "code"} {
			candidates = append(candidates, filepath.Join(home, sub))
		}
	}

	// 3. 常用驱动器和路径
	if runtime.GOOS == "windows" {
		for _, drive := range []string{"C:", "D:", "E:"} {
			for _, sub := range []string{"Downloads", "Projects", "Code", "Workspace"} {
				dir := drive + "\\" + sub
				if _, err := os.Stat(dir); err == nil {
					candidates = append(candidates, dir)
				}
			}
		}
	} else {
		candidates = append(candidates, "/Users", "/home", "/opt")
	}

	// 搜索
	var foundPath string
	for _, candidate := range candidates {
		entries, err := os.ReadDir(candidate)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && e.Name() == name {
				found := filepath.Join(candidate, name)
				// 确认是项目目录（有 package.json 或 src 目录等）
				if isProjectDir(found) {
					foundPath = found
					break
				}
			}
		}
		if foundPath != "" {
			break
		}
	}

	if foundPath != "" {
		writeJSON(w, http.StatusOK, map[string]string{"path": foundPath})
	} else {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "未找到匹配的项目目录: " + name, "hint": "请使用「浏览目录」手动定位或直接输入完整路径"})
	}
}

// isProjectDir 检查目录是否包含项目标志文件
func isProjectDir(dir string) bool {
	for _, f := range []string{"package.json", "go.mod", "pom.xml", "Cargo.toml", "src", "app", "pages"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

// ---- Utilities ----

var idCounter int
// extractCodeSections extracts code regions around regex-matched lines.
// Instead of sending the entire file to AI, we only send ±contextLines around each match.
// This dramatically reduces prompt size for large files with few matches.
func extractCodeSections(filePath string, lines []string, fileIssues []models.ScanIssue, contextLines int) []ai.CodeSection {
	if len(fileIssues) == 0 {
		return nil
	}

	// Collect unique line numbers to extract
	lineSet := make(map[int]bool)
	for _, iss := range fileIssues {
		lineSet[iss.Line] = true
	}

	// Build merged ranges (merge overlapping intervals)
	var intervals []struct{ start, end int }
	for line := range lineSet {
		start := line - contextLines
		if start < 1 {
			start = 1
		}
		end := line + contextLines
		if end > len(lines) {
			end = len(lines)
		}
		intervals = append(intervals, struct{ start, end int }{start, end})
	}

	// Merge overlapping intervals
	merged := mergeIntervals(intervals)

	// Build sections
	sections := make([]ai.CodeSection, 0, len(merged))
	for _, iv := range merged {
		sectionLines := lines[iv.start-1 : iv.end]
		sections = append(sections, ai.CodeSection{
			StartLine: iv.start,
			EndLine:   iv.end,
			Code:      strings.Join(sectionLines, "\n"),
		})
	}
	return sections
}

// mergeIntervals merges overlapping intervals and returns sorted, non-overlapping ranges.
func mergeIntervals(intervals []struct{ start, end int }) []struct{ start, end int } {
	if len(intervals) == 0 {
		return nil
	}
	// Sort by start
	sort.Slice(intervals, func(i, j int) bool {
		return intervals[i].start < intervals[j].start
	})
	merged := []struct{ start, end int }{intervals[0]}
	for i := 1; i < len(intervals); i++ {
		last := &merged[len(merged)-1]
		if intervals[i].start <= last.end+1 {
			if intervals[i].end > last.end {
				last.end = intervals[i].end
			}
		} else {
			merged = append(merged, intervals[i])
		}
	}
	return merged
}

var idMu sync.Mutex

func generateID() string {
	idMu.Lock()
	defer idMu.Unlock()
	idCounter++
	return fmt.Sprintf("scan-%d-%d", time.Now().UnixMilli(), idCounter)
}

// ---- Rename Doc ----

// POST /api/rules/rename-doc — 重命名规则组（更新所有匹配 sourceDoc 的规则的 sourceDoc）
func (r *Router) handleRenameDoc(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var body struct {
		OldName string `json:"oldName"`
		NewName string `json:"newName"`
	}
	if err := readJSON(req, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request: "+err.Error())
		return
	}
	if body.OldName == "" || body.NewName == "" {
		writeError(w, http.StatusBadRequest, "oldName and newName are required")
		return
	}
	updated, err := r.store.RenameDoc(body.OldName, body.NewName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to rename: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": "ok",
		"updated": updated,
	})
}

// ---- DB Reset ----

// POST /api/db/reset — 重置数据库，恢复到仅含规则模板的初始状态
func (r *Router) handleDBReset(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if err := r.store.Reset(); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to reset database: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "数据库已重置为初始状态"})
}

func sanitizeFilename(name string) string {
	// Remove unsafe characters
	safeName := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, name)

	// Remove consecutive dashes
	safeName = regexp.MustCompile(`-+`).ReplaceAllString(safeName, "-")
	safeName = strings.Trim(safeName, "-")

	if safeName == "" {
		safeName = "report"
	}

	return safeName
}

// Ensure project path uses correct separators
var _ = filepath.ToSlash

// ---- AI Config ----

// GET /api/config/ai  — get current config (apiKey masked)
// POST /api/config/ai — update config
func (r *Router) handleAIConfig(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case "GET":
		cfg, err := r.store.GetAIConfig()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load config: "+err.Error())
			return
		}
		if cfg == nil {
			writeJSON(w, http.StatusOK, models.AIConfig{})
			return
		}
		// Mask API key for safe retrieval
		safe := *cfg
		if len(safe.APIKey) > 8 {
			safe.APIKey = safe.APIKey[:4] + "****" + safe.APIKey[len(safe.APIKey)-4:]
		} else if safe.APIKey != "" {
			safe.APIKey = "****"
		}
		writeJSON(w, http.StatusOK, safe)

	case "POST":
		var config models.AIConfig
		if err := readJSON(req, &config); err != nil {
			writeError(w, http.StatusBadRequest, "Invalid config: "+err.Error())
			return
		}

		// 如果是已知供应商切换，尝试从历史配置中恢复 apiKey（防止脱敏值覆盖真实 key）
		if strings.Contains(config.APIKey, "****") {
			saved, _ := r.store.GetProviderConfig(config.Provider)
			if saved == nil {
				saved, _ = r.store.GetAIConfig() // 兜底：旧版全局配置
			}
			if saved != nil && saved.APIKey != "" {
				config.APIKey = saved.APIKey
			}
		}

		// 兜底：如果 provider 为空，标记为 custom
		// endpoint 和 model 不再硬编码默认值，统一由前端在保存前从用户输入获取
		if config.Provider == "" {
			config.Provider = "custom"
		}

		// 按供应商独立存储配置
		if err := r.store.SaveProviderConfig(config.Provider, config); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to save config: "+err.Error())
			return
		}

		// Also save to legacy ai_config for backward compatibility
		_ = r.store.SaveAIConfig(config)

		// Return updated (masked) config
		safe := config
		if len(safe.APIKey) > 8 {
			safe.APIKey = safe.APIKey[:4] + "****" + safe.APIKey[len(safe.APIKey)-4:]
		}
		writeJSON(w, http.StatusOK, safe)

	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// GET /api/config/ai/providers — 获取所有供应商的已保存配置（key 脱敏）
func (r *Router) handleAIConfigProviders(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// 一次性迁移：如果 ai_config 有遗留数据而 ai_provider_configs 为空，自动迁移
	if err := r.store.MigrateLegacyAIConfig(); err != nil {
		log.Println("[AIConfig] migrate legacy:", err)
	}

	configs, err := r.store.GetAllProviderConfigs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load provider configs: "+err.Error())
		return
	}
	if configs == nil {
		configs = make(map[string]*models.AIConfig)
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": configs})
}

// DELETE /api/config/ai/provider/{name} — 删除指定供应商的已保存配置
func (r *Router) handleAIConfigProviderByID(w http.ResponseWriter, req *http.Request) {
	if req.Method != "DELETE" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// 从 URL 路径提取 provider 名
	// 路径格式: /api/config/ai/provider/{name}
	name := strings.TrimPrefix(req.URL.Path, "/api/config/ai/provider/")
	name = strings.TrimSpace(name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "Provider name is required")
		return
	}

	// 防止删除当前正在使用的唯一 provider（避免无 AI 可用）
	allConfigs, err := r.store.GetAllProviderConfigs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load configs: "+err.Error())
		return
	}
	usable := 0
	for _, c := range allConfigs {
		if c == nil || c.Provider == name {
			continue
		}
		full, ferr := r.store.GetProviderConfig(c.Provider)
		if ferr == nil && full != nil && full.APIKey != "" && !strings.Contains(full.APIKey, "****") {
			usable++
		}
	}
	if usable == 0 {
		full, _ := r.store.GetProviderConfig(name)
		if full != nil && full.APIKey != "" && !strings.Contains(full.APIKey, "****") {
			writeError(w, http.StatusBadRequest, "无法删除：这是当前唯一已配置的可用 AI provider，请先配置其他可用的 provider")
			return
		}
	}

	rows, err := r.store.DeleteProviderConfig(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to delete provider: "+err.Error())
		return
	}
	if rows == 0 {
		writeError(w, http.StatusNotFound, "Provider not found: "+name)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":  "Provider deleted: " + name,
		"provider": name,
	})
}

// POST /api/config/ai/test — test AI connection
func (r *Router) handleAIConfigTest(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var config models.AIConfig
	if err := readJSON(req, &config); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid config: "+err.Error())
		return
	}

	// 如果前端传回的 apiKey 是脱敏版本（包含 ****），说明用户没改 key，
	// 应该从后端存储中取真实 key 用于测试，否则会被当成无效 key 拒绝。
	if strings.Contains(config.APIKey, "****") {
		saved, _ := r.store.GetProviderConfig(config.Provider)
		if saved == nil {
			saved, _ = r.store.GetAIConfig() // 兜底：旧版全局配置
		}
		if saved != nil && saved.APIKey != "" {
			config.APIKey = saved.APIKey
		} else {
			// 后端没有保存过真实 key，但前端发来的是脱敏字符串 → 直接拒绝
			writeError(w, http.StatusBadRequest, "API Key 未保存到后端，无法用脱敏值测试。请重新输入完整的 API Key 后再点测试连接。")
			return
		}
	}

	// 兜底：endpoint 和 model 不再有内置默认值，必须由用户在设置中填写
	// 这里只确保 provider 不为空，标记为 custom
	if config.Provider == "" {
		config.Provider = "custom"
	}

	// 检测 Anthropic 协议端点（本服务只支持 OpenAI 协议）
	if msg := detectAnthropicEndpoint(config.Endpoint); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	svc := ai.NewService(config)
	if err := svc.TestConnection(); err != nil {
		writeError(w, http.StatusBadGateway, "连接失败: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "连接成功", "model": config.Model})
}

// GET /api/config/ai/models — 拉取供应商的可用模型列表
func (r *Router) handleAIConfigModels(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" && req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var config models.AIConfig
	if err := readJSON(req, &config); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid config: "+err.Error())
		return
	}

	// 脱敏 key 还原
	if strings.Contains(config.APIKey, "****") {
		saved, _ := r.store.GetProviderConfig(config.Provider)
		if saved == nil {
			saved, _ = r.store.GetAIConfig() // 兜底：旧版全局配置
		}
		if saved != nil && saved.APIKey != "" {
			config.APIKey = saved.APIKey
		} else {
			writeError(w, http.StatusBadRequest, "API Key 未保存到后端，无法拉取模型列表。请先保存完整 API Key。")
			return
		}
	}

	// 兜底：endpoint 缺省时按 provider 填默认
	if config.Endpoint == "" {
		switch config.Provider {
		}
	}

	// 检测 Anthropic 协议端点（本服务只支持 OpenAI 协议）
	if msg := detectAnthropicEndpoint(config.Endpoint); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	svc := ai.NewService(config)
	models, err := svc.ListModels()
	if err != nil {
		writeError(w, http.StatusBadGateway, "拉取失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "endpoint": config.Endpoint})
}

// detectAnthropicEndpoint 检测 endpoint 是否是 Anthropic 协议端点。
// 本服务只支持 OpenAI 兼容协议（Authorization: Bearer + /chat/completions），
// 如果用户填了 /anthropic 或 /v1/messages，给出明确的中文错误。
func detectAnthropicEndpoint(endpoint string) string {
	lower := strings.ToLower(endpoint)
	if strings.Contains(lower, "/anthropic") {
		return "该 endpoint 看起来是 Anthropic 协议（含 /anthropic 路径），需要 x-api-key 鉴权和 /v1/messages 路径。本工具仅支持 OpenAI 协议，请改用基础端点，例如 https://api.deepseek.com（去掉 /anthropic 后缀）。"
	}
	if strings.Contains(lower, "/v1/messages") {
		return "该 endpoint 路径 /v1/messages 是 Anthropic 协议。本工具仅支持 OpenAI 协议（/chat/completions），请改用供应商的 OpenAI 兼容端点。"
	}
	return ""
}


// POST /api/scan/ai — 别名，统一走 handleScan (AI 智能扫描)
func (r *Router) handleAIScan(w http.ResponseWriter, req *http.Request) {
	r.handleScan(w, req)
}

// GET /api/scan/progress — SSE 进度流（前端 EventSource 消费）

// filterRulesByFile selects rules that are likely relevant to a given file based on:
// 1. File extension matching the rule's `files` field (glob patterns)
// 2. Rule category matching the file extension (e.g., "html" rules for .html files)
// 3. Built-in rules have a `Category` field; custom rules may not
//
// This dramatically reduces the prompt size sent to AI, resulting in faster
// responses and higher accuracy (less noise).
func filterRulesByFile(filePath string, rules []models.CheckRule) []models.CheckRule {
	if len(rules) == 0 {
		return rules
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	base := strings.ToLower(filepath.Base(filePath))
	if ext == "" && base == "" {
		return rules
	}

	// Map common extensions to rule categories
	extToCat := map[string][]string{
		".html":  {"html", "html-a11y", "html-semantic", "html-seo", "accessibility"},
		".htm":   {"html", "html-a11y", "html-semantic", "html-seo", "accessibility"},
		".vue":   {"vue", "html", "js-ts", "html-a11y", "html-semantic", "html-seo"},
		".jsx":   {"react", "js-ts", "jsx"},
		".tsx":   {"react", "js-ts", "tsx"},
		".js":    {"js-ts", "javascript"},
		".ts":    {"js-ts", "typescript"},
		".mjs":   {"js-ts", "javascript"},
		".cjs":   {"js-ts", "javascript"},
		".css":   {"css"},
		".scss":  {"css", "scss"},
		".less":  {"css", "less"},
		".json":  {"json"},
		".go":    {"go"},
		".py":    {"python"},
		".java":  {"java"},
		".rs":    {"rust"},
		".md":    {"markdown"},
	}

	cats := extToCat[ext]

	out := make([]models.CheckRule, 0, len(rules))
	for _, rule := range rules {
		// 1. 如果规则有 `files` 字段（glob 模式），检查是否匹配
		if len(rule.Files) > 0 {
			matched := false
			for _, pat := range rule.Files {
				if matchedFilePattern(pat, filePath, base, ext) {
					matched = true
					break
				}
			}
			if matched {
				out = append(out, rule)
				continue
			}
			// 有 `files` 字段但不匹配，跳过
			continue
		}
		// 2. 按 Category 匹配
		if len(cats) > 0 {
			matched := false
			for _, c := range cats {
				if strings.EqualFold(string(rule.Category), c) {
					matched = true
					break
				}
			}
			if matched {
				out = append(out, rule)
				continue
			}
			// 类别不匹配，跳过
			continue
		}
		// 3. 没有任何过滤信息（既无 files 也无法按 cat 匹配），保留
		out = append(out, rule)
	}

	// 如果过滤后没有任何规则，至少保留 5 条作为兜底（避免 prompt 过空）
	if len(out) == 0 && len(rules) > 0 {
		limit := 5
		if len(rules) < limit {
			limit = len(rules)
		}
		out = rules[:limit]
	}
	return out
}

// matchedFilePattern checks if a file path matches a simple glob pattern.
// Supports "**", "*", and exact matches. Good enough for rule file filters.
func matchedFilePattern(pattern, filePath, base, ext string) bool {
	// Strip leading "./"
	if strings.HasPrefix(pattern, "./") {
		pattern = pattern[2:]
	}
	// Exact basename match
	if !strings.Contains(pattern, "*") && !strings.Contains(pattern, "/") {
		return base == strings.ToLower(pattern)
	}
	// Simple ext match: "*.vue"
	if strings.HasPrefix(pattern, "*.") {
		patExt := strings.ToLower(pattern[1:])
		return ext == patExt
	}
	// Path-like: lowercase substring match
	lowPath := strings.ToLower(filePath)
	lowPat := strings.ToLower(pattern)
	if strings.Contains(lowPat, "**") {
		// Convert "**" to match anything
		parts := strings.Split(lowPat, "**")
		if len(parts) == 2 {
			return strings.HasPrefix(lowPath, parts[0]) && strings.HasSuffix(lowPath, parts[1])
		}
	}
	return strings.Contains(lowPath, lowPat)
}

func (r *Router) handleScanProgress(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "Streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	ctx := req.Context()
	ch := r.progressBus.Subscribe()
	defer r.progressBus.Unsubscribe(ch)

	// 初始注释让浏览器确认连接
	fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "data: %s\n\n", data)
			flusher.Flush()
		}
	}
}

// GET /api/scan/record?id=xxx  — 获取单次扫描的完整结果
// DELETE /api/scan/record?id=xxx — 删除扫描记录
func (r *Router) handleScanRecord(w http.ResponseWriter, req *http.Request) {
	scanID := req.URL.Query().Get("id")
	if scanID == "" {
		writeError(w, http.StatusBadRequest, "id parameter is required")
		return
	}

	switch req.Method {
	case "GET":
		result, err := r.loadScanResult(scanID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to load scan record: "+err.Error())
			return
		}
		if result == nil {
			writeError(w, http.StatusNotFound, "Scan record not found")
			return
		}
		writeJSON(w, http.StatusOK, result)

	case "DELETE":
		// 从内存中删除
		r.mu.Lock()
		delete(r.scanStore, scanID)
		r.mu.Unlock()

		// 从 SQLite 中删除
		if err := r.store.DeleteScanRecord(scanID); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed to delete scan record: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "deleted", "id": scanID})

	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// GET /api/scan/records — 获取所有项目的扫描记录，最新在前
func (r *Router) handleAllScanRecords(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	records, err := r.store.GetAllScanRecords()
	if err != nil {
		log.Printf("[Router] WARN: failed to load all scan records from DB: %v", err)
		writeJSON(w, http.StatusOK, []models.ScanHistory{})
		return
	}
	if records == nil {
		records = []models.ScanHistory{}
	}

	writeJSON(w, http.StatusOK, records)
}

