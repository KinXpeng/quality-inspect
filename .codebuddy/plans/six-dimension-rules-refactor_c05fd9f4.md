---
name: six-dimension-rules-refactor
overview: 将内置规则从 12 个语言分类重组为 6 个质量维度（代码规范/潜在缺陷/性能/安全/可维护性/工程化），覆盖前后端两套规则，支持自动项目类型检测，并更新前端 Dashboard/规则管理/扫描页 UI。约 66 条新规则。
todos:
  - id: refactor-backend-types
    content: 后端类型重构：models/types.go 将12个RuleCategory常量替换为6维度（code-standard/potential-defect/performance/security/maintainability/engineering），新增ProjectType枚举（frontend/backend/fullstack/unknown），CheckRule加projectType字段，ProjectInfo加ProjectType字段
    status: completed
  - id: add-project-detection
    content: scanner/scanner.go 新增后端项目识别逻辑：检测go.mod/pyproject.toml/pom.xml/Cargo.toml/composer.json等文件，为ProjectInfo设置ProjectType（frontend/backend/fullstack/unknown）
    status: completed
    dependencies:
      - refactor-backend-types
  - id: rewrite-builtin-rules
    content: 全量重写backend/internal/rules/builtin.go：66条六维规则（代码规范12条/潜在缺陷12条/性能10条/安全14条/可维护性10条/工程化10条），每条标记projectType，使用新6维category枚举
    status: completed
    dependencies:
      - refactor-backend-types
  - id: update-scorer-scan
    content: 更新scorer.go的categoryToDimension映射为新6维键值（一一对应），更新scan.go中filterRulesByFile移除旧category引用和CategoryQuality默认值改为CategoryCodeStandard
    status: completed
    dependencies:
      - refactor-backend-types
  - id: sync-frontend-types
    content: 同步frontend/src/types/index.ts：RuleCategory枚举值改为6维度、RULE_CATEGORY_LABELS替换为6维中文名、新增ProjectType类型、CheckRule和ProjectInfo补充projectType字段
    status: completed
    dependencies:
      - refactor-backend-types
  - id: update-dashboard-card
    content: 更新DashboardPage.tsx内置规则卡片desc文字：根据builtinRules和projectType动态计算适用规则数（如"31条规则·6维度·前端项目"）
    status: completed
    dependencies:
      - sync-frontend-types
  - id: refactor-rules-page
    content: 重构RulesPage.tsx：ALL_CATEGORIES改为6维度数组、顶部增加[全部/前端/后端]项目类型筛选tab、每条规则显示projectType标签（前端/后端）
    status: completed
    dependencies:
      - sync-frontend-types
  - id: refactor-scanner-chips
    content: 重构ScannerPage.tsx：替换CHIPS为6维度chip（代码规范/潜在缺陷/性能/安全/可维护性/工程化）、filteredRules按projectType过滤、保留全部检查/Error级/自定义规则chip
    status: completed
    dependencies:
      - sync-frontend-types
  - id: build-verify
    content: 执行构建验证：go build ./... && go vet ./... && cd frontend && npx tsc --noEmit，确保零错误
    status: completed
    dependencies:
      - rewrite-builtin-rules
      - update-scorer-scan
      - refactor-rules-page
      - refactor-scanner-chips
---

## Product Overview
将当前基于12个语言分类（HTML/CSS/JS/React/Vue/工程化/安全/质量）的内置规则体系，重组为6个质量维度（代码规范、潜在缺陷、性能、安全、可维护性、工程化），覆盖前后端双重场景，共66条规则。根据项目类型（前端/后端/全栈）自动应用对应规则子集。

## Core Features
- **6维度规则体系**：替换现有12个语言分类，重新组织为：代码规范（12条）、潜在缺陷（12条）、性能（10条）、安全（14条）、可维护性（10条）、工程化（10条），每条规则标记适用项目类型（frontend/backend）
- **项目类型自动检测**：在`scanner/scanner.go`的`DetectProject`中新增后端项目识别（`go.mod`/`pyproject.toml`/`pom.xml`/`Cargo.toml`/`composer.json`），为`ProjectInfo`设置`projectType`字段（frontend/backend/fullstack/unknown）
- **Dashboard内置规则卡片**：更新文字从"36条覆盖HTML/CSS/JS/React/Vue"改为实际适用规则数和维度数（如"31条规则·6维度·前端项目"），根据当前项目类型动态计算
- **规则管理页6维度分组**：将现有12个分类折叠区改为6个维度折叠区，顶部增加[全部/前端/后端]项目类型筛选tab，每条规则显示projectType标签（前端/后端）
- **扫描页6维度chip**：替换现有"安全审计/性能检查/React专项/Vue专项"chip为"代码规范/潜在缺陷/性能/安全/可维护性/工程化"6个chip，增加projectType自动过滤逻辑


## Tech Stack
- Backend: Go + SQLite（复用现有架构）
- Frontend: React + TypeScript + Tailwind CSS（复用现有架构）
- 无新增依赖

## Implementation Approach
采用**逐文件替换+接口演进**策略。核心思路是将Category语义从"语言维度"切换为"质量维度"，并通过projectType字段区分前后端适用规则。保持CheckRule结构体向后兼容（仅追加projectType字段），旧扫描结果中的category字段值自然迁移。

