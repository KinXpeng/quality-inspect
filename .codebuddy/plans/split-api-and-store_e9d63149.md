---
name: split-api-and-store
overview: 将 `api.ts`（305 行）和 `store/index.ts`（370 行）按功能模块拆分为独立文件，同时保持对外接口完全向后兼容，不影响 11 个消费组件的功能。
todos:
  - id: split-api-core
    content: 创建 `services/api/core.ts`，抽取基础层：`getBaseUrl`、`BASE_URL`、`refreshApiBaseUrl`、`request`、`CancelError`
    status: completed
  - id: split-api-modules
    content: 创建 `services/api/` 下其余 8 个模块文件（`scan.ts`、`history.ts`、`rules.ts`、`project.ts`、`quality.ts`、`report.ts`、`profile.ts`、`fs.ts`、`ai.ts`），各自从 core 导入 `request`/`BASE_URL`
    status: completed
    dependencies:
      - split-api-core
  - id: split-api-index
    content: 创建 `services/api/index.ts` 作为 barrel 重导出所有函数和类型，删除旧 `api.ts` 文件
    status: completed
    dependencies:
      - split-api-modules
  - id: split-store-slices
    content: 创建 `store/` 下 8 个 Zustand 切片文件（`project.ts`、`rules.ts`、`scan.ts`、`quality.ts`、`profile.ts`、`history.ts`、`theme.ts`、`logs.ts`），每个切片定义独立接口和工厂函数
    status: completed
    dependencies:
      - split-api-index
  - id: split-store-index
    content: 重构 `store/index.ts`，组合所有切片为完整 `AppState` 并通过 `create` 导出 `useStore`
    status: completed
    dependencies:
      - split-store-slices
  - id: verify-build
    content: 运行 TypeScript 编译和构建验证，确保所有引用正常，功能无回归
    status: completed
    dependencies:
      - split-store-index
---

## 用户需求
将 `frontend/src/services/api.ts`（305 行）和 `frontend/src/store/index.ts`（370 行）两个大文件按功能模块拆分为独立的单文件模块，每个文件名使用单个单词，拆分后不得影响原有功能。

## 产品概览
对现有质量管理工具前端代码进行模块化重构。API 服务层按业务域拆分为 9 个独立模块，Zustand 状态管理按领域拆分为 8 个切片。所有现有 `import * as api` 和 `import { useStore }` 的调用方式完全保持不变，零功能影响。

## 核心要点
- **API 层拆分**：从 1 个 305 行的 `api.ts` 拆分为 `core.ts`、`scan.ts`、`rules.ts`、`project.ts`、`quality.ts`、`report.ts`、`profile.ts`、`fs.ts`、`ai.ts` 共 9 个模块文件 + 1 个聚合 `index.ts`，保留所有 6 个消费方的 `import * as api from '../../services/api'` 使用方式不变
- **Store 层拆分**：从 1 个 370 行的 `index.ts` 拆分为 `project.ts`、`rules.ts`、`scan.ts`、`quality.ts`、`profile.ts`、`history.ts`、`theme.ts`、`logs.ts` 共 8 个 Zustand 切片文件 + 1 个组合 `index.ts`，保留所有 11 个消费方的 `import { useStore } from '.../store'` 使用方式不变
- **类型导出保持**：`FsEntry`、`FsListResponse`、`CodeLine` 等类型通过 barrel 重导出保持可用


## 技术栈
- 语言：TypeScript
- 状态管理：Zustand（`create`）
- 现有模式：函数式 API 模块 + Zustand `create<AppState>` 单文件

## 实现方案

### API 层拆分策略
将 `api.ts` 按现有注释分区拆分为独立模块。每个子模块内部 `import { request, BASE_URL } from './core'` 引用基础层能力，通过 `services/api/index.ts` 做 barrel 聚合重导出，对外完全透明。

**模块依赖关系**：
```
core.ts          ← 基础层：getBaseUrl, BASE_URL, refreshApiBaseUrl, request, CancelError
scan.ts          ← 依赖 core.request
history.ts       ← 依赖 core.request
rules.ts         ← 依赖 core.request
project.ts       ← 依赖 core.request
quality.ts       ← 依赖 core.request
report.ts        ← 依赖 core.BASE_URL（直接使用 fetch + BASE_URL）
profile.ts       ← 依赖 core.request
fs.ts            ← 依赖 core.request，包含 FsEntry/FsListResponse/CodeLine 类型
ai.ts            ← 依赖 core.request
index.ts         ← 聚合所有模块的 barrel export
```

### Store 层拆分策略
采用 Zustand 原生切片（Slice）模式。每个切片文件导出一个工厂函数 `createXxxSlice(set, get)`，返回该域的状态 + 方法。`index.ts` 将所有切片合并后传入 `create<AppState>()`。

**切片间交叉引用**：通过 `get()` 和 `set()` 的全局能力自然支持。例如 `setProject` 中需清空 `scanResult`/`qualityReport` 等跨切片字段，由于 Zustand 的 `set` 可操作完整状态树，无需额外依赖注入。

**类型组织**：每个切片文件定义自身的接口（如 `ProjectSlice`），`index.ts` 中组合为 `AppState = ProjectSlice & RulesSlice & ScanSlice & ...`。

### 关键设计决定
- **保持 import * as api 兼容**：`index.ts` 必须使用 `export { ... } from './xxx'` 方式重导出所有函数和类型，确保 namespace import 正常工作
- **避免循环依赖**：所有子模块只依赖 `./core`，互相之间无依赖；store 切片只依赖 `../services/api` 和 `../../types`
- **单一职责**：每个文件只包含一个业务域的逻辑，行数控制在 15-60 行之间

## 执行细节
- **向后兼容**：原有 `api.ts` 和 `store/index.ts` 文件保留到确认拆分无误后删除。拆分后的 `index.ts` 作为新的 barrel 入口
- **构建验证**：拆分完成后运行 `npm run build`（或项目的编译命令）确保 TypeScript 编译通过
- **类型重导出**：`fs.ts` 中的 `FsEntry`、`FsListResponse`、`CodeLine` 类型必须在 `index.ts` 中重导出，以满足 `ProjectPage.tsx` 的 `import type { FsEntry, FsListResponse }` 需求

