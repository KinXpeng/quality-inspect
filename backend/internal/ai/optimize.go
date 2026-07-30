package ai

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ============================================================
// Rule optimization entry points
// ============================================================

// OptimizeRules sends an MD rule document to AI and returns structured violations.
func (s *Service) OptimizeRules(mdContent string, docName string) (*OptimizeResult, error) {
	return s.OptimizeRulesWithTimeout(mdContent, docName, 0)
}

// OptimizeRulesWithTimeout is OptimizeRules with a caller-controlled timeout.
// Pass 0 to use the 180s default.
func (s *Service) OptimizeRulesWithTimeout(mdContent string, docName string, timeout time.Duration) (*OptimizeResult, error) {
	if timeout <= 0 {
		timeout = 300 * time.Second
	}

	const singleCallThreshold = 30_000
	if len(mdContent) <= singleCallThreshold {
		return s.optimizeRulesSingle(mdContent, docName, timeout, false, false)
	}
	return s.optimizeRulesChunked(mdContent, docName, timeout)
}

// ============================================================
// Single-document optimization
// ============================================================

// optimizeRulesSingle sends one AI call for the given MD content, with a
// 3-tier fallback chain to guarantee non-empty output.
func (s *Service) optimizeRulesSingle(mdContent string, docName string, timeout time.Duration, isChunk, truncated bool) (*OptimizeResult, error) {
	const aiMaxChars = 250_000
	if len(mdContent) > aiMaxChars {
		mdContent = mdContent[:aiMaxChars] + "\n\n...(后续内容已截断)"
		truncated = true
	}

	// Tier 1: primary prompt
	tier1, tier1Err := s.optimizeRulesWithPrompt(mdContent, docName, timeout, isChunk, truncated)
	if tier1Err == nil && len(tier1.Violations) >= 5 {
		return tier1, nil
	}
	if tier1Err != nil {
		log.Printf("[AI OPTIMIZE] tier1 error for %s: %v", docName, tier1Err)
	} else {
		log.Printf("[AI OPTIMIZE] tier1 only returned %d rules for %s (target >= 5)", len(tier1.Violations), docName)
	}

	// Tier 1.5: supplement call
	if tier1Err == nil && len(tier1.Violations) > 0 && len(mdContent) > 3000 {
		log.Printf("[AI OPTIMIZE] tier1.5 supplement call for %s (have %d rules)", docName, len(tier1.Violations))
		supplementTimeout := timeout / 3
		if supplementTimeout < 30*time.Second {
			supplementTimeout = 30 * time.Second
		}
		supp, suppErr := s.optimizeRulesSupplement(mdContent, docName, tier1.Violations, supplementTimeout)
		if suppErr == nil && len(supp.Violations) > 0 {
			merged := mergeUniqueViolations(tier1.Violations, supp.Violations)
			log.Printf("[AI OPTIMIZE] tier1.5 supplement added %d new rules (total: %d)",
				len(merged)-len(tier1.Violations), len(merged))
			return &OptimizeResult{Violations: merged}, nil
		}
		if suppErr != nil {
			log.Printf("[AI OPTIMIZE] tier1.5 supplement error for %s: %v", docName, suppErr)
		}
	}

	// If Tier 1 already has >= 1 rule and docName is small, return directly
	if tier1Err == nil && len(tier1.Violations) > 0 {
		return tier1, nil
	}

	// Tier 2: forced prompt
	log.Printf("[AI OPTIMIZE] tier1 empty/failed for %s, trying forced prompt", docName)
	forcedTimeout := timeout / 2
	if forcedTimeout < 30*time.Second {
		forcedTimeout = 30 * time.Second
	}
	tier2, tier2Err := s.optimizeRulesForced(mdContent, docName, forcedTimeout)
	if tier2Err == nil && len(tier2.Violations) > 0 {
		return tier2, nil
	}
	if tier2Err != nil {
		log.Printf("[AI OPTIMIZE] tier2 error for %s: %v", docName, tier2Err)
	}

	// Tier 3: local heuristic generator
	log.Printf("[AI OPTIMIZE] tier2 empty/failed for %s, falling back to heuristic generator", docName)
	violations := generateRulesHeuristically(mdContent, docName)
	if len(violations) > 0 {
		log.Printf("[AI OPTIMIZE] tier3 heuristic generated %d rules for %s", len(violations), docName)
		return &OptimizeResult{Violations: violations, Heuristic: true}, nil
	}

	var errs []string
	if tier1Err != nil {
		errs = append(errs, fmt.Sprintf("主 prompt: %v", tier1Err))
	}
	if tier2Err != nil {
		errs = append(errs, fmt.Sprintf("强制 prompt: %v", tier2Err))
	}
	if len(errs) == 0 {
		errs = append(errs, "AI 返回空结果且启发式生成器未产出规则")
	}
	return nil, fmt.Errorf("AI 未能生成规则（已尝试三次）: %s", strings.Join(errs, "; "))
}

