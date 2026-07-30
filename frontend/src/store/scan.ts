// 扫描切片 — 扫描执行、结果和问题选择管理
import type { AppState } from './types'
import type { ScanResult, ScanIssue } from '../types'
import * as api from '../services/api'

/** 扫描切片接口 */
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
  /** 取消当前正在运行的扫描 */
  cancelScan: () => Promise<void>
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
  /** 处理 scan POST 的响应：识别 {cancelled: true} 这种特殊响应，
   *  防止被当成正常 scanResult 存进 store 导致 UI 渲染崩溃 */
  const handleScanResponse = (
    result: any,
  ): { scanResult: any; cancelled: boolean } => {
    if (result && typeof result === 'object' && result.cancelled === true) {
      return { scanResult: null, cancelled: true }
    }
    return { scanResult: result, cancelled: false }
  }

  return {
    scanResult: null,
    isScanning: false,
    scanError: '',
    scan: async (projectPath, ruleIds, profileId) => {
      set({ isScanning: true, scanResult: null, scanError: '' })
      try {
        const result = await api.scanProject({ projectPath, ruleIds, profileId })
        const { scanResult, cancelled } = handleScanResponse(result)
        if (cancelled) {
          // 取消响应：写入 scanError，不污染 scanResult
          set({ scanResult: null, isScanning: false, scanError: '扫描已取消' })
        } else {
          set({ scanResult, isScanning: false })
        }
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
        const { scanResult, cancelled } = handleScanResponse(result)
        if (cancelled) {
          set({ scanResult: null, isScanning: false, scanError: '扫描已取消' })
        } else {
          set({ scanResult, isScanning: false })
        }
      } catch (err) {
        const msg = err instanceof Error ? err.message : 'AI 扫描失败，请检查 AI 配置是否正确'
        console.error('[Quality Inspect] AI scan failed:', msg)
        set({ isScanning: false, scanError: msg })
      }
    },
    cancelScan: async () => {
      // 取消时一并清空 scanResult，避免残留导致进入"Scan complete"视图崩溃
      try {
        await api.cancelScan()
      } catch (err) {
        console.error('[Quality Inspect] Cancel scan failed:', err)
      }
      set({ isScanning: false, scanResult: null, scanError: '扫描已取消' })
    },
    clearScanError: () => set({ scanError: '' }),
    setScanError: (msg: string) => set({ scanError: msg }),
    selectedIssue: null,
    setSelectedIssue: (issue) => set({ selectedIssue: issue }),
  }
}
