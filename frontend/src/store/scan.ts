// 扫描切片
import type { AppState } from './types'
import type { ScanResult, ScanIssue } from '../types'
import * as api from '../services/api'

export interface ScanSlice {
  scanResult: ScanResult | null
  isScanning: boolean
  scanError: string
  scan: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  scanAI: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  setScanError: (msg: string) => void
  clearScanError: () => void
  selectedIssue: ScanIssue | null
  setSelectedIssue: (issue: ScanIssue | null) => void
}

export function createScanSlice(
  set: (partial: Partial<AppState>) => void,
  _get: () => AppState
): ScanSlice {
  return {
    scanResult: null,
    isScanning: false,
    scanError: '',
    scan: async (projectPath, ruleIds, profileId) => {
      set({ isScanning: true, scanResult: null, scanError: '' })
      try {
        const result = await api.scanProject({ projectPath, ruleIds, profileId })
        set({ scanResult: result, isScanning: false })
      } catch (err) {
        const msg = err instanceof Error ? err.message : '扫描失败，请检查项目路径和后端服务是否正常运行'
        console.error('[Quality Inspect] Scan failed:', msg)
        set({ isScanning: false, scanError: msg })
      }
    },
    scanAI: async (projectPath, ruleIds, profileId) => {
      set({ isScanning: true, scanResult: null, scanError: '' })
      try {
        const result = await api.scanProjectAI({ projectPath, ruleIds, profileId })
        set({ scanResult: result, isScanning: false })
      } catch (err) {
        const msg = err instanceof Error ? err.message : 'AI 扫描失败，请检查 AI 配置是否正确'
        console.error('[Quality Inspect] AI scan failed:', msg)
        set({ isScanning: false, scanError: msg })
      }
    },
    clearScanError: () => set({ scanError: '' }),
    setScanError: (msg: string) => set({ scanError: msg }),
    selectedIssue: null,
    setSelectedIssue: (issue) => set({ selectedIssue: issue }),
  }
}