// optimizeRulesSupplement asks AI for additional rules it may have missed.
func (s *Service) optimizeRulesSupplement(mdContent string, docName string, existing []AIViolation, timeout time.Duration) (*OptimizeResult, error) {
	existingSummary := make([]string, 0, len(existing))
	for _, v := range existing {
		existingSummary = append(existingSummary, fmt.Sprintf("- [%s] %s", v.RuleID, v.RuleName))
	}

	prompt := fmt.Sprintf(`你已经从下面的 Markdown 文档中提取了以下规则：

%s

现在请**重新阅读**这个文档，提取**额外的、你之前可能遗漏的规则**。
要求：
1. **不要重复**已经列出的规则
2. **至少再输出 5 条**新规则，最多 15 条
3. 每条规则都必须是文档中实际提到的
4. 只输出 JSON 格式：{"violations": [...]}
5. 每条规则包含: ruleId, ruleName, severity, message, suggestion, pattern
6. ruleId 编号从 CUSTOM-%03d 开始
7. 严格返回有效 JSON，不要截断

文档名称: %s

文档内容:
"""
%s
"""
`, strings.Join(existingSummary, "\n"), len(existing)+1, docName, mdContent)

	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: `You are a code quality rule optimizer. Extract additional rules that were missed. Output ONLY valid JSON.`},
			{Role: "user", Content: prompt},
		},
		MaxTokens: 0,
	}
	return s.runOptimizeRequest(req, mdContent, docName, timeout, false)
}

// mergeUniqueViolations merges two slices of AIViolation, deduplicating by RuleName.
func mergeUniqueViolations(existing, addition []AIViolation) []AIViolation {
	seen := make(map[string]bool, len(existing))
	merged := make([]AIViolation, 0, len(existing)+len(addition))
	for _, v := range existing {
		key := strings.ToLower(strings.TrimSpace(v.RuleName))
		if key == "" {
			key = v.RuleID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		merged = append(merged, v)
	}
	for _, v := range addition {
		key := strings.ToLower(strings.TrimSpace(v.RuleName))
		if key == "" {
			key = v.RuleID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		merged = append(merged, v)
	}
	return merged
}

// optimizeRulesWithPrompt runs the primary AI prompt.
func (s *Service) optimizeRulesWithPrompt(mdContent string, docName string, timeout time.Duration, isChunk, truncated bool) (*OptimizeResult, error) {
	prompt := buildRuleOptimizerPrompt(mdContent, docName, truncated, isChunk)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: `You are a code quality rule optimizer. Extract structured detection rules from raw documentation. Output ONLY valid JSON, no markdown code blocks.`},
			{Role: "user", Content: prompt},
		},
		MaxTokens: 0,
	}
	return s.runOptimizeRequest(req, mdContent, docName, timeout, isChunk)
}

