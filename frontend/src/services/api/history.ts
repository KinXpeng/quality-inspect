// 历史记录 API
import type { ScanHistory, ScanResult } from '../../types'
import { request } from './core'

export async function getScanHistory(projectPath: string): Promise<ScanHistory[]> {
  return request(`/history?projectPath=${encodeURIComponent(projectPath)}`)
}

export async function getScanRecord(scanId: string): Promise<ScanResult> {
  return request(`/scan/record?id=${scanId}`)
}

export async function deleteScanRecord(scanId: string): Promise<void> {
  return request(`/scan/record?id=${scanId}`, { method: 'DELETE' })
}

export async function getAllScanRecords(): Promise<ScanHistory[]> {
  return request('/scan/records')
}
