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
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"quality-inspect/internal/ai"
	"quality-inspect/internal/models"
	"quality-inspect/internal/quality"
	"quality-inspect/internal/scanner"
)

// POST /api/scan
func (r *Router) handleScan(w http.ResponseWriter, req *http.Request) {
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

	// 1. 验证请求参数
	scanReq, unmaskedCfgs, absPath, err := r.validateScanRequest(req)
	if err != nil {
		writeError(w, err.status, err.message)
		return
	}

	aiCfg := unmaskedCfgs[0]
	startTime := time.Now()

	// 2. 创建可取消 context 并注册到 activeScans，
	//    这样 handleScanCancel 可以主动取消正在跑的扫描。
	//    注意：要基于 context.Background() 而不是 req.Context()，
	//    否则前端切换菜单/关闭页面导致 fetch abort 时会被连累误取消。
	scanID := generateID()
	scanCtx, cancelScan := context.WithCancel(context.Background())
	startedAt := time.Now()
	r.registerActiveScan(scanID, cancelScan, startedAt)
	defer r.unregisterActiveScan(scanID)

	// 3. 加载规则
	applicableRules, ruleMap, loadErr := r.loadScanRules(scanReq)
	if loadErr != nil {
		writeError(w, http.StatusInternalServerError, loadErr.Error())
		return
	}
	if len(applicableRules) == 0 {
		writeError(w, http.StatusBadRequest, "未选择任何规则")
		return
	}

	// 4. 扫描文件
	fileList, scanErr := scanner.ScanFiles(absPath, scanReq.FileFilter)
	if scanErr != nil {
		writeError(w, http.StatusInternalServerError, "扫描文件失败: "+scanErr.Error())
		return
	}

	if len(fileList.Files) == 0 {
		r.progressBus.Publish(models.ProgressEvent{Type: "done", Phase: "ai", Message: "没有可扫描的文件"})
		// 返回空结果。注意 fileReports 必须传空切片（不是 nil），
		// 否则 json.Marshal 会输出 null，前端解构默认值不会触发，.filter 会崩。
		empty := []models.FileReport{}
		result := r.collectAndPersist(nil, empty, fileList, applicableRules, absPath, "success", 0, 0, startTime)
		writeJSON(w, http.StatusOK, result)
		return
	}

	// 5. 构建 file report 基础结构
	fileReports := make([]models.FileReport, 0, len(fileList.Files))
	for _, f := range fileList.Files {
		fileReports = append(fileReports, models.FileReport{
			Path: f, RulesApplied: len(applicableRules), IssuesFound: 0,
			BySeverity: make(map[models.Severity]int),
		})
	}

	// 6. 构建 AI providers
	providers := make([]struct {
		name string
		svc  *ai.Service
	}, 0, len(unmaskedCfgs))
	for _, c := range unmaskedCfgs {
		cp := *c
		providers = append(providers, struct {
			name string
			svc  *ai.Service
		}{c.Provider, ai.NewService(cp)})
	}
	if len(providers) == 0 {
		writeError(w, http.StatusInternalServerError, "未找到可用的 AI provider 配置")
		return
	}

	// 确定单文件超时：仅当用户在设置中开启时才生效
	var fileTimeout time.Duration
	if aiCfg.TimeoutEnabled && aiCfg.TimeoutSeconds > 0 {
		fileTimeout = time.Duration(aiCfg.TimeoutSeconds) * time.Second
	}

	// 7. 执行 AI 分析（使用可取消 context）
	allIssues, aiStatus, aiFilesDone, aiFilesFailed := r.runAIAnalysis(
		scanCtx, providers, aiCfg, absPath, fileList.Files, fileReports,
		applicableRules, ruleMap, fileTimeout,
	)

	// 8. 检测用户取消：返回 499 + 取消消息（前端可识别）
	if aiStatus == "cancelled" {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"cancelled": true,
			"message":   "扫描已取消",
		})
		return
	}

	// 9. 汇总并持久化
	result := r.collectAndPersist(allIssues, fileReports, fileList, applicableRules,
		absPath, aiStatus, aiFilesDone, aiFilesFailed, startTime)

	writeJSON(w, http.StatusOK, result)
}

