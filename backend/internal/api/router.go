package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"quality-inspect/internal/checker"
	"quality-inspect/internal/models"
	"quality-inspect/internal/quality"
	"quality-inspect/internal/report"
	"quality-inspect/internal/rules"
	"quality-inspect/internal/scanner"
)

// Router handles HTTP API routing
type Router struct {
	mux             *http.ServeMux
	scanStore       map[string]*models.ScanResult
	profileStore    map[string]*models.CheckProfile
	customRuleStore map[string]models.CheckRule // ID → rule
	mu              sync.RWMutex
	customRuleMu    sync.RWMutex
}

const customRulesFile = "custom-rules.json"

// NewRouter creates a new API router
func NewRouter() *Router {
	r := &Router{
		mux:             http.NewServeMux(),
		scanStore:       make(map[string]*models.ScanResult),
		profileStore:    make(map[string]*models.CheckProfile),
		customRuleStore: make(map[string]models.CheckRule),
	}
	r.loadCustomRules()
	r.setupRoutes()
	return r
}

// loadCustomRules loads custom rules from the JSON file
func (r *Router) loadCustomRules() {
	data, err := os.ReadFile(customRulesFile)
	if err != nil {
		return // file doesn't exist yet, that's OK
	}
	var rules []models.CheckRule
	if err := json.Unmarshal(data, &rules); err != nil {
		return
	}
	r.customRuleMu.Lock()
	for _, rule := range rules {
		r.customRuleStore[rule.ID] = rule
	}
	r.customRuleMu.Unlock()
}

// saveCustomRules persists custom rules to the JSON file
func (r *Router) saveCustomRules() {
	r.customRuleMu.RLock()
	rules := make([]models.CheckRule, 0, len(r.customRuleStore))
	for _, rule := range r.customRuleStore {
		rules = append(rules, rule)
	}
	r.customRuleMu.RUnlock()

	data, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(customRulesFile, data, 0644)
}

func (r *Router) setupRoutes() {
	r.mux.HandleFunc("/api/rules/builtin", r.handleBuiltinRules)
	r.mux.HandleFunc("/api/rules/parse-md", r.handleParseMdRules)
	r.mux.HandleFunc("/api/rules/custom", r.handleCustomRules)
	r.mux.HandleFunc("/api/rules/custom/", r.handleCustomRuleByID)
	r.mux.HandleFunc("/api/rules/update", r.handleUpdateRule)
	r.mux.HandleFunc("/api/scan", r.handleScan)
	r.mux.HandleFunc("/api/project/detect", r.handleDetectProject)
	r.mux.HandleFunc("/api/quality/report", r.handleQualityReport)
	r.mux.HandleFunc("/api/quality/improvements", r.handleImprovements)
	r.mux.HandleFunc("/api/history", r.handleHistory)
	r.mux.HandleFunc("/api/report/export", r.handleExportReport)
	r.mux.HandleFunc("/api/profiles", r.handleProfiles)
	r.mux.HandleFunc("/api/profiles/", r.handleProfileByID)
	r.mux.HandleFunc("/api/fs/list", r.handleFsList)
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

	builtinRules := rules.GetBuiltinRules()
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

	// 持久化存储解析出的规则到后端
	if result.Success && len(result.Rules) > 0 {
		r.customRuleMu.Lock()
		for _, rule := range result.Rules {
			r.customRuleStore[rule.ID] = rule
		}
		r.customRuleMu.Unlock()
		r.saveCustomRules()
	}

	writeJSON(w, http.StatusOK, result)
}

// GET /api/rules/custom — 获取所有自定义规则
// DELETE /api/rules/custom — 删除所有自定义规则
func (r *Router) handleCustomRules(w http.ResponseWriter, req *http.Request) {
	switch req.Method {
	case "GET":
		r.customRuleMu.RLock()
		rules := make([]models.CheckRule, 0, len(r.customRuleStore))
		for _, rule := range r.customRuleStore {
			rules = append(rules, rule)
		}
		r.customRuleMu.RUnlock()
		writeJSON(w, http.StatusOK, rules)

	case "DELETE":
		r.customRuleMu.Lock()
		r.customRuleStore = make(map[string]models.CheckRule)
		r.customRuleMu.Unlock()
		r.saveCustomRules()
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
		r.customRuleMu.RLock()
		rule, exists := r.customRuleStore[id]
		r.customRuleMu.RUnlock()
		if !exists {
			writeError(w, http.StatusNotFound, "Rule not found: "+id)
			return
		}
		writeJSON(w, http.StatusOK, rule)

	case "DELETE":
		r.customRuleMu.Lock()
		delete(r.customRuleStore, id)
		r.customRuleMu.Unlock()
		r.saveCustomRules()
		writeJSON(w, http.StatusOK, map[string]string{"message": "Rule deleted: " + id})

	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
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
	builtinRules := rules.GetBuiltinRules()

	// 从后端持久化存储加载自定义规则
	r.customRuleMu.RLock()
	customRules := make([]models.CheckRule, 0, len(r.customRuleStore))
	for _, rule := range r.customRuleStore {
		customRules = append(customRules, rule)
	}
	r.customRuleMu.RUnlock()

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
