package ai

import (
	"fmt"
	"strings"

	"quality-inspect/internal/models"
)

// ============================================================
// 共享的审查原则（所有分析 prompt 共用，避免重复）
// ============================================================

// writeReviewPrinciples 追加代码审查的核心约束。所有分析类 prompt 构建函数都应调用它。
// 设计要点：
//   - 先讲约束条件，再讲输出格式 —— AI 对 prompt 前半段更重视
//   - 安全名单集中维护一处，避免多份脱节
//   - 明确允许输出空数组，防止 AI 硬凑违规
func writeReviewPrinciples(buf *strings.Builder) {
	// ── 第 1 层：身份与硬约束 ──
	buf.WriteString("## 审查原则\n\n")
	buf.WriteString("### 核心铁律\n")
	buf.WriteString("- **宁可漏报，绝不误报**。误报浪费开发者时间，损害工具信任。\n")
	buf.WriteString("- 每条违规必须引用「具体行号 + 实际代码片段 + 精确违规原因」。\n")
	buf.WriteString("- **禁止套用规则描述作为 message**。必须描述「在这一行具体看到了什么、为什么不符规则」。\n")
	buf.WriteString("- **每条违规的 message 必须包含「文件名+行号+具体违规代码片段」**，禁止仅描述规则本身。\n")
	buf.WriteString("- **同一规则的不同违规行，message 必须各不相同**（第15行和第30行的违规，描述必须不一样）。\n")
	buf.WriteString("- **如果代码完全合规，返回空 violations 数组**。不要为了输出而虚构违规。\n\n")

	// ── 第 2 层：置信度标尺 ──
	buf.WriteString("### 置信度标尺\n")
	buf.WriteString("- **0.90-1.0**：明确违规。可通过规则名+代码行直接判定。如 `console.log()`、`var x =`、`eval()`。\n")
	buf.WriteString("- **0.70-0.89**：高概率违规，需结合上下文判断。如可疑命名风格、潜在的 XSS 风险。\n")
	buf.WriteString("- **0.60-0.69**：低概率违规，可能是例外或合理用法。\n")
	buf.WriteString("- **< 0.60**：**不报告**。不确定就不要报。\n\n")

	// ── 第 3 层：命名类规则防误报（误报重灾区） ──
	buf.WriteString("### 命名规范判定流程（严格遵守顺序）\n")
	buf.WriteString("```\n")
	buf.WriteString("Step 1: 检查是否含拼音(yonghu/shijian/mima/denglu/zhuce)或中文字符\n")
	buf.WriteString("        → 是 → 进入 Step 2\n")
	buf.WriteString("        → 否 → 不是违规，检查下一条\n")
	buf.WriteString("Step 2: 排除安全名单（见下方）\n")
	buf.WriteString("        → 在安全名单中 → 不是违规\n")
	buf.WriteString("        → 不在安全名单中 → 报告违规，confidence ≥ 0.85\n")
	buf.WriteString("```\n\n")

	buf.WriteString("### 安全名单（下列标识符 100% 不是拼音，绝不报告）\n")
	buf.WriteString("- **框架/库 API**：ref, reactive, computed, watch, onMounted, onUnmounted, useRoute, useRouter,\n")
	buf.WriteString("  useStore, nextTick, defineProps, defineEmits, provide, inject, createApp,\n")
	buf.WriteString("  useState, useEffect, useMemo, useCallback, useRef, useContext, useNavigate,\n")
	buf.WriteString("  useLocation, useParams, useSearchParams, createRouter, createWebHistory\n")
	buf.WriteString("- **常见英文标识符**：route, router, user, name, list, data, error, info, request, response,\n")
	buf.WriteString("  next, tick, mounted, computed, watch, props, state, page, app, view, form, input,\n")
	buf.WriteString("  button, modal, table, item, value, key, index, count, size, type, status, code,\n")
	buf.WriteString("  msg, text, label, title, content, desc, url, src, href, id, total, config,\n")
	buf.WriteString("  option, result, callback, handler, dispatch, commit, action, mutation, store\n")
	buf.WriteString("- **语言关键字**：import, export, default, function, return, const, let, var, class,\n")
	buf.WriteString("  extends, new, this, async, await, yield, typeof, instanceof, interface, type, enum\n\n")

	// ── 第 4 层：常见误报场景 ──
	buf.WriteString("### 常见误报（禁止报告）\n")
	buf.WriteString("- 驼峰命名(userName, getUserList) → **不是拼音**，是英文\n")
	buf.WriteString("- 箭头函数 `() => ...` → **不是** function 声明\n")
	buf.WriteString("- 注释内容 → 不要因为注释风格判违规\n")
	buf.WriteString("- 第三方库调用 → 不在本项目控制范围内\n")
	buf.WriteString("- import 语句 → 不是违规代码\n\n")

	// ── 第 5 层：输出格式 ──
	buf.WriteString("### 输出格式\n")
	buf.WriteString("- 只输出纯 JSON，不要 ```json 包裹，不要任何解释文字。\n")
	buf.WriteString("- ruleId 必须从规则列表中精确复制，不能自创。\n")
	buf.WriteString("- line 从 1 开始计数。\n")
	buf.WriteString("- message 用中文；suggestion 用中文，给出具体修改方案。\n")
	buf.WriteString("- code 字段放该行原始代码。\n")
	buf.WriteString("- 无违规时输出：`{\"violations\":[]}`\n\n")
	buf.WriteString("格式：\n")
	buf.WriteString(`{"violations":[{"ruleId":"HTML001","line":15,"severity":"error","message":"第15行 <img src='...'> 缺少 alt 属性","suggestion":"添加 alt='描述图片内容'","confidence":0.95,"code":"<img src='logo.png' />"}]}`)
	buf.WriteString("\n\n")

	// ── 第 6 层：输出前自检（作为最后一道防线） ──
	buf.WriteString("### 输出前自检（违者属于误报）\n")
	buf.WriteString("1. 每条违规的代码片段是否真实存在于文件中？\n")
	buf.WriteString("2. 我是否对安全名单中的标识符报了命名违规？\n")
	buf.WriteString("3. 我是否对 import/export/框架 API 调用报了违规？\n")
	buf.WriteString("4. message 是否有具体行号和违规字符，而非模板文本？\n")
	buf.WriteString("5. suggestion 是否针对本条违规给出了具体改法（而非复用规则模板）？\n")
	buf.WriteString("6. 同一规则下不同行的违规，它们的 message 是否各不相同（不能条条一样）？\n")
}

