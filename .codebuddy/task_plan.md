# Task Plan: Electron -> Tauri Rust 桌面壳迁移

## 目标
在不改变现有 React/Vite 前端、Go 扫描服务和用户功能的前提下，用 Rust/Tauri 2 替换 Electron，减少桌面运行时和安装包体积；所有改动只进入 `master-rust` 分支。

## 阶段

### Phase 1：仓库摸底
**状态：complete ✅**
- React/Vite 前端，Go HTTP 后端。
- Electron 仅负责窗口、目录选择、后端子进程、端口发现和生产加载。
- Go 已支持 `-serve -frontend-dir`、端口 fallback、`QUALITY_INSPECT_DATA_DIR`。

### Phase 2：Tauri 迁移设计
**状态：complete ✅**
- 使用 Tauri 2 core + dialog plugin。
- Rust 启动 Go 后端并让 Go 托管 `frontend/dist`，WebView 加载本地 HTTP，保持 API 同源和现有前端路由。
- Rust command 覆盖目录选择、窗口控制、版本、后端端口；事件覆盖端口变化和后端错误。

### Phase 3：实现
**状态：complete ✅**
- 已新建 `src-tauri` Rust 工程与 Tauri 配置。
- 已将前端主要 Electron API 改为 Tauri/浏览器兼容适配。
- 已将新分支默认脚本切到 Tauri；Electron 脚本保留为 `electron:legacy:*` 回退入口。
- 根 lockfile、默认依赖和 CI 已从 Electron 路线切换到 Tauri。
- Go Tauri 构建脚本已改为按宿主平台输出正确文件名。
- Rust 路径已改为跨平台 `PathBuf` 拼接。

### Phase 4：验证
**状态：complete ✅（本地桌面包除外）**
- ✅ 前端 TypeScript 检查通过（`npx tsc -p frontend/tsconfig.json --noEmit`）。
- ⚠️ Vite build 在当前沙箱环境被 `esbuild spawn EPERM` 阻塞。
- ⚠️ Rust `cargo check` 因当前机器缺少可用 crates TLS/`cargo tauri` CLI 未完成。
- ✅ Go Tauri backend build 已通过。
- ✅ Tauri/根配置 JSON 语法、CI 关键字段和 `git diff --check` 通过。
- ✅ `master-rust` 分支已确认，`master` 未切换或改写。

## 设计决策
- 不迁移 Go 业务到 Rust：这是高风险且不会减少主要体积，Tauri sidecar 复用现有后端即可。
- 不把前端改成 Tauri IPC API：扫描接口继续 HTTP，只有原生能力替换。
- 生产模式由 Rust 启动 Go；Go 负责静态前端服务，前端仍通过端口探测获得 API 地址。

## 错误记录
暂无。