// registerActiveScan 注册一个活跃 scan，以便 handleScanCancel 能够触发取消
func (r *Router) registerActiveScan(scanID string, cancel context.CancelFunc, startedAt time.Time) {
	r.scansMu.Lock()
	defer r.scansMu.Unlock()
	r.activeScans[scanID] = &scanHandle{
		scanID:    scanID,
		cancel:    cancel,
		startedAt: startedAt,
	}
}

// unregisterActiveScan 注销已结束的 scan
func (r *Router) unregisterActiveScan(scanID string) {
	r.scansMu.Lock()
	defer r.scansMu.Unlock()
	delete(r.activeScans, scanID)
}

// POST /api/scan/cancel — 取消最近一次活跃扫描（可选带 id）
func (r *Router) handleScanCancel(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var body struct {
		ScanID string `json:"scanId"`
	}
	_ = readJSON(req, &body)

	r.scansMu.Lock()
	defer r.scansMu.Unlock()

	if len(r.activeScans) == 0 {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success": false,
			"message": "当前没有正在运行的扫描",
		})
		return
	}

	var target *scanHandle
	if body.ScanID != "" {
		target = r.activeScans[body.ScanID]
	}
	if target == nil {
		// 没传 ID 时取消最近开始的（取 startedAt 最大值）
		var latestAt time.Time
		for _, h := range r.activeScans {
			if target == nil || h.startedAt.After(latestAt) {
				target = h
				latestAt = h.startedAt
			}
		}
	}

	if target == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success": false,
			"message": "未找到对应的活跃扫描",
		})
		return
	}

	target.cancel()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"scanId":  target.scanID,
		"message": "已发送取消信号",
	})
}

// scanRequestError 封装请求校验错误
type scanRequestError struct {
	status  int
	message string
}

func (e *scanRequestError) Error() string { return e.message }

// validateScanRequest 校验扫描请求并加载 AI 配置
func (r *Router) validateScanRequest(req *http.Request) (*models.ScanRequest, []*models.AIConfig, string, *scanRequestError) {
	var scanReq models.ScanRequest
	if err := readJSON(req, &scanReq); err != nil {
		return nil, nil, "", &scanRequestError{http.StatusBadRequest, "Invalid request body: " + err.Error()}
	}
	if scanReq.ProjectPath == "" {
		return nil, nil, "", &scanRequestError{http.StatusBadRequest, "projectPath is required"}
	}

	// 加载 AI providers
	allCfgs, err := r.store.GetAllProviderConfigs()
	if err != nil {
		return nil, nil, "", &scanRequestError{http.StatusInternalServerError, "Failed to load AI configs: " + err.Error()}
	}
	providerNames := make([]string, 0, len(allCfgs))
	for name, c := range allCfgs {
		if c != nil && c.Endpoint != "" {
			providerNames = append(providerNames, name)
		}
	}
	sort.Slice(providerNames, func(i, j int) bool {
		return providerNames[i] < providerNames[j]
	})
	unmaskedCfgs := make([]*models.AIConfig, 0, len(providerNames))
	for _, name := range providerNames {
		full, err := r.store.GetProviderConfig(name)
		if err == nil && full != nil && full.APIKey != "" {
			unmaskedCfgs = append(unmaskedCfgs, full)
		}
	}
	if len(unmaskedCfgs) == 0 {
		aiCfg, err := r.store.GetAIConfig()
		if err != nil || aiCfg == nil || aiCfg.APIKey == "" {
			return nil, nil, "", &scanRequestError{http.StatusBadRequest, "AI 配置未完成，请先在设置页面配置 AI 模型"}
		}
		unmaskedCfgs = append(unmaskedCfgs, aiCfg)
	}

	aiCfg := unmaskedCfgs[0]
	if msg := detectAnthropicEndpoint(aiCfg.Endpoint); msg != "" {
		return nil, nil, "", &scanRequestError{http.StatusBadRequest, msg}
	}

	absPath, err := filepath.Abs(scanReq.ProjectPath)
	if err != nil {
		return nil, nil, "", &scanRequestError{http.StatusBadRequest, "Invalid project path: " + err.Error()}
	}
	info, err := os.Stat(absPath)
	if err != nil || !info.IsDir() {
		return nil, nil, "", &scanRequestError{http.StatusBadRequest, fmt.Sprintf("项目路径不存在或不是目录: %s", absPath)}
	}

	return &scanReq, unmaskedCfgs, absPath, nil
}

