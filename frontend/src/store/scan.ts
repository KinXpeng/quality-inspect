// 扫描切片 — 扫描执行、结果和问题选择管理
import type { AppState } from './types'
import type { ScanResult, ScanIssue } from '../types'
import * as api from '../services/api'

/** 扫描切片接口 */
export interface ScanSlice {
  /** 扫描结果 */
  scanResult: ScanResult | null
  /** 是否正在扫描中 */
  isScanning: boolean
  /** 扫描过程中的错误信息 */
  scanError: string
  /** 执行普通代码质量扫描 */
  scan: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  /** 执行 AI 增强扫描 */
  scanAI: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  /** 设置扫描错误 */
  setScanError: (msg: string) => void
  /** 清除扫描错误 */
  clearScanError: () => void
  /** 当前在右侧详情面板选中的代码问题 */
  selectedIssue: ScanIssue | null
  /** 设置选中的问题 */
  setSelectedIssue: (issue: ScanIssue | null) => void
}

/** 创建扫描切片 */
export function createScanSlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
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
