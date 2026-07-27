package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"quality-inspect/internal/ai"
	"quality-inspect/internal/checker"
	"quality-inspect/internal/models"
	"quality-inspect/internal/quality"
	"quality-inspect/internal/scanner"
)

// POST /api/scan
func (r *Router) handleScan(w http.ResponseWriter, req *http.Request) {
	// Imported at top of file — uses debug.Stack for panic recovery
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[PANIC] handleScan: %v", rec)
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

	// Load AI providers
	allCfgs, err := r.store.GetAllProviderConfigs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load AI configs: "+err.Error())
		return
	}
	providerNames := make([]string, 0, len(allCfgs))
	for name, c := range allCfgs {
		if c != nil && c.Endpoint != "" { providerNames = append(providerNames, name) }
	}
	sort.Slice(providerNames, func(i, j int) bool {
		ci, cj := allCfgs[providerNames[i]], allCfgs[providerNames[j]]
		if ci.Enabled != cj.Enabled { return ci.Enabled }
		return providerNames[i] < providerNames[j]
	})
	unmaskedCfgs := make([]*models.AIConfig, 0, len(providerNames))
	for _, name := range providerNames {
		full, err := r.store.GetProviderConfig(name)
		if err == nil && full != nil && full.APIKey != "" { unmaskedCfgs = append(unmaskedCfgs, full) }
	}
	if len(unmaskedCfgs) == 0 {
		aiCfg, err := r.store.GetAIConfig()
		if err != nil || aiCfg == nil || aiCfg.APIKey == "" {
			writeError(w, http.StatusBadRequest, "AI 配置未完成，请先在设置页面配置 AI 模型")
			return
		}
		unmaskedCfgs = append(unmaskedCfgs, aiCfg)
	}

	aiCfg := unmaskedCfgs[0]
	if msg := detectAnthropicEndpoint(aiCfg.Endpoint); msg != "" {
		writeError(w, http.StatusBadRequest, msg); return
	}

	absPath, err := filepath.Abs(scanReq.ProjectPath)
	if err != nil { writeError(w, http.StatusBadRequest, "Invalid project path: "+err.Error()); return }
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() { writeError(w, http.StatusBadRequest, fmt.Sprintf("项目路径不存在或不是目录: %s", absPath)); return }

	startTime := time.Now()

	// Load rules
	var applicableRules []models.CheckRule
	builtinRules, err := r.store.GetBuiltinRules()
	if err != nil { writeError(w, http.StatusInternalServerError, "Failed to load rules: "+err.Error()); return }
	customRules, _ := r.store.GetCustomRules()

	ruleIDSet := make(map[string]bool)
	for _, id := range scanReq.RuleIDs { ruleIDSet[id] = true }
	hasFilter := len(ruleIDSet) > 0

	for _, rule := range builtinRules {
		if !hasFilter || ruleIDSet[rule.ID] { applicableRules = append(applicableRules, rule) }
	}
	for _, rule := range customRules {
		if !hasFilter || ruleIDSet[rule.ID] { applicableRules = append(applicableRules, rule) }
	}
	if len(applicableRules) == 0 { writeError(w, http.StatusBadRequest, "未选择任何规则"); return }

	ruleMap := make(map[string]models.CheckRule, len(applicableRules))
	for _, rule := range applicableRules { ruleMap[rule.ID] = rule }

	fileList, err := scanner.ScanFiles(absPath, scanReq.FileFilter)
	if err != nil { writeError(w, http.StatusInternalServerError, "Failed to scan files: "+err.Error()); return }

	// Build providers
	type providerEntry struct { name string; svc *ai.Service }
	providers := make([]providerEntry, 0, len(unmaskedCfgs))
	for _, c := range unmaskedCfgs { cp := *c; providers = append(providers, providerEntry{c.Provider, ai.NewService(cp)}) }
	if len(providers) == 0 { writeError(w, http.StatusInternalServerError, "未找到可用的 AI provider 配置"); return }

	// Build file reports
	fileReports := make([]models.FileReport, 0, len(fileList.Files))
	for _, f := range fileList.Files {
		fileReports = append(fileReports, models.FileReport{
			Path: f, RulesApplied: len(applicableRules), IssuesFound: 0,
			BySeverity: make(map[models.Severity]int),
		})
	}
	allIssues := make([]models.ScanIssue, 0)
	issueOffset := 0
	aiStatus := "success"
	aiFilesDone, aiFilesFailed := 0, 0

	if len(fileList.Files) == 0 {
		r.progressBus.Publish(checker.ProgressEvent{Type: "done", Phase: "ai", Message: "没有可扫描的文件"})
	} else {
		maxDeepFiles := aiCfg.MaxDeepFiles
		if maxDeepFiles <= 0 { maxDeepFiles = 40 }
		if len(fileList.Files) < maxDeepFiles { maxDeepFiles = len(fileList.Files) }
		const minConfidence = 0.5

		var triageFiles []ai.TriageFileResult
		triageOK := false

		if len(fileList.Files) <= maxDeepFiles {
			triageFiles = make([]ai.TriageFileResult, 0, len(fileList.Files))
			for i, f := range fileList.Files {
				triageFiles = append(triageFiles, ai.TriageFileResult{Path: f, Priority: i + 1, Reason: "文件数较少，直接全部分析"})
			}
			triageOK = true
		} else {
			r.progressBus.Publish(checker.ProgressEvent{Type: "ai-start", Phase: "triage", Current: 0, Total: 1, Message: fmt.Sprintf("AI 智能分诊：%d 条规则 × %d 个文件", len(applicableRules), len(fileList.Files))})
			for _, p := range providers {
				if p.svc.CircuitOpen() { continue }
				files, err := p.svc.TriageWithRules(context.Background(), fileList.Files, applicableRules, maxDeepFiles)
				if err == nil { triageFiles = files; triageOK = true; break }
			}
		}

		if !triageOK {
			priorityExts := map[string]int{".tsx": 1, ".jsx": 2, ".vue": 3, ".ts": 4, ".js": 5, ".css": 6, ".scss": 7, ".html": 8}
			type fileRank struct{ path string; priority int }
			ranked := make([]fileRank, 0, len(fileList.Files))
			for _, f := range fileList.Files {
				p := priorityExts[strings.ToLower(filepath.Ext(f))]; if p == 0 { p = 100 }
				ranked = append(ranked, fileRank{f, p})
			}
			sort.Slice(ranked, func(i, j int) bool { return ranked[i].priority < ranked[j].priority })
			for i := 0; i < maxDeepFiles && i < len(ranked); i++ {
				triageFiles = append(triageFiles, ai.TriageFileResult{Path: ranked[i].path, Priority: i + 1, Reason: "fallback：源码文件优先级"})
			}
		}

		triagePathSet := make(map[string]bool, len(triageFiles))
		for _, tf := range triageFiles { triagePathSet[tf.Path] = true }
		filesToReview := make([]models.FileReport, 0, len(triageFiles))
		for _, fr := range fileReports { if triagePathSet[fr.Path] { filesToReview = append(filesToReview, fr) } }

		// Deep analysis
		type reviewResult struct { path string; violations []ai.AIViolation; err error; lines []string }
		results := make(chan reviewResult, len(filesToReview))
		maxWorkers := 6; if len(filesToReview) < maxWorkers { maxWorkers = len(filesToReview) }; if maxWorkers < 1 { maxWorkers = 1 }
		sem := make(chan struct{}, maxWorkers)
		atomicDone, atomicStarted, aiFailedCount := int32(0), int32(0), int32(0)
		const maxConsecutiveAIFailures = 3

		r.progressBus.Publish(checker.ProgressEvent{Type: "ai-start", Phase: "ai", Current: 0, Total: len(filesToReview), Message: fmt.Sprintf("AI 深度分析 %d 个文件（%d 并发）", len(filesToReview), maxWorkers)})

		for _, fr := range filesToReview {
			if atomic.LoadInt32(&aiFailedCount) >= maxConsecutiveAIFailures {
				go func(path string) { <-sem; atomic.AddInt32(&atomicDone, 1); results <- reviewResult{path: path, err: fmt.Errorf("skipped: circuit breaker")} }(fr.Path)
				continue
			}
			sem <- struct{}{}
			go func(fr models.FileReport) {
				defer func() { <-sem }()
				defer func() { if rec := recover(); rec != nil { atomic.AddInt32(&atomicDone, 1); results <- reviewResult{path: fr.Path, err: fmt.Errorf("panic: %v", rec)} } }()
				fullPath := filepath.Join(absPath, fr.Path)
				codeBytes, err := os.ReadFile(fullPath)
				if err != nil { atomic.AddInt32(&atomicDone, 1); results <- reviewResult{path: fr.Path, err: err}; return }
				code := string(codeBytes)
				lines := strings.Split(code, "\n")
				if len(strings.TrimSpace(code)) < 50 { atomic.AddInt32(&atomicDone, 1); results <- reviewResult{path: fr.Path, lines: lines}; return }
				sections := []ai.CodeSection{{StartLine: 1, EndLine: len(lines), Code: code}}
				started := atomic.AddInt32(&atomicStarted, 1)
				start := time.Now()
				lang := strings.TrimPrefix(filepath.Ext(fr.Path), ".")
				var violations []ai.AIViolation
				var lastErr error
				for pi, p := range providers {
					if p.svc.CircuitOpen() { continue }
					// Throttle
					time.Sleep(50 * time.Millisecond)
					_ = pi
					vs, err := p.svc.AnalyzeSections(context.Background(), "", fr.Path, lang, sections, applicableRules)
					if err == nil { violations = vs; lastErr = nil; break }
					lastErr = err
				}
				completed := atomic.AddInt32(&atomicDone, 1)
				if lastErr != nil {
					atomic.AddInt32(&aiFailedCount, 1)
				} else {
					atomic.StoreInt32(&aiFailedCount, 0)
				}
				_ = started; _ = start
				results <- reviewResult{path: fr.Path, violations: violations, err: lastErr, lines: lines}
				_ = completed
			}(fr)
		}

		aiFileErrors := make(map[string]string)
		for i := 0; i < len(filesToReview); i++ {
			rr := <-results
			if rr.err != nil {
				aiFilesFailed++; aiFileErrors[rr.path] = rr.err.Error(); continue
			}
			aiFilesDone++
			for _, v := range rr.violations {
				issueOffset++
				if v.Confidence < minConfidence { continue }
				rule := ruleMap[v.RuleID]; if rule.ID == "" { continue }
				line, snippet, verified := resolveAIViolationLine(rr.lines, v)
				if line < 1 || line > len(rr.lines) { continue }
				actualLine := strings.TrimSpace(rr.lines[line-1])
				if rule.Pattern != "" {
					if re, err := regexp.Compile(rule.Pattern); err == nil && !re.MatchString(actualLine) { continue }
				} else if pattern := ai.InferPatternFallback(rule.Message + rule.BadExample); pattern != "" {
					if re, err := regexp.Compile(pattern); err == nil && !re.MatchString(actualLine) { continue }
				}
				if !verified && strings.TrimSpace(v.Code) != "" { continue }
				severity := normalizeAISeverity(v.Severity, rule)
				ruleName := v.RuleName; if ruleName == "" { ruleName = rule.Name }
				category := rule.Category; if category == "" { category = models.CategoryQuality }
				allIssues = append(allIssues, models.ScanIssue{
					ID: fmt.Sprintf("AI-%d", issueOffset), RuleID: v.RuleID, RuleName: ruleName,
					Category: category, Severity: severity, File: rr.path, Line: line,
					Message: v.Message, Suggestion: v.Suggestion, Snippet: snippet,
				})
			}
		}

		fileReportMap := make(map[string]*models.FileReport, len(fileReports))
		for i := range fileReports { fileReportMap[fileReports[i].Path] = &fileReports[i] }
		for _, issue := range allIssues {
			fr := fileReportMap[issue.File]
			if fr == nil { continue }
			fr.IssuesFound++; if fr.BySeverity == nil { fr.BySeverity = make(map[models.Severity]int) }
			fr.BySeverity[issue.Severity]++
		}
		for path, errMsg := range aiFileErrors { if fr := fileReportMap[path]; fr != nil { fr.Error = errMsg } }

		aiStatus = "success"
		if aiFilesFailed > 0 && aiFilesDone > 0 { aiStatus = "partial" } else if aiFilesDone == 0 { aiStatus = "unavailable" }
	}

	// Summary
	summary := models.IssueSummary{Total: len(allIssues), BySeverity: make(map[models.Severity]int), ByCategory: make(map[string]int)}
	for _, issue := range allIssues { summary.BySeverity[issue.Severity]++; summary.ByCategory[string(issue.Category)]++ }
	duration := time.Since(startTime).Milliseconds()
	scanID := generateID()

	result := &models.ScanResult{
		ID: scanID, ProjectPath: absPath, Timestamp: models.NowTimestamp(), Duration: duration,
		TotalFiles: fileList.TotalFiles, ScannedFiles: len(fileList.Files), AppliedRules: len(applicableRules),
		Issues: allIssues, FileReports: fileReports, Summary: summary,
		AIStatus: aiStatus, AIFiles: aiFilesDone, AIFailed: aiFilesFailed,
	}

	r.mu.Lock(); r.scanStore[scanID] = result; r.mu.Unlock()
	r.saveScanRecord(result)
	r.progressBus.Publish(checker.ProgressEvent{Type: "complete", Message: "扫描完成", Current: 1, Total: 1})
	writeJSON(w, http.StatusOK, result)
}

