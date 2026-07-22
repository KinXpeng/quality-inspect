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
	r.mux.HandleFunc("/api/rules/regenerate-patterns", r.handleRegeneratePatterns)
	r.mux.HandleFunc("/api/config/ai", r.handleAIConfig)
	r.mux.HandleFunc("/api/config/ai/test", r.handleAIConfigTest)
	r.mux.HandleFunc("/api/config/ai/models", r.handleAIConfigModels)
	r.mux.HandleFunc("/api/config/ai/providers", r.handleAIConfigProviders)
	r.mux.HandleFunc("/api/config/ai/provider/", r.handleAIConfigProviderByID)
	r.mux.HandleFunc("/api/scan", r.handleScan)
	r.mux.HandleFunc("/api/scan/ai", r.handleAIScan)
	r.mux.HandleFunc("/api/scan/progress", r.handleScanProgress)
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
	violations, err := svc.OptimizeRules(request.Content, request.Name)
	if err != nil {
		// 截断长错误信息，避免前端报错时显示一大坨
		msg := err.Error()
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		writeError(w, http.StatusBadGateway, "AI 优化规则失败: "+msg)
		return
	}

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
				log.Printf("[Router] AI 生成的 pattern 无效 (%s): %v, fallback to inferPattern", ruleID, err)
				pattern = inferPattern(v.Message + v.Code)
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
		Success: true,
		Rules:   optimized,
		Errors:  nil,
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

	// 用正则做快速预筛（只筛出有 Pattern 的规则），找出可能有问题 的文件
	// 关键：当用户明确指定了 ruleIds（hasFilter=true），就视为用户主动启用这些规则，
	// 不再二次过滤 rule.Enabled；只有当用户没指定时（如默认扫描），才按 Enabled 过滤
	regexRules := make([]models.CheckRule, 0, len(applicableRules))
	for _, rule := range applicableRules {
		if rule.Pattern == "" {
			continue
		}
		if hasFilter || rule.Enabled {
			regexRules = append(regexRules, rule)
		}
	}

	engine := checker.NewEngine(regexRules)
	engine.OnProgress = func(ev checker.ProgressEvent) {
		r.progressBus.Publish(ev)
	}
	// 关键：捕获 regex 找到的问题作为基线（防止 AI 审查失败/超时/返回空 时丢失结果）
	regexIssues, fileReports := engine.RunChecks(absPath, fileList.Files, regexRules)
	log.Printf("[AI SCAN] Regex pre-filter found %d issues across %d files", len(regexIssues), len(fileReports))

	// 决定 AI 审查范围
	customOnlyRules := 0
	for _, rule := range applicableRules {
		if rule.Pattern == "" {
			customOnlyRules++
		}
	}

	// 决定 AI 审查范围：按问题数降序，只看 top N 个文件，避免对 73+ 文件逐个 AI 调用导致扫描耗时长
	maxAIFiles := 15
	if customOnlyRules > 0 {
		// 有自定义无 Pattern 规则：扩大审查范围（这些规则需要 AI 语义分析）
		maxAIFiles = 20
	}
	type fileWithCount struct {
		report models.FileReport
		count  int
	}
	candidates := make([]fileWithCount, 0, len(fileReports))
	for _, fr := range fileReports {
		if fr.IssuesFound > 0 || customOnlyRules > 0 {
			candidates = append(candidates, fileWithCount{fr, fr.IssuesFound})
		}
	}
	// 按问题数降序
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].count > candidates[j].count
	})
	if len(candidates) > maxAIFiles {
		candidates = candidates[:maxAIFiles]
	}
	filesToReview := make([]models.FileReport, len(candidates))
	for i, c := range candidates {
		filesToReview[i] = c.report
	}
	log.Printf("[AI SCAN] Selected top %d files for AI review (max=%d, customOnly=%d)", len(filesToReview), maxAIFiles, customOnlyRules)

	// 以 regex 结果为基线，AI 在此基础上增强 / 补充 / 验证
	allIssues := make([]models.ScanIssue, 0, len(regexIssues))
	issueOffset := 0

	// 先加入所有 regex 找到的问题
	for _, iss := range regexIssues {
		issueOffset++
		// 重新分配 ID 以保证唯一性
		iss.ID = fmt.Sprintf("ISSUE-%d", issueOffset)
		allIssues = append(allIssues, iss)
	}
	log.Printf("[AI SCAN] Baseline: %d regex issues included", len(regexIssues))

	// 并发 AI 审查：用 worker pool 同时处理多个文件，大幅减少扫描时间
	// 每个文件独立处理，AI 调用互不阻塞
	type reviewResult struct {
		path       string
		violations []ai.AIViolation
		err        error
		aiTime     time.Duration
	}
	results := make(chan reviewResult, len(filesToReview))
	maxWorkers := 3
	if len(filesToReview) < maxWorkers {
		maxWorkers = len(filesToReview)
	}
	if maxWorkers < 1 {
		maxWorkers = 1
	}
	sem := make(chan struct{}, maxWorkers)
	aiStart := time.Now()
	log.Printf("[AI SCAN] Starting parallel AI review: %d files, %d workers", len(filesToReview), maxWorkers)

	// 发布"开始 AI 审查"事件
	r.progressBus.Publish(checker.ProgressEvent{
		Type: "ai-start", Phase: "ai",
		Current: 0, Total: len(filesToReview),
		Message: fmt.Sprintf("开始 AI 智能审查 %d 个文件（%d 并发）", len(filesToReview), maxWorkers),
	})
	atomicDone := int32(0)
	atomicStarted := int32(0)

	// ⚡ L1 优化：一次性构建 system prompt（规则 + 反误报原则），所有文件复用
	// AI 模型可以复用 system prompt 的 KV cache，大幅减少每文件 token 处理开销
	systemPrompt := ai.BuildSystemPrompt(applicableRules)
	log.Printf("[AI SCAN] Built system prompt (%d chars), will reuse for all files", len(systemPrompt))

	// Rate limiter: ensure at least 800ms between consecutive AI API calls
	// to avoid triggering 429 rate limits from the provider
	var apiMu sync.Mutex
	var lastAPICall time.Time
	throttle := func() {
		apiMu.Lock()
		defer apiMu.Unlock()
		elapsed := time.Since(lastAPICall)
		minInterval := 800 * time.Millisecond
		if elapsed < minInterval {
			time.Sleep(minInterval - elapsed)
		}
		lastAPICall = time.Now()
	}

	for _, fr := range filesToReview {
		sem <- struct{}{}
		go func(fr models.FileReport) {
			defer func() { <-sem }()
			// 关键：goroutine 内部 panic 必须 recover，否则整个 /api/scan 会 500
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[AI SCAN] PANIC in AI review for %s: %v", fr.Path, rec)
					completed := atomic.AddInt32(&atomicDone, 1)
					r.progressBus.Publish(checker.ProgressEvent{
						Type: "ai-file-error", Phase: "ai",
						File: fr.Path, Current: int(completed), Total: len(filesToReview),
						Message: fmt.Sprintf("审查 %s 时发生内部错误", fr.Path),
					})
					// 非阻塞发送，防止主 goroutine 已退出时死锁
					select {
					case results <- reviewResult{path: fr.Path, err: fmt.Errorf("panic: %v", rec)}:
					default:
						log.Printf("[AI SCAN] results channel full/closed, dropping panic result for %s", fr.Path)
					}
				}
			}()

			// 跳过空文件 / 纯注释文件
			fullPath := filepath.Join(absPath, fr.Path)
			codeBytes, err := os.ReadFile(fullPath)
			if err != nil {
				completed := atomic.AddInt32(&atomicDone, 1)
				r.progressBus.Publish(checker.ProgressEvent{
					Type: "ai-file-error", Phase: "ai",
					File: fr.Path, Current: int(completed), Total: len(filesToReview),
					Message: fmt.Sprintf("读取 %s 失败: %v", fr.Path, err),
				})
				results <- reviewResult{path: fr.Path, err: err}
				return
			}
			code := string(codeBytes)
			// 文件太小（< 50 字节）通常没什么可审查的
			if len(strings.TrimSpace(code)) < 50 {
				completed := atomic.AddInt32(&atomicDone, 1)
				r.progressBus.Publish(checker.ProgressEvent{
					Type: "ai-file-skip", Phase: "ai",
					File: fr.Path, Current: int(completed), Total: len(filesToReview),
					Message: fmt.Sprintf("跳过 %s（文件过小）", fr.Path),
				})
				results <- reviewResult{path: fr.Path}
				return
			}
			if len(code) > 6000 {
				code = code[:6000] + "\n\n...(truncated)"
			}
			lang := strings.TrimPrefix(filepath.Ext(fr.Path), ".")

			// 实时进度：开始审查时推送（使用 started 计数器，不干扰 completed 计数器）
			started := atomic.AddInt32(&atomicStarted, 1)
			r.progressBus.Publish(checker.ProgressEvent{
				Type: "ai-file-start", Phase: "ai",
				File: fr.Path, Current: int(started), Total: len(filesToReview),
				Message: fmt.Sprintf("审查中 (%d/%d): %s", started, len(filesToReview), fr.Path),
			})

			// ⚡ L2 优化：只发送正则匹配到的规则 + 按文件类型过滤
			applicableToFile := filterRulesByFile(fr.Path, applicableRules)
			log.Printf("[AI SCAN] File %s: sending %d/%d relevant rules to AI", fr.Path, len(applicableToFile), len(applicableRules))

			// ⚡ L1 优化：使用预构建的 system prompt（所有文件复用），
			// 只发送可变内容（文件路径 + 代码），减少 ~70% 每文件 token 处理量
			start := time.Now()
			// Throttle API calls to avoid 429 rate limits
			throttle()
			var violations []ai.AIViolation
			var lastErr error
			for _, p := range providers {
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				vs, err := p.svc.AnalyzeFast(ctx, systemPrompt, fr.Path, lang, code)
				cancel()
				if err == nil {
					violations = vs
					break
				}
				lastErr = err
				log.Printf("[AI SCAN] AI review failed on provider %s for %s: %v", p.name, fr.Path, err)
			}

			// 进度：完成时推送（包含文件名和违规数，前端可以实时显示）
			completed := atomic.AddInt32(&atomicDone, 1)
			if lastErr != nil {
				errMsg := lastErr.Error()
				if len(errMsg) > 100 {
					errMsg = errMsg[:100] + "..."
				}
				r.progressBus.Publish(checker.ProgressEvent{
					Type: "ai-file-error", Phase: "ai",
					File: fr.Path, Current: int(completed), Total: len(filesToReview),
					IssuesFound: 0,
					Message: fmt.Sprintf("✗ %s (%d/%d) — AI 调用失败: %s", fr.Path, completed, len(filesToReview), errMsg),
				})
			} else {
				// 过滤低置信度违规
				validCount := 0
				for _, v := range violations {
					if v.Confidence >= 0.6 {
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
				path:       fr.Path,
				violations: violations,
				err:        lastErr,
				aiTime:     time.Since(start),
			}
		}(fr)
	}

	// 收集结果 — 用 defer 确保 channel 始终关闭
	defer close(results)
	for i := 0; i < len(filesToReview); i++ {
		r := <-results
		if r.err != nil {
			log.Printf("[AI SCAN] AI review FAILED for %s: %v (%.1fs)", r.path, r.err, r.aiTime.Seconds())
			continue
		}
		log.Printf("[AI SCAN] AI review DONE for %s: %d violations (%.1fs)", r.path, len(r.violations), r.aiTime.Seconds())
		for _, v := range r.violations {
			issueOffset++
			if v.Confidence < 0.6 {
				continue
			}
			allIssues = append(allIssues, models.ScanIssue{
				ID:         fmt.Sprintf("AI-%d", issueOffset),
				RuleID:     v.RuleID,
				RuleName:   v.RuleName,
				Severity:   models.Severity(v.Severity),
				File:       r.path,
				Line:       v.Line,
				Message:    v.Message,
				Suggestion: v.Suggestion,
				Snippet:    v.Code,
			})
		}
	}
	log.Printf("[AI SCAN] Parallel AI review done: %d files in %s (avg %.1fs/file)",
		len(filesToReview), time.Since(aiStart).Round(time.Millisecond),
		time.Since(aiStart).Seconds()/float64(len(filesToReview)))

	log.Printf("[AI SCAN] Total violations: %d (regex baseline + AI additions)", len(allIssues))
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
	}

	r.mu.Lock()
	r.scanStore[scanID] = result
	r.mu.Unlock()

	r.progressBus.Publish(checker.ProgressEvent{Type: "complete", Message: "扫描完成", Current: 1, Total: 1})

	writeJSON(w, http.StatusOK, result)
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

	r.mu.RLock()
	result, exists := r.scanStore[scanID]
	r.mu.RUnlock()

	if !exists {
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

	r.mu.RLock()
	result, exists := r.scanStore[scanID]
	r.mu.RUnlock()

	if !exists {
		writeError(w, http.StatusNotFound, "Scan result not found")
		return
	}

	scorer := quality.NewScorer()
	improvements := scorer.GetImprovements(result.Issues)

	writeJSON(w, http.StatusOK, improvements)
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

	r.mu.RLock()
	defer r.mu.RUnlock()

	history := make([]models.ScanHistory, 0)
	for _, result := range r.scanStore {
		if result.ProjectPath == projectPath {
			scorer := quality.NewScorer()
			score, grade := scorer.CalculateScore(result.Issues, result.TotalFiles)

			history = append(history, models.ScanHistory{
				ID:           result.ID,
				ProjectPath:  result.ProjectPath,
				Timestamp:    result.Timestamp,
				Duration:     result.Duration,
				TotalIssues:  result.Summary.Total,
				OverallScore: score,
				Grade:        grade,
			})
		}
	}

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

	r.mu.RLock()
	result, exists := r.scanStore[scanID]
	r.mu.RUnlock()

	if !exists {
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
var idMu sync.Mutex

func generateID() string {
	idMu.Lock()
	defer idMu.Unlock()
	idCounter++
	return fmt.Sprintf("scan-%d-%d", time.Now().UnixMilli(), idCounter)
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
