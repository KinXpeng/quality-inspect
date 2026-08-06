// 扫描日志切片 — 扫描过程实时日志和进度展示
//
// 重要设计：SSE EventSource 的生命周期由 store 管理（而非组件），
// 这样即使用户在扫描进行中切换菜单离开扫描页面、卸载了 ScanningView，
// 日志订阅仍然保持。后端持续推送的事件会持续更新 store 中的 scanLogs/scanProgress，
// 当用户切回扫描页面时看到的也是完整的实时日志。
import type { AppState } from './types'

type LogLevel = 'info' | 'phase' | 'success' | 'warn'

/** 扫描日志条目类型 */
export type ScanLogEntry = { time: number; level: LogLevel; text: string }

/** 扫描进度类型 */
export type ScanProgress = { current: number; total: number; phase: string }

/** 解析 SSE 事件并应用进度更新（独立函数，方便共享与测试） */
function handleProgressEvent(
  ev: any,
  appendScanLog: (level: LogLevel, text: string) => void,
  setScanProgress: (p: ScanProgress | null) => void,
) {
  if (!ev || !ev.type) return
  switch (ev.type) {
    case 'phase': {
      appendScanLog('phase', ev.message || ev.phase)
      setScanProgress({ current: ev.current || 0, total: ev.total || 0, phase: ev.phase || '' })
      break
    }
    case 'file': {
      const fileName = ev.file ? ev.file.split('/').pop() : ''
      if (ev.issuesFound > 0) {
        appendScanLog('warn', `扫描 ${ev.current}/${ev.total}: ${fileName} (发现 ${ev.issuesFound} 个问题)`)
      } else if (ev.current % Math.max(1, Math.floor(ev.total / 10)) === 0 || ev.current === ev.total) {
        appendScanLog('info', `扫描 ${ev.current}/${ev.total}: ${fileName}`)
      }
      setScanProgress({ current: ev.current, total: ev.total, phase: 'regex' })
      break
    }
    case 'ai-start': {
      appendScanLog('phase', `🤖 ${ev.message || '开始 AI 智能审查'}`)
      setScanProgress({ current: 0, total: ev.total || 0, phase: 'ai' })
      break
    }
    case 'ai-file': {
      const fileName = ev.currentFile ? ev.currentFile.split('/').pop() : ''
      const total = ev.total || 0
      const current = ev.current || 0
      if (ev.aiStatus === 'calling') {
        appendScanLog('info', `🔍 审查中 (${current}/${total}): ${fileName}`)
      } else if (ev.aiStatus === 'success') {
        const violationMatch = /\((\d+)\s*个违规\)/.exec(ev.message || '')
        const hasIssues = violationMatch && parseInt(violationMatch[1], 10) > 0
        const level = hasIssues ? 'warn' : 'success'
        const icon = hasIssues ? '⚠' : '✓'
        appendScanLog(level, `${icon} 完成 (${current}/${total}): ${fileName} — ${ev.message || ''}`)
      } else if (ev.aiStatus === 'failed') {
        appendScanLog('warn', `⚠ 失败 (${current}/${total}): ${fileName} — ${ev.message || ''}`)
      } else if (ev.aiStatus === 'parsing') {
        appendScanLog('info', `🔍 解析中 (${current}/${total}): ${fileName}`)
      }
      setScanProgress({ current, total, phase: 'ai' })
      break
    }
    case 'ai-progress': {
      appendScanLog('info', ev.message || `AI 审查进度 ${ev.current}/${ev.total}`)
      setScanProgress({ current: ev.current, total: ev.total, phase: 'ai' })
      break
    }
    case 'cancelled': {
      appendScanLog('warn', `🚫 ${ev.message || '扫描已取消'}`)
      break
    }
    case 'done': {
      appendScanLog('success', ev.message || '阶段完成')
      break
    }
    case 'complete': {
      appendScanLog('success', '✓ 扫描全部完成')
      setScanProgress({ current: 1, total: 1, phase: 'done' })
      break
    }
  }
}

// ============================================================
// 模块级 SSE 管理 —— 全局唯一 EventSource，跨组件生命周期持有
// ============================================================
let sseSource: EventSource | null = null
let sseCloseTimer: ReturnType<typeof setTimeout> | null = null
let sseSafetyTimer: ReturnType<typeof setTimeout> | null = null

/**
 * 启动 SSE 日志订阅。
 * - 由 store.scan/scanAI 在 isScanning 变 true 时调用
 * - 由 store.cancelScan 在结束时调用 stopScanLogStream 关闭
 * - 即使前端组件卸载，SSE 订阅也不会断，后端进度事件持续写入 store
 */
