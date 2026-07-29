// 质量分析 API
import type { QualityReport, ImprovementItem } from '../../types'
import { request } from './core'

export async function getQualityReport(scanId: string): Promise<QualityReport> {
  return request(`/quality/report?scanId=${scanId}`)
}

export async function getImprovements(scanId: string): Promise<ImprovementItem[]> {
  return request(`/quality/improvements?scanId=${scanId}`)
}
