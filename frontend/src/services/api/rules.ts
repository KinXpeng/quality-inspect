// 规则管理 API
import type { CheckRule, ParseMdRulesRequest, ParseMdRulesResponse } from '../../types'
import { request } from './core'

export async function getBuiltinRules(): Promise<CheckRule[]> {
  return request('/rules/builtin')
}

export async function parseMdRules(params: ParseMdRulesRequest, signal?: AbortSignal): Promise<ParseMdRulesResponse> {
  return request('/rules/parse-md', { method: 'POST', body: JSON.stringify(params), signal })
}

export async function optimizeMdRules(params: ParseMdRulesRequest, signal?: AbortSignal): Promise<ParseMdRulesResponse> {
  return request('/rules/optimize-md', { method: 'POST', body: JSON.stringify(params), signal })
}

export async function getCustomRules(): Promise<CheckRule[]> {
  return request('/rules/custom')
}

export async function deleteCustomRule(id: string): Promise<void> {
  return request(`/rules/custom/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export async function updateRule(rule: Partial<CheckRule> & { id: string }): Promise<void> {
  return request('/rules/update', { method: 'PUT', body: JSON.stringify(rule) })
}

export async function renameRuleDoc(oldName: string, newName: string): Promise<{ updated: number }> {
  return request('/rules/rename-doc', { method: 'POST', body: JSON.stringify({ oldName, newName }) })
}

export async function resetDatabase(): Promise<{ message: string }> {
  return request('/db/reset', { method: 'POST' })
}
