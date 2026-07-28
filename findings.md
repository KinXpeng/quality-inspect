# Findings: 扫描检测功能慢 + 500 错误调查

## 1. 扫描流程架构

```
handleScan (router.go:625)
  ├── 加载 AI 配置 (多 provider 支持)
  ├── 加载规则 (内置 + 自定义)
  ├── scanner.ScanFiles() — 文件发现
  ├── checker.Engine.RunChecks() — 正则预筛
  │   └── 对每个文件逐行匹配 regex pattern
  ├── 选择 top 15-20 个问题最多的文件
  ├── [并发] AI 审查 (max 3 workers)
  │   ├── 构建 system prompt (所有文件复用)
  │   ├── throttle: 800ms 最小间隔
  │   ├── 每文件: 读取代码 → AI API 调用 (90s timeout)
  │   └── 解析 AI 返回的 violations
  └── 合并结果 → 返回 JSON
```

## 2. 慢的根本原因

### 2.1 AI API 调用固有延迟
- **每文件 AI 调用**: 每个问题文件都需要一次独立的 AI API 请求
- **限流间隔**: 800ms throttle 确保不触发 rate limit
- **并发限制**: 仅 3 个 worker 并发 → 15 个文件至少 5 轮
- **AI 响应时间**: 每次 AI 调用需 5-30 秒（取决于模型和代码量）
- **最乐观计算**: 15 文件/(3 worker) × (5s AI + 0.8s throttle) ≈ 30s

### 2.2 重试机制加剧延迟（关键问题）
`callAPIWithContext` (ai/service.go:612) 的重试逻辑:
```go
maxRetries := 3  // 实际执行 4 次 (attempt 0,1,2,3)
backoffs := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second}
```
- **5xx 错误自动重试**: 每次 5xx 都会等 backoff 后重试
- **最坏情况下每文件耗时**: 60s (HTTP timeout) × 4 + 2s + 4s + 8s = 254s
- **但 context timeout 90s 限制了上限**

### 2.3 HTTP Client Timeout
```go
client: &http.Client{Timeout: 60 * time.Second}
```
- 单次 HTTP 请求最多等 60 秒才超时
- AI 推理模型可能需要更长时间

## 3. 500 错误的根因分析

### 3.1 AI Provider 返回 5xx（最可能原因）
`callAPIWithContext` 中:
```go
if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
    // 重试最多 3 次，每次等 backoff
    // 全部失败后返回错误: "API 限流/服务错误（HTTP 503）：..."
}
```

**问题**: 当 AI provider 持续返回 500/503:
1. 每个文件重试 4 次 × 3 provider ≈ 大量等待
2. 所有 AI 调用失败 → 只返回 regex 基- 用户体验：等了 2-3 分钟，只看到很少的结果

### 3.2 但 scan endpoint 本身不应 500
`handleScan` 有 panic recovery + goroutine 级错误处理，不会因为单个文件失败就 500。

**用户可能看到的"500"来源**:
- AI provider 的 500 错误被包装在中文消息中显示
- 前端可能因为超时或空结果显示错误
- 如果所有 provider 都不可用，scan 仍会返回结果但可能为空

### 3.3 潜在 panic 风险点
- `extractStreamContent` (ai/service.go:749): 响应体过大（10MB buffer）可能 OOM
- goroutine panic 已 recover，结果发到 channel
- `defer close(results)` 位置: 在 for 循环前 defer，循环后才真正 close，安全

### 3.4 Server 级别的 WriteTimeout
```go
WriteTimeout: 60 * time.Second  // main.go:90
```
**这是一个重要发现！** HTTP 响应写超时只有 60 秒。如果整个扫描（包括 AI 调用）超过 60 秒才开始写响应，服务器会断开连接，导致客户端收到 500/连接错误。

但实际上扫描是同步的：先完成所有 AI 调用，然后 `writeJSON(w, http.StatusOK, result)` 一次性写入。如果扫描总耗时 > 60s，WriteTimeout 不会触发（因为还没开始写）。但 WriteTimeout 是从请求开始到响应写完的总时间... 不对，Go 的 `http.Server.WriteTimeout` 是从请求头读取完成到响应写入完成的时间。

