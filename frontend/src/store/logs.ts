// 扫描日志切片 — 扫描过程实时日志和进度展示
import type { AppState } from './types'

type LogLevel = 'info' | 'phase' | 'success' | 'warn'

/** 扫描日志切片接口 */
export interface LogsSlice {
  /** 扫描日志条目列表（保留最近 200 条） */
  scanLogs: Array<{ time: number; level: LogLevel; text: string }>
  /** 扫描进度（当前/总数/阶段描述） */
  scanProgress: { current: number; total: number; phase: string } | null
  /** 追加一条日志，自动裁剪超出的旧条目 */
  appendScanLog: (level: LogLevel, text: string) => void
  /** 更新扫描进度 */
  setScanProgress: (p: { current: number; total: number; phase: string } | null) => void
  /** 清空日志和进度 */
  clearScanLogs: () => void
}

/** 创建扫描日志切片 */
export function createLogsSlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
  _get: () => AppState
): LogsSlice {
  return {
    scanLogs: [],
    scanProgress: null,
    appendScanLog: (level, text) => {
      const entry = { time: Date.now(), level, text }
      // 保留最新 200 条，避免日志无限增长
      set(s => ({ scanLogs: [...s.scanLogs.slice(-200), entry] }))
    },
    setScanProgress: (p) => set({ scanProgress: p }),
    clearScanLogs: () => set({ scanLogs: [], scanProgress: null }),
  }
}
