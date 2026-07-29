// 扫描日志切片
import type { AppState } from './types'

type LogLevel = 'info' | 'phase' | 'success' | 'warn'

export interface LogsSlice {
  scanLogs: Array<{ time: number; level: LogLevel; text: string }>
  scanProgress: { current: number; total: number; phase: string } | null
  appendScanLog: (level: LogLevel, text: string) => void
  setScanProgress: (p: { current: number; total: number; phase: string } | null) => void
  clearScanLogs: () => void
}

export function createLogsSlice(
  set: (partial: Partial<AppState>) => void,
  _get: () => AppState
): LogsSlice {
  return {
    scanLogs: [],
    scanProgress: null,
    appendScanLog: (level, text) => {
      const entry = { time: Date.now(), level, text }
      set(s => ({ scanLogs: [...s.scanLogs.slice(-200), entry] }))
    },
    setScanProgress: (p) => set({ scanProgress: p }),
    clearScanLogs: () => set({ scanLogs: [], scanProgress: null }),
  }
}