## 4. 已实施修复 (2026-07-22)

### 4.1 ai/service.go — 熔断器 + 智能重试
- **熔断器**: Service 结构体新增 circuit breaker 状态。连续 3 次失败 → 熔断 30s，期间所有调用快速失败（不走网络）
- **重试分类**: `isRetryableStatus()` 函数区分可重试（429/502/503/504）和不可重试（500/400/401/403/404）
- **重试次数**: 从 4 次（0-3）降为 3 次（0-2），backoff 为 2s/4s
- **HTTP 超时**: 60s → 30s；新增连接超时 10s、TLS 握手超时 10s、响应头超时 30s

### 4.2 api/router.go — 快速失败 + 去除全局限流瓶颈
- **快速失败**: `maxConsecutiveAIFailures = 3`，连续 3 个文件 AI 调用失败后跳过剩余文件
- **去除全局限流**: 之前的 `apiMu sync.Mutex` + 800ms throttle 在所有 goroutine 间互斥，让 3 worker 并发退化串行。改为 per-provider 500ms throttle
- **熔断器检查**: 每个 provider 调用前检查 `CircuitOpen()`，已熔断则跳过
- **并发提升**: 3 → 4 workers
- **AI 状态追踪**: 收集 `aiFilesDone`、`aiFilesFailed`，计算 `aiStatus`

### 4.3 models/types.go — 响应增加 AI 状态
- `AIStatus`: "success" | "partial" | "unavailable"
- `AIFiles`: AI 成功审查的文件数
- `AIFailed`: AI 失败的文件数

### 4.4 架构保障
- **正则基线始终返回**：不管 AI 成功/失败/熔断，regex 扫描结果始终在 `issues` 中
- **AI 是增强层**：AI 失败只是没有增强结果，不影响基础扫描
- **前端可感知**：通过 `aiStatus` 字段，前端可以显示"AI 分析部分可用"等提示

## 5. GitHub Actions 安装包后端缺失调查（2026-07-28）

### 已确认现象
- 本地开发和本地打包均正常。
- GitHub Actions 能成功完成打包并发布安装包。
- 安装 CI 产物后，Electron 在 `resources/backend/qcheck-server.exe` 查找后端，但文件不存在。
- 说明前端/Electron 安装成功，问题集中在 CI 生成或复制 `dist-backend` 产物的阶段，而不是应用运行时路径拼接本身。
- 仓库仅有一个 Actions 工作流：`.github/workflows/build.yml`，CI 差异应集中在该文件。

### 根因定位
- 本地 Windows 脚本明确执行 `go build -o ../dist-backend/qcheck-server.exe .`，因此安装包中存在 `.exe`。
- Actions 却统一执行 `go build -o ../dist-backend/qcheck-server .`，即使 `GOOS=windows`，显式 `-o` 指定文件名时也不会可靠地替开发者补上 `.exe`。
- 因此 CI 的 Windows 安装包实际复制的是 `resources/backend/qcheck-server`，而 Electron 运行时查找 `resources/backend/qcheck-server.exe`，两者文件名不一致。
- Actions 第 89 行“Go 在 Windows 上自动追加 `.exe` 后缀”的注释假设错误；这也解释了为什么本地包正常而 GitHub 包安装后失败。
- `electron/main.cjs` 在生产环境 Windows 明确查找 `resources/backend/qcheck-server.exe`，与截图路径完全一致，运行时逻辑正确。
- `dist-backend/` 被 `.gitignore` 忽略，因此 CI 必须在每次构建中生成名称完全正确的后端文件，不能依赖仓库内已有产物。
- Go 官方 `cmd/go` 文档确认：Windows `.exe` 自动追加属于默认命名行为；一旦使用 `-o <明确文件名>`，输出会写入指定文件名。因此 Actions 的 `-o ../dist-backend/qcheck-server` 不应依赖自动补后缀。
