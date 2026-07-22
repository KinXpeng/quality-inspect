package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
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

// ServeHTTP implements http.Handler
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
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
	if aiCfg.Endpoint == "" {
		switch aiCfg.Provider {
		case "deepseek":
			aiCfg.Endpoint = "https://api.deepseek.com"
			if aiCfg.Model == "" {
				aiCfg.Model = "deepseek-v4-flash"
			}
		case "glm":
			aiCfg.Endpoint = "https://open.bigmodel.cn/api/paas/v4"
			if aiCfg.Model == "" {
				aiCfg.Model = "glm-4-flash"
			}
		case "openai":
			aiCfg.Endpoint = "https://api.openai.com/v1"
			if aiCfg.Model == "" {
				aiCfg.Model = "gpt-4o-mini"
			}
		}
	}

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
	if aiCfg.Endpoint == "" {
		switch aiCfg.Provider {
		case "deepseek":
			aiCfg.Endpoint = "https://api.deepseek.com"
			if aiCfg.Model == "" {
				aiCfg.Model = "deepseek-v4-flash"
			}
		case "glm":
			aiCfg.Endpoint = "https://open.bigmodel.cn/api/paas/v4"
			if aiCfg.Model == "" {
				aiCfg.Model = "glm-4-flash"
			}
		case "openai":
			aiCfg.Endpoint = "https://api.openai.com/v1"
			if aiCfg.Model == "" {
				aiCfg.Model = "gpt-4o-mini"
			}
		}
	}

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

// POST /api/scan
func (r *Router) handleScan(w http.ResponseWriter, req *http.Request) {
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

	// Resolve to absolute path so relative paths work too
	absPath, err := filepath.Abs(scanReq.ProjectPath)
	if err != nil {
		absPath = scanReq.ProjectPath
	}

	// Validate path exists
	info, err := os.Stat(absPath)
	if err != nil {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("项目路径不存在或无法访问: %s。请使用完整的绝对路径。", absPath))
		return
	}
	if !info.IsDir() {
		writeError(w, http.StatusBadRequest, "路径不是一个目录: "+absPath)
		return
	}

	startTime := time.Now()

	// Scan files
	fileList, err := scanner.ScanFiles(absPath, scanReq.FileFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to scan files: "+err.Error())
		return
	}

	// Get applicable rules
	var applicableRules []models.CheckRule
	builtinRules, err := r.store.GetBuiltinRules()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load rules: "+err.Error())
		return
	}

	// 从后端持久化存储加载自定义规则
	customRules, err := r.store.GetCustomRules()
	if err != nil {
		customRules = nil
	}

	if len(scanReq.RuleIDs) > 0 {
		// Filter by specified rule IDs (check both builtin and stored custom rules)
		ruleIDSet := make(map[string]bool)
		for _, id := range scanReq.RuleIDs {
			ruleIDSet[id] = true
		}
		for _, rule := range builtinRules {
			if ruleIDSet[rule.ID] {
				applicableRules = append(applicableRules, rule)
			}
		}
		for _, rule := range customRules {
			if ruleIDSet[rule.ID] {
				applicableRules = append(applicableRules, rule)
			}
		}
	} else if scanReq.ProfileID != "" {
		// Use profile
		r.mu.RLock()
		profile, exists := r.profileStore[scanReq.ProfileID]
		r.mu.RUnlock()

		if exists {
			ruleIDSet := make(map[string]bool)
			for _, id := range profile.RuleIDs {
				ruleIDSet[id] = true
			}

			checkRule := func(rule models.CheckRule) {
				if !ruleIDSet[rule.ID] {
					return
				}
				// Apply category filter
				if len(profile.CategoryFilter) > 0 {
					found := false
					for _, cat := range profile.CategoryFilter {
						if cat == rule.Category {
							found = true
							break
						}
					}
					if !found {
						return
					}
				}
				// Apply severity filter
				if len(profile.SeverityFilter) > 0 {
					found := false
					for _, sev := range profile.SeverityFilter {
						if sev == rule.Severity {
							found = true
							break
						}
					}
					if !found {
						return
					}
				}
				applicableRules = append(applicableRules, rule)
			}

			for _, rule := range builtinRules {
				checkRule(rule)
			}
			for _, rule := range customRules {
				checkRule(rule)
			}
		} else {
			applicableRules = builtinRules
			applicableRules = append(applicableRules, customRules...)
		}
	} else {
		// Use all builtin + custom rules
		applicableRules = builtinRules
		applicableRules = append(applicableRules, customRules...)
	}

	// Run checks
	engine := checker.NewEngine(applicableRules)
	engine.OnProgress = func(ev checker.ProgressEvent) {
		r.progressBus.Publish(ev)
	}
	issues, fileReports := engine.RunChecks(absPath, fileList.Files, applicableRules)

	// Build summary
	summary := models.IssueSummary{
		Total:      len(issues),
		BySeverity: make(map[models.Severity]int),
		ByCategory: make(map[string]int),
	}
	for _, issue := range issues {
		summary.BySeverity[issue.Severity]++
		summary.ByCategory[string(issue.Category)]++
	}

	duration := time.Since(startTime).Milliseconds()

	// Generate scan ID
	scanID := generateID()

	result := &models.ScanResult{
		ID:           scanID,
		ProjectPath:  absPath,
		Timestamp:    models.NowTimestamp(),
		Duration:     duration,
		TotalFiles:   fileList.TotalFiles,
		ScannedFiles: len(fileList.Files),
		AppliedRules: len(applicableRules),
		Issues:       issues,
		FileReports:  fileReports,
		Summary:      summary,
	}

	// Store result in memory
	r.mu.Lock()
	r.scanStore[scanID] = result
	r.mu.Unlock()

	writeJSON(w, http.StatusOK, result)
}