func (r *Router) saveScanRecord(result *models.ScanResult) {
	scorer := quality.NewScorer()
	score, grade := scorer.CalculateScore(result.Issues, result.TotalFiles)
	resultBytes, err := json.Marshal(result)
	if err != nil { log.Printf("[Router] WARN: marshal scan result: %v", err); return }
	record := models.ScanRecord{
		ID: result.ID, ProjectPath: result.ProjectPath, ProjectName: filepath.Base(result.ProjectPath),
		Timestamp: result.Timestamp, Duration: result.Duration, TotalFiles: result.TotalFiles,
		ScannedFiles: result.ScannedFiles, AppliedRules: result.AppliedRules, TotalIssues: result.Summary.Total,
		OverallScore: score, Grade: string(grade), AIStatus: result.AIStatus, AIFiles: result.AIFiles,
		ResultJSON: string(resultBytes), CreatedAt: result.Timestamp,
	}
	if err := r.store.SaveScanRecord(record); err != nil { log.Printf("[Router] WARN: persist scan record: %v", err) }
}

func normalizeAISeverity(raw string, rule models.CheckRule) models.Severity {
	switch strings.ToLower(raw) {
	case "error", "err", "e", "严重": return models.SeverityError
	case "warning", "warn", "w", "警告": return models.SeverityWarning
	case "info", "i", "提示", "information": return models.SeverityInfo
	case "hint", "suggestion", "h", "建议": return models.SeverityHint
	}
	if rule.Severity != "" { return rule.Severity }; return models.SeverityWarning
}