// writeRulesSection 输出规则列表（公共逻辑）
func writeRulesSection(buf *strings.Builder, rules []models.CheckRule) {
	buf.WriteString("## 审查规则\n\n")
	buf.WriteString("重要：下列规则的 Description/Suggestion 是「规则定义」而非「违规报告」。\n")
	buf.WriteString("**严禁将 Description 直接复制为 violations[].message，严禁将 Suggestion 直接复制为 violations[].suggestion**。\n")
	buf.WriteString("必须根据当前文件、当前行的实际代码，写出具体的、独一无二的 message 和 suggestion。\n\n")
	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### [%s] %s（%s）\n", rule.ID, rule.Name, rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- 检查: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- 违规示例: %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("- 正确示例: %s\n", rule.GoodExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- 修复: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}
}

// ============================================================
// 代码分析 prompt — 三个入口，共享同一套审查原则
// ============================================================

// BuildSystemPrompt 构建 system prompt（AnalyzeWithSystemPrompt/AnalyzeFast 使用）。
// 包含：审查原则 + 规则列表。
func BuildSystemPrompt(rules []models.CheckRule) string {
	var buf strings.Builder
	buf.WriteString("你是一位代码质量审查工程师。核心职责：只报告真实违规，宁可漏报也不要误报。\n\n")
	writeRulesSection(&buf, rules)
	writeReviewPrinciples(&buf)
	return buf.String()
}