// GET /api/project/detect?path=xxx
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

		// Set defaults for known providers
		if config.Endpoint == "" {
			switch config.Provider {
			case "deepseek":
				config.Endpoint = "https://api.deepseek.com"
				if config.Model == "" {
					config.Model = "deepseek-v4-flash"
				}
			case "glm":
				config.Endpoint = "https://open.bigmodel.cn/api/paas/v4"
				if config.Model == "" {
					config.Model = "glm-4-flash"
				}
			case "openai":
				config.Endpoint = "https://api.openai.com/v1"
				if config.Model == "" {
					config.Model = "gpt-4o-mini"
				}
			default:
				if config.Provider == "" {
					config.Provider = "custom"
				}
			}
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

	// 兜底：若 endpoint 为空，按 provider 填默认值
	if config.Endpoint == "" {
		switch config.Provider {
		case "deepseek":
			config.Endpoint = "https://api.deepseek.com"
			if config.Model == "" {
				config.Model = "deepseek-v4-flash"
			}
		case "glm":
			config.Endpoint = "https://open.bigmodel.cn/api/paas/v4"
			if config.Model == "" {
				config.Model = "glm-4-flash"
			}
		case "openai":
			config.Endpoint = "https://api.openai.com/v1"
			if config.Model == "" {
				config.Model = "gpt-4o-mini"
			}
		}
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
		case "deepseek":
			config.Endpoint = "https://api.deepseek.com"
		case "glm":
			config.Endpoint = "https://open.bigmodel.cn/api/paas/v4"
		case "openai":
			config.Endpoint = "https://api.openai.com/v1"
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

// POST /api/scan/ai — AI-enhanced code scan
func (r *Router) handleAIScan(w http.ResponseWriter, req *http.Request) {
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

	// Validate AI config — 优先从供应商配置表读取，兜底旧版全局表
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
		writeError(w, http.StatusBadRequest, "AI 配置未完成，请先在设置页面配置 AI 模型")
		return
	}

	// 兜底 endpoint
	if aiCfg.Endpoint == "" {
		switch aiCfg.Provider {
		case "deepseek":
			aiCfg.Endpoint = "https://api.deepseek.com"
			if aiCfg.Model == "" {
				aiCfg.Model = "deepseek-v4-flash"
			}
		case "glm":
			aiCfg.Endpoint = "https://open.bigmodel.cn/api/paas/v4"
			if aiCfg.Model == "" {
				aiCfg.Model = "glm-4-flash"
			}
		case "openai":
			aiCfg.Endpoint = "https://api.openai.com/v1"
			if aiCfg.Model == "" {
				aiCfg.Model = "gpt-4o-mini"
			}
		}
	}

	// 检测 Anthropic 协议
	if msg := detectAnthropicEndpoint(aiCfg.Endpoint); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	absPath, err := filepath.Abs(scanReq.ProjectPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid project path: "+err.Error())
		return
	}
	if info, err := os.Stat(absPath); err != nil || !info.IsDir() {
		writeError(w, http.StatusBadRequest, "Project path is not a valid directory: "+absPath)
		return
	}

	startTime := time.Now()

	// First: regex scan to get candidate files and rules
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

	if len(scanReq.RuleIDs) > 0 {
		ruleIDSet := make(map[string]bool)
		for _, id := range scanReq.RuleIDs {
			ruleIDSet[id] = true
		}
		// Don't filter by Pattern here — AI scan can use rules with empty patterns
		// (semantic rules generated from MD docs) since the AI understands them
		// directly. Regex-only filtering happens later in `filtered`.
		for _, rule := range builtinRules {
			if ruleIDSet[rule.ID] {
				applicableRules = append(applicableRules, rule)
			}
		}
		for _, rule := range customRules {
			if ruleIDSet[rule.ID] {
				applicableRules = append(applicableRules, rule)
			}
		}
	} else if scanReq.ProfileID != "" {
		applicableRules = builtinRules
		applicableRules = append(applicableRules, customRules...)
	} else {
		applicableRules = builtinRules
		applicableRules = append(applicableRules, customRules...)
	}

	// Filter rules: only keep those with valid patterns
	filtered := make([]models.CheckRule, 0)
	for _, rule := range applicableRules {
		if rule.Pattern != "" && rule.Enabled {
			filtered = append(filtered, rule)
		}
	}

	// Scan files
	fileList, err := scanner.ScanFiles(absPath, scanReq.FileFilter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to scan files: "+err.Error())
		return
	}

	// AI service — 深拷贝防止并发修改原配置
	deref := *aiCfg
	aiSvc := ai.NewService(deref)

	log.Println("[AI SCAN] Phase 1: regex scan started, rules:", len(filtered), "files:", len(fileList.Files))

	// Phase 2: Run regex scan to get candidate files
	engine := checker.NewEngine(filtered)
	engine.OnProgress = func(ev checker.ProgressEvent) {
		r.progressBus.Publish(ev)
	}
	allIssues, fileReports := engine.RunChecks(absPath, fileList.Files, filtered)

	log.Println("[AI SCAN] Regex scan done, issues:", len(allIssues))

	// Detect if any custom rules lack a Pattern (require AI semantic analysis).
	// If so, we cannot rely on regex scan to find candidate files — we must
	// expand the AI review to more files so custom rules can actually be applied.
	customOnlyRules := 0
	for _, rule := range applicableRules {
		if rule.Pattern == "" {
			customOnlyRules++
		}
	}
	// 根据是否有自定义无 Pattern 规则决定审查范围:
	// - 无: AI 只用来增强已有匹配，审查前 3 个有问题的文件即可（快速）
	// - 有: 自定义规则需要 AI 语义分析，扩大到前 10 个文件（更智能）
	maxFilesToReview := 3
	if customOnlyRules > 0 {
		maxFilesToReview = 10
		log.Printf("[AI SCAN] Detected %d custom rules without pattern, expanding AI review to %d files", customOnlyRules, maxFilesToReview)
	}

	// Phase 3: AI review — for each candidate file, ask AI to re-analyze
	// against ALL applicable rules (including custom rules without patterns).
	aiIssues := make([]models.ScanIssue, 0)
	reviewedFiles := 0
	issueOffset := len(allIssues)

	for _, fr := range fileReports {
		// Skip files with no issues only if we're not relying on AI for custom rules.
		// When custom rules exist, every scanned file is a potential AI candidate.
		if customOnlyRules == 0 && fr.IssuesFound == 0 {
			continue
		}
		if reviewedFiles >= maxFilesToReview {
			break
		}
		reviewedFiles++

		fullPath := filepath.Join(absPath, fr.Path)
		codeBytes, err := os.ReadFile(fullPath)
		if err != nil {
			log.Println("[AI SCAN] Skip file", fr.Path, "read error:", err)
			continue
		}
		code := string(codeBytes)
		if len(code) > 4000 {
			code = code[:4000]
		}

		lang := strings.TrimPrefix(filepath.Ext(fr.Path), ".")

		log.Println("[AI SCAN] AI reviewing file:", fr.Path, "regex_issues:", fr.IssuesFound, "bytes sent:", len(code))

		// AI reviews the file with ALL applicable rules (including custom rules without patterns)
		violations, err := aiSvc.AnalyzeWithRules(fr.Path, lang, code, applicableRules, 300)
		if err != nil {
			log.Println("[AI SCAN] AI review FAILED for", fr.Path, ":", err)
			fr.Error = fmt.Sprintf("AI 分析跳过: %v", err)
			continue
		}

		log.Println("[AI SCAN] AI review DONE for", fr.Path, ":", len(violations), "violations found")

		for _, v := range violations {
			issueOffset++
			aiIssues = append(aiIssues, models.ScanIssue{
				ID:         fmt.Sprintf("AI-%d", issueOffset),
				RuleID:     v.RuleID,
				RuleName:   v.RuleName,
				Severity:   models.Severity(v.Severity),
				File:       fr.Path,
				Line:       v.Line,
				Message:    v.Message,
				Suggestion: v.Suggestion,
				Snippet:    v.Code,
			})
		}
	}

	log.Println("[AI SCAN] AI phase done, total regex issues:", len(allIssues), "AI issues:", len(aiIssues))
	r.progressBus.Publish(checker.ProgressEvent{Type: "done", Phase: "ai", Message: fmt.Sprintf("AI 复核完成，新增 %d 个智能识别问题", len(aiIssues))})

	// Merge results
	allIssues = append(allIssues, aiIssues...)

	// Rebuild summary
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

// GET /api/scan/progress — SSE 进度流（前端 EventSource 消费）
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
