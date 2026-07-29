// 质量分析切片 — 质量报告和 AI 改进建议
import type { AppState } from './types'
import type { QualityReport, ImprovementItem } from '../types'
import * as api from '../services/api'

/** 质量分析切片接口 */
export interface QualitySlice {
  /** 质量分析报告 */
  qualityReport: QualityReport | null
  /** AI 改进建议列表 */
  improvements: ImprovementItem[]
  /** 并发加载指定扫描的质量报告和改进建议 */
  loadQualityReport: (scanId: string) => Promise<void>
}

/** 创建质量分析切片 */
export function createQualitySlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
  _get: () => AppState
): QualitySlice {
  return {
    qualityReport: null,
    improvements: [],
    loadQualityReport: async (scanId) => {
      try {
        // 并发请求报告和改进建议
        const [report, improvements] = await Promise.all([
          api.getQualityReport(scanId),
          api.getImprovements(scanId),
        ])
        set({ qualityReport: report, improvements })
      } catch { /* ignore */ }
    },
  }
}