// loadScanRules 加载适用规则
func (r *Router) loadScanRules(scanReq *models.ScanRequest) ([]models.CheckRule, map[string]models.CheckRule, error) {
	builtinRules, err := r.store.GetBuiltinRules()
	if err != nil {
		return nil, nil, fmt.Errorf("加载内置规则失败: %w", err)
	}
	customRules, _ := r.store.GetCustomRules()

	ruleIDSet := make(map[string]bool)
	for _, id := range scanReq.RuleIDs {
		ruleIDSet[id] = true
	}
	hasFilter := len(ruleIDSet) > 0

	var applicableRules []models.CheckRule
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

	ruleMap := make(map[string]models.CheckRule, len(applicableRules))
	for _, rule := range applicableRules {
		ruleMap[rule.ID] = rule
	}

	return applicableRules, ruleMap, nil
}

// runAIAnalysis 执行 AI 智能分诊 + 深度分析，返回 issues 和 AI 状态
func (r *Router) runAIAnalysis(
	ctx context.Context,
	providers []struct {
		name string
		svc  *ai.Service
	},
	aiCfg *models.AIConfig,
	absPath string,
	files []string,
	fileReports []models.FileReport,
	applicableRules []models.CheckRule,
	ruleMap map[string]models.CheckRule,
	fileTimeout time.Duration,
) (allIssues []models.ScanIssue, aiStatus string, aiFilesDone int, aiFilesFailed int) {
	allIssues = make([]models.ScanIssue, 0)
	aiStatus = "success"

	if len(files) == 0 {
		r.progressBus.Publish(models.ProgressEvent{Type: "done", Phase: "ai", Message: "没有可扫描的文件"})
		return
	}

	// 获取 AI 深度审查文件上限，默认 100
	maxDeepFiles := aiCfg.MaxDeepFiles
	if maxDeepFiles <= 0 {
		maxDeepFiles = 100
	}
	if len(files) < maxDeepFiles {
		maxDeepFiles = len(files)
	}

	const minConfidence = 0.5

	// ----- AI 智能分诊 -----
	var triageFiles []ai.TriageFileResult
	triageOK := false

	if len(files) <= maxDeepFiles {
		// 文件数不多，直接全部分析
		triageFiles = make([]ai.TriageFileResult, 0, len(files))
		for i, f := range files {
			triageFiles = append(triageFiles, ai.TriageFileResult{Path: f, Priority: i + 1, Reason: "文件数较少，直接全部分析"})
		}
		triageOK = true
	} else {
		r.progressBus.Publish(models.ProgressEvent{
			Type: "ai-start", Phase: "triage", Current: 0, Total: 1,
			Message: fmt.Sprintf("AI 智能分诊：%d 条规则 × %d 个文件", len(applicableRules), len(files)),
		})
		for _, p := range providers {
			if p.svc.CircuitOpen() {
				continue
			}
			result, err := p.svc.TriageWithRules(ctx, files, applicableRules, maxDeepFiles)
			if err == nil {
				triageFiles = result
				triageOK = true
				break
			}
		}
	}

	// Fallback：按扩展名优先级排序
	if !triageOK {
		priorityExts := map[string]int{".tsx": 1, ".jsx": 2, ".vue": 3, ".ts": 4, ".js": 5, ".css": 6, ".scss": 7, ".html": 8}
		type fileRank struct {
			path     string
			priority int
		}
		ranked := make([]fileRank, 0, len(files))
		for _, f := range files {
			p := priorityExts[strings.ToLower(filepath.Ext(f))]
			if p == 0 {
				p = 100
			}
			ranked = append(ranked, fileRank{f, p})
		}
		sort.Slice(ranked, func(i, j int) bool { return ranked[i].priority < ranked[j].priority })
		for i := 0; i < maxDeepFiles && i < len(ranked); i++ {
			triageFiles = append(triageFiles, ai.TriageFileResult{Path: ranked[i].path, Priority: i + 1, Reason: "fallback：源码文件优先级"})
		}
	}

	// 构建待分析文件列表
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

	// ----- AI 深度分析（并行） -----
	type reviewResult struct {
		path       string
		violations []ai.AIViolation
		err        error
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
	var atomicDone, atomicStarted, aiFailedCount int32
	const maxConsecutiveAIFailures = 3

	r.progressBus.Publish(models.ProgressEvent{
		Type: "ai-start", Phase: "ai", Current: 0, Total: len(filesToReview),
		Message: fmt.Sprintf("AI 深度分析 %d 个文件（%d 并发）", len(filesToReview), maxWorkers),
	})

	cancelled := false
	for _, fr := range filesToReview {
		// 检查用户取消：发现 ctx 已 Done，立刻发 cancelled 事件并跳出
		if ctx.Err() != nil {
			cancelled = true
			r.progressBus.Publish(models.ProgressEvent{
				Type: "cancelled", Phase: "ai", Current: int(atomic.LoadInt32(&atomicDone)),
				Total: len(filesToReview),
				Message: "用户取消，停止调度新文件",
			})
			// 后续未被调度的文件补一个占位结果，防止结果收集循环永久阻塞
			results <- reviewResult{path: fr.Path, err: fmt.Errorf("cancelled")}
			continue
		}

		if atomic.LoadInt32(&aiFailedCount) >= maxConsecutiveAIFailures {
			go func(path string) {
				<-sem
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
					atomic.AddInt32(&atomicDone, 1)
					results <- reviewResult{path: fr.Path, err: fmt.Errorf("panic: %v", rec)}
				}
			}()

			// 文件级 goroutine 也检查取消，避免漏网分析
			if ctx.Err() != nil {
				atomic.AddInt32(&atomicDone, 1)
				results <- reviewResult{path: fr.Path, err: fmt.Errorf("cancelled")}
				return
			}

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

			// 推送进度：当前文件开始 AI 分析
			doneSoFar := int(atomic.LoadInt32(&atomicDone))
			r.progressBus.Publish(models.ProgressEvent{
				Type: "ai-file", Phase: "ai", CurrentFile: fr.Path, AIStatus: "calling",
				Current: doneSoFar, Total: len(filesToReview),
				Message: fmt.Sprintf("正在分析: %s", fr.Path),
			})

			sections := []ai.CodeSection{{StartLine: 1, EndLine: len(lines), Code: code}}
			_ = atomic.AddInt32(&atomicStarted, 1)
			lang := strings.TrimPrefix(filepath.Ext(fr.Path), ".")

			var violations []ai.AIViolation
			var lastErr error

			// 为单文件创建 context（如果配置了超时）
			fileCtx := ctx
			var fileCancel context.CancelFunc
			if fileTimeout > 0 {
				fileCtx, fileCancel = context.WithTimeout(ctx, fileTimeout)
				defer fileCancel()
			}

			for _, p := range providers {
				if p.svc.CircuitOpen() {
					continue
				}
				time.Sleep(50 * time.Millisecond) // 节流
				vs, err := p.svc.AnalyzeSections(fileCtx, "", fr.Path, lang, sections, applicableRules)
				if err == nil {
					violations = vs
					lastErr = nil
					break
				}
				lastErr = err
			}

			completed := int(atomic.AddInt32(&atomicDone, 1))
			if lastErr != nil {
				atomic.AddInt32(&aiFailedCount, 1)
				r.progressBus.Publish(models.ProgressEvent{
					Type: "ai-file", Phase: "ai", CurrentFile: fr.Path, AIStatus: "failed",
					Current: completed, Total: len(filesToReview),
					Message: fmt.Sprintf("分析失败: %s — %v", fr.Path, lastErr),
				})
			} else {
				atomic.StoreInt32(&aiFailedCount, 0)
				r.progressBus.Publish(models.ProgressEvent{
					Type: "ai-file", Phase: "ai", CurrentFile: fr.Path, AIStatus: "success",
					Current: completed, Total: len(filesToReview),
					Message: fmt.Sprintf("分析完成: %s (%d 个违规)", fr.Path, len(violations)),
				})
			}

			results <- reviewResult{path: fr.Path, violations: violations, err: lastErr, lines: lines}
		}(fr)
	}

	// 收集结果
	aiFileErrors := make(map[string]string)
	issueOffset := 0

	for i := 0; i < len(filesToReview); i++ {
		rr := <-results
		if rr.err != nil {
			aiFilesFailed++
			// rr.err.Error() 可能是 "cancelled"（来自 ctx 取消），记录但不递增 failed 计数影响后续文件
			// —— 这里保持简单，把 cancelled 视为失败但不发布额外事件（已经在调度前发了 cancelled 总事件）
			aiFileErrors[rr.path] = rr.err.Error()
			continue
		}
		aiFilesDone++

		for _, v := range rr.violations {
			issueOffset++
			if v.Confidence < minConfidence {
				continue
			}
			rule := ruleMap[v.RuleID]
			if rule.ID == "" {
				continue
			}

			// AI 结果验证：验证行号和代码片段，不再使用正则二次验证
			line, snippet, verified := resolveAIViolationLine(rr.lines, v)
			if line < 1 || line > len(rr.lines) {
				continue
			}
			if !verified && strings.TrimSpace(v.Code) != "" {
				continue
			}

			severity := normalizeAISeverity(v.Severity, rule)
			ruleName := v.RuleName
			if ruleName == "" {
				ruleName = rule.Name
			}
			category := rule.Category
			if category == "" {
				category = models.CategoryCodeStandard
			}

			// 兜底：检测 AI 是否套用了规则模板作为 message/suggestion，
			// 如果是则用实际代码上下文自动生成更具体的描述。
			message := enrichMessageIfNeeded(v.Message, rule, rr.path, line, rr.lines)
			suggestion := enrichSuggestionIfNeeded(v.Suggestion, rule, rr.path, line)

			allIssues = append(allIssues, models.ScanIssue{
				ID:         fmt.Sprintf("AI-%d", issueOffset),
				RuleID:     v.RuleID,
				RuleName:   ruleName,
				Category:   category,
				Severity:   severity,
				File:       rr.path,
				Line:       line,
				Message:    message,
				Suggestion: suggestion,
				Snippet:    snippet,
			})
		}
	}

	// 更新 fileReports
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

	if cancelled {
		aiStatus = "cancelled"
	} else if aiFilesFailed > 0 && aiFilesDone > 0 {
		aiStatus = "partial"
	} else if aiFilesDone == 0 {
		aiStatus = "unavailable"
	}

	return
}

