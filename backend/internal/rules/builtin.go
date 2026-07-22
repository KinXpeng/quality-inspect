package rules

import "quality-inspect/internal/models"

// GetBuiltinRules returns all built-in check rules
func GetBuiltinRules() []models.CheckRule {
	rules := make([]models.CheckRule, 0)

	// ============================
	// HTML 语义化规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "HTML001",
		Name:        "缺少语义化标签",
		Category:    models.CategoryHtmlSemantic,
		Severity:    models.SeverityWarning,
		Description: "页面应使用 HTML5 语义化标签替代 div 嵌套，如 header、nav、main、section、article、aside、footer 等",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<div\s+class=["'][^"']*header[^"']*["']|<div\s+class=["'][^"']*nav[^"']*["']|<div\s+class=["'][^"']*footer[^"']*["']|<div\s+class=["'][^"']*main[^"']*["']`,
		Message:     "建议使用语义化标签替代 div.{class}",
		Suggestion:  "将带有 header/nav/main/footer 类名的 div 替换为对应的语义化标签 <header>、<nav>、<main>、<footer>",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "HTML002",
		Name:        "图片缺少 alt 属性",
		Category:    models.CategoryHtmlA11y,
		Severity:    models.SeverityError,
		Description: "<img> 标签必须包含 alt 属性以提升可访问性",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<img\s(?!.*\balt\b)[^>]*>`,
		Message:     "图片标签缺少 alt 属性，影响可访问性",
		Suggestion:  "为 <img> 标签添加 alt 属性，描述图片内容",
		BadExample:  `<img src="logo.png" />`,
		GoodExample: `<img src="logo.png" alt="公司Logo" />`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "HTML003",
		Name:        "标题层级跳跃",
		Category:    models.CategoryHtmlSeo,
		Severity:    models.SeverityWarning,
		Description: "标题标签应按照层级顺序使用，不应跳过 h1 直接使用 h2，或 h2 后直接使用 h4",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<h[3-6][^>]*>`,
		Message:     "可能存在标题层级跳跃问题",
		Suggestion:  "确保标题按 h1 -> h2 -> h3 的层级顺序使用，不要跳跃",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "HTML004",
		Name:        "使用已废弃的 HTML 标签",
		Category:    models.CategoryHtmlSemantic,
		Severity:    models.SeverityError,
		Description: "不应使用已废弃的 HTML 标签如 <center>、<font>、<marquee>、<bgsound> 等",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `</?(?:center|font|marquee|bgsound|blink|big|strike|tt|u|s|dir|frame|frameset|noframes|applet|acronym|basefont|isindex|listing|nextid|noembed|plaintext|spacer|xmp)\b`,
		Message:     "使用了已废弃的 HTML 标签，建议使用 CSS 替代",
		Suggestion:  "使用 CSS 样式替代废弃标签，如用 text-align:center 替代 <center>",
		BadExample:  `<center>内容</center>`,
		GoodExample: `<div style="text-align:center">内容</div>`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "HTML005",
		Name:        "缺少 ARIA 属性",
		Category:    models.CategoryHtmlA11y,
		Severity:    models.SeverityInfo,
		Description: "交互元素应包含适当的 ARIA 属性以提升无障碍访问体验",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<button\s[^>]*onClick[^>]*>(?!.*aria-label)[^<]*</button>|<a\s[^>]*onClick[^>]*>(?!.*aria-label)[^<]*</a>`,
		Message:     "交互元素缺少 aria-label 属性",
		Suggestion:  "为带有 onClick 事件但没有文本内容的按钮或链接添加 aria-label",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "HTML006",
		Name:        "表单缺少 label 关联",
		Category:    models.CategoryHtmlA11y,
		Severity:    models.SeverityError,
		Description: "表单输入元素应有关联的 <label> 标签或 aria-label 属性",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<input\s(?!.*aria-label)(?!.*aria-labelledby)[^>]*type=["'](?:text|password|email|number|tel|url|search|date)[^>]*>`,
		Message:     "表单输入框缺少关联的 label 标签",
		Suggestion:  "使用 <label> 标签关联输入框，或添加 aria-label 属性",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ============================
	// CSS 规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "CSS001",
		Name:        "选择器嵌套层级过深",
		Category:    models.CategoryCssStyle,
		Severity:    models.SeverityWarning,
		Description: "CSS/SCSS 选择器嵌套层级不应超过 4 层",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `(&[^{]*\{[^}]*){4,}`,
		Message:     "CSS 选择器嵌套层级过深（超过4层），影响可读性和性能",
		Suggestion:  "将嵌套层级控制在 4 层以内，使用 BEM 命名或 CSS Modules 减少嵌套",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "CSS002",
		Name:        "不应使用 !important",
		Category:    models.CategoryCssStyle,
		Severity:    models.SeverityWarning,
		Description: "尽量避免使用 !important，它会使样式优先级变得难以管理",
		Files:       []string{"*.css", "*.scss", "*.less", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `!important`,
		Message:     "使用了 !important，可能导致样式覆盖问题",
		Suggestion:  "通过提升选择器特异性或调整样式结构来替代 !important",
		BadExample:  `.btn { color: red !important; }`,
		GoodExample: `.header .btn { color: red; }`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "CSS003",
		Name:        "CSS 属性排序不规范",
		Category:    models.CategoryCssStyle,
		Severity:    models.SeverityHint,
		Description: "CSS 属性应按照一定的顺序排列：定位 -> 盒模型 -> 排版 -> 视觉",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `\b(?:z-index|position|top|right|bottom|left)\s*:`,
		Message:     "建议按照规范顺序排列 CSS 属性",
		Suggestion:  "属性建议排序：定位属性 > 盒模型属性 > 排版属性 > 视觉属性",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "CSS004",
		Name:        "应避免使用 ID 选择器",
		Category:    models.CategoryCssStyle,
		Severity:    models.SeverityWarning,
		Description: "在组件化开发中，应避免使用 ID 选择器，优先使用 class 选择器",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `#[a-zA-Z][a-zA-Z0-9_-]*\s*\{`,
		Message:     "使用了 ID 选择器，在组件化开发中容易造成样式冲突",
		Suggestion:  "使用 class 选择器替代 ID 选择器",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "CSS005",
		Name:        "硬编码像素值过多",
		Category:    models.CategoryCssResponsive,
		Severity:    models.SeverityInfo,
		Description: "过多的 px 单位硬编码不利于响应式设计，建议使用相对单位",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `\b\d{2,}px\b`,
		Message:     "检测到大像素值的硬编码，建议考虑使用 rem/em 或 CSS 变量",
		Suggestion:  "将大像素值替换为 rem/em 单位或 CSS 自定义属性",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "CSS006",
		Name:        "使用了 CSS 表达式",
		Category:    models.CategoryCssPerformance,
		Severity:    models.SeverityError,
		Description: "CSS 表达式（expression()）已废弃且有性能问题，不应使用",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `expression\s*\(`,
		Message:     "使用了已废弃的 CSS expression()，存在性能问题",
		Suggestion:  "使用 JavaScript 替代 CSS expression()",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ============================
	// JS/TS 规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "JS001",
		Name:        "应使用 const/let 替代 var",
		Category:    models.CategoryJsTs,
		Severity:    models.SeverityError,
		Description: "var 存在变量提升和作用域问题，应使用 const 或 let",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\bvar\s+\w+\s*=`,
		Message:     "使用了 var 声明变量，建议使用 const 或 let",
		Suggestion:  "将 var 替换为 const（如果不会重新赋值）或 let（如果需要重新赋值）",
		BadExample:  `var count = 0;`,
		GoodExample: `let count = 0;`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS002",
		Name:        "生产代码中不应包含 console.log",
		Category:    models.CategoryQuality,
		Severity:    models.SeverityWarning,
		Description: "console.log 调试语句不应出现在生产代码中",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `console\.log\s*\(`,
		Message:     "代码中包含 console.log 调试语句",
		Suggestion:  "移除 console.log 或使用统一的日志工具替代",
		BadExample:  `console.log('debug info');`,
		GoodExample: `logger.info('debug info');`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS003",
		Name:        "不应包含 debugger 语句",
		Category:    models.CategoryJsTs,
		Severity:    models.SeverityError,
		Description: "debugger 语句不应提交到代码仓库",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\bdebugger\b`,
		Message:     "代码中包含 debugger 语句",
		Suggestion:  "删除 debugger 语句",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS004",
		Name:        "避免使用 any 类型",
		Category:    models.CategoryJsTs,
		Severity:    models.SeverityWarning,
		Description: "使用 any 类型会失去 TypeScript 的类型检查优势",
		Files:       []string{"*.ts", "*.tsx"},
		Pattern:     `:\s*any\b`,
		Message:     "使用了 any 类型，应使用更具体的类型",
		Suggestion:  "将 any 替换为具体的类型定义或使用 unknown + 类型守卫",
		BadExample:  `function process(data: any) {}`,
		GoodExample: `function process(data: Record<string, unknown>) {}`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS005",
		Name:        "应使用 === 替代 ==",
		Category:    models.CategoryJsTs,
		Severity:    models.SeverityWarning,
		Description: "使用 == 可能导致意外的类型转换，应始终使用 ===",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `[^=!<>]==[^=]`,
		Message:     "使用了 == 而非 ===，可能导致意外的类型转换",
		Suggestion:  "将 == 替换为 ===，将 != 替换为 !==",
		BadExample:  `if (value == null) {}`,
		GoodExample: `if (value === null || value === undefined) {}`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS006",
		Name:        "函数圈复杂度过高",
		Category:    models.CategoryJsTs,
		Severity:    models.SeverityWarning,
		Description: "函数内 if/for/while/switch 等分支过多，表明圈复杂度过高",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\b(if|for|while|switch|catch)\s*\(`,
		Message:     "函数包含多个分支语句，可能圈复杂度过高",
		Suggestion:  "将复杂函数拆分为多个小函数，或使用策略模式简化和重构",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS007",
		Name:        "不应使用 eval",
		Category:    models.CategorySecurity,
		Severity:    models.SeverityError,
		Description: "eval() 执行动态代码存在严重安全风险",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\beval\s*\(`,
		Message:     "使用了 eval()，存在代码注入安全风险",
		Suggestion:  "避免使用 eval()，使用 Function 构造器或 JSON.parse 等安全替代方案",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS008",
		Name:        "使用了 innerHTML",
		Category:    models.CategorySecurity,
		Severity:    models.SeverityError,
		Description: "直接使用 innerHTML 可能导致 XSS 攻击",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\.innerHTML\s*=`,
		Message:     "使用了 innerHTML 赋值，存在 XSS 安全风险",
		Suggestion:  "使用 textContent 或 createElement/appendChild 等安全的 DOM API",
		BadExample:  `element.innerHTML = userInput;`,
		GoodExample: `element.textContent = userInput;`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS009",
		Name:        "缺少分号",
		Category:    models.CategoryJsTs,
		Severity:    models.SeverityHint,
		Description: "语句末尾缺少分号（如果团队规范要求使用分号）",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx"},
		Pattern:     `[^;\s{}]\s*$`,
		Message:     "语句末尾可能缺少分号",
		Suggestion:  "在语句末尾添加分号，或配置 Prettier 自动格式化",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS010",
		Name:        "硬编码的 API 密钥/令牌",
		Category:    models.CategorySecurity,
		Severity:    models.SeverityError,
		Description: "代码中不应包含硬编码的 API 密钥、令牌或密码",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `(?i)(api[_-]?key|secret|token|password|passwd)\s*[:=]\s*["'][^"']{8,}["']`,
		Message:     "检测到硬编码的敏感信息（API Key/Token/Password）",
		Suggestion:  "将敏感信息移至环境变量或配置文件，不要硬编码在代码中",
		BadExample:  `const API_KEY = "sk-1234567890abcdef";`,
		GoodExample: `const API_KEY = process.env.API_KEY;`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS011",
		Name:        "未使用的 import",
		Category:    models.CategoryQuality,
		Severity:    models.SeverityWarning,
		Description: "导入但未使用的模块应被移除",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `(?m)^import\s+`,
		Message:     "存在 import 语句，请检查是否有未使用的导入",
		Suggestion:  "移除未使用的 import 语句，保持代码整洁",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "JS012",
		Name:        "魔法数字",
		Category:    models.CategoryJsTs,
		Severity:    models.SeverityHint,
		Description: "代码中不应出现未命名的魔法数字，应定义为常量",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\b(?<!\w)(?:[3-9]\d{2,}|[1-9]\d{3,})(?!\w)\b`,
		Message:     "检测到魔法数字，建议定义为命名常量",
		Suggestion:  "将数字定义为有意义的常量，如 const MAX_RETRY_COUNT = 3",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ============================
	// React 规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "R001",
		Name:        "组件缺少 displayName",
		Category:    models.CategoryReact,
		Severity:    models.SeverityHint,
		Description: "React 组件建议设置 displayName 以便于调试",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `export\s+(?:default\s+)?function\s+(\w+)\s*\(`,
		Message:     "React 函数组件建议添加 displayName",
		Suggestion:  "为组件添加 ComponentName.displayName = 'ComponentName'",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "R002",
		Name:        "列表渲染缺少 key 属性",
		Category:    models.CategoryReact,
		Severity:    models.SeverityError,
		Description: "使用 .map() 渲染列表时，每个子元素必须设置唯一的 key 属性",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `\.map\s*\(`,
		Message:     "使用 .map() 渲染列表，请确保每个元素有唯一的 key 属性",
		Suggestion:  "为列表每个元素添加 key 属性，使用唯一 ID 而非 index",
		BadExample:  `{items.map(item => <div>{item.name}</div>)}`,
		GoodExample: `{items.map(item => <div key={item.id}>{item.name}</div>)}`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "R003",
		Name:        "组件内有过多内联函数",
		Category:    models.CategoryReact,
		Severity:    models.SeverityInfo,
		Description: "在 JSX Props 中使用内联函数可能导致不必要的重渲染",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `on\w+=\{\s*\(\)\s*=>|on\w+=\{\s*function`,
		Message:     "Props 中使用了内联函数，可能导致子组件不必要的重渲染",
		Suggestion:  "使用 useCallback 包裹回调函数，减少不必要的重渲染",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "R004",
		Name:        "Hook 调用不符合规则",
		Category:    models.CategoryReact,
		Severity:    models.SeverityError,
		Description: "Hooks 应在组件顶层调用，且不能在条件语句/循环中使用",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `\bif\s*\([^)]*\)\s*\{[^}]*\buse[A-Z]\w*\s*\(`,
		Message:     "Hook 在条件语句中调用，违反 React Hooks 规则",
		Suggestion:  "将 Hook 调用移至组件函数顶层，条件逻辑放在 Hook 内部",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "R005",
		Name:        "使用了 dangerouslySetInnerHTML",
		Category:    models.CategorySecurity,
		Severity:    models.SeverityError,
		Description: "dangerouslySetInnerHTML 可能导致 XSS 攻击，需要谨慎使用",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `dangerouslySetInnerHTML`,
		Message:     "使用了 dangerouslySetInnerHTML，存在 XSS 安全风险",
		Suggestion:  "尽量使用 JSX 表达式替代，如必须使用请先用 DOMPurify 等库清理 HTML",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "R006",
		Name:        "组件 Prop 未定义类型",
		Category:    models.CategoryReact,
		Severity:    models.SeverityWarning,
		Description: "React 组件的 Props 应定义 TypeScript 类型接口",
		Files:       []string{"*.tsx"},
		Pattern:     `(?:const|function)\s+\w+\s*(?:=\s*)?\(\s*(?:props|{)\s*(?!\w+\s*:\s*\w+\s*})`,
		Message:     "组件 Props 可能未定义 TypeScript 类型",
		Suggestion:  "为组件 Props 定义 interface 并显式标注类型",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ============================
	// Vue 规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "V001",
		Name:        "v-if 和 v-for 不应同时使用",
		Category:    models.CategoryVue,
		Severity:    models.SeverityError,
		Description: "在同一元素上同时使用 v-if 和 v-for，v-if 优先级更高可能导致性能问题",
		Files:       []string{"*.vue"},
		Pattern:     `v-if=["'][^"']*["'].*v-for=["'][^"']*["']|v-for=["'][^"']*["'].*v-if=["'][^"']*["']`,
		Message:     "同一元素上同时使用了 v-if 和 v-for，应使用 computed 过滤数据",
		Suggestion:  "使用 computed 属性过滤列表数据，在模板中只使用 v-for",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "V002",
		Name:        "Props 缺少类型定义",
		Category:    models.CategoryVue,
		Severity:    models.SeverityWarning,
		Description: "Vue 组件的 props 应定义类型以增强代码健壮性",
		Files:       []string{"*.vue"},
		Pattern:     `props\s*:\s*\[`,
		Message:     "Props 使用了数组语法，缺少类型定义",
		Suggestion:  "使用对象语法定义 props 并指定类型，如 props: { name: String }",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "V003",
		Name:        "缺少事件清理",
		Category:    models.CategoryVue,
		Severity:    models.SeverityWarning,
		Description: "在 setup 或 mounted 中注册的事件监听器应在组件销毁时清理",
		Files:       []string{"*.vue"},
		Pattern:     `addEventListener\s*\(`,
		Message:     "使用了 addEventListener，请确保在组件销毁时调用 removeEventListener",
		Suggestion:  "在 onBeforeUnmount/onUnmounted 或 beforeDestroy/destroyed 中清理事件监听",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "V004",
		Name:        "组件 name 属性缺失",
		Category:    models.CategoryVue,
		Severity:    models.SeverityHint,
		Description: "Vue 组件建议设置 name 属性以便于调试和递归组件",
		Files:       []string{"*.vue"},
		Pattern:     `<script\s[^>]*(?:setup|lang=["']ts["'])>`,
		Message:     "Vue 组件建议设置 name 属性",
		Suggestion:  "在 script 中添加 name 属性或在 <script> 标签中单独定义",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "V005",
		Name:        "watch 缺少清理函数",
		Category:    models.CategoryVue,
		Severity:    models.SeverityInfo,
		Description: "watch 中启动的定时器或订阅应在清理函数中取消",
		Files:       []string{"*.vue"},
		Pattern:     `\bwatch\s*\(.*setInterval|watch\s*\(.*setTimeout`,
		Message:     "watch 中使用了定时器，请确保在 onCleanup 回调中清理",
		Suggestion:  "使用 watch 的 onCleanup 参数清理定时器和订阅",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ============================
	// 工程化规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "ENG001",
		Name:        "文件名不符合规范",
		Category:    models.CategoryEngineering,
		Severity:    models.SeverityWarning,
		Description: "文件名应使用 kebab-case 或 camelCase 命名",
		Files:       []string{"*.tsx", "*.jsx", "*.ts", "*.js", "*.vue"},
		Pattern:     `[A-Z][a-z]+[A-Z]`,
		Message:     "文件名不符合命名规范",
		Suggestion:  "使用 kebab-case（如 user-profile.tsx）或 camelCase（如 userProfile.tsx）命名文件",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "ENG002",
		Name:        "TODOs 和 FIXMEs",
		Category:    models.CategoryQuality,
		Severity:    models.SeverityInfo,
		Description: "代码中遗留的 TODO/FIXME 注释可能被遗忘",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue", "*.css", "*.scss", "*.less", "*.html"},
		Pattern:     `(?i)\b(TODO|FIXME|HACK|XXX)\b`,
		Message:     "代码中包含标记注释",
		Suggestion:  "检查注释中的 TODO/FIXME 是否已解决，或创建 issue 跟踪",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "ENG003",
		Name:        "可能存在循环依赖",
		Category:    models.CategoryEngineering,
		Severity:    models.SeverityWarning,
		Description: "循环依赖会导致模块加载问题",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx"},
		Pattern:     `(?m)^import\s+.*from\s+['"]\.\.\/`,
		Message:     "使用相对路径导入上层目录，可能存在循环依赖风险",
		Suggestion:  "检查导入关系，避免循环依赖，可使用依赖注入或事件总线解耦",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "ENG004",
		Name:        "import 语句顺序不规范",
		Category:    models.CategoryEngineering,
		Severity:    models.SeverityHint,
		Description: "import 语句应按 第三方库 -> 内部模块 -> 相对路径 的顺序组织",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx"},
		Pattern:     `(?m)^import\s+`,
		Message:     "请检查 import 语句的组织顺序",
		Suggestion:  "import 顺序建议：React/Vue 核心 -> 第三方库 -> 内部模块 -> 相对导入 -> 样式",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ============================
	// 安全规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "SEC001",
		Name:        "使用 document.write",
		Category:    models.CategorySecurity,
		Severity:    models.SeverityError,
		Description: "document.write 存在 XSS 风险且会阻塞页面渲染",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `document\.write\s*\(`,
		Message:     "使用了 document.write，存在 XSS 安全风险",
		Suggestion:  "使用 createElement/appendChild 或 innerHTML（经过消毒后）替代",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "SEC002",
		Name:        "硬编码的密码变量",
		Category:    models.CategorySecurity,
		Severity:    models.SeverityError,
		Description: "代码中不应包含硬编码的密码字符串",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue", "*.html"},
		Pattern:     `(?i)(password|passwd|pwd|secret)\s*[:=]\s*["'][^"']+["']`,
		Message:     "检测到硬编码的密码或密钥",
		Suggestion:  "使用环境变量或密钥管理服务存储敏感信息",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ============================
	// 质量规则
	// ============================

	rules = append(rules, models.CheckRule{
		ID:          "Q001",
		Name:        "console 调试语句",
		Category:    models.CategoryQuality,
		Severity:    models.SeverityWarning,
		Description: "不应保留 console.warn、console.error 之外的 console 调试输出",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `console\.(log|debug|info|dir|table|trace)\s*\(`,
		Message:     "代码中包含 console 调试输出语句",
		Suggestion:  "移除调试 console 语句，或使用统一的日志框架",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "Q002",
		Name:        "注释掉的代码",
		Category:    models.CategoryQuality,
		Severity:    models.SeverityInfo,
		Description: "代码中不应保留被注释掉的旧代码",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `(?m)^\s*//\s*(?:const|let|var|function|if|for|while|return|import|export)\s+`,
		Message:     "检测到被注释掉的代码",
		Suggestion:  "删除注释掉的代码，如需保留历史请使用版本控制系统",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "Q003",
		Name:        "过长的代码行",
		Category:    models.CategoryQuality,
		Severity:    models.SeverityHint,
		Description: "代码行不应超过 120 个字符",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue", "*.css", "*.scss", "*.less"},
		Pattern:     `^.{121,}$`,
		Message:     "代码行超过 120 字符，影响可读性",
		Suggestion:  "将长行拆分为多行，提高代码可读性",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "Q004",
		Name:        "多个空行",
		Category:    models.CategoryQuality,
		Severity:    models.SeverityHint,
		Description: "连续的空行不应超过 2 个",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue", "*.css", "*.scss", "*.less"},
		Pattern:     `(?m)^\s*$\n\s*$\n\s*$`,
		Message:     "存在连续多个空行",
		Suggestion:  "将连续空行合并为最多两个空行",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	return rules
}
