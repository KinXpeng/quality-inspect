# Task Plan: AI 扫描架构重构 — 更智能、更快速、更准确

## 目标

彻底重构 AI 扫描检测逻辑，解决三个核心问题：
- **慢** — 对 15-20 个文件逐个调用 AI
- **容易出错** — AI 不稳定时大量调用失败
- **不够准** — 全规则发给每个文件，上下文噪声大

## 新架构

```
Regex 预扫 → 智能评分 → AI 批量分诊(1 call) → AI 聚焦深析(N calls) → 智能合并
```

## 阶段

### Phase 1-5: 全部完成 ✅

### 修改的文件

| 文件 | 操作 | 关键内容 |
|------|------|----------|
| `backend/internal/checker/scorer.go` | **新建** | 智能文件评分（密度+严重度+多样性） |
| `backend/internal/ai/service.go` | **修改** | 熔断器 + BatchTriage + AnalyzeSections |
| `backend/internal/api/router.go` | **修改** | 三阶段流水线 + extractCodeSections + 代码片段截取 |
| `backend/internal/models/types.go` | **修改** | ScanResult 新增 aiStatus/aiFiles/aiFailed |

### 验证

- ✅ Go build 成功，零错误
- ✅ 前端 API 契约不变（新增字段向后兼容）

## Phase 6：排查 GitHub Actions 安装包后端缺失

**状态：complete ✅**

### 目标
- 对比本地与 CI 的 Go 构建产物名称、目录和目标平台
- 核对 Electron `extraResources` 与 Actions 上传产物的包含范围
- 修复 CI 安装后 `resources/backend/qcheck-server.exe` 缺失问题
- 验证修改不影响本地 Windows 和 macOS 打包

### 结果
- 根因是 Actions 为 Windows 显式输出了无 `.exe` 后缀的 `qcheck-server`。
- CI 矩阵现在按平台指定 `backend_binary`，Windows 与 Electron 运行时统一为 `qcheck-server.exe`。
- 增加打包前后两层文件存在性校验，缺失时 Actions 会直接失败，不再发布不可运行的安装包。
- macOS 两个架构继续输出 `qcheck-server`，本地 npm 构建脚本未改动。
- 工作流静态检查通过；最终安装验证需由下一次 Actions 构建完成。