// collectAndPersist 汇总扫描结果并持久化
func (r *Router) collectAndPersist(
	allIssues []models.ScanIssue,
	fileReports []models.FileReport,
	fileList *scanner.FileList,
	applicableRules []models.CheckRule,
	absPath string,
	aiStatus string,
	aiFilesDone int,
	aiFilesFailed int,
	startTime time.Time,
) *models.ScanResult {
	// Summary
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
	r.saveScanRecord(result)

	r.progressBus.Publish(models.ProgressEvent{
		Type: "complete", Message: "扫描完成", Current: 1, Total: 1,
	})

	return result
}

func (r *Router) saveScanRecord(result *models.ScanResult) {
	scorer := quality.NewScorer()
	score, grade := scorer.CalculateScore(result.Issues, result.TotalFiles)
	resultBytes, err := json.Marshal(result)
	if err != nil {
		log.Printf("[Router] WARN: marshal scan result: %v", err)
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
		log.Printf("[Router] WARN: persist scan record: %v", err)
	}
}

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
		return line, snippet, false
	}
	normCode := collapseWhitespace(code)
	normSnippet := collapseWhitespace(snippet)
	if strings.Contains(normSnippet, normCode) || strings.Contains(normCode, normSnippet) {
		return line, snippet, true
	}
	for i, l := range fileLines {
		if strings.Contains(collapseWhitespace(l), normCode) {
			return i + 1, strings.TrimSpace(l), true
		}
	}
	return line, snippet, false
}

