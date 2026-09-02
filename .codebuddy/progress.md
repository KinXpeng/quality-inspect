# Progress: 扫描检测功能慢 + 500 错误 — 完整修复

## Session 2026-07-22

### 根因分析 ✅
- AI 扫描耗时 > 60s → server `WriteTimeout: 60s` 掐断连接 → 客户端收到 500
- AI 调用对 5xx 错误做了无效重试（500 不应该重试）
- 全局 800ms throttle 使并发 worker 退化为串行
- 全文件+全规则发送给 AI，prompt 过大且噪声多

### 修复内容 ✅

| 文件 | 修改 | 效果 |
|------|------|------|
| `backend/main.go:90` | **WriteTimeout 60s → 10min** | 解决 500 根因 |
| `backend/internal/ai/service.go` | 熔断器 + 智能重试 + BatchTriage + AnalyzeSections | 快速失败、减少调用 |
| `backend/internal/checker/scorer.go` | 新建智能评分引擎 | 精准选文件 |
| `backend/internal/api/router.go` | 三阶段流水线 + extractCodeSections | 代码片段替代全文件 |
| `backend/internal/models/types.go` | aiStatus/aiFiles/aiFailed | 前端可感知 AI 状态 |

### 验证 ✅
- Go build 成功
- 服务器正常启动响应
- API 契约不变（前端兼容）

## Session 2026-07-28：GitHub Actions 安装包后端缺失

### 调查中
- 本地运行及本地 Windows 打包正常。
- Actions 构建与发布成功，但安装后缺少 `resources/backend/qcheck-server.exe`。
- 正在核对工作流的 Go 构建命令、产物目录、Electron 资源复制配置及发布文件。

### 根因与修复 ✅
- 根因：Actions 使用显式输出名 `qcheck-server` 构建 Windows 后端，本地脚本则使用 `qcheck-server.exe`；安装包中后端名称与 Electron 运行时查找名称不一致。
- 已在 CI 矩阵增加 `backend_binary`：Windows 为 `qcheck-server.exe`，macOS 为 `qcheck-server`。
- Go 构建命令改为输出到 `${{ matrix.backend_binary }}`。
- 增加打包前源产物校验，以及 Windows 打包后 `resources/backend/qcheck-server.exe` 校验。
- `.github/workflows/build.yml` 静态检查无错误。
- 本地 Windows/macOS 构建脚本和 Electron 运行时路径均未修改；等待下一次 Actions 构建产物做最终安装验证。

## Session 2026-08-xx：Electron -> Tauri Rust 壳迁移

### 进行中
- 已创建 `master-rust` 分支。
- 已新增 `src-tauri/` Rust/Tauri 2 工程骨架，并开始把前端从 Electron API 迁移到统一桌面 API。
- Go 后端仍复用现有 HTTP 服务与数据库逻辑，不改业务功能。

### 发现的问题
- `cargo tauri` 在当前环境不可用，需要补安装 Tauri CLI 或用项目内脚本完成构建。
- `npm run build:frontend` 目前在本机触发 `esbuild` 的 `spawn EPERM`，属于环境限制，未能完成本地验证。
- 迁移 CI 的过程中，YAML 需要用文本校验而不是 JSON 解析；已识别并避免这种检查方式。

### 新进展
- 根 `package.json` 已去掉 Electron 作为默认打包路径，Tauri 成为主入口。
- `package-lock.json` 已重新生成，Electron 构建依赖不再是根依赖目标。
- `.github/workflows/build.yml` 已改为 Tauri bundle 方案，保留 Go 后端交叉编译。
- 修正 Tauri macOS/Linux 后端输出名和 Rust 跨平台路径拼接。
- Go backend、TypeScript、配置静态检查全部通过；仅当前沙箱缺少 `cargo tauri` 且 Vite 被 `spawn EPERM` 阻塞。