func resolveAIViolationLine(fileLines []string, v ai.AIViolation) (line int, snippet string, verified bool) {
	n := len(fileLines); if n == 0 { return v.Line, strings.TrimSpace(v.Code), false }
	line = v.Line; if line < 1 || line > n { line = 1 }
	snippet = strings.TrimSpace(fileLines[line-1])
	code := strings.TrimSpace(v.Code); if code == "" { return line, snippet, false }
	normCode := collapseWhitespace(code); normSnippet := collapseWhitespace(snippet)
	if strings.Contains(normSnippet, normCode) || strings.Contains(normCode, normSnippet) { return line, snippet, true }
	for i, l := range fileLines {
		if strings.Contains(collapseWhitespace(l), normCode) { return i + 1, strings.TrimSpace(l), true }
	}
	return line, snippet, false
}

func collapseWhitespace(s string) string { return strings.Join(strings.Fields(s), " ") }

// POST /api/scan/ai — 别名
func (r *Router) handleAIScan(w http.ResponseWriter, req *http.Request) { r.handleScan(w, req) }

// GET /api/scan/progress — SSE 进度流
func (r *Router) handleScanProgress(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	flusher, ok := w.(http.Flusher)
	if !ok { writeError(w, http.StatusInternalServerError, "Streaming unsupported"); return }
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	ctx := req.Context()
	ch := r.progressBus.Subscribe(); defer r.progressBus.Unsubscribe(ch)
	fmt.Fprintf(w, ": connected\n\n"); flusher.Flush()
	ticker := time.NewTicker(15 * time.Second); defer ticker.Stop()
	for {
		select {
		case <-ctx.Done(): return
		case <-ticker.C: fmt.Fprintf(w, ": heartbeat\n\n"); flusher.Flush()
		case ev, ok := <-ch:
			if !ok { return }
			data, err := json.Marshal(ev); if err != nil { continue }
			fmt.Fprintf(w, "data: %s\n\n", data); flusher.Flush()
		}
	}
}

