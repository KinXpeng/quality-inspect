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