// optimizeRulesForced runs a simpler, more directive prompt.
func (s *Service) optimizeRulesForced(mdContent string, docName string, timeout time.Duration) (*OptimizeResult, error) {
	prompt := buildForcedRulePrompt(mdContent, docName)
	req := chatRequest{
		Model: s.config.Model,
		Messages: []chatMessage{
			{Role: "system", Content: `You are a helpful coding assistant. Summarize the given Markdown document into code-quality rules. Output ONLY valid JSON.`},
			{Role: "user", Content: prompt},
		},
		MaxTokens: 0,
	}
	return s.runOptimizeRequest(req, mdContent, docName, timeout, false)
}

// runOptimizeRequest performs the common HTTP + parse steps for optimize prompts.
func (s *Service) runOptimizeRequest(req chatRequest, mdContent string, docName string, timeout time.Duration, isChunk bool) (*OptimizeResult, error) {
	log.Printf("[AI OPTIMIZE] start: doc=%s model=%s endpoint=%s md_len=%d timeout=%v chunk=%v",
		docName, s.config.Model, s.config.Endpoint, len(mdContent), timeout, isChunk)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	body, err := s.callAPIWithContext(ctx, req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			log.Printf("[AI OPTIMIZE] timeout after %v: doc=%s", timeout, docName)
			return nil, fmt.Errorf("AI 响应超时（%v）：AI 服务响应太慢，请稍后重试或换用更快的模型", timeout)
		}
		log.Printf("[AI OPTIMIZE] callAPI error: %v", err)
		return nil, err
	}
	log.Printf("[AI OPTIMIZE] raw response (first 200): %s", truncate(body, 200))

	violations, err := parseAIResponse(body)
	if err != nil {
		log.Printf("[AI OPTIMIZE] parse error: %v", err)
		return nil, fmt.Errorf("AI 响应解析失败：%w", err)
	}
	log.Printf("[AI OPTIMIZE] success: %s extracted %d rules", docName, len(violations))
	if len(violations) == 0 {
		log.Printf("[AI OPTIMIZE] WARNING: 0 rules. doc=%s raw_response (first 2000): %s",
			docName, truncate(body, 2000))
	}
	return &OptimizeResult{Violations: violations}, nil
}

// ============================================================
// Chunked optimization for large documents
// ============================================================

