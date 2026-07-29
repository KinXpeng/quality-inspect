// 扫描 API
import type { ScanRequest, ScanResult } from '../../types'
import { request } from './core'

/** 对指定项目执行代码质量扫描 */
export async function scanProject(params: ScanRequest): Promise<ScanResult> {
  return request('/scan', { method: 'POST', body: JSON.stringify(params) })
}

/** 对指定项目执行 AI 增强代码质量扫描 */
export async function scanProjectAI(params: ScanRequest): Promise<ScanResult> {
  return request('/scan/ai', { method: 'POST', body: JSON.stringify(params) })
}