function startScanLogStream(
  appendScanLog: (level: LogLevel, text: string) => void,
  setScanProgress: (p: ScanProgress | null) => void,
  clearScanLogs: () => void,
) {
  // 若已有连接（无论是进行中还是已 complete 即将关闭），都先关闭旧的再重建。
  // 因为 startScanLogStream 只会在 scan()/scanAI() 启动时调用一次，
  // 且 scan() 有 guardDuplicateScan 防止并发，不会出现需要"复用旧连接"的场景。
  // 每次都是新一轮扫描，必须使用全新连接，否则新扫描的进度事件会错投到旧连接。
  if (sseSource) {
    stopScanLogStream()
  }
  // 清空任何待关闭的定时器
  if (sseCloseTimer) {
    clearTimeout(sseCloseTimer)
    sseCloseTimer = null
  }
  if (sseSafetyTimer) {
    clearTimeout(sseSafetyTimer)
    sseSafetyTimer = null
  }
  // 启动前清空旧日志，避免显示上一次扫描残留
  clearScanLogs()
  try {
    const es = new EventSource('/api/scan/progress')
    es.onmessage = (e) => {
      try {
        const ev = JSON.parse(e.data)
        handleProgressEvent(ev, appendScanLog, setScanProgress)
        // 收到 complete 事件后，延迟一小段时间再自动关闭连接，
        // 确保末尾的收尾日志（如 "✓ 扫描全部完成"）都已被前端接收。
        if (ev?.type === 'complete') {
          scheduleAutoClose()
        }
      } catch {
        /* ignore parse errors */
      }
    }
    es.onerror = () => {
      appendScanLog('warn', '日志流连接异常，将在扫描完成时自动结束')
    }
    sseSource = es

    // Safety timeout: if the backend crashes and never sends a "complete" event,
    // close the SSE connection after 10 minutes to prevent a permanent leak.
    sseSafetyTimer = setTimeout(() => {
      if (sseSource === es) {
        appendScanLog('warn', '日志流长时间无响应，已自动关闭')
        stopScanLogStream()
      }
    }, 10 * 60 * 1000)
  } catch (err) {
    // 浏览器不支持 EventSource（极少见）—— 静默失败，扫描仍可完成
    console.error('[Quality Inspect] Failed to open SSE stream:', err)
  }
}

/** 收到 complete 后延迟关闭，给尾部日志一个接收窗口 */
function scheduleAutoClose() {
  if (sseCloseTimer) clearTimeout(sseCloseTimer)
  sseCloseTimer = setTimeout(() => {
    stopScanLogStream()
    sseCloseTimer = null
  }, 1000)
}

/** 关闭 SSE 日志订阅。幂等：多次调用安全 */
function stopScanLogStream() {
  if (sseCloseTimer) {
    clearTimeout(sseCloseTimer)
    sseCloseTimer = null
  }
  if (sseSafetyTimer) {
    clearTimeout(sseSafetyTimer)
    sseSafetyTimer = null
  }
  if (sseSource) {
    try { sseSource.close() } catch { /* ignore */ }
    sseSource = null
  }
}

/** 扫描日志切片接口 */
export interface LogsSlice {
  /** 扫描日志条目列表（保留最近 200 条） */
  scanLogs: ScanLogEntry[]
  /** 扫描进度（当前/总数/阶段描述） */
  scanProgress: ScanProgress | null
  /** 追加一条日志，自动裁剪超出的旧条目 */
  appendScanLog: (level: LogLevel, text: string) => void
  /** 更新扫描进度 */
  setScanProgress: (p: ScanProgress | null) => void
  /** 清空日志和进度 */
  clearScanLogs: () => void
  /** 启动 SSE 日志订阅（由 store.scan/scanAI 调用） */
  startScanLogStream: () => void
  /** 停止 SSE 日志订阅（由 store.cancelScan/扫描完成/出错时调用） */
  stopScanLogStream: () => void
}

/** 创建扫描日志切片 */
export function createLogsSlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
  _get: () => AppState
): LogsSlice {
  const appendScanLog = (level: LogLevel, text: string) => {
    const entry: ScanLogEntry = { time: Date.now(), level, text }
    // 保留最新 200 条，避免日志无限增长
    set(s => ({ scanLogs: [...s.scanLogs.slice(-200), entry] }))
  }
  const setScanProgress = (p: ScanProgress | null) => set({ scanProgress: p })
  const clearScanLogs = () => set({ scanLogs: [], scanProgress: null })

  return {
    scanLogs: [],
    scanProgress: null,
    appendScanLog,
    setScanProgress,
    clearScanLogs,
    startScanLogStream: () => startScanLogStream(appendScanLog, setScanProgress, clearScanLogs),
    stopScanLogStream,
  }
}