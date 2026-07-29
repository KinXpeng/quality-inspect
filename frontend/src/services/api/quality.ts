// 质量分析 API
import type { QualityReport, ImprovementItem } from '../../types'
import { request } from './core'

/** 获取指定扫描的质量分析报告（含评分和各项指标） */
export async function getQualityReport(scanId: string): Promise<QualityReport> {
  return request(`/quality/report?scanId=${scanId}`)
}

/** 获取指定扫描的改进建议列表 */
export async function getImprovements(scanId: string): Promise<ImprovementItem[]> {
  return request(`/quality/improvements?scanId=${scanId}`)
}
