package ai

import (
	"fmt"
	"strings"

	"quality-inspect/internal/models"
)

// ============================================================
// Code analysis prompts
// ============================================================

// BuildSystemPrompt generates the static part of the analysis prompt that
// remains identical for every file in a scan: rules list + anti-false-positive principles.
func BuildSystemPrompt(rules []models.CheckRule) string {
	var buf strings.Builder

	buf.WriteString("你是一位严谨的代码质量审查工程师。核心职责：只报告真实违规，宁可漏报也不要误报。\n")
	buf.WriteString("绝对禁止套用规则模板答案。每条违规必须基于实际代码分析。\n\n")

	buf.WriteString("## 审查规则（以下规则对所有待审查文件生效）\n\n")
	buf.WriteString("重要：上面列出的【违规特征】【正确做法】【修复建议】仅供参考，严禁直接复制为违规报告。\n\n")

	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### 规则 [%s] — %s\n", rule.ID, rule.Name))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("检查目标: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("违规特征(参考): %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("正确做法(参考): %s\n", rule.GoodExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("修复建议: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 关键审查原则\n\n")
	buf.WriteString("### 00. 严禁套用模板答案\n")
	buf.WriteString("- 禁止直接复制规则描述作为 message\n")
	buf.WriteString("- 禁止直接复制规则的【违规特征】【正确做法】作为 suggestion\n")
	buf.WriteString("- 必须说明具体行号 + 代码片段 + 具体违规字符\n\n")

	buf.WriteString("### 01. 命名规范类规则判定标准\n")
	buf.WriteString("第1步: 找拼音(yonghu,shijian,mima,denglu,zhuce等)或中文(用户,时间,密码等)\n")
	buf.WriteString("第2步: 找中英混合(userName中文等)\n")
	buf.WriteString("第3步: 纯英文(route,ref,useRoute,onMounted等) -> 不是违规,不报告\n\n")

	buf.WriteString("### 02. 绝对安全名单(不要报违规)\n")
	buf.WriteString("- 英文单词: route,router,ref,user,name,list,data,error,info,request,response,next,tick,mounted,computed,watch,props,state\n")
	buf.WriteString("- Vue API: onMounted,onUnmounted,useRoute,useRouter,defineProps,defineEmits,createApp,provide,inject,nextTick\n")
	buf.WriteString("- 路由: createRouter,createWebHistory,push,replace,go,back\n")
	buf.WriteString("- React: useState,useEffect,useMemo,useCallback,useRef,useContext,useNavigate\n")
	buf.WriteString("- 框架关键字: import,export,default,function,return,const,let,var,class,extends,new,this\n\n")

	buf.WriteString("### 03. 报告格式\n")
	buf.WriteString("- ruleId: 从规则列表精确选取\n")
	buf.WriteString("- line: 实际行号(从1开始)\n")
	buf.WriteString("- message: 必须包含 行号+代码片段+违规字符\n")
	buf.WriteString("- suggestion: 针对本次违规的具体改法\n")
	buf.WriteString("- code: 该行完整原文\n")
	buf.WriteString("- confidence: <0.6不报告, 0.9+明确违规\n\n")

	buf.WriteString("### 04. 输出格式\n")
	buf.WriteString(`{"violations":[{"ruleId":"x","line":N,"severity":"w","message":"...","suggestion":"...","confidence":0.95,"code":"..."}]}`)
	buf.WriteString("\n\n")

	buf.WriteString("### 05. 输出前自检\n")
	buf.WriteString("1.我引用的违规字符真的存在于代码中?\n")
	buf.WriteString("2.我是否对纯英文标识符(router,ref,onMounted)误报?\n")
	buf.WriteString("3.我是否对框架/库合法调用(import,export)误报?\n")
	buf.WriteString("4.suggestion是否针对本次违规而非通用模板?\n\n")

	return buf.String()
}

// BuildUserPrompt generates only the variable part of the analysis prompt.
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

