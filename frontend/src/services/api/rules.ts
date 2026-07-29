// 规则管理 API
import type { CheckRule, ParseMdRulesRequest, ParseMdRulesResponse } from '../../types'
import { request } from './core'

/** 获取内置的预定义检查规则列表 */
export async function getBuiltinRules(): Promise<CheckRule[]> {
  return request('/rules/builtin')
}

/** 解析 Markdown 文档中的编码规范为检查规则 */
export async function parseMdRules(params: ParseMdRulesRequest, signal?: AbortSignal): Promise<ParseMdRulesResponse> {
  return request('/rules/parse-md', { method: 'POST', body: JSON.stringify(params), signal })
}

/** AI 优化 Markdown 文档中解析出的检查规则 */
export async function optimizeMdRules(params: ParseMdRulesRequest, signal?: AbortSignal): Promise<ParseMdRulesResponse> {
  return request('/rules/optimize-md', { method: 'POST', body: JSON.stringify(params), signal })
}

/** 获取用户自定义的检查规则列表 */
export async function getCustomRules(): Promise<CheckRule[]> {
  return request('/rules/custom')
}

/** 删除指定 ID 的自定义规则 */
export async function deleteCustomRule(id: string): Promise<void> {
  return request(`/rules/custom/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

/** 更新已有规则的属性（如启用/禁用、严重程度等） */
export async function updateRule(rule: Partial<CheckRule> & { id: string }): Promise<void> {
  return request('/rules/update', { method: 'PUT', body: JSON.stringify(rule) })
}

/** 重命名规则文档，返回受影响的规则数量 */
export async function renameRuleDoc(oldName: string, newName: string): Promise<{ updated: number }> {
  return request('/rules/rename-doc', { method: 'POST', body: JSON.stringify({ oldName, newName }) })
}

/** 重置后端数据库到初始状态 */
export async function resetDatabase(): Promise<{ message: string }> {
  return request('/db/reset', { method: 'POST' })
}
