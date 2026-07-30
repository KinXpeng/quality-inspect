---
name: remove-regex-optimize-ai-scan
overview: 移除正则扫描引擎及相关代码，优化 AI 扫描流程，并在设置页面添加可选的超时配置（默认关闭，开启后默认 60 秒）。
todos:
  - id: backend-delete-checker
    content: 删除 `backend/internal/checker/` 目录（engine.go + scorer.go），更新 go.mod 引用
    status: completed
  - id: backend-refactor-scan
    content: 重构 `scan.go`：拆分 handleScan 为 4 子函数，移除 AI 结果的正则二次验证，新增 context 取消和增量持久化
    status: completed
    dependencies:
      - backend-delete-checker
  - id: backend-remove-regex-patterns
    content: 清理 AI 层正则：移除 `ai/patterns.go` 的 inferPatternFallback 和 fallbackKeywordPattern；更新 `ai/prompts.go` 去掉正则 pattern 字段
    status: completed
    dependencies:
      - backend-delete-checker
  - id: backend-clean-rules
    content: 清理规则层：移除 `api/rules.go` 的 inferPattern 和 regexpCompileCheck；移除 `rules/md_parser.go` 的 regexp.Compile 验证
    status: completed
    dependencies:
      - backend-delete-checker
  - id: backend-update-models
    content: 更新 `models/types.go`：AIConfig 新增 TimeoutEnabled/TimeoutSeconds，ScanRequest 新增 TimeoutSeconds，ProgressEvent 增加当前文件和 AI 状态字段
    status: completed
  - id: backend-triage-batching
    content: AI 分诊 `triage.go` 增加分批逻辑（每批最多 100 文件）
    status: completed
  - id: frontend-types-api
    content: 更新 `types/index.ts` 的 AIConfig 接口和 `api/ai.ts` 超时字段序列化；`core.ts` 的 request() 支持 AbortSignal.timeout
    status: completed
  - id: frontend-settings-timeout
    content: 设置页新增超时配置区块：Switch 开关 + NumberInput（10-600s，默认 60），关闭时置灰
    status: completed
    dependencies:
      - frontend-types-api
  - id: verify-build
    content: 编译验证：后端 `go build ./...` + 前端 `npx tsc --noEmit`，确保无报错
    status: completed
    dependencies:
      - backend-update-models
      - frontend-settings-timeout
---

## 需求概述
基于前一轮后端扫描分析报告，对项目进行三项核心改造：移除正则引擎、优化 AI 扫描流程、前端新增可配置超时。

## 核心功能

### 1. 移除正则扫描全部代码
- 删除 `backend/internal/checker/` 目录（engine.go + scorer.go），不再执行逐行正则匹配
- 从 `handleScan` 中移除 AI 结果的正则二次验证逻辑（`regexp.Compile` + `inferPatternFallback`）
- 删除 `backend/internal/ai/patterns.go` 中的正则兜底生成（`inferPatternFallback`、`fallbackKeywordPattern`）
- 删除 `backend/internal/api/rules.go` 中的 `inferPattern` 和 `regexpCompileCheck` 函数
- 从 `backend/internal/rules/md_parser.go` 中移除 `regexp.Compile` 验证用户 pattern 的逻辑
- 内置规则 `backend/internal/rules/builtin.go` 保留但标记 Pattern 字段为仅作 AI 提示
- **保留** `router.go` 中的 `sanitizeFilename` 工具正则（不影响扫描）

### 2. 优化 AI 扫描流程
- 拆分 `handleScan`（当前 ~350 行）：抽取 `validateScanRequest`、`loadAIRules`、`runAIAnalysis`、`collectAndPersist` 独立函数
- AI 结果后处理简化：仅保留行号验证和置信度过滤，去掉正则二次匹配
- AI Triage 分批发送（每批最多 100 文件），避免超 token 限制
- 增加 `ScanRequest` 中的 `timeoutSeconds` 字段支持（可选，0 表示无超时）
- `main.go` 的 `WriteTimeout` 保持 10min 不变（文件多时靠用户主动配置 timeout 控制，而非强制截断）

### 3. 前端超时配置
- `AIConfig` 类型新增 `timeoutEnabled: boolean` 和 `timeoutSeconds: number` 字段
- 设置页面新增超时配置区块：开关 + 秒数输入框（开启后默认 60，范围 10-600）
- `request()` 函数支持通过 `AbortSignal.timeout()` 实现请求超时
- 超时配置保存到后端，扫描时随 `ScanRequest` 传递

### 4. 其余改进项
- SSE 进度事件追加当前文件名和 AI 调用状态
- 增量持久化：每分析完一个文件立即写入 SQLite
- 支持 `context.WithCancel` 取消扫描（前端关闭页面时取消）


## 技术方案

### 后端改造（Go）

#### 一、删除的文件
| 文件 | 原因 |
|------|------|
| `backend/internal/checker/engine.go` | 正则引擎核心，不再需要 |
| `backend/internal/checker/scorer.go` | 文件评分用于正则预筛，AI 扫描有自己的分诊逻辑 |

#### 二、修改的文件

**`backend/internal/api/scan.go`**
- 删除 AI 结果的正则二次验证块（`regexp.Compile(rule.Pattern)` + `inferPatternFallback`）
- 拆分 `handleScan` 为 4 个子函数：`validateScanRequest` / `loadAIRules` / `runAIAnalysis` / `collectAndPersist`
- 新增 `context.WithCancel` 支持，从请求中读取 `timeoutSeconds`
- 增量持久化：每分析完一个文件调用 `store.SaveScanRecord`（覆盖写入）
- SSE 进度事件增加 `currentFile` 和 `aiCallStatus` 字段

