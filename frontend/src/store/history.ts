// 历史记录切片
import type { AppState } from './types'
import type { ScanHistory } from '../types'
import * as api from '../services/api'

export interface HistorySlice {
  history: ScanHistory[]
  allScanRecords: ScanHistory[]
  loadHistory: (projectPath: string) => Promise<void>
  loadAllScanRecords: () => Promise<void>
  deleteScanRecord: (scanId: string) => Promise<void>
  loadScanRecord: (scanId: string) => Promise<void>
}

export function createHistorySlice(
  set: (partial: Partial<AppState>) => void,
  get: () => AppState
): HistorySlice {
  return {
    history: [],
    allScanRecords: [],
    loadHistory: async (projectPath) => {
      try {
        const history = await api.getScanHistory(projectPath)
        set({ history })
      } catch { /* ignore */ }
    },
    loadAllScanRecords: async () => {
      try {
        const records = await api.getAllScanRecords()
        set({ allScanRecords: records })
      } catch { /* ignore */ }
    },
    deleteScanRecord: async (scanId) => {
      try {
        await api.deleteScanRecord(scanId)
        const projectPath = get().project?.path || '/'
        const history = await api.getScanHistory(projectPath)
        set({ history })
        try {
          const allRecords = await api.getAllScanRecords()
          set({ allScanRecords: allRecords })
        } catch { /* ignore */ }
        if (get().scanResult?.id === scanId) {
          set({ scanResult: null, qualityReport: null, improvements: [] })
        }
      } catch (err) {
        console.error('[Quality Inspect] Failed to delete scan record:', err)
      }
    },
    loadScanRecord: async (scanId) => {
      try {
        const result = await api.getScanRecord(scanId)
        set({ scanResult: result })
        await get().loadQualityReport(scanId)
      } catch (err) {
        console.error('[Quality Inspect] Failed to load scan record:', err)
      }
    },
  }
}
