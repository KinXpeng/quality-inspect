// 扫描 API
import type { ScanRequest, ScanResult } from '../../types'
import { request } from './core'

export async function scanProject(params: ScanRequest): Promise<ScanResult> {
  return request('/scan', { method: 'POST', body: JSON.stringify(params) })
}

export async function scanProjectAI(params: ScanRequest): Promise<ScanResult> {
  return request('/scan/ai', { method: 'POST', body: JSON.stringify(params) })
}