// optimizeRulesChunked splits a large MD doc by sections and processes each in parallel.
func (s *Service) optimizeRulesChunked(mdContent string, docName string, timeout time.Duration) (*OptimizeResult, error) {
	sections := splitMarkdownBySections(mdContent)
	if len(sections) == 0 {
		return nil, fmt.Errorf("无法将文档拆分为章节（文档可能为空）")
	}

	const maxSections = 50
	originalSectionCount := len(sections)
	if len(sections) > maxSections {
		log.Printf("[AI OPTIMIZE] chunked: truncating %d sections to %d", len(sections), maxSections)
		sections = sections[:maxSections]
	}

	chunkTimeout := timeout / 3
	if chunkTimeout < 60*time.Second {
		chunkTimeout = 60 * time.Second
	}
	if chunkTimeout > 180*time.Second {
		chunkTimeout = 180 * time.Second
	}

	log.Printf("[AI OPTIMIZE] chunked start: doc=%s total_sections=%d (showing %d) chunk_timeout=%v total_timeout=%v",
		docName, originalSectionCount, len(sections), chunkTimeout, timeout)

	type chunkResult struct {
		idx    int
		result *OptimizeResult
		err    error
	}
	results := make([]chunkResult, len(sections))

	const maxWorkers = 3
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup

	for i, sec := range sections {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, sec markdownSection) {
			defer wg.Done()
			defer func() { <-sem }()

			if strings.TrimSpace(sec.content) == "" || len(sec.content) < 50 {
				log.Printf("[AI OPTIMIZE] chunk %d skipped (too small): %s", idx+1, sec.title)
				results[idx] = chunkResult{idx: idx}
				return
			}

			chunkDocName := fmt.Sprintf("%s § %s", docName, sec.title)
			result, err := s.optimizeRulesSingle(sec.content, chunkDocName, chunkTimeout, true, false)
			results[idx] = chunkResult{idx: idx, result: result, err: err}
			if err != nil {
				log.Printf("[AI OPTIMIZE] chunk %d failed: %v", idx+1, err)
			} else if result != nil {
				log.Printf("[AI OPTIMIZE] chunk %d ok: %d rules (heuristic=%v) from '%s'",
					idx+1, len(result.Violations), result.Heuristic, sec.title)
			}
		}(i, sec)
	}
	wg.Wait()

	var merged []AIViolation
	heuristicUsed := false
	counter := 0
	var failedChunks []string
	for _, r := range results {
		if r.err != nil || r.result == nil {
			failedChunks = append(failedChunks, fmt.Sprintf("§%d", r.idx+1))
			continue
		}
		if r.result.Heuristic {
			heuristicUsed = true
		}
		for _, v := range r.result.Violations {
			counter++
			v.RuleID = fmt.Sprintf("CUSTOM-%03d", counter)
			merged = append(merged, v)
		}
	}

	if len(merged) == 0 {
		return nil, fmt.Errorf("所有 %d 个章节处理均失败: %s", len(sections), strings.Join(failedChunks, ", "))
	}

	if len(failedChunks) > 0 {
		log.Printf("[AI OPTIMIZE] chunked partial: %d rules, %d/%d sections failed: %v",
			len(merged), len(failedChunks), len(sections), failedChunks)
	} else {
		log.Printf("[AI OPTIMIZE] chunked success: %d rules from %d sections", len(merged), len(sections))
	}
	return &OptimizeResult{Violations: merged, Heuristic: heuristicUsed}, nil
}

// ============================================================
// Markdown splitting
// ============================================================

