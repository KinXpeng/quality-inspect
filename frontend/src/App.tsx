import { Routes, Route } from 'react-router-dom'
import { useEffect, useState, useCallback } from 'react'
import { useStore } from './store'
import Layout from './components/layout/Layout'
import DashboardPage from './components/dashboard/DashboardPage'
import ProjectPage from './components/project/ProjectPage'
import RulesPage from './components/rules/RulesPage'
import ScannerPage from './components/scanner/ScannerPage'
import ResultsPage from './components/results/ResultsPage'
import QualityPage from './components/quality/QualityPage'
import ReportsPage from './components/reports/ReportsPage'
import SettingsPage from './components/settings/SettingsPage'
import { WifiOff, RefreshCw, Minus, Square, X } from 'lucide-react'
import { getDesktopAPI } from './types/desktop'

// ---- 后端断连提示 ----

function Banner() {
  const backendOnline = useStore(s => s.backendOnline)

  if (backendOnline) return null

  return (
    <div className="bg-amber-50/80 dark:bg-amber-900/40 backdrop-blur-sm border-b border-amber-200/60 dark:border-amber-800/50 px-5 py-2 flex items-center gap-2 flex-shrink-0">
      <WifiOff size={13} className="text-amber-600 dark:text-amber-400" />
      <span className="text-xs text-amber-700/90 dark:text-amber-300/90">
        Go 后端未连接（端口 9527），请先启动后端服务
      </span>
      <button
        onClick={() => useStore.getState().checkBackend()}
        className="ml-auto flex items-center gap-1 text-xs text-amber-600 dark:text-amber-400 hover:text-amber-800 dark:hover:text-amber-200 font-medium"
      >
        <RefreshCw size={12} />
        重试
      </button>
    </div>
  )
}

// ---- 自定义标题栏（替代系统原生标题栏，frame: false 模式） ----

function TitleBar() {
  const [maximized, setMaximized] = useState(false)
  const [isMac, setIsMac] = useState(false)

  // 检测桌面环境：只有 frame: false 模式下才显示自定义标题栏
  const api = getDesktopAPI()

  const inDesktop = !!(api?.minimizeWindow)

  useEffect(() => {
    if (api?.getPlatform) {
      setIsMac(api.getPlatform() === 'darwin')
    }
  }, [])

  useEffect(() => {
    if (!api?.isMaximized) return
    api.isMaximized().then(setMaximized).catch(() => {})
  }, [])

  useEffect(() => {
    if (!api?.onMaximizedChanged) return
    return api.onMaximizedChanged(setMaximized)
  }, [])

  const minimize = useCallback(() => api?.minimizeWindow?.(), [api])
  const toggleMax = useCallback(() => api?.maximizeWindow?.(), [api])
  const closeWin = useCallback(() => api?.closeWindow?.(), [api])

  // 非桌面环境不显示
  if (!inDesktop) return null

  // ============================================================
  // macOS 布局：原生红绿灯按钮在左，标题居中，无自定义按钮
  // ============================================================
  if (isMac) {
    return (
      <div
        className="flex items-center justify-center h-10 flex-shrink-0 select-none
          bg-surface-50 dark:bg-surface-950"
        style={{ WebkitAppRegion: 'drag' } as React.CSSProperties}
      >
        <span
          className="text-[13px] font-semibold text-surface-600 dark:text-surface-400 tracking-tight pointer-events-none"
          style={{ WebkitAppRegion: 'no-drag' } as React.CSSProperties}
        >
          Quality Inspect
        </span>
      </div>
    )
  }

  // ============================================================
  // Windows 布局：标题在左，自定义窗口控制按钮在右
  // ============================================================
  const btnBase = 'h-full w-12 flex items-center justify-center transition-colors outline-none focus:outline-none focus-visible:ring-0 focus-visible:ring-offset-0'
  const btnHover = 'hover:bg-surface-200 dark:hover:bg-surface-700'
  const btnCloseHover = 'hover:bg-red-600 hover:text-white dark:hover:bg-red-600'

  return (
    <div
      className="flex items-center justify-between h-9 flex-shrink-0 select-none
        bg-surface-50 dark:bg-surface-950"
      style={{ WebkitAppRegion: 'drag' } as React.CSSProperties}
    >
      {/* 左侧可拖拽区域：应用标题 */}
      <div className="flex items-center gap-2 pl-3">
        <span
          className="text-[12px] font-semibold text-surface-600 dark:text-surface-400 tracking-tight pointer-events-none"
          style={{ WebkitAppRegion: 'no-drag' } as React.CSSProperties}
        >
          Quality Inspect
        </span>
      </div>

      {/* 右侧窗口控制按钮 */}
      <div
        className="flex items-center h-full"
        style={{ WebkitAppRegion: 'no-drag' } as React.CSSProperties}
      >
        {/* 最小化 */}
        <button
          onClick={minimize}
          className={`${btnBase} ${btnHover}`}
          title="最小化"
          aria-label="最小化"
        >
          <Minus size={14} className="text-surface-500 dark:text-surface-400" />
        </button>

        {/* 最大化 / 还原 */}
        <button
          onClick={toggleMax}
          className={`${btnBase} ${btnHover}`}
          title={maximized ? '还原' : '最大化'}
          aria-label={maximized ? '还原' : '最大化'}
        >
          <Square size={12} className="text-surface-500 dark:text-surface-400" />
        </button>

        {/* 关闭 */}
        <button
          onClick={closeWin}
          className={`${btnBase} ${btnCloseHover}`}
          title="关闭"
          aria-label="关闭"
        >
          <X size={15} className="text-surface-500 dark:text-surface-400" />
        </button>
      </div>
    </div>
  )
}

// ---- App 主入口 ----

export default function App() {
  const loadBuiltinRules = useStore(s => s.loadBuiltinRules)
  const loadMdRules = useStore(s => s.loadMdRules)
  const checkBackend = useStore(s => s.checkBackend)
  const initTheme = useStore(s => s.initTheme)
  const initBackendPortListener = useStore(s => s.initBackendPortListener)

  useEffect(() => {
    initTheme()
    let cancelled = false
    const sleep = (ms: number) => new Promise(resolve => setTimeout(resolve, ms))
    const init = async () => {
      for (let i = 0; i < 20 && !cancelled; i++) {
        await checkBackend()
        if (useStore.getState().backendOnline) break
        await sleep(250)
      }
      if (cancelled || !useStore.getState().backendOnline) return
      await loadBuiltinRules()
      loadMdRules()
    }
    void init()
    // 监听后端端口变化（9527 被占用时可能自动切换到其他端口），
    // 返回的卸载函数用于组件卸载时移除 IPC 监听
    const cleanup = initBackendPortListener()
    return () => {
      cancelled = true
      cleanup()
    }
  }, [])

  return (
    <div className="flex flex-col h-screen overflow-hidden">
      {/* 自定义标题栏（桌面环境） / 浏览器环境不显示 */}
      <TitleBar />
      <Banner />
      <Layout>
        <Routes>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/project" element={<ProjectPage />} />
          <Route path="/rules" element={<RulesPage />} />
          <Route path="/scanner" element={<ScannerPage />} />
          <Route path="/results" element={<ResultsPage />} />
          <Route path="/quality" element={<QualityPage />} />
          <Route path="/reports" element={<ReportsPage />} />
          <Route path="/settings" element={<SettingsPage />} />
        </Routes>
      </Layout>
    </div>
  )
}
