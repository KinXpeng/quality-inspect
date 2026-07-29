// 历史记录切片 — 扫描历史的管理和回溯加载
import type { AppState } from './types'
import type { ScanHistory } from '../types'
import * as api from '../services/api'

/** 历史记录切片接口 */
export interface HistorySlice {
  /** 当前项目的历史记录列表 */
  history: ScanHistory[]
  /** 全部项目的历史记录 */
  allScanRecords: ScanHistory[]
  /** 加载当前项目的历史记录 */
  loadHistory: (projectPath: string) => Promise<void>
  /** 加载所有项目的全部历史记录 */
  loadAllScanRecords: () => Promise<void>
  /** 删除指定记录并刷新列表；删除的是当前 scanResult 时同步清空 */
  deleteScanRecord: (scanId: string) => Promise<void>
  /** 加载某次扫描的完整结果到 scanResult 并加载其质量报告 */
  loadScanRecord: (scanId: string) => Promise<void>
}

/** 创建历史记录切片 */
export function createHistorySlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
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
        // 删除后刷新当前项目历史
        const projectPath = get().project?.path || '/'
        const history = await api.getScanHistory(projectPath)
        set({ history })
        // 同步刷新全局记录
        try {
          const allRecords = await api.getAllScanRecords()
          set({ allScanRecords: allRecords })
        } catch { /* ignore */ }
        // 删除的是当前显示的扫描结果时清空相关数据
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
        // 加载历史记录时同时获取质量报告
        await get().loadQualityReport(scanId)
      } catch (err) {
        console.error('[Quality Inspect] Failed to load scan record:', err)
      }
    },
  }
}