// GET/DELETE /api/scan/record
func (r *Router) handleScanRecord(w http.ResponseWriter, req *http.Request) {
	scanID := req.URL.Query().Get("id"); if scanID == "" { writeError(w, http.StatusBadRequest, "id required"); return }
	switch req.Method {
	case "GET":
		result, err := r.loadScanResult(scanID)
		if err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
		if result == nil { writeError(w, http.StatusNotFound, "Not found"); return }
		writeJSON(w, http.StatusOK, result)
	case "DELETE":
		r.mu.Lock(); delete(r.scanStore, scanID); r.mu.Unlock()
		if err := r.store.DeleteScanRecord(scanID); err != nil { writeError(w, http.StatusInternalServerError, "Failed: "+err.Error()); return }
		writeJSON(w, http.StatusOK, map[string]string{"message": "deleted", "id": scanID})
	default: writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// GET /api/scan/records
func (r *Router) handleAllScanRecords(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" { writeError(w, http.StatusMethodNotAllowed, "Method not allowed"); return }
	records, err := r.store.GetAllScanRecords()
	if err != nil { writeJSON(w, http.StatusOK, []models.ScanHistory{}); return }
	if records == nil { records = []models.ScanHistory{} }
	writeJSON(w, http.StatusOK, records)
}

// filterRulesByFile selects rules relevant to a file based on extension match.
func filterRulesByFile(filePath string, rules []models.CheckRule) []models.CheckRule {
	if len(rules) == 0 { return rules }
	ext := strings.ToLower(filepath.Ext(filePath)); base := strings.ToLower(filepath.Base(filePath))
	if ext == "" && base == "" { return rules }
	extToCat := map[string][]string{
		".html": {"html", "html-a11y", "html-semantic", "html-seo", "accessibility"},
		".vue":  {"vue", "html", "js-ts", "html-a11y", "html-semantic", "html-seo"},
		".jsx":  {"react", "js-ts", "jsx"}, ".tsx": {"react", "js-ts", "tsx"},
		".js":   {"js-ts", "javascript"}, ".ts": {"js-ts", "typescript"},
		".css":  {"css"}, ".scss": {"css", "scss"},
	}
	cats := extToCat[ext]
	out := make([]models.CheckRule, 0, len(rules))
	for _, rule := range rules {
		if len(rule.Files) > 0 {
			matched := false
			for _, pat := range rule.Files { if matchedFilePattern(pat, filePath, base, ext) { matched = true; break } }
			if matched { out = append(out, rule) }; continue
		}
		if len(cats) > 0 {
			matched := false
			for _, c := range cats { if strings.EqualFold(string(rule.Category), c) { matched = true; break } }
			if matched { out = append(out, rule) }; continue
		}
		out = append(out, rule)
	}
	if len(out) == 0 && len(rules) > 0 { limit := 5; if len(rules) < limit { limit = len(rules) }; out = rules[:limit] }
	return out
}

func matchedFilePattern(pattern, filePath, base, ext string) bool {
	if strings.HasPrefix(pattern, "./") { pattern = pattern[2:] }
	if !strings.Contains(pattern, "*") && !strings.Contains(pattern, "/") { return base == strings.ToLower(pattern) }
	if strings.HasPrefix(pattern, "*.") { return strings.ToLower(pattern[1:]) == ext }
	lowPath := strings.ToLower(filePath); lowPat := strings.ToLower(pattern)
	if strings.Contains(lowPat, "**") {
		parts := strings.Split(lowPat, "**")
		if len(parts) == 2 { return strings.HasPrefix(lowPath, parts[0]) && strings.HasSuffix(lowPath, parts[1]) }
	}
	return strings.Contains(lowPath, lowPat)
}