**`backend/internal/ai/patterns.go`**
- 删除 `inferPatternFallback()`（102 关键词正则映射）
- 删除 `fallbackKeywordPattern()`
- 保留 `GeneratePatternsForRules()` 作为纯 AI 生成（不改正则）

**`backend/internal/ai/prompts.go`**
- 从 prompt 模板中移除正则 pattern 相关填充字段
- 规则描述改为让 AI 基于语义分析而不是正则参考

**`backend/internal/ai/triage.go`**
- `TriageWithRules` 增加分批逻辑：每批最多 100 文件，合并结果

**`backend/internal/api/rules.go`**
- 删除 `inferPattern()` 函数
- 删除 `regexpCompileCheck()` 函数
- `handleRegeneratePatterns` 中的正则验证改为仅 AI 生成

**`backend/internal/rules/builtin.go`**
- 所有规则的 `Pattern` 字段保留但标注为 `// 仅供 AI 提示参考`
- 不删除 Pattern 字段避免破坏前端展示

**`backend/internal/rules/md_parser.go`**
- 移除 `regexp.Compile` 验证用户 pattern 的逻辑
- 用户输入的 pattern 直接存储，标记来源为 `custom-md`

**`backend/internal/models/types.go`**
- `AIConfig` 增加 `TimeoutEnabled bool` 和 `TimeoutSeconds int` 字段
- `ScanRequest` 增加 `TimeoutSeconds int` 字段（0 表示无超时）
- `ProgressEvent` 增加 `CurrentFile string` 和 `AIStatus string` 字段

**`backend/internal/api/router.go`**
- 移除 `/api/scan/ai` 到 `handleScan` 的别名（统一入口）
- 工具函数 `sanitizeFilename` 保留

**`backend/main.go`**
- `WriteTimeout` 保持 10min 不变

#### 三、AI 扫描新流程

```
POST /api/scan
  ├─ validateScanRequest()        // 参数校验
  ├─ loadAIRules()                // 加载 AI 配置 + 规则
  ├─ runAIAnalysis()              // ★ 核心 AI 流程
  │   ├─ scanner.ScanFiles()      // 文件遍历
  │   ├─ ai.TriageWithRules()     // 分批分诊（100文件/批）
  │   ├─ 并发 ai.AnalyzeSections() // 4 worker
  │   │   └─ [增量持久化] 每文件分析完立即写入 DB
  │   └─ SSE 进度推送（含文件名 + AI 状态）
  ├─ collectAndPersist()          // 汇总统计 + 最终持久化
  └─ 返回 ScanResult
```

### 前端改造（React/TypeScript）

#### 一、修改的文件

**`frontend/src/types/index.ts`**
- `AIConfig` 接口新增：
  ```ts
  timeoutEnabled: boolean    // 是否启用超时，默认 false
  timeoutSeconds: number     // 超时秒数，默认 60
  ```

**`frontend/src/components/settings/SettingsPage.tsx`**
- 新增「扫描超时」配置区块（位于 AI 配置区下方）
- UI：Switch 开关 + NumberInput（范围 10-600，step 5，默认 60）
- 开关关闭时 NumberInput 置灰不可编辑
- 配置保存到后端 `AIConfig`

**`frontend/src/services/api/core.ts`**
- `request()` 支持可选 `timeoutMs` 参数
- 使用 `AbortSignal.timeout(timeoutMs)` 实现超时中断
- 超时时返回明确错误消息

**`frontend/src/services/api/ai.ts`**
- `saveAIConfig` 新增 `timeoutEnabled` 和 `timeoutSeconds` 字段序列化

#### 二、前端新 UI 布局（设置页）
在「AI 审查文件上限」下方新增：
```
[扫描超时]  ──────────────────
  启用超时  [○────●]  默认关闭
  超时时间  [  60  ] 秒  (10-600)
  ──────────────────────────
```
开关关闭时：时间输入框灰色 + 提示"不限制扫描时间"
开关开启时：默认 60，可修改

### 架构设计

```mermaid
flowchart TB
    subgraph Frontend
        SP[SettingsPage] --> |saveAIConfig| API
        SP --> |timeoutEnabled/timeoutSeconds| AC[AIConfig]
    end

    subgraph Backend
        API --> |POST /api/scan| HS[handleScan]
        HS --> VSR[validateScanRequest]
        VSR --> LAR[loadAIRules]
        LAR --> RAA[runAIAnalysis]
        RAA --> |每文件完成| IP[增量持久化 SQLite]
        RAA --> |实时| SSE[SSE Progress]
        RAA --> CAP[collectAndPersist]
        CAP --> SR[ScanResult]
    end

    subgraph AI
        RAA --> |并发4 worker| AS[AnalyzeSections]
        RAA --> |分批100| TW[TriageWithRules]
    end
```

### 关键实现细节

1. **增量持久化**：`runAIAnalysis` 中每完成一个文件的 AI 分析，立即调用 `store.SaveScanRecord` 覆盖写入。最终 `collectAndPersist` 只做状态标记和评分计算，不再重复序列化。

2. **Context 取消**：`handleScan` 创建 `context.WithCancel(req.Context())`，传给所有下游调用（`AnalyzeSections`、`TriageWithRules`）。前端 AbortController 断开时自动取消。

3. **超时逻辑**：读取 `ScanRequest.TimeoutSeconds`，若 > 0，用 `context.WithTimeout` 包装。文件多时不自动超时（值为 0 跳过）。

4. **TTUI 正则验证**：AI 返回的 violations 只需：(a) 置信度 >= 0.5；(b) 行号在文件范围内；(c) 代码片段能在文件中找到。不再用 `regexp.Compile` 二次验证。

5. **SSE 进度增强**：`ProgressEvent` 增加 `currentFile`（当前正在分析的文件名）和 `aiStatus`（calling/parsing/success/failed），前端实时展示。

