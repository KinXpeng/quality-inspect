package rules

import (
	"fmt"
	"regexp"
	"strings"

	"quality-inspect/internal/models"
)

// ParseMdRules 解析 Markdown 规则文档，兼容多种常见格式
func ParseMdRules(content, docName string) *models.ParseMdRulesResponse {
	response := &models.ParseMdRulesResponse{
		Success: true,
		Rules:   make([]models.CheckRule, 0),
		Errors:  make([]string, 0),
	}

	lines := strings.Split(content, "\n")

	// 灵活的规则标题匹配
	// 格式1: ## [ERROR] R001: 规则名
	// 格式2: ## 规则1: 规则名
	// 格式3: ### [警告] 规则名
	// 格式4: ## 规则名（后面用字段指定 severity）
	ruleHeaderRe := regexp.MustCompile(`^(#{2,4})\s*(?:\[(ERROR|WARNING|INFO|HINT|错误|警告|提示|建议)]\s*)?(?:(MD-?\w+)\s*[:：]\s*)?(.+)$`)

	// 字段匹配 - 兼容中英文
	fieldRe := regexp.MustCompile(`^[-*]\s*\*{0,2}([^*:\n]+)\*{0,2}\s*[:：]\s*(.*)$`)

	// severity 关键词映射
	severityKeywords := map[string]models.Severity{
		"error":   models.SeverityError,
		"错误":     models.SeverityError,
		"err":     models.SeverityError,
		"warning": models.SeverityWarning,
		"警告":     models.SeverityWarning,
		"warn":    models.SeverityWarning,
		"info":    models.SeverityInfo,
		"提示":     models.SeverityInfo,
		"hint":    models.SeverityHint,
		"建议":     models.SeverityHint,
	}

	// 分类关键词映射（映射到六大质量维度）
	categoryKeywords := map[string]models.RuleCategory{
		"html":       models.CategoryCodeStandard,
		"html语义化": models.CategoryCodeStandard,
		"css":        models.CategoryCodeStandard,
		"样式":       models.CategoryCodeStandard,
		"less":       models.CategoryCodeStandard,
		"scss":       models.CategoryCodeStandard,
		"js":         models.CategoryCodeStandard,
		"ts":         models.CategoryCodeStandard,
		"javascript": models.CategoryCodeStandard,
		"typescript": models.CategoryCodeStandard,
		"react":      models.CategoryCodeStandard,
		"vue":        models.CategoryCodeStandard,
		"规范":       models.CategoryCodeStandard,
		"命名":       models.CategoryCodeStandard,
		"bug":        models.CategoryPotentialDefect,
		"缺陷":       models.CategoryPotentialDefect,
		"错误":       models.CategoryPotentialDefect,
		"异常":       models.CategoryPotentialDefect,
		"漏洞":       models.CategoryPotentialDefect,
		"性能":       models.CategoryPerformance,
		"performance": models.CategoryPerformance,
		"优化":       models.CategoryPerformance,
		"安全":       models.CategorySecurity,
		"security":   models.CategorySecurity,
		"xss":        models.CategorySecurity,
		"注入":       models.CategorySecurity,
		"可维护":     models.CategoryMaintainability,
		"维护":       models.CategoryMaintainability,
		"可读":       models.CategoryMaintainability,
		"复杂度":     models.CategoryMaintainability,
		"可访问性":   models.CategoryMaintainability,
		"a11y":       models.CategoryMaintainability,
		"seo":        models.CategoryEngineering,
		"工程化":     models.CategoryEngineering,
		"工程":       models.CategoryEngineering,
		"响应式":     models.CategoryMaintainability,
	}

	// 字段名别名映射（各种写法统一）
	fieldAliases := map[string]string{
		"匹配文件": "files", "适用文件": "files", "检查文件": "files",
		"files": "files", "file": "files", "文件": "files",
		"匹配模式": "pattern", "正则": "pattern", "模式": "pattern",
		"pattern": "pattern", "regex": "pattern", "匹配规则": "pattern",
		"说明": "description", "描述": "description", "解释": "description",
		"description": "description", "desc": "description", "详情": "description",
		"分类": "category", "类型": "category", "category": "category",
		"cat": "category", "类别": "category",
		"等级": "severity", "严重程度": "severity", "severity": "severity",
		"级别": "severity", "严重性": "severity",
		"错误示例": "badExample", "反例": "badExample",
		"修复建议": "suggestion", "正确示例": "goodExample", "正例": "goodExample",
		"suggestion": "suggestion", "修复": "suggestion", "建议": "suggestion",
	}

	var currentRule *models.CheckRule
	var inCodeBlock bool
	var codeBlockLines []string
	var lastCodeBlockField string
	var ruleCounter int

	// 解析辅助：在新规则开始前保存旧规则
	saveCurrent := func() {
		if currentRule != nil {
			if currentRule.Name == "" && currentRule.Description != "" {
				// 没有名称时从描述截取
				if len(currentRule.Description) > 30 {
					currentRule.Name = currentRule.Description[:30]
				} else {
					currentRule.Name = currentRule.Description
				}
			}
			if currentRule.Name == "" {
				currentRule.Name = currentRule.ID
			}
			// 自动填充默认值
			if len(currentRule.Files) == 0 {
				currentRule.Files = []string{"*.tsx", "*.jsx", "*.ts", "*.js", "*.vue", "*.css", "*.scss", "*.less", "*.html"}
			}
			if currentRule.Category == "" {
				currentRule.Category = models.CategoryCodeStandard
			}
			if currentRule.Message == "" {
				currentRule.Message = currentRule.Description
			}
			if currentRule.Severity == "" {
				currentRule.Severity = models.SeverityWarning
			}
			if currentRule.Source == "" {
				currentRule.Source = models.SourceCustomMd
			}
			if currentRule.SourceDoc == "" {
				currentRule.SourceDoc = docName
			}

			response.Rules = append(response.Rules, *currentRule)
			currentRule = nil
		}
	}

	// 匹配 severity
	matchSeverity := func(s string) (models.Severity, bool) {
		lower := strings.ToLower(strings.TrimSpace(s))
		for k, v := range severityKeywords {
			if lower == k || strings.Contains(lower, k) {
				return v, true
			}
		}
		return "", false
	}

	// 匹配 category
	matchCategory := func(s string) (models.RuleCategory, bool) {
		lower := strings.ToLower(strings.TrimSpace(s))
		for k, v := range categoryKeywords {
			if lower == k || strings.Contains(lower, k) {
				return v, true
			}
		}
		return "", false
	}

	isRuleHeading := func(line string) bool {
		trimmed := strings.TrimSpace(line)
		// 匹配 ## xxx 格式，但排除 ## 规则组 等非规则标题
		if !strings.HasPrefix(trimmed, "##") && !strings.HasPrefix(trimmed, "###") {
			return false
		}
		lower := strings.ToLower(trimmed)
		// 排除章节标题
		skipWords := []string{"规则组", "概述", "说明", "简介", "前言", "目录", "group", "overview", "intro"}
		for _, w := range skipWords {
			if strings.Contains(lower, w) {
				return false
			}
		}
		// 四级以上标题不算规则
		if strings.HasPrefix(trimmed, "####") {
			return false
		}
		return true
	}

	codeBlockRe := regexp.MustCompile("^```")

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// 处理代码块
		if codeBlockRe.MatchString(trimmed) {
			if !inCodeBlock {
				inCodeBlock = true
				codeBlockLines = make([]string, 0)
			} else {
				inCodeBlock = false
				codeContent := strings.TrimSpace(strings.Join(codeBlockLines, "\n"))
				if currentRule != nil && lastCodeBlockField != "" && codeContent != "" {
					switch lastCodeBlockField {
					case "badExample":
						currentRule.BadExample = codeContent
					case "goodExample":
						currentRule.GoodExample = codeContent
					case "suggestion":
						if currentRule.Suggestion == "" {
							currentRule.Suggestion = codeContent
						}
					case "pattern":
						if currentRule.Pattern == "" {
							// 从代码块提取第一行作为 pattern 提示
							firstLine := strings.TrimSpace(codeBlockLines[0])
							firstLine = strings.Trim(firstLine, "`/ ")
							currentRule.Pattern = firstLine
						}
					}
				}
				codeBlockLines = nil
				lastCodeBlockField = ""
			}
			continue
		}

		if inCodeBlock {
			codeBlockLines = append(codeBlockLines, line)
			continue
		}

		// 规则标题匹配
		if isRuleHeading(trimmed) {
			matches := ruleHeaderRe.FindStringSubmatch(trimmed)
			if matches != nil {
				saveCurrent()

				ruleCounter++
				ruleName := strings.TrimSpace(matches[4])
				ruleID := strings.TrimSpace(matches[3])

				// 从标题提取 severity
				var sev models.Severity
				sevStr := strings.TrimSpace(matches[2])
				if sevStr != "" {
					s, ok := matchSeverity(sevStr)
					if ok {
						sev = s
					}
				}

				// 自动生成 ID
				if ruleID == "" {
					ruleID = fmt.Sprintf("MD-%03d", ruleCounter)
				}
				// 标题即为规则名（如果单独提取不出来）
				if ruleName == "" {
					// 整个标题去掉 [xxx] MD-xxx: 部分
					rest := trimmed
					rest = strings.TrimLeft(rest, "# ")
					rest = regexp.MustCompile(`\[[^\]]*\]`).ReplaceAllString(rest, "")
					rest = regexp.MustCompile(`MD-?\w+\s*[:：]?\s*`).ReplaceAllString(rest, "")
					ruleName = strings.TrimSpace(rest)
				}

				currentRule = &models.CheckRule{
					ID:        ruleID,
					Name:      ruleName,
					Severity:  sev,
					Enabled:   true,
					Source:    models.SourceCustomMd,
					SourceDoc: docName,
				}
				lastCodeBlockField = ""
			}
			continue
		}

		// 字段匹配
		if matches := fieldRe.FindStringSubmatch(trimmed); matches != nil {
			fieldRaw := strings.TrimSpace(matches[1])
			fieldValue := strings.TrimSpace(matches[2])

			// 查找字段别名
			fieldLower := strings.ToLower(fieldRaw)
			canonical, known := fieldAliases[fieldLower]
			if !known {
				// 尝试模糊匹配
				for k, v := range fieldAliases {
					if strings.Contains(fieldLower, k) || strings.Contains(k, fieldLower) {
						canonical = v
						known = true
						break
					}
				}
			}
			if !known {
				continue
			}

			// 如果还没有规则，但有字段行，可能前面漏了解析规则标题
			if currentRule == nil {
				ruleCounter++
				currentRule = &models.CheckRule{
					ID:        fmt.Sprintf("MD-%03d", ruleCounter),
					Enabled:   true,
					Source:    models.SourceCustomMd,
					SourceDoc: docName,
				}
			}

			switch canonical {
			case "files":
				files := strings.Split(fieldValue, ",")
				patterns := make([]string, 0, len(files))
				for _, f := range files {
					f = strings.TrimSpace(f)
					f = strings.Trim(f, "`\"' ")
					if f != "" {
						patterns = append(patterns, f)
					}
				}
				currentRule.Files = patterns

			case "pattern":
				fieldValue = strings.Trim(fieldValue, "`\"' ")
				// 直接存储 pattern 值，不做正则编译验证（不再使用正则扫描）
				if fieldValue != "" {
					currentRule.Pattern = fieldValue
				}
				lastCodeBlockField = "pattern"

			case "description":
				currentRule.Description = fieldValue

			case "category":
				if cat, ok := matchCategory(fieldValue); ok {
					currentRule.Category = cat
				}

			case "severity":
				if sev, ok := matchSeverity(fieldValue); ok {
					currentRule.Severity = sev
				} else if currentRule.Severity == "" {
					currentRule.Severity = models.SeverityWarning
				}

			case "badExample":
				lastCodeBlockField = "badExample"
				if fieldValue != "" {
					currentRule.BadExample = fieldValue
				}

			case "suggestion":
				lastCodeBlockField = "suggestion"
				if fieldValue != "" {
					currentRule.Suggestion = fieldValue
				}

			case "goodExample":
				lastCodeBlockField = "goodExample"
				if fieldValue != "" {
					currentRule.GoodExample = fieldValue
				}
			}
			continue
		}
	}

	// 保存最后一条规则
	saveCurrent()

	if len(response.Rules) == 0 {
		response.Success = false
		if len(response.Errors) == 0 {
			response.Errors = append(response.Errors,
				"未解析到任何规则。支持的格式：\n"+
					"- ## [ERROR] R001: 规则标题\n"+
					"- ## 规则1: 检查项名称\n"+
					"- ### 规则名称\n"+
					"字段格式：- **字段**: 值\n"+
					"可用字段：匹配文件、匹配模式、说明、分类、等级、错误示例、修复建议")
		}
	}

	if len(response.Errors) > 0 {
		response.Success = false
	}

	return response
}
