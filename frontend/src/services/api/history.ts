// 历史记录 API
import type { ScanHistory, ScanResult } from '../../types'
import { request } from './core'

/** 获取指定项目的扫描历史记录列表 */
export async function getScanHistory(projectPath: string): Promise<ScanHistory[]> {
  return request(`/history?projectPath=${encodeURIComponent(projectPath)}`)
}

/** 根据扫描 ID 获取单次扫描的详细结果 */
export async function getScanRecord(scanId: string): Promise<ScanResult> {
  return request(`/scan/record?id=${scanId}`)
}

/** 删除指定扫描 ID 的历史记录 */
export async function deleteScanRecord(scanId: string): Promise<void> {
  return request(`/scan/record?id=${scanId}`, { method: 'DELETE' })
}

/** 获取所有项目的全部扫描记录 */
export async function getAllScanRecords(): Promise<ScanHistory[]> {
  return request('/scan/records')
}
