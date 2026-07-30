---
name: fix-rule-toggle-persistence
overview: 修复规则管理页启用规则后，扫描页规则数仍为 0 的 Bug。涉及后端启动时强制重置 enabled、后端 update API 空实现、前端 toggleRule 未持久化、ScannerPage 未预选已启用规则 4 个问题。
todos:
  - id: fix-backend-persist
    content: 调整 backend/internal/store/rules.go 的 SeedBuiltinRules 为不覆盖 enabled 的 UPSERT，并新增 UpdateRule 方法；同步去掉 backend/internal/api/router.go 的 ResetAllRulesEnabled(false) 调用，实现 backend/internal/api/rules.go 的 handleUpdateRule 真实落库
    status: completed
  - id: fix-frontend-toggle
    content: 在 frontend/src/store/rules.ts 修改 toggleRule，本地更新后调用 api.updateRule({id, enabled})；批量切换走并发 Promise.all + 失败统一回滚快照
    status: completed
    dependencies:
      - fix-backend-persist
  - id: scanner-preselect
    content: 在 frontend/src/components/scanner/ScannerPage.tsx 增加 useEffect，监听 builtinRules/customRules/projectType 变化，自动将 enabled=true 且匹配当前项目类型的规则 ID 加入 selectedRuleIds，并补充"已启用 M 条"统计显示
    status: completed
    dependencies:
      - fix-frontend-toggle
  - id: verify-build
    content: 运行 go build ./...、go vet ./...、前端 npm run lint 验证整体编译与 Lint 通过
    status: completed
    dependencies:
      - scanner-preselect
---

## 用户反馈
用户反馈：在规则管理页启用规则（如代码规范 3/11、安全 20/20、性能 3/10 等）后，切到扫描检测页时，"0 内置 · 共 0 条"，已启用的规则没有反映到扫描页，且后端重启或刷新页面后用户的所有启用选择都丢失。

## Bug 根因（4 个连锁 Bug）
1. **前端 toggleRule 未持久化**：`frontend/src/store/rules.ts` 切换 `enabled` 仅更新 zustand store，未调用任何后端 API
2. **后端 handleUpdateRule 是空壳**：`backend/internal/api/rules.go` 解析请求后直接返回 success，未实际更新 SQLite
3. **后端每次启动强制重置所有规则 enabled=false**：`backend/internal/api/router.go` 在 `SeedBuiltinRules` 后立刻调用 `ResetAllRulesEnabled(false)`，**`builtin.go` 中所有 67 条规则默认 `Enabled: false`**，组合效果即"每次启动/重启都把用户的辛苦配置清零"
4. **ScannerPage 不预选已启用规则**：`selectedRuleIds` 是 ScannerPage 内 useState，离开页面再回来会清空，顶部统计基于它计算（=0）

## 核心修复目标
- 用户的"启用"操作持久化到后端 SQLite，重启/刷新不丢失
- 扫描页进入时自动预选已启用规则，规则数量正确反映
- 不破坏已有用户的自定义启用状态
- 保持 opt-in 默认值（首次安装仍 disabled，需手动开启），不强制重置


## 后端修复（Go + SQLite）
1. **`backend/internal/store/rules.go`** —— 调整 `SeedBuiltinRules` SQL 为 UPSERT，**仅同步定义字段（name/category/severity/pattern 等）保留 `enabled` 状态**；新增 `UpdateRule(id string, fields map[string]any) error` 方法，支持更新 `enabled`/`severity`/`category`
2. **`backend/internal/api/router.go`** —— 去掉 `s.ResetAllRulesEnabled(false)` 调用；`SeedBuiltinRules` 保留，确保新规则按 builtin.go 默认值插入
3. **`backend/internal/api/rules.go`** —— 实现 `handleUpdateRule`：解析 body → 调用 `store.UpdateRule` → 返回成功/失败详情

## 前端修复（React + zustand）
1. **`frontend/src/store/rules.ts`** —— `toggleRule` 在本地 set 后调用 `api.updateRule({id, enabled: newEnabled})`，失败时回滚本地 state；批量切换（Category 头部"全部启用/全部禁用"）需要扩展 API 或循环调用（先用循环，可优化为批量端点）
2. **`frontend/src/components/scanner/ScannerPage.tsx`** —— 进入时 `useEffect` 监听 `builtinRules`/`customRules`/项目类型变化，**自动初始化 `selectedRuleIds = new Set(enabledRules.map(r=>r.id).filter(r=>matchesProjectType))`**；并增加"统计：已启用 M 条，本次已选 N 条"提示

## 性能 / 可靠性
- 单条 `updateRule` 调用走异步，不阻塞 UI（toggleRule 不 await，但失败要回滚）
- 批量切换（"全部启用"按钮触发 N 次 API）需要做并发控制 —— 改用 `Promise.all` 并发请求，失败时统一回滚到初始快照
- SeedBuiltinRules UPSERT 是 O(n) 启动时一次性，开销可忽略

## 安全 / 数据完整性
- `UpdateRule` 仅允许更新 `enabled`/`severity`/`category` 三个字段（白名单），避免被改 ID 等关键字段
- builtin 规则的 `enabled` 字段保留用户设置，不被 SeedBuiltinRules 覆盖
- 已有数据库的 `enabled` 状态被尊重，不会被强制 reset
	