// BuildUserPrompt 构建 user prompt（与 BuildSystemPrompt 配对使用）。
func BuildUserPrompt(filePath string, language string, code string) string {
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("审查文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}
	buf.WriteString("\n代码:\n")
	buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
	buf.WriteString(code)
	buf.WriteString("\n```\n")
	return buf.String()
}

// buildAnalysisPrompt 构建完整 prompt（AnalyzeWithRules 使用，system+user 合一）。
func buildAnalysisPrompt(filePath string, language string, code string, rules []models.CheckRule) string {
	var buf strings.Builder
	buf.WriteString("你是一位代码质量审查工程师。核心职责：只报告真实违规，宁可漏报也不要误报。\n\n")
	buf.WriteString(fmt.Sprintf("待审查文件: %s", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("（%s）", language))
	}
	buf.WriteString("\n\n")
	writeRulesSection(&buf, rules)
	buf.WriteString("## 待审查代码\n\n")
	buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
	buf.WriteString(code)
	buf.WriteString("\n```\n\n")
	writeReviewPrinciples(&buf)
	return buf.String()
}

// buildFocusedSystemPrompt 构建精简 system prompt（AnalyzeSections 使用，主分析路径）。
// 包含：审查原则 + 规则列表。
func buildFocusedSystemPrompt(matchedRules []models.CheckRule) string {
	var buf strings.Builder
	buf.WriteString("你是一位代码质量审查工程师。核心职责：只报告真实违规，宁可漏报也不要误报。\n\n")
	writeRulesSection(&buf, matchedRules)
	writeReviewPrinciples(&buf)
	return buf.String()
}

// buildSectionsPrompt 构建 user prompt，发送完整文件代码。
func buildSectionsPrompt(filePath string, language string, sections []CodeSection) string {
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("审查文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}
	buf.WriteString("\n对上述审查原则逐条检查以下代码，输出所有违规：\n\n")
	for i, sec := range sections {
		buf.WriteString(fmt.Sprintf("--- 区域 %d (行 %d-%d) ---\n", i+1, sec.StartLine, sec.EndLine))
		buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
		buf.WriteString(sec.Code)
		buf.WriteString("\n```\n\n")
	}
	return buf.String()
}

// ============================================================
// 规则优化 prompt（文档 → 结构化规则）
// ============================================================

// buildRuleOptimizerPrompt 构建规则提取 prompt。
func buildRuleOptimizerPrompt(mdContent string, docName string, truncated, isChunk bool) string {
	notes := ""
	if isChunk {
		notes += "\n**注意**: 这是大文档的某个章节，只提取本章节内的规则。\n"
	}
	if truncated {
		notes += "\n**注意**: 文档已超出长度限制被截断，只解析文档中实际可见的部分。\n"
	}
	triTick := "```"
	return fmt.Sprintf(`你的任务: 从以下 Markdown 文档中**智能识别**所有可能的代码质量检查规则。

关键原则: 无论格式如何，你必须输出规则（violations 数组不能为空）。
即使不是标准规则清单，也要从内容中总结出规则。%s

文档: %s

内容:
"""
%s
"""

---
支持的输入格式（你必须能处理以下所有）:

1. 正式规则列表 (例: "## 1.1 禁止使用 var")
   → 直接提取

2. 段落描述 (例: "我们建议使用 const 而非 var...")
   → 总结为规则 + 说明原因

3. 代码示例 (用 %sjs ... %s 包裹的代码块)
   → 提取为规则 + 从代码中提取关键词作为 pattern

4. 项目符号列表 → 每个项目一条规则

5. 章节标题 → 提取核心原则

6. 模糊内容 → 基于通用最佳实践生成规则

---
输出要求:

1. 只输出 JSON，不要额外文字
2. 至少 8 条，最多 30 条
3. 绝对不要返回空数组
4. 每条包含: ruleId, ruleName, severity, message, suggestion, pattern

特别提醒:
- 每条独立的陈述都算规则
- 每个"应该/禁止/避免"都提取
- 每个项目符号（- 或 *）都提取
- 代码块都尝试总结一条规则
- 内容少时，基于主题补充到 8 条

JSON 结构:
{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "使用 const 优于 var",
      "line": 0,
      "severity": "warning",
      "message": "应使用 const 声明不变变量",
      "suggestion": "将 var 替换为 const: const x = 1",
      "confidence": 0.9,
      "code": "var x = 1;",
      "pattern": "var "
    }
  ]
}

字段说明:
- ruleId: 格式 "CUSTOM-001"，从 001 开始
- ruleName: 保持原文语言；无标题则自行概括
- severity: "error"（bug/安全）、"warning"（风格/实践）、"info"（建议）
- message: 描述本条规则检查什么
- suggestion: 如何修复，最好附代码示例
- pattern: 关键词或代码片段（如 "var "、"console.log"），不是正则表达式

核心原则: 宁多勿少
`, notes, docName, mdContent, triTick, triTick)
}

// buildForcedRulePrompt 构建强制提取 prompt（主 prompt 返回空时使用）。
func buildForcedRulePrompt(mdContent string, docName string) string {
	return fmt.Sprintf(`仔细阅读下面文档，总结成代码质量检查规则。

文档: %s

内容:
"""
%s
"""

要求:
1. 必须输出 JSON。
2. violations 不能为空，至少 8 条，最多 20 条。
3. 有明确规则直接提取；没有则根据内容自行总结。
4. 每条包含: ruleId, ruleName, severity, message, suggestion, pattern。
5. severity: "error"/"warning"/"info"。
6. pattern: 关键词或代码片段（如 "var "），不是正则。
7. 只输出 JSON，不要 markdown 包裹。

特别提醒:
- 每条独立陈述都算规则
- 每个项目符号都提取为规则
- 内容少时补充到 8 条
- 不要合并相似规则

示例:
{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "避免 var 声明",
      "line": 0,
      "severity": "warning",
      "message": "var 存在提升且无块级作用域",
      "suggestion": "改用 const 或 let",
      "confidence": 0.8,
      "code": "var x = 1;",
      "pattern": "var "
    }
  ]
}
`, docName, mdContent)
}

// ============================================================
// 分诊 prompt
// ============================================================

// buildTriagePrompt 构建批量分诊 prompt（基于文件摘要）。
// Deprecated: 新架构使用 buildTriageWithRulesPrompt。
func buildTriagePrompt(summaries []FileSummaryInput, maxFiles int) string {
	var buf strings.Builder
	buf.WriteString("你是代码质量分诊专家。以下文件需要筛选。\n")
	buf.WriteString(fmt.Sprintf("最多返回 %d 个文件。\n\n", maxFiles))
	for i, s := range summaries {
		buf.WriteString(fmt.Sprintf("%d. **%s** — 问题:%d, 规则:%s\n",
			i+1, s.Path, s.IssuesFound, strings.Join(s.TopRules, ", ")))
	}
	buf.WriteString("\n只输出 JSON：\n")
	buf.WriteString(`{"files":[{"path":"...","priority":1,"reason":"..."},...]}`)
	return buf.String()
}

// buildTriageWithRulesPrompt 构建规则感知分诊 prompt（发送全部文件路径+全部规则给 AI）。
func buildTriageWithRulesPrompt(filePaths []string, rules []models.CheckRule, maxFiles int) string {
	var buf strings.Builder
	buf.WriteString("你是代码质量审查调度专家。请根据规则描述，判断哪些文件最需要深度分析。\n\n")

	buf.WriteString("## 审查规则（共 " + fmt.Sprintf("%d", len(rules)) + " 条）\n\n")
	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### [%s] %s（严重度: %s）\n", rule.ID, rule.Name, rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- 说明: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- 违规示例: %s\n", rule.BadExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- 修复: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 项目文件（共 " + fmt.Sprintf("%d", len(filePaths)) + " 个）\n\n")
	displayPaths := filePaths
	if len(displayPaths) > 200 {
		displayPaths = displayPaths[:200]
	}
	for i, p := range displayPaths {
		buf.WriteString(fmt.Sprintf("%d. %s\n", i+1, p))
	}
	if len(filePaths) > 200 {
		buf.WriteString(fmt.Sprintf("\n... (还有 %d 个文件未列出)", len(filePaths)-200))
	}

	buf.WriteString(fmt.Sprintf("\n\n## 任务\n"))
	buf.WriteString("根据规则描述和文件路径，")
	buf.WriteString(fmt.Sprintf("选出最可能有违规的 %d 个文件，按优先级排序。\n", maxFiles))
	buf.WriteString("- 优先选核心业务代码（src/components、pages、services、utils 等）\n")
	buf.WriteString("- 忽略配置文件（*.config.js、.eslintrc 等）、node_modules\n")
	buf.WriteString("- 忽略测试文件（*.test.*、*.spec.*、__tests__/）\n\n")

	buf.WriteString("## 输出格式\n")
	buf.WriteString("只输出 JSON，不要 markdown 包裹：\n")
	buf.WriteString(`{"files":[{"path":"src/components/User.tsx","priority":1,"reason":"组件文件，可能违反命名和 Hook 规则"},{"path":"src/api/index.ts","priority":2,"reason":"API 层，可能违反安全规则"},...]}`)
	buf.WriteString("\n")
	return buf.String()
}
