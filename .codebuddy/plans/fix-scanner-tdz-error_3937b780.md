---
name: fix-scanner-tdz-error
overview: 修复点击开始扫描后页面空白、控制台报 "Cannot access 'projectType' before initialization" 的 TDZ 错误。原因：ScannerPage.tsx 新增的预选用 useEffect 依赖数组中引用了 projectType，但其 const 声明在 useEffect 之后。同步抽取 matchesProjectType 公共函数，避免后续类似错误。
todos:
  - id: extract-matches-project-type
    content: 在 ScannerPage.tsx 顶部新增模块级 helper matchesProjectType(rule, projectType)
    status: completed
  - id: hoist-project-type
    content: 把 const projectType = project?.projectType ?? 'unknown' 上移到所有 useEffect 之前
    status: completed
  - id: refactor-preselect-effect
    content: 预选用 useEffect 改用 matchesProjectType，依赖数组保持 [projectType, builtinRules.length, customRules.length]
    status: completed
    dependencies:
      - extract-matches-project-type
      - hoist-project-type
  - id: refactor-enabled-count
    content: enabledRulesCount useMemo 改用 matchesProjectType 复用
    status: completed
    dependencies:
      - extract-matches-project-type
  - id: verify-tsc
    content: 运行 tsc --noEmit 验证无类型错误，read_lints 确认无 ESLint 报错
    status: completed
    dependencies:
      - refactor-preselect-effect
      - refactor-enabled-count
---

## 反馈
用户点击"开始扫描"按钮跳转到扫描检测页时，页面渲染空白。浏览器控制台报错：
```
Uncaught ReferenceError: Cannot access 'projectType' before initialization
  at ScannerPage (ScannerPage.tsx:208:7)
```

## 根因
上一轮新增的"自动预选已启用规则" useEffect 中，`projectType` 出现在依赖数组（208 行），但 `const projectType = project?.projectType ?? 'unknown'` 在 211 行才声明，触发了 TDZ 错误，导致整个组件渲染失败、页面空白。

## 修复目标
- 把 `const projectType` 上移到 useEffect 之前，解除 TDZ
- 抽取项目类型过滤逻辑为模块级 `matchesProjectType` 辅助函数，DRY useEffect 与 enabledRulesCount useMemo 中的重复代码
- 验证整页恢复正常渲染


## 技术方案

### 单文件改动
仅修改 `frontend/src/components/scanner/ScannerPage.tsx`

### 改动 1：模块级 helper（DRY）
在 `CheckRule` 导入之后、组件定义之前，新增：
```ts
function matchesProjectType(rule: CheckRule, projectType: string): boolean {
  if (projectType === 'frontend') {
    return rule.projectType === 'frontend' || rule.projectType === 'backend'
        || rule.projectType === 'fullstack' || rule.projectType === 'unknown'
  }
  if (projectType === 'backend') {
    return rule.projectType === 'backend' || rule.projectType === 'fullstack'
        || rule.projectType === 'unknown'
  }
  return true
}
```

### 改动 2：声明顺序调整
把 `const projectType = project?.projectType ?? 'unknown'` 从 211 行上移到所有 useEffect 调用之前（即 189 行附近），保证依赖数组能安全求值。

### 改动 3：useEffect 内联重构
预选用 useEffect 的过滤回调改成 `.filter(r => r.enabled && matchesProjectType(r, projectType))`，依赖数组保持 `[projectType, builtinRules.length, customRules.length]`。

### 改动 4：enabledRulesCount useMemo 同步重构
useMemo 内部同样替换为 helper，保持两处逻辑一致。

## 其他排查结论（无需修改）
- `frontend/src/store/rules.ts` 的 `toggleRule` 持久化逻辑（乐观更新 + 失败回滚）正确
- 后端 `UpdateRule` + `SeedBuiltinRules` UPSERT 改动已通过 `go build` + `go vet`
- `enabledRulesCount` useMemo（312-325 行）位置在 `projectType` 声明之后，本身无 TDZ 风险，仅作为重构受益方
- `api.updateRule({ id, enabled })` 调用格式与后端 `UpdateRule` 字段白名单（enabled/severity/category）匹配
- `api.core.ts` 的 `request` 函数 PUT 方法支持正常（已使用 `JSON.stringify` + `Content-Type: application/json`）

## 性能 / 可靠性
- 抽取 helper 不引入额外开销，仅减少 8 行重复代码
- 上移 `const projectType` 声明 0 性能影响，仅修复 TDZ
- 重构后 useEffect 依赖数组稳定不变（`[projectType, builtinRules.length, customRules.length]`），不会引入额外重渲染

