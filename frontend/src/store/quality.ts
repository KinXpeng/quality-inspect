// 质量分析切片
import type { AppState } from './types'
import type { QualityReport, ImprovementItem } from '../types'
import * as api from '../services/api'

export interface QualitySlice {
  qualityReport: QualityReport | null
  improvements: ImprovementItem[]
  loadQualityReport: (scanId: string) => Promise<void>
}

export function createQualitySlice(
  set: (partial: Partial<AppState>) => void,
  _get: () => AppState
): QualitySlice {
  return {
    qualityReport: null,
    improvements: [],
    loadQualityReport: async (scanId) => {
      try {
        const [report, improvements] = await Promise.all([
          api.getQualityReport(scanId),
          api.getImprovements(scanId),
        ])
        set({ qualityReport: report, improvements })
      } catch { /* ignore */ }
    },
  }
}