// splitMarkdownBySections splits an MD document by level-2/3 headers.
func splitMarkdownBySections(md string) []markdownSection {
	lines := strings.Split(md, "\n")
	var sections []markdownSection
	var currentTitle = "前言"
	var currentLines []string

	flush := func() {
		if len(currentLines) > 0 {
			sections = append(sections, markdownSection{
				title:   currentTitle,
				content: strings.Join(currentLines, "\n"),
			})
			currentLines = nil
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		isSectionHeader := false
		var headerText string
		if strings.HasPrefix(trimmed, "## ") && !strings.HasPrefix(trimmed, "#### ") {
			isSectionHeader = true
			headerText = strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
		} else if strings.HasPrefix(trimmed, "### ") && !strings.HasPrefix(trimmed, "#### ") {
			isSectionHeader = true
			headerText = strings.TrimSpace(strings.TrimPrefix(trimmed, "### "))
		}
		if isSectionHeader {
			flush()
			currentTitle = headerText
			currentLines = []string{line}
		} else {
			currentLines = append(currentLines, line)
		}
	}
	flush()

	if len(sections) == 0 {
		return []markdownSection{{title: "全文", content: md}}
	}
	return sections
}

// ============================================================
// Heuristic rule generator (Tier 3 safety net)
// ============================================================

// generateRulesHeuristically is the final safety net that mines the MD document locally.
func generateRulesHeuristically(mdContent string, docName string) []AIViolation {
	log.Printf("[AI OPTIMIZE] heuristic generator running for %s", docName)

	var rules []AIViolation
	sections := splitMarkdownBySections(mdContent)

	// 1) Generate one rule per non-empty section heading
	seen := make(map[string]bool)
	for _, sec := range sections {
		title := strings.TrimSpace(sec.title)
		if title == "" || title == "前言" {
			continue
		}
		if len(title) > 80 {
			title = title[:80] + "..."
		}
		if seen[title] {
			continue
		}
		seen[title] = true

		content := strings.TrimSpace(sec.content)
		msg := "文档章节要求遵守该规则"
		if len(content) > 0 {
			lines := strings.Split(content, "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "```") {
					msg = line
					if len(msg) > 120 {
						msg = msg[:120] + "..."
					}
					break
				}
			}
		}

		// 从标题中提取关键词作为 pattern 提示
		kw := extractFirstKeyword(title)
		if kw == "" {
			kw = extractFirstKeyword(msg)
		}
		rules = append(rules, AIViolation{
			RuleID:     fmt.Sprintf("CUSTOM-%03d", len(rules)+1),
			RuleName:   title,
			Line:       0,
			Severity:   "warning",
			Message:    msg,
			Suggestion: "请参照文档本章节的要求编写代码",
			Confidence: 0.6,
			Pattern:    kw,
		})
		if len(rules) >= 15 {
			break
		}
	}

	// 2) If no headings, extract keywords from the whole doc
	if len(rules) == 0 {
		keywords := extractDocKeywords(mdContent)
		for i, kw := range keywords {
			if i >= 10 {
				break
			}
			rules = append(rules, AIViolation{
				RuleID:     fmt.Sprintf("CUSTOM-%03d", i+1),
				RuleName:   fmt.Sprintf("检查 %s 的使用", kw),
				Line:       0,
				Severity:   "warning",
				Message:    fmt.Sprintf("文档提到了 %s，请检查相关代码是否符合规范", kw),
				Suggestion: fmt.Sprintf("请参照文档中关于 %s 的说明调整代码", kw),
				Confidence: 0.5,
				Pattern:    fmt.Sprintf("\\b%s\\b", regexp.QuoteMeta(kw)),
			})
		}
	}

	// 3) Absolute last resort
	if len(rules) == 0 {
		rules = append(rules, AIViolation{
			RuleID:     "CUSTOM-001",
			RuleName:   fmt.Sprintf("%s 通用规范检查", docName),
			Line:       0,
			Severity:   "info",
			Message:    "AI 未能自动提取具体规则，已根据文档生成通用检查项。建议手动编辑或补充更明确的规则描述。",
			Suggestion: "在文档中使用 ## 规则标题 和 // bad / // good 代码示例，可显著提升 AI 识别效果",
			Confidence: 0.3,
			Pattern:    "",
		})
	}

	// Re-number rule IDs sequentially
	for i := range rules {
		rules[i].RuleID = fmt.Sprintf("CUSTOM-%03d", i+1)
	}
	return rules
}

// extractFirstKeyword extracts the most meaningful keyword from a text as a pattern hint.
func extractFirstKeyword(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	// Extract first code-like identifier (camelCase, snake_case, kebab-case)
	re := regexp.MustCompile(`[A-Za-z][A-Za-z0-9_.-]{1,}`)
	if m := re.FindString(text); m != "" {
		return m
	}
	return ""
}

// extractDocKeywords pulls likely code-quality keywords from free-form Markdown.
func extractDocKeywords(md string) []string {
	candidates := []string{
		"eval", "alert", "console.log", "document.write", "innerHTML",
		"dangerouslySetInnerHTML", "v-html", "setTimeout", "setInterval",
		"var", "any", "TODO", "FIXME", "debugger",
	}
	var found []string
	for _, kw := range candidates {
		if strings.Contains(md, kw) {
			found = append(found, kw)
		}
	}

	btRe := regexp.MustCompile("`([^`]{2,})`")
	for _, m := range btRe.FindAllStringSubmatch(md, -1) {
		token := strings.TrimSpace(m[1])
		if regexp.MustCompile("^[A-Za-z0-9_.\\-]+$").MatchString(token) && len(token) <= 40 {
			found = append(found, token)
		}
	}

	idRe := regexp.MustCompile("[A-Za-z][A-Za-z0-9_-]{2,}")
	for _, m := range idRe.FindAllString(md, -1) {
		found = append(found, m)
	}

	return deduplicateSlice(found)
}