func collapseWhitespace(s string) string { return strings.Join(strings.Fields(s), " ") }

// normalizeMessage 将文本归一化（去空白+小写），用于比对 AI 输出与规则模板。
func normalizeMessage(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

// lineRefRe 匹配 message 中提到的具体行号，支持：
//   - "第38行" / "第 38 行"  （中文）
//   - "line 38" / "Line: 38"   （英文）
//   - "L38" / "L 38"           （紧凑写法）
// 用于检测 AI 是否在 message 中引用了与实际验证行不一致的行号。
var lineRefRe = regexp.MustCompile(`(?:第\s*(\d+)\s*行|line\s*[:\s]*(\d+)|\bL\s*(\d+)\b)`)

// messageMentionsWrongLine 检查 message 中提到的行号是否与 verifiedLine 不一致。
// 若 message 提到任意一个行号 ≠ verifiedLine（且 verifiedLine > 0），返回 true。
func messageMentionsWrongLine(msg string, verifiedLine int) bool {
	if verifiedLine <= 0 {
		return false
	}
	for _, m := range lineRefRe.FindAllStringSubmatch(msg, -1) {
		var n int
		var err error
		switch {
		case m[1] != "":
			n, err = strconv.Atoi(m[1])
		case m[2] != "":
			n, err = strconv.Atoi(m[2])
		case m[3] != "":
			n, err = strconv.Atoi(m[3])
		}
		if err != nil || n <= 0 {
			continue
		}
		// 容忍行号差 1（offs-by-one 误差可接受），超过则视为错误
		if absInt(n-verifiedLine) > 1 {
			return true
		}
	}
	return false
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// enrichMessageIfNeeded 检测 AI 的 message 是否是套用规则模板，
// 或其引用的行号与实际验证行不一致；若是则返回用代码上下文生成的描述。
func enrichMessageIfNeeded(aiMsg string, rule models.CheckRule, filePath string, line int, lines []string) string {
	msg := strings.TrimSpace(aiMsg)
	if msg == "" {
		return buildSpecificMessage(rule, filePath, line, lines)
	}

	// 行号一致性检查：AI 经常引用错误的行号（如 "第31行" 实际在第38行），
	// 若检测到此类不一致，直接重新生成以保证 message 与代码上下文一致。
	if messageMentionsWrongLine(msg, line) {
		return buildSpecificMessage(rule, filePath, line, lines)
	}

	normMsg := normalizeMessage(msg)
	normDesc := normalizeMessage(rule.Description)
	normRuleMsg := normalizeMessage(rule.Message)

	// 如果 message 与规则模板完全相同或高度包含，则替换
	if normMsg == normDesc || normMsg == normRuleMsg ||
		(len(normDesc) > 10 && strings.Contains(normMsg, normDesc)) ||
		(len(normRuleMsg) > 10 && strings.Contains(normMsg, normRuleMsg)) {
		return buildSpecificMessage(rule, filePath, line, lines)
	}

	// message 中没有提到具体文件/行号/代码片段，且很短，很可能是套用模板
	if !strings.Contains(msg, "行") && !strings.Contains(msg, "line") && len(msg) < 40 {
		return buildSpecificMessage(rule, filePath, line, lines)
	}

	return msg
}

// buildSpecificMessage 构建包含文件名、行号和代码片段的上下文相关描述。
func buildSpecificMessage(rule models.CheckRule, filePath string, targetLine int, lines []string) string {
	fileName := filepath.Base(filePath)
	line := targetLine
	if line < 1 {
		line = 1
	}

	var codeCtx string
	if line >= 1 && line <= len(lines) {
		codeCtx = strings.TrimSpace(lines[line-1])
		if len(codeCtx) > 100 {
			codeCtx = codeCtx[:100] + "..."
		}
	}

	if codeCtx != "" {
		return fmt.Sprintf("%s 第%d行 `%s` — 违反「%s」规则", fileName, line, codeCtx, rule.Name)
	}
	return fmt.Sprintf("%s 第%d行违反了「%s」规则", fileName, line, rule.Name)
}

// enrichSuggestionIfNeeded 检测 AI 的 suggestion 是否套用规则模板。
func enrichSuggestionIfNeeded(aiSug string, rule models.CheckRule, filePath string, line int) string {
	sug := strings.TrimSpace(aiSug)
	ruleSug := strings.TrimSpace(rule.Suggestion)

	// 如果 suggestion 为空或与规则模板完全相同，生成具体建议
	if sug == "" || normalizeMessage(sug) == normalizeMessage(ruleSug) {
		fileName := filepath.Base(filePath)
		if line > 0 {
			return fmt.Sprintf("请修改 %s 第%d行的代码，使其符合「%s」规范", fileName, line, rule.Name)
		}
		return fmt.Sprintf("请按「%s」规范修改相关代码", rule.Name)
	}

	return sug
}

// POST /api/scan/ai — 别名
func (r *Router) handleAIScan(w http.ResponseWriter, req *http.Request) { r.handleScan(w, req) }

// GET /api/scan/progress — SSE 进度流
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

// GET/DELETE /api/scan/record
func (r *Router) handleScanRecord(w http.ResponseWriter, req *http.Request) {
	scanID := req.URL.Query().Get("id")
	if scanID == "" {
		writeError(w, http.StatusBadRequest, "id required")
		return
	}
	switch req.Method {
	case "GET":
		result, err := r.loadScanResult(scanID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Failed: "+err.Error())
			return
		}
		if result == nil {
			writeError(w, http.StatusNotFound, "Not found")
			return
		}
		writeJSON(w, http.StatusOK, result)
	case "DELETE":
		r.mu.Lock()
		delete(r.scanStore, scanID)
		r.mu.Unlock()
		if err := r.store.DeleteScanRecord(scanID); err != nil {
			writeError(w, http.StatusInternalServerError, "Failed: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "deleted", "id": scanID})
	default:
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// GET /api/scan/records
func (r *Router) handleAllScanRecords(w http.ResponseWriter, req *http.Request) {
	if req.Method != "GET" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	records, err := r.store.GetAllScanRecords()
	if err != nil {
		writeJSON(w, http.StatusOK, []models.ScanHistory{})
		return
	}
	if records == nil {
		records = []models.ScanHistory{}
	}
	writeJSON(w, http.StatusOK, records)
}

// filterRulesByFile selects rules relevant to a file based on extension match.
func filterRulesByFile(filePath string, rules []models.CheckRule) []models.CheckRule {
	if len(rules) == 0 {
		return rules
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	base := strings.ToLower(filepath.Base(filePath))
	if ext == "" && base == "" {
		return rules
	}
	out := make([]models.CheckRule, 0, len(rules))
	for _, rule := range rules {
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
			}
			continue
		}
		// Rule has no Files patterns — include it (generic rule, applies to all files)
		out = append(out, rule)
	}
	if len(out) == 0 && len(rules) > 0 {
		limit := 5
		if len(rules) < limit {
			limit = len(rules)
		}
		out = rules[:limit]
	}
	return out
}

func matchedFilePattern(pattern, filePath, base, ext string) bool {
	if strings.HasPrefix(pattern, "./") {
		pattern = pattern[2:]
	}
	if !strings.Contains(pattern, "*") && !strings.Contains(pattern, "/") {
		return base == strings.ToLower(pattern)
	}
	if strings.HasPrefix(pattern, "*.") {
		return strings.ToLower(pattern[1:]) == ext
	}
	lowPath := strings.ToLower(filePath)
	lowPat := strings.ToLower(pattern)
	if strings.Contains(lowPat, "**") {
		parts := strings.Split(lowPat, "**")
		if len(parts) == 2 {
			return strings.HasPrefix(lowPath, parts[0]) && strings.HasSuffix(lowPath, parts[1])
		}
	}
	return strings.Contains(lowPath, lowPat)
}


