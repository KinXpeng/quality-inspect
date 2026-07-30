package rules

import "quality-inspect/internal/models"

// GetBuiltinRules returns all built-in check rules organized by six quality dimensions
// Each rule is tagged with its applicable project type (frontend / backend)
func GetBuiltinRules() []models.CheckRule {
	rules := make([]models.CheckRule, 0)

	// ====================================================================
	// 维度 1：代码规范 (Code Standard) — 11 条
	// ====================================================================

	// --- 前端代码规范 ---

	rules = append(rules, models.CheckRule{
		ID:          "F-CS-001",
		Name:        "应使用 const/let 替代 var",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "var 存在变量提升和作用域问题，应使用 const 或 let",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\bvar\s+\w+\s*=`,
		Message:     "使用了 var 声明变量，建议使用 const 或 let",
		Suggestion:  "将 var 替换为 const（不会重新赋值）或 let（需要重新赋值）",
		BadExample:  `var count = 0;`,
		GoodExample: `let count = 0;`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-CS-002",
		Name:        "应使用 === 替代 ==",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectFrontend,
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
		ID:          "F-CS-003",
		Name:        "React 组件 Props 缺少类型定义",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "React 组件的 Props 应定义 TypeScript 类型接口",
		Files:       []string{"*.tsx"},
		Pattern:     `(?:const|function)\s+\w+\s*(?:=\s*)?\(\s*(?:props|{)\s*(?!\w+\s*:\s*\w+\s*})`,
		Message:     "组件 Props 可能未定义 TypeScript 类型",
		Suggestion:  "为组件 Props 定义 interface 并显式标注类型",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-CS-004",
		Name:        "Vue Props 缺少类型定义",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectFrontend,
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
		ID:          "F-CS-005",
		Name:        "不应使用已废弃的 HTML 标签",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "不应使用已废弃的 HTML 标签如 center、font、marquee 等",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<center|<font|<marquee|<bgsound|<blink|<big|<strike`,
		Message:     "使用了已废弃的 HTML 标签，建议使用 CSS 替代",
		Suggestion:  "使用 CSS 样式替代废弃标签",
		BadExample:  `<center>内容</center>`,
		GoodExample: `<div style=\"text-align:center\">内容</div>`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-CS-006",
		Name:        "CSS 属性顺序应规范",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityHint,
		Description: "CSS 属性应按照定位 -> 盒模型 -> 排版 -> 视觉的顺序排列",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `(?:z-index|position|top|right|bottom|left)\s*:`,
		Message:     "建议按照规范顺序排列 CSS 属性",
		Suggestion:  "属性建议排序：定位属性 > 盒模型属性 > 排版属性 > 视觉属性",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// --- 后端代码规范 ---

	rules = append(rules, models.CheckRule{
		ID:          "B-CS-001",
		Name:        "Go 函数命名应遵循导出规则",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "Go 中导出的函数/类型首字母必须大写，非导出的小写开头",
		Files:       []string{"*.go"},
		Pattern:     `func\s+[a-z]\w+`,
		Message:     "Go 函数可能未按规范命名（导出函数应大写开头）",
		Suggestion:  "检查函数是否需要导出，导出函数首字母大写，内部函数首字母小写",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-CS-002",
		Name:        "Go 错误不应被忽略",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "Go 中使用 _ 忽略 error 返回值可能导致隐藏 bug",
		Files:       []string{"*.go"},
		Pattern:     `[A-Za-z0-9_]+,\s*_\s*:=\s*.*(?i)err`,
		Message:     "error 返回值被 _ 忽略，可能隐藏错误",
		Suggestion:  "显式检查并处理 error 返回值，不要使用 _ 忽略",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-CS-003",
		Name:        "Go struct tag 应规范",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityHint,
		Description: "Go struct 字段的 json/db 等 tag 应使用正确的命名格式",
		Files:       []string{"*.go"},
		Pattern:     "`json:\"[A-Z]",
		Message:     "struct tag 中的 json 字段名应以小写开头",
		Suggestion:  "json tag 使用 snake_case 或 camelCase，避免大写开头",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-CS-004",
		Name:        "Python 不应使用 from module import *",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "使用通配符导入会污染命名空间，应显式导入需要的符号",
		Files:       []string{"*.py"},
		Pattern:     `from\s+\w+\s+import\s+\*`,
		Message:     "使用了通配符导入，污染命名空间",
		Suggestion:  "显式列出需要导入的符号，避免使用 *",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-CS-005",
		Name:        "Java 类名应使用 PascalCase",
		Category:    models.CategoryCodeStandard,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "Java 类名应遵循 PascalCase 命名规范（首字母大写）",
		Files:       []string{"*.java"},
		Pattern:     `class\s+[a-z]\w+`,
		Message:     "Java 类名可能未使用 PascalCase",
		Suggestion:  "类名首字母大写，如 MyService 而非 myService",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ====================================================================
	// 维度 2：潜在缺陷 (Potential Defect) — 12 条
	// ====================================================================

	// --- 前端潜在缺陷 ---

	rules = append(rules, models.CheckRule{
		ID:          "F-PD-001",
		Name:        "异步函数缺少错误处理",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "async/await 或 Promise 调用缺少 try/catch 或 .catch() 错误处理",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\bawait\s+\w+\b(?!.*\bcatch\b)`,
		Message:     "await 调用缺少错误处理（try/catch）",
		Suggestion:  "使用 try/catch 包裹 await 调用，或在 Promise 后添加 .catch()",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PD-002",
		Name:        "v-if 和 v-for 不应同时使用",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "同一元素上同时使用 v-if 和 v-for 会导致性能问题和逻辑混乱",
		Files:       []string{"*.vue"},
		Pattern:     `v-if.*v-for|v-for.*v-if`,
		Message:     "同一元素上同时使用了 v-if 和 v-for",
		Suggestion:  "使用 computed 属性过滤数据，模板中只保留 v-for",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PD-003",
		Name:        "React Hook 调用违反规则",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "Hooks 应在组件顶层调用，不能在条件语句/循环中使用",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `\bif\s*\([^)]*\)[^{]*\{[^}]*\buse[A-Z]\w*\s*\(`,
		Message:     "Hook 在条件语句中调用，违反 React Hooks 规则",
		Suggestion:  "将 Hook 调用移至组件顶层，条件逻辑放在 Hook 内部",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PD-004",
		Name:        "useEffect 缺少依赖数组",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "useEffect 缺少依赖数组可能导致无限循环或使用过期闭包",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `useEffect\s*\([^)]*\)|\buseEffect\s*\(\s*\(\)\s*=>`,
		Message:     "useEffect 可能缺少正确的依赖数组",
		Suggestion:  "检查 useEffect 依赖数组，确保包含所有使用的响应式值",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PD-005",
		Name:        "URL 参数未做空值检查",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "使用 URL 参数或 props 前未检查 undefined/null",
		Files:       []string{"*.tsx", "*.jsx", "*.vue"},
		Pattern:     `useParams\(\)|useSearchParams\(\)|params\.\w+`,
		Message:     "使用了 URL 参数，请确保有空值检查",
		Suggestion:  "在访问属性前做空值检查，如 params?.id ?? ''",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PD-006",
		Name:        "图片缺少 alt 属性",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "img 标签必须包含 alt 属性以提升可访问性",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<img\s(?!.*\balt\b)[^>]*>`,
		Message:     "图片标签缺少 alt 属性",
		Suggestion:  "为 img 标签添加 alt 属性，描述图片内容",
		BadExample:  `<img src=\"logo.png\" />`,
		GoodExample: `<img src=\"logo.png\" alt=\"公司Logo\" />`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// --- 后端潜在缺陷 ---

	rules = append(rules, models.CheckRule{
		ID:          "B-PD-001",
		Name:        "可能空指针解引用",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "Go 中解引用指针前未检查 nil，可能导致 panic",
		Files:       []string{"*.go"},
		Pattern:     `\*\w+\.\w+|\.\w+\s*\([^)]*\)`,
		Message:     "可能在解引用前未检查 nil",
		Suggestion:  "在解引用前添加 nil 检查：if ptr != nil { ... }",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PD-002",
		Name:        "资源未关闭",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "文件/数据库连接/网络连接打开后未使用 defer 关闭",
		Files:       []string{"*.go"},
		Pattern:     `(?:os\.Open|sql\.Open|net\.Dial)\(`,
		Message:     "资源打开后可能未使用 defer 关闭",
		Suggestion:  "使用 defer f.Close() 确保资源被释放",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PD-003",
		Name:        "Python bare except 吞掉异常",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "使用 bare except 会吞掉所有异常（包括 KeyboardInterrupt），应捕获具体异常类型",
		Files:       []string{"*.py"},
		Pattern:     `except\s*:`,
		Message:     "使用了 bare except，应指定具体异常类型",
		Suggestion:  "改用 except Exception as e 捕获具体异常",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PD-004",
		Name:        "并发数据竞争风险",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "Go 中多个 goroutine 读写共享变量未加锁，存在 data race 风险",
		Files:       []string{"*.go"},
		Pattern:     `go\s+func\s*\(\)|go\s+\w+\(`,
		Message:     "使用了 goroutine，请确保共享变量有锁保护",
		Suggestion:  "使用 sync.Mutex 或 sync.RWMutex 保护共享状态",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PD-005",
		Name:        "数据库事务未回滚",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "数据库事务在出错时未调用 Rollback",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `\.Begin\s*\(|Transaction\b|transaction\b`,
		Message:     "使用了数据库事务，请确保错误时调用 Rollback",
		Suggestion:  "在 defer 中调用 tx.Rollback()，提交成功时会自动忽略",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PD-006",
		Name:        "字符串在循环中拼接",
		Category:    models.CategoryPotentialDefect,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "在循环中使用 += 拼接字符串导致大量内存分配",
		Files:       []string{"*.go"},
		Pattern:     `for\s.*s\s*\+=\s*`,
		Message:     "在循环中使用字符串拼接，可能导致性能问题",
		Suggestion:  "Go 使用 strings.Builder，Java 使用 StringBuilder",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ====================================================================
	// 维度 3：性能 (Performance) — 10 条
	// ====================================================================

	// --- 前端性能 ---

	rules = append(rules, models.CheckRule{
		ID:          "F-PF-001",
		Name:        "列表渲染缺少 key 属性",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "使用 .map() 渲染列表时，每个子元素必须有唯一的 key 属性",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `\.map\s*\(`,
		Message:     "使用 .map() 渲染列表，请确保每个元素有唯一的 key 属性",
		Suggestion:  "为列表元素添加 key 属性，使用唯一 ID 而非 index",
		BadExample:  `{items.map(item => <div>{item.name}</div>)}`,
		GoodExample: `{items.map(item => <div key={item.id}>{item.name}</div>)}`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PF-002",
		Name:        "内联函数导致不必要的重渲染",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityInfo,
		Description: "在 JSX Props 中使用内联函数会导致子组件不必要重渲染",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `on\w+=\{(?:\(\)\s*=>|function)`,
		Message:     "Props 中使用了内联函数，可能导致重渲染",
		Suggestion:  "使用 useCallback 包裹回调函数",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PF-003",
		Name:        "大型图片未 lazy-load",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "大尺寸图片未设置 loading=lazy，影响首屏加载速度",
		Files:       []string{"*.html", "*.htm", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `<img\s(?!.*\bloading=)[^>]*src=`,
		Message:     "img 标签未设置 loading 属性",
		Suggestion:  "为 img 标签添加 loading=\"lazy\" 属性",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PF-004",
		Name:        "格式化了 CSS expression()",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "CSS expression() 已废弃且性能极差，不应使用",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `expression\s*\(`,
		Message:     "使用了已废弃的 CSS expression()",
		Suggestion:  "使用 JavaScript 替代 CSS expression()",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-PF-005",
		Name:        "应避免使用 !important",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "!important 破坏样式优先级逻辑，影响维护性和性能",
		Files:       []string{"*.css", "*.scss", "*.less", "*.tsx", "*.jsx", "*.vue"},
		Pattern:     `!important`,
		Message:     "使用了 !important，可能导致样式覆盖问题",
		Suggestion:  "通过提升选择器特异性或调整样式结构替代 !important",
		BadExample:  `.btn { color: red !important; }`,
		GoodExample: `.header .btn { color: red; }`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// --- 后端性能 ---

	rules = append(rules, models.CheckRule{
		ID:          "B-PF-001",
		Name:        "N+1 数据库查询问题",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "在循环中执行数据库查询导致 N+1 查询问题",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `for\s.*\.Query|for\s.*\.Find|for\s.*query|for\s.*fetch`,
		Message:     "可能在循环中包含数据库查询（N+1 问题）",
		Suggestion:  "使用 JOIN 或批量查询替代循环中的单独查询",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PF-002",
		Name:        "缺少数据库索引",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "频繁查询的字段缺少数据库索引提示",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `\.Where\(|\.Filter\(|\.filter\(|WHERE\s+\w+\s*=`,
		Message:     "WHERE 条件字段建议添加数据库索引",
		Suggestion:  "为 WHERE 条件中的字段创建数据库索引",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PF-003",
		Name:        "Go 字符串拼接使用 + 而非 StringBuilder",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "频繁字符串拼接应使用 strings.Builder 或 bytes.Buffer",
		Files:       []string{"*.go"},
		Pattern:     `for\s.*\+\s*=`,
		Message:     "循环内使用字符串拼接，建议使用 strings.Builder",
		Suggestion:  "使用 strings.Builder 替代循环内 + 拼接",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PF-004",
		Name:        "同步阻塞 I/O 调用",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityInfo,
		Description: "高频路径中的同步阻塞调用应考虑异步化",
		Files:       []string{"*.go", "*.py"},
		Pattern:     `http\.Get\(|http\.Post\(|requests\.get\(|requests\.post\(`,
		Message:     "同步 HTTP 调用可能阻塞，建议使用异步或超时控制",
		Suggestion:  "设置超时并使用异步调用（Go: goroutine，Python: asyncio）",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-PF-005",
		Name:        "缺少缓存策略",
		Category:    models.CategoryPerformance,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityInfo,
		Description: "重复计算或查询的结果应使用缓存",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `func\s+\w+Get|\bfunc\s+\w+Query`,
		Message:     "数据获取函数建议添加缓存层",
		Suggestion:  "对高频访问且变化不频繁的数据使用缓存（Redis/本地缓存）",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ====================================================================
	// 维度 4：安全 (Security) — 14 条
	// ====================================================================

	// --- 前端安全 ---

	rules = append(rules, models.CheckRule{
		ID:          "F-SC-001",
		Name:        "使用了 innerHTML（XSS 风险）",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "直接使用 innerHTML 赋值可能导致 XSS 攻击",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\.innerHTML\s*=`,
		Message:     "使用了 innerHTML 赋值，存在 XSS 安全风险",
		Suggestion:  "使用 textContent 或 createElement/appendChild 等安全 API",
		BadExample:  `element.innerHTML = userInput;`,
		GoodExample: `element.textContent = userInput;`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-SC-002",
		Name:        "使用了 dangerouslySetInnerHTML",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "dangerouslySetInnerHTML 可能导致 XSS，需谨慎使用",
		Files:       []string{"*.tsx", "*.jsx"},
		Pattern:     `dangerouslySetInnerHTML`,
		Message:     "使用了 dangerouslySetInnerHTML，存在 XSS 风险",
		Suggestion:  "尽量用 JSX 表达式替代，必须使用时先用 DOMPurify 清理 HTML",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-SC-003",
		Name:        "硬编码的 API 密钥/令牌",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "代码中不应包含硬编码的 API 密钥、令牌或密码",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `(?i)(api[_-]?key|secret|token|password|passwd)\s*[:=]\s*[\"'][^\"']{8,}[\"']`,
		Message:     "检测到硬编码的敏感信息",
		Suggestion:  "将敏感信息移至环境变量或配置中心",
		BadExample:  `const API_KEY = \"sk-1234567890abcdef\";`,
		GoodExample: `const API_KEY = process.env.API_KEY;`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-SC-004",
		Name:        "使用了 eval()",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "eval() 执行动态代码存在严重安全风险",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\beval\s*\(`,
		Message:     "使用了 eval()，存在代码注入风险",
		Suggestion:  "避免使用 eval()，使用 JSON.parse 或 Function 构造器替代",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-SC-005",
		Name:        "localStorage 存储敏感信息",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "不应在 localStorage 中存储密码、token 等敏感信息",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `localStorage\.setItem\s*\(\s*[\"'](?:token|auth|password|secret)`,
		Message:     "敏感信息存储在 localStorage 中，存在 XSS 窃取风险",
		Suggestion:  "使用 httpOnly cookie 或 sessionStorage（页面关闭即清除）",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-SC-006",
		Name:        "不安全的 URL 跳转",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "使用用户输入直接构造跳转 URL 存在钓鱼风险",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx"},
		Pattern:     `window\.location\s*=|location\.href\s*=`,
		Message:     "URL 跳转使用了直接赋值，可能存在开放重定向风险",
		Suggestion:  "校验跳转 URL 是否在白名单内",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// --- 后端安全 ---

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-001",
		Name:        "SQL 注入风险（字符串拼接）",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "使用字符串拼接构造 SQL 语句存在 SQL 注入风险",
		Files:       []string{"*.go", "*.py", "*.java", "*.php"},
		Pattern:     `\"SELECT|\"INSERT|\"UPDATE|\"DELETE|'SELECT|'INSERT`,
		Message:     "可能使用字符串拼接构造 SQL，存在注入风险",
		Suggestion:  "使用参数化查询或 ORM 框架",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-002",
		Name:        "命令注入风险",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "使用用户输入拼接系统命令存在命令注入风险",
		Files:       []string{"*.go", "*.py"},
		Pattern:     `exec\.Command\(|os\.exec\(|os\.system\(|subprocess\.`,
		Message:     "使用了系统命令执行，请确保参数经过安全校验",
		Suggestion:  "对用户输入做白名单校验，避免拼接命令字符串",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-003",
		Name:        "路径遍历风险",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "文件操作使用用户输入拼接路径存在路径遍历风险（../）",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `os\.Open|ioutil\.ReadFile|open\(.*\+|os\.ReadFile`,
		Message:     "文件操作路径可能来自用户输入",
		Suggestion:  "使用 filepath.Clean 清理路径并检查是否在允许目录内",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-004",
		Name:        "不安全的反序列化",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "使用不安全的反序列化函数（如 pickle、yaml.load）可能执行恶意代码",
		Files:       []string{"*.py"},
		Pattern:     `pickle\.loads|pickle\.load|yaml\.load\s*\(`,
		Message:     "使用了不安全的反序列化函数",
		Suggestion:  "Python 使用 yaml.safe_load，避免使用 pickle 处理不可信数据",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-005",
		Name:        "弱加密算法",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "使用 MD5/SHA1 等弱加密算法处理密码",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `md5\.|sha1\.|MD5|SHA1|md5\s*\(|sha1\s*\(`,
		Message:     "使用了弱加密算法 MD5/SHA1",
		Suggestion:  "使用 bcrypt/scrypt/argon2 等强密码哈希算法",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-006",
		Name:        "缺少认证/授权检查",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "API 接口缺少用户身份认证或权限校验",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `func\s+\w+Handler|func\s+\w+Endpoint|@app\.route|@router\.`,
		Message:     "API 接口定义，请确保有认证中间件",
		Suggestion:  "为 API 添加认证中间件（JWT/OAuth2/Session）",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-007",
		Name:        "CORS 配置过于开放",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "CORS 允许所有来源（Access-Control-Allow-Origin: *）存在安全风险",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `Allow-Origin.*\*|Access-Control-Allow-Origin.*\*|AllowOrigins.*\*`,
		Message:     "CORS 配置允许所有来源",
		Suggestion:  "将 CORS 限制为特定的可信域名",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-SC-008",
		Name:        "硬编码的数据库密码",
		Category:    models.CategorySecurity,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityError,
		Description: "数据库连接密码不应硬编码在代码中",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `(?i)(password|passwd|pwd|secret)\s*[:=]\s*[\"'][^\"']+[\"']`,
		Message:     "检测到硬编码的密码或密钥",
		Suggestion:  "使用环境变量或密钥管理服务存储敏感信息",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ====================================================================
	// 维度 5：可维护性 (Maintainability) — 10 条
	// ====================================================================

	// --- 前端可维护性 ---

	rules = append(rules, models.CheckRule{
		ID:          "F-MA-001",
		Name:        "避免使用 any 类型",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "使用 any 类型会失去 TypeScript 的类型检查优势",
		Files:       []string{"*.ts", "*.tsx"},
		Pattern:     `:\s*any\b`,
		Message:     "使用了 any 类型，应使用更具体的类型",
		Suggestion:  "将 any 替换为具体类型或使用 unknown + 类型守卫",
		BadExample:  `function process(data: any) {}`,
		GoodExample: `function process(data: Record<string, unknown>) {}`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-MA-002",
		Name:        "硬编码的魔法数字",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityHint,
		Description: "代码中不应出现未命名的魔法数字，应定义为命名常量",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\b(?:[3-9]\d{2,}|[1-9]\d{3,})\b`,
		Message:     "检测到魔法数字，建议定义为命名常量",
		Suggestion:  "将数字定义为有意义的常量",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-MA-003",
		Name:        "注释掉的代码应删除",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityInfo,
		Description: "代码中不应保留被注释掉的旧代码",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `^\s*//\s*(?:const|let|var|function|if|for|while|return|import|export)\s+`,
		Message:     "检测到被注释掉的代码",
		Suggestion:  "删除注释掉的代码，如需保留历史请使用版本控制系统",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-MA-004",
		Name:        "过长的代码行",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityHint,
		Description: "代码行不应超过 120 个字符",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue", "*.css", "*.scss", "*.less"},
		Pattern:     `^.{121,}$`,
		Message:     "代码行超过 120 字符，影响可读性",
		Suggestion:  "将长行拆分为多行",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-MA-005",
		Name:        "函数圈复杂度过高",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "函数内 if/for/while/switch 等分支过多，表明圈复杂度过高",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\b(if|for|while|switch|catch)\s*\(`,
		Message:     "函数包含多个分支语句，可能圈复杂度过高",
		Suggestion:  "将复杂函数拆分为多个小函数",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// --- 后端可维护性 ---

	rules = append(rules, models.CheckRule{
		ID:          "B-MA-001",
		Name:        "函数过长",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "函数超过 50 行，建议拆分以提高可读性和可测试性",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `func\s+\w+|def\s+\w+|public.*\w+\s*\(`,
		Message:     "函数定义，请检查函数行数是否过长",
		Suggestion:  "将超过 50 行的函数拆分为多个小函数",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-MA-002",
		Name:        "函数参数过多",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityHint,
		Description: "函数参数超过 5 个，建议使用结构体/对象传参",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `\([^)]*,[^)]*,[^)]*,[^)]*,[^)]*,`,
		Message:     "函数参数可能过多（>=5 个）",
		Suggestion:  "将多个参数封装为结构体或 DTO 对象",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-MA-003",
		Name:        "Go 缺少导出函数文档注释",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "Go 导出的函数/类型应有文档注释（以名称开头）",
		Files:       []string{"*.go"},
		Pattern:     `^func\s+[A-Z]\w+|^type\s+[A-Z]\w+`,
		Message:     "导出的函数/类型可能缺少文档注释",
		Suggestion:  "添加以名称开头的文档注释：// FuncName does something",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-MA-004",
		Name:        "硬编码配置值",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityHint,
		Description: "配置值（端口、超时时间、URL）不应硬编码",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `= ("[^"]*:\d{2,5}"):\d{4,5}"|\d{4,5}\b`,
		Message:     "可能硬编码了端口或配置值",
		Suggestion:  "使用环境变量或配置文件管理配置值",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-MA-005",
		Name:        "循环依赖风险",
		Category:    models.CategoryMaintainability,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "模块间交叉引用可能导致循环依赖",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `import\s*\(|from\s+\.\.|import\s+`,
		Message:     "请检查模块间的导入关系，避免循环依赖",
		Suggestion:  "使用接口解耦或提取公共模块打破循环",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// ====================================================================
	// 维度 6：工程化 (Engineering) — 10 条
	// ====================================================================

	// --- 前端工程化 ---

	rules = append(rules, models.CheckRule{
		ID:          "F-EN-001",
		Name:        "console.log 调试语句残留",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "console.log 调试语句不应出现在生产代码中",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `console\.(log|debug|info|dir|table|trace)\s*\(`,
		Message:     "代码中包含 console 调试输出语句",
		Suggestion:  "移除调试 console 语句，或使用统一的日志框架",
		BadExample:  `console.log('debug info');`,
		GoodExample: `logger.info('debug info');`,
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-EN-002",
		Name:        "debugger 语句残留",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityError,
		Description: "debugger 语句不应提交到代码仓库",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue"},
		Pattern:     `\bdebugger\b`,
		Message:     "代码中包含 debugger 语句",
		Suggestion:  "提交前删除 debugger 语句",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-EN-003",
		Name:        "TODO/FIXME 遗留",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityInfo,
		Description: "代码中遗留的 TODO/FIXME 注释可能被遗忘",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx", "*.vue", "*.css", "*.html"},
		Pattern:     `(?i)\b(TODO|FIXME|HACK|XXX)\b`,
		Message:     "代码中包含标记注释",
		Suggestion:  "检查 TODO/FIXME 是否已解决，或创建 issue 跟踪",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-EN-004",
		Name:        "import 顺序不规范",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityHint,
		Description: "import 语句应按第三方库 -> 内部模块 -> 相对路径组织",
		Files:       []string{"*.js", "*.ts", "*.jsx", "*.tsx"},
		Pattern:     `(?m)^import\s+`,
		Message:     "请检查 import 语句的组织顺序",
		Suggestion:  "import 顺序：核心库 -> 第三方 -> 内部模块 -> 相对导入 -> 样式",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "F-EN-005",
		Name:        "应避免使用 ID 选择器",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectFrontend,
		Severity:    models.SeverityWarning,
		Description: "组件化开发中应避免使用 ID 选择器，优先使用 class",
		Files:       []string{"*.css", "*.scss", "*.less"},
		Pattern:     `#[a-zA-Z][a-zA-Z0-9_-]*\s*\{`,
		Message:     "使用了 ID 选择器，在组件化中容易造成样式冲突",
		Suggestion:  "使用 class 选择器替代 ID 选择器",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	// --- 后端工程化 ---

	rules = append(rules, models.CheckRule{
		ID:          "B-EN-001",
		Name:        "Print 调试语句残留",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "fmt.Println / print() 等调试输出不应出现在生产代码中",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `fmt\.Println|fmt\.Printf\b.*\bdebug|print\(|System\.out\.println`,
		Message:     "代码中包含调试输出语句",
		Suggestion:  "使用结构化日志框架替代 print 调试语句",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-EN-002",
		Name:        "TODO/FIXME 遗留",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityInfo,
		Description: "代码中遗留的 TODO/FIXME 注释可能被遗忘",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `(?i)\b(TODO|FIXME|HACK|XXX)\b`,
		Message:     "代码中包含标记注释",
		Suggestion:  "检查 TODO/FIXME 是否已解决，或创建 issue 跟踪",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-EN-003",
		Name:        "缺少结构化日志",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "应使用结构化日志框架（如 Go: zerolog/zap，Python: structlog）而非原始格式化",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `fmt\.Sprintf.*%v|logging\.(info|debug|warn)\(`,
		Message:     "可能使用了非结构化日志",
		Suggestion:  "使用结构化日志框架（键值对形式），便于日志检索和分析",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-EN-004",
		Name:        "硬编码文件路径",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityWarning,
		Description: "文件路径硬编码不利于多环境部署",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `[\"']/(?:var|opt|etc|home|tmp)/`,
		Message:     "检测到硬编码的文件系统路径",
		Suggestion:  "将路径配置化，从环境变量或配置文件读取",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	rules = append(rules, models.CheckRule{
		ID:          "B-EN-005",
		Name:        "缺少 API 文档注释",
		Category:    models.CategoryEngineering,
		ProjectType: models.ProjectBackend,
		Severity:    models.SeverityInfo,
		Description: "HTTP 接口缺少文档注释，不利于团队协作和 API 文档生成",
		Files:       []string{"*.go", "*.py", "*.java"},
		Pattern:     `@router\.|@app\.route|@RequestMapping|@PostMapping|@GetMapping`,
		Message:     "API 路由定义，建议添加简要的接口说明注释",
		Suggestion:  "添加接口用途说明注释，配合 Swagger/OpenAPI 注解",
		Enabled:     false,
		Source:      models.SourceBuiltin,
	})

	return rules
}