// buildAnalysisPrompt constructs the full prompt for AI code analysis.
func buildAnalysisPrompt(filePath string, language string, code string, rules []models.CheckRule) string {
	var buf strings.Builder

	buf.WriteString("你是一位严谨的代码质量审查工程师。你的核心职责是：\n")
	buf.WriteString("**只报告真实存在的违规，宁可漏报也不要误报**。\n")
	buf.WriteString("每一次误报都会浪费开发者的时间，损害工具的可信度。\n\n")

	buf.WriteString(fmt.Sprintf("待审查文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}

	buf.WriteString("\n## 审查规则\n\n")
	buf.WriteString("以下是本次扫描要应用的规则，每条规则都有明确的检查目标和违规特征：\n\n")

	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### 规则 [%s] — %s\n", rule.ID, rule.Name))
		buf.WriteString(fmt.Sprintf("严重度: %s\n", rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("检查目标: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("**违规特征**: %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("**正确做法**: %s\n", rule.GoodExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("修复建议: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 待审查的代码\n\n")
	buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
	buf.WriteString(code)
	buf.WriteString("\n```\n\n")

	writeAnalysisPrinciples(&buf)

	return buf.String()
}

// writeAnalysisPrinciples appends the shared anti-false-positive principles to the prompt buffer.
func writeAnalysisPrinciples(buf *strings.Builder) {
	buf.WriteString(`## 关键审查原则（务必严格遵守，避免误判）

### 1. 证据要求（最重要）
**对每条违规，你必须能回答以下问题**：
- 这一行具体哪段代码（变量名 / 函数名 / 行号）违反了规则？
- 规则描述中的"违规特征"是什么？这段代码如何匹配该特征？
- 为什么你认为这是违规而不是正确做法？

如果不能给出具体答案，**不要报告**。

### 2. 误报高发区（务必小心）

**【命名规范类规则】**
- "禁止拼音/中文/中英混合"类规则：
  - 常见英文单词（route, ref, user, name, list 等）**不是拼音**
  - 框架 API 名（useRoute, ref, onMounted 等）**不是违规**
  - **只有** 看起来像拼音（yonghu, shijian, mima）或中文的命名才算违规
  - 驼峰命名（userName, getUserList）**是标准英文命名**，不要报违规

**【注释规范类规则】**
- 注释**存在**即可，不要因为风格判断为违规

**【方法定义类规则】**
- "禁止 function 声明"：检查 function 关键字，不是箭头函数

### 3. 报告格式要求
- **ruleId**: 必须从规则列表中**精确选取**
- **line**: 违规所在的实际行号（从 1 开始）
- **severity**: 使用规则列表中标注的严重度
- **message**: 用中文，具体说明哪个变量/函数、为什么违规
- **suggestion**: 用中文，给出具体改法
- **confidence**: <0.6 不报告

### 4. 输出格式
只输出 JSON，不要任何 markdown 包装：
{"violations":[{"ruleId":"...","line":N,"severity":"...","message":"...","suggestion":"...","confidence":0.95,"code":"..."}]}

### 5. 最终自检
- 我是否给 framework/库的合法用法判了违规？
- 我是否对正确的英文命名判了拼音违规？
`)

	// 追加模板答案禁令（独立写，避免 raw string 反引号问题）
	buf.WriteString("\n\n## ⚠️ 严禁套用模板答案（AI 最常犯的错误！）\n\n")
	buf.WriteString("### 错误示范（绝对禁止）\n")
	buf.WriteString("- ❌ 直接复制规则描述作为 message\n")
	buf.WriteString("- ❌ 直接复制规则中的【违规特征】【正确做法】作为 suggestion\n")
	buf.WriteString("- ❌ message 中没有具体说明哪个变量名包含什么具体违规字符\n\n")
	buf.WriteString("### 正确示范\n")
	buf.WriteString("- ✅ 第 31 行 const yonghuList = [] 中，变量名 'yonghuList' 包含拼音 'yonghu'\n")
	buf.WriteString("- ✅ 第 45 行 const mima = '123' 中，变量名 'mima' 是拼音（=密码）\n\n")
	buf.WriteString("### 绝对安全名单（不要报违规）\n")
	buf.WriteString("- 常见英文：route, router, ref, user, name, list, data, error, info, request, response, next, tick, mounted, computed, watch, props, state, page, app, view, form, input, button, modal, table, item, value, key, index, count, size, type, status, code, msg, text, label, title, content, desc, url, src, href, id, total\n")
	buf.WriteString("- Vue API：ref, reactive, computed, watch, onMounted, onUnmounted, useRoute, useRouter, useStore, nextTick, defineProps, defineEmits\n")
	buf.WriteString("- React Hooks：useState, useEffect, useMemo, useCallback, useRef, useContext, useNavigate\n")
	buf.WriteString("- 框架关键字：import, export, default, function, return, const, let, var, class, extends, new, this\n\n")
	buf.WriteString("### 命名类违规判定步骤\n")
	buf.WriteString("1. 查找含有拼音特征的标识符（yonghu, shijian, mima 等）或中文字符\n")
	buf.WriteString("2. 查找中英混合（如 userName中文）\n")
	buf.WriteString("3. 纯英文（userName, route, ref 等）→ 不是违规\n\n")
	buf.WriteString("### 输出前必做的自检\n")
	buf.WriteString("1. 我引用的违规字符是否真的存在于代码中？\n")
	buf.WriteString("2. 我是否对纯英文标识符误报？\n")
	buf.WriteString("3. 我是否对框架/库合法调用误报？\n")
	buf.WriteString("4. suggestion 是否针对本次违规的具体改法？\n")
}

// ============================================================
// Rule optimization prompts
// ============================================================

// buildRuleOptimizerPrompt constructs the prompt for AI rule optimization.
func buildRuleOptimizerPrompt(mdContent string, docName string, truncated, isChunk bool) string {
	notes := ""
	if isChunk {
		notes += "\n**注意**: 这是大文档的某个章节,**只提取本章节内的规则**。\n"
	}
	if truncated {
		notes += "\n**注意**: 文档已超出长度限制被截断,**只解析文档中实际可见的部分**。\n"
	}
	triTick := "```"
	return fmt.Sprintf(`你的任务: 从以下 Markdown 文档中**智能识别**所有可能的代码质量检查规则。

**关键原则: 无论文档格式如何,你都必须输出规则(violations 数组不能为空)。**
即使文档不是标准的规则清单,你也要从内容中**总结**出规则。%s

文档: %s

内容:
"""
%s
"""

---

**支持的输入格式** (你必须能处理以下所有情况):

1. **正式规则列表** (例: "## 1.1 禁止使用 var" 或 "### 规则 1: 使用 const")
   → 直接提取为一条规则

2. **段落描述** (例: "我们建议使用 const 而不是 var...")
   → 总结为规则"使用 const 优于 var" + 描述为什么

3. **代码示例 + 注释** (例: 用 %sjs ... %s 包裹代码块,内含 // bad 和 // good 标记)
   → 提取为规则"避免使用 var,推荐 const/let" + pattern 匹配 \bvar\b

4. **项目符号列表** → 每个项目一条规则

5. **带标题的章节** → 提取核心原则作为规则

6. **模糊主题** → 基于通用最佳实践生成 5-10 条规则

---

**输出要求** (必须严格遵守):

1. **只输出 JSON,不要任何额外文字**
2. **至少输出 8 条规则, 最多 30 条** —— **宁多勿少**！
3. **如果文档没有明确规则**, 基于文档主题生成通用规则,**绝对不要返回空数组**
4. **每条规则必须包含**: ruleId, ruleName, severity, message, suggestion, pattern

**特别提醒 - 如何处理"非标准格式"的文档**：
- **每条独立的陈述都算一条规则**
- **每个"应该/禁止/避免"陈述都要提取为一条规则**
- **每个项目符号都要提取为一条规则**
- **每个代码块都要尝试从中总结一条规则**
- **如果内容很少，基于主题补充到 8 条**

**JSON 结构**:
{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "使用 const 优于 var 声明常量",
      "line": 0,
      "severity": "warning",
      "message": "应使用 const 声明不会被重新赋值的变量",
      "suggestion": "将 var 替换为 const: const x = 1",
      "confidence": 0.9,
      "code": "var x = 1;",
      "pattern": "\\bvar\\s+\\w+\\s*="
    }
  ]
}

**字段说明**:
- **ruleId**: 格式 "CUSTOM-001", 从 001 开始
- **ruleName**: 保持文档原语言；如果无明确标题,根据内容生成
- **severity**: "error" 用于 bug/安全, "warning" 用于风格/最佳实践, "info" 用于提示
- **message**: 清晰描述这条规则检查什么
- **suggestion**: 如何修复,最好附正确做法代码示例
- **pattern**: JavaScript 兼容的 REGEX,匹配违规代码(不是正确代码)

**最后强调**:
- 绝对不要返回空 violations 数组
- 文档即使很短,也要基于内容生成 **8 条以上** 规则
- 严格返回有效 JSON,不要截断
- **核心原则: 宁多勿少**
`, notes, docName, mdContent, triTick, triTick)
}

// buildForcedRulePrompt is a simpler, more directive prompt used when the
// primary prompt returns zero rules.
func buildForcedRulePrompt(mdContent string, docName string) string {
	return fmt.Sprintf(`仔细阅读下面的 Markdown 文档，把它总结成代码质量检查规则。

文档名称: %s

内容:
"""
%s
"""

要求:
1. 无论文档格式如何，必须输出 JSON。
2. violations 数组不能为空，**至少 8 条，最多 20 条**。宁多勿少。
3. 如果文档有明确规则，直接提取；如果没有，根据文档主题、段落、代码示例、项目符号自己总结规则。
4. 每条规则包含: ruleId, ruleName, severity, message, suggestion, pattern。
5. severity 只能是 "error"/"warning"/"info"。
6. pattern 是 JavaScript 兼容正则，简单即可（如 \bvar\b）。
7. 只输出 JSON，不要 markdown 代码块，不要解释。

特别提醒:
- 每条独立的陈述（"应该/禁止/避免..."）都算一条规则
- 每个独立的项目符号（- 或 *）都提取为一条规则
- 即使文档内容很少，也要基于主题补充到 8 条
- 不要因为觉得"差不多"就合并相似的规则

示例输出:
{
  "violations": [
    {
      "ruleId": "CUSTOM-001",
      "ruleName": "避免使用 var 声明变量",
      "line": 0,
      "severity": "warning",
      "message": "var 声明会提升且没有块级作用域",
      "suggestion": "使用 const 或 let 替代 var",
      "confidence": 0.8,
      "code": "var x = 1;",
      "pattern": "\\bvar\\s+\\w+\\s*="
    }
  ]
}
`, docName, mdContent)
}

// ============================================================
// Triage & section prompts
// ============================================================

// buildTriagePrompt creates a compact prompt for AI batch triage.
// Deprecated: use buildTriageWithRulesPrompt for the new regex-free architecture.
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

// buildTriageWithRulesPrompt creates a prompt that sends ALL file paths + ALL rule
// definitions to AI for smart file selection.
func buildTriageWithRulesPrompt(filePaths []string, rules []models.CheckRule, maxFiles int) string {
	var buf strings.Builder
	buf.WriteString("你是代码质量审查调度专家。请根据规则描述，判断项目文件中哪些文件最需要深度分析。\n\n")

	buf.WriteString("## 审查规则（共 " + fmt.Sprintf("%d", len(rules)) + " 条）\n\n")
	for _, rule := range rules {
		buf.WriteString(fmt.Sprintf("### [%s] %s（严重度: %s）\n", rule.ID, rule.Name, rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- 规则说明: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- 违规示例: %s\n", rule.BadExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- 修复建议: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 项目文件列表（共 " + fmt.Sprintf("%d", len(filePaths)) + " 个）\n\n")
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
	buf.WriteString("根据每条规则的描述和文件路径，")
	buf.WriteString(fmt.Sprintf("选出最可能有违规问题的 %d 个文件，按优先级排序。\n", maxFiles))
	buf.WriteString("- 优先选核心业务代码（src/components、pages、services、utils 等）\n")
	buf.WriteString("- 忽略配置文件（*.config.js、.eslintrc 等）和 node_modules\n")
	buf.WriteString("- 忽略测试文件（*.test.*、*.spec.*、__tests__/）\n\n")

	buf.WriteString("## 输出格式\n")
	buf.WriteString("只输出 JSON，不要 markdown 包裹：\n")
	buf.WriteString(`{"files":[{"path":"src/components/User.tsx","priority":1,"reason":"组件文件，可能违反React Hook规则和命名规范"},{"path":"src/api/index.ts","priority":2,"reason":"API层，可能违反安全规则"},...]}`)
	buf.WriteString("\n")
	return buf.String()
}

// buildFocusedSystemPrompt creates a compact system prompt containing only
// the rules that actually matched in the regex scan for a specific file.
func buildFocusedSystemPrompt(matchedRules []models.CheckRule) string {
	var buf strings.Builder
	buf.WriteString("你是一位严谨的代码质量审查工程师。只报告真实违规，不要猜测。\n\n")
	buf.WriteString("## 适用规则\n\n")

	for _, rule := range matchedRules {
		buf.WriteString(fmt.Sprintf("### [%s] %s（严重度: %s）\n", rule.ID, rule.Name, rule.Severity))
		if rule.Description != "" {
			buf.WriteString(fmt.Sprintf("- 检查: %s\n", rule.Description))
		}
		if rule.BadExample != "" {
			buf.WriteString(fmt.Sprintf("- 违规特征: %s\n", rule.BadExample))
		}
		if rule.GoodExample != "" {
			buf.WriteString(fmt.Sprintf("- 正确做法: %s\n", rule.GoodExample))
		}
		if rule.Suggestion != "" {
			buf.WriteString(fmt.Sprintf("- 修复: %s\n", rule.Suggestion))
		}
		buf.WriteString("\n")
	}

	buf.WriteString("## 输出格式\n")
	buf.WriteString(`{"violations":[{"ruleId":"X","line":N,"severity":"warning","message":"具体说明","suggestion":"具体改法","confidence":0.9,"code":"原文"}]}`)
	buf.WriteString("\n\n")
	buf.WriteString("注意: confidence<0.5 不报告；severity 必须使用规则列表中的严重度（error/warning/info/hint）；message 必须包含具体行号和违规代码片段。\n")
	return buf.String()
}

// buildSectionsPrompt creates a user prompt containing only the code regions
// around regex-matched lines, not the entire file.
func buildSectionsPrompt(filePath string, language string, sections []CodeSection) string {
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("审查文件: %s\n", filePath))
	if language != "" {
		buf.WriteString(fmt.Sprintf("语言: %s\n", language))
	}
	buf.WriteString(fmt.Sprintf("\n以下是完整文件内容，请逐行审查：\n\n"))

	for i, sec := range sections {
		buf.WriteString(fmt.Sprintf("--- 区域 %d (行 %d-%d) ---\n", i+1, sec.StartLine, sec.EndLine))
		buf.WriteString(fmt.Sprintf("```%s\n", safeLanguage(language)))
		buf.WriteString(sec.Code)
		buf.WriteString("\n```\n\n")
	}
	return buf.String()
}
