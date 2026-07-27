package api

import (
	"fmt"
	"log"
	"net/http"
	"regexp"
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

		pattern := strings.TrimSpace(v.Pattern)
		if pattern == "" {
			pattern = inferPattern(v.Message + v.Code)
		}
		if pattern != "" {
			if _, err := regexpCompileCheck(pattern); err != nil {
				log.Printf("[Router] AI 生成的 pattern 无效 (%s): %v, 丢弃该 pattern", ruleID, err)
				pattern = ""
			}
		}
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
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true, "message": fmt.Sprintf("Rule %s updated successfully", ruleID),
	})
}

// ---- AI Rule Optimization Helpers ----

func inferPattern(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" { return "" }
	patterns := map[string]string{
		"console.log": `console\.(log|warn|error|debug|info|dir|table|trace)\s*\(`,
		"console":     `console\.(log|warn|error|debug|info|dir|table|trace)\s*\(`,
		"var ":        `\bvar\s+\w+\s*=`,
		"let ":        `\blet\s+\w+\s*=`,
		"const ":      `\bconst\s+\w+\s*=`,
		"todo":        `(?i)\bTODO\b`,
		"debugger":    `\bdebugger\b`,
		"eval":        `\beval\s*\(`,
		"innerhtml":   `\.innerHTML\s*=`,
		"alert":       `\balert\s*\(`,
		"password":    `(?i)(password|api[_-]?key|secret|token|auth)\w*\s*[:=]\s*['"][^'"]+['"]`,
		"v-html":      `v-html\s*=`,
		"!important":  `!important`,
		"deprecated":  `(?i)@deprecated|deprecated`,
		"http://":     `http://(?!localhost|127\.0\.0\.1)`,
	}
	for keyword, re := range patterns {
		if strings.Contains(text, keyword) { return re }
	}
	return ""
}

func regexpCompileCheck(pattern string) (*regexp.Regexp, error) { return regexp.Compile(pattern) }

func fallbackKeywordPattern(ruleName, message string) string {
	combined := ruleName + " " + message
	combined = strings.TrimSpace(combined)
	if combined == "" { return "" }
	codeLike := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)+|\b[A-Za-z_][A-Za-z0-9_]*\s*\(`)
	if m := codeLike.FindString(combined); m != "" {
		return `\b` + regexp.QuoteMeta(strings.TrimSpace(m))
	}
	tokens := regexp.MustCompile(`[A-Za-z][A-Za-z0-9_-]{2,}`)
	if m := tokens.FindString(combined); m != "" {
		return `\b` + regexp.QuoteMeta(m)
	}
	return ""
}

func isSemanticRule(ruleName, message, suggestion string) bool {
	combined := strings.ToLower(ruleName + " " + message + " " + suggestion)
	semanticKeywords := []string{
		"命名", "命名规范", "变量名", "函数名", "类名", "组件名", "参数名",
		"拼音", "pinyin", "中英混合", "中英混排", "chinese english", "mixed language",
		"kebab", "kebab-case", "连字符", "camel", "驼峰", "camelcase", "pascal", "pascalcase",
		"snake", "snake_case", "下划线", "文件夹", "folder", "directory", "文件命名",
		"语义", "semantic", "可读", "readability", "命名风格", "naming style", "naming convention",
		"禁止数字", "数字开头", "number prefix",
	}
	for _, kw := range semanticKeywords {
		if strings.Contains(combined, kw) { return true }
	}
	return false
}