关键决策：
- **RuleCategory枚举量从12减到6**：删除html-semantic/html-a11y/html-seo/css-style/css-performance/css-responsive/js-ts/react/vue/engineering/security/quality，新增code-standard/potential-defect/performance/security/maintainability/engineering。注意security和engineering在新老体系中均存在但语义不同。
- **projectType粒度**：规则级标记（每条规则标注frontend或backend），而非规则分组级。少数跨项目类型规则标记为both。
- **projectAutoScroll兼容**：`loadScanRules`在无指定ruleIds时，自动按projectType过滤（保证未登录用户也能扫描）。

## Implementation Notes
- **blast radius**：仅修改`RuleCategory`常量名、`categoryToDimension`映射和`builtin.go`规则定义，不涉及AI prompt、数据库表结构变更。旧扫描结果中的category字段值变化由前端`RULE_CATEGORY_LABELS`自然适配。
- **向后兼容**：`CheckRule`结构体仅追加`ProjectType`字段（默认值为frontend以兼容旧数据），不影响现有JSON序列化。
- **search_content 不工作时的回退**：当搜索工具失效时，直接使用`read_file`读取已知受影响文件（types.go/builtin.go/scorer.go/scan.go/rules.go），基于已知文件列表逐文件修改。

## Architecture Design

### System Architecture
```mermaid
flowchart LR
    A[前端 ScannerPage] -->|POST /api/scan| B[handleScan]
    B -->|loadScanRules| C[store.GetBuiltinRules]
    C -->|66条规则| D[projectType过滤]
    D --> E[applicableRules]
    B -->|DetectProject| F[scanner/scanner.go]
    F -->|go.mod/pom.xml等| G[ProjectType判定]
    G --> H[ProjectInfo.projectType]
    H -->|自动过滤规则| D
    E --> I[AI 深度审查]
    I --> J[scorer.CalculateDimensions]
    J -->|6维度评分| K[QualityReport]
    K --> L[前端 Dashboard 雷达图]
```

### Data Flow
1. 用户打开项目 → `DetectProject` 检测前后端 → 返回 `ProjectInfo.projectType`
2. 用户触发扫描 → `loadScanRules` 根据 `projectType` 过滤规则（后端项目跳过 frontend 规则）
3. AI 逐文件审查 → 分析结果按规则新category归类
4. `scorer.CalculateDimensions` 将 6 个 category 一一映射到 6 个维度名 → 生成雷达图数据
5. 前端 Dashboard 读取 `QualityReport.dimensions` 展示雷达图

## Directory Structure

```
backend/internal/models/types.go           [MODIFY] 替换12个RuleCategory为6维度；新增ProjectType枚举；CheckRule加ProjectType字段；ProjectInfo加ProjectType字段
backend/internal/scanner/scanner.go        [MODIFY] DetectProject中新增后端项目检测逻辑，设置ProjectType
backend/internal/rules/builtin.go           [MODIFY] 全量重写：66条六维规则（CS=代码规范12，PD=潜在缺陷12，PF=性能10，SC=安全14，MA=可维护性10，EN=工程化10），每条标记projectType
backend/internal/quality/scorer.go          [MODIFY] categoryToDimension映射改为新6维键值（一一对应）
backend/internal/api/scan.go                [MODIFY] filterRulesByFile移除旧category引用；CategoryQuality回退改为CategoryCodeStandard
frontend/src/types/index.ts                [MODIFY] RuleCategory枚举/LABELS改为6维度；新增ProjectType类型；CheckRule和ProjectInfo补充projectType字段
frontend/src/components/dashboard/DashboardPage.tsx [MODIFY] 内置规则卡片desc按projectType统计显示适用规则数+维度数
frontend/src/components/rules/RulesPage.tsx          [MODIFY] ALL_CATEGORIES改为6维度数组；顶部增加项目类型筛选tab；每条规则显示projectType标签
frontend/src/components/scanner/ScannerPage.tsx      [MODIFY] CHIPS替换为6维度chip；filteredRules和grouped增加projectType过滤逻辑
```

## Key Code Structures

### RuleCategory 新枚举（models/types.go）
```go
type RuleCategory string
const (
    CategoryCodeStandard    RuleCategory = "code-standard"
    CategoryPotentialDefect  RuleCategory = "potential-defect"
    CategoryPerformance     RuleCategory = "performance"
    CategorySecurity        RuleCategory = "security"
    CategoryMaintainability RuleCategory = "maintainability"
    CategoryEngineering     RuleCategory = "engineering"
)
```

### ProjectType 新类型
```go
type ProjectType string
const (
    ProjectFrontend  ProjectType = "frontend"
    ProjectBackend   ProjectType = "backend"
    ProjectFullstack ProjectType = "fullstack"
    ProjectUnknown   ProjectType = "unknown"
)
```

### CheckRule 结构体变更
```go
type CheckRule struct {
    // ... 现有字段保留
    ProjectType ProjectType `json:"projectType"`  // 新增
}
```

### ProjectInfo 结构体变更
```go
type ProjectInfo struct {
    // ... 现有字段保留
    ProjectType ProjectType `json:"projectType"`  // 新增
}
```


## Agent Extensions

### Skill
- **vue**
  - Purpose: 修改前端Vue相关UI组件时参考Vue 3 Composition API最佳实践，确保RulesPage.tsx和ScannerPage.tsx的重构符合现有Vue模式（虽然本项目用React，但可作为参考）
  - Expected outcome: 无（本项目使用React，此skill不直接应用）

- **frontend-design**
  - Purpose: 在设计6维度规则管理页和扫描页的新筛选chip布局时，确保视觉设计不呈现模板化默认风格
  - Expected outcome: 生成更具区分度的UI设计方案，用于规则管理页6维度分组卡片的视觉优化
