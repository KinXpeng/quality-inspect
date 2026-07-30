package api

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"quality-inspect/internal/ai"
	"quality-inspect/internal/models"
	"quality-inspect/internal/rules"
)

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

// POST /api/rules/parse-md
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

	if result.Success && len(result.Rules) > 0 {
		if err := r.store.SaveCustomRules(result.Rules); err != nil {
			log.Println("[Router] save md rules:", err)
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// POST /api/rules/optimize-md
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

	svc := ai.NewService(*aiCfg)
	result, err := svc.OptimizeRules(request.Content, request.Name)
	if err != nil {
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

		category := models.CategoryCodeStandard
		lowerName := strings.ToLower(v.RuleName + v.Message)
		switch {
		case strings.Contains(lowerName, "security") || strings.Contains(lowerName, "password") || strings.Contains(lowerName, "token") || strings.Contains(lowerName, "secret"):
			category = models.CategorySecurity
		case strings.Contains(lowerName, "performance") || strings.Contains(lowerName, "性能") || strings.Contains(lowerName, "慢") || strings.Contains(lowerName, "latency"):
			category = models.CategoryPerformance
		case strings.Contains(lowerName, "bug") || strings.Contains(lowerName, "缺陷") || strings.Contains(lowerName, "错误") || strings.Contains(lowerName, "异常") || strings.Contains(lowerName, "null") || strings.Contains(lowerName, "nil") || strings.Contains(lowerName, "race"):
			category = models.CategoryPotentialDefect
		case strings.Contains(lowerName, "维护") || strings.Contains(lowerName, "复杂度") || strings.Contains(lowerName, "可读") || strings.Contains(lowerName, "complexity") || strings.Contains(lowerName, "duplicate"):
			category = models.CategoryMaintainability
		case strings.Contains(lowerName, "工程") || strings.Contains(lowerName, "build") || strings.Contains(lowerName, "ci") || strings.Contains(lowerName, "deploy"):
			category = models.CategoryEngineering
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

		// pattern 直接存储 AI 生成的值，不做正则验证（只做 AI 语义匹配）
		pattern := strings.TrimSpace(v.Pattern)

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

// DELETE /api/rules/custom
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

// GET/DELETE /api/rules/custom/{id}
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

// POST /api/rules/regenerate-patterns
func (r *Router) handleRegeneratePatterns(w http.ResponseWriter, req *http.Request) {
	if req.Method != "POST" {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	aiCfg, err := r.store.GetAnyValidProviderConfig()
	if err != nil || aiCfg == nil || aiCfg.APIKey == "" {
		aiCfg, err = r.store.GetAIConfig()
		if err != nil || aiCfg == nil || aiCfg.APIKey == "" {
			writeError(w, http.StatusBadRequest, "AI 配置未完成，请先在设置页面配置 AI 模型")
			return
		}
	}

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
			"updated": 0, "total": 0,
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
		"updated": updated, "total": len(empty), "patterns": patternMap,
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
	ruleID, ok := ruleUpdate["id"].(string)
	if !ok || ruleID == "" {
		writeError(w, http.StatusBadRequest, "Rule ID is required")
		return
	}

	if err := r.store.UpdateRule(ruleID, ruleUpdate); err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to update rule: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true, "message": fmt.Sprintf("Rule %s updated successfully", ruleID),
	})
}

// ---- AI Rule Optimization Helpers ----

// Note: 正则相关的辅助函数（inferPattern, regexpCompileCheck, fallbackKeywordPattern, isSemanticRule）
// 已全部移除。AI 优化的规则 pattern 直接存储为语义提示，不做正则验证。
// Pattern 仅作 AI 分析时的参考关键词，不影响扫描逻辑。
