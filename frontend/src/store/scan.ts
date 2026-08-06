// 扫描切片 — 扫描执行、结果和问题选择管理
//
// 设计要点：
// - scan/scanAI 在执行前检查 isScanning，如有进行中的扫描则拒绝并提示
// - 扫描开始时启动 SSE 日志流（由 logs slice 提供），
//   扫描结束（成功/失败/取消）时停止 SSE 流
// - 这样即使用户切换菜单离开扫描页面，后端进度事件也能持续更新 store，
//   切回扫描页时看到完整实时日志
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
  get: () => AppState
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

  /**
   * 启动扫描前的通用前置检查：防止重复触发。
   * 若已有进行中的扫描，写入错误消息并返回 false，调用方应中止。
   */
  const guardDuplicateScan = (): boolean => {
    const state = get()
    if (state.isScanning) {
      set({
        scanError:
          '已有项目正在进行扫描。请等待当前扫描完成或点击取消后，再开始新的扫描。',
      })
      return false
    }
    return true
  }

  return {
    scanResult: null,
    isScanning: false,
    scanError: '',
    scan: async (projectPath, ruleIds, profileId) => {
      // 防止重复触发扫描
      if (!guardDuplicateScan()) return

      set({ isScanning: true, scanResult: null, scanError: '' })
      // 启动 SSE 日志订阅（在 isScanning 变 true 之后立即订阅，确保后端发送的
      // phase/ai-start 等早期事件也能被前端捕获）
      get().startScanLogStream()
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
        // 扫描异常（不会收到 complete 事件）：立即关闭 SSE，避免连接泄漏
        get().stopScanLogStream()
      }
      // 正常完成（成功或取消）不在这里关闭 SSE：
      // - 成功：后端 publish 的 complete 事件会让 logs.ts 收到后自动延迟关闭
      // - 取消：cancelScan() 内部已立即关闭
      // 避免过早关闭导致末尾 complete 收尾日志丢失。
    },
    scanAI: async (projectPath, ruleIds, profileId) => {
      // 防止重复触发扫描
      if (!guardDuplicateScan()) return

      set({ isScanning: true, scanResult: null, scanError: '' })
      get().startScanLogStream()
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
        // 扫描异常（不会收到 complete 事件）：立即关闭 SSE，避免连接泄漏
        get().stopScanLogStream()
      }
      // 正常完成（成功或取消）不在这里关闭 SSE（同上说明）。
    },
    cancelScan: async () => {
      // 取消时一并清空 scanResult，避免残留导致进入"Scan complete"视图崩溃
      try {
        await api.cancelScan()
      } catch (err) {
        console.error('[Quality Inspect] Cancel scan failed:', err)
      }
      // 关闭 SSE 订阅
      get().stopScanLogStream()
      set({ isScanning: false, scanResult: null, scanError: '扫描已取消' })
    },
    clearScanError: () => set({ scanError: '' }),
    setScanError: (msg: string) => set({ scanError: msg }),
    selectedIssue: null,
    setSelectedIssue: (issue) => set({ selectedIssue: issue }),
  }
}