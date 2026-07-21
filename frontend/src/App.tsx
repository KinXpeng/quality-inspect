import { Routes, Route } from 'react-router-dom'
import { useEffect } from 'react'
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
import { WifiOff, RefreshCw } from 'lucide-react'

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

export default function App() {
  const loadBuiltinRules = useStore(s => s.loadBuiltinRules)
  const loadMdRules = useStore(s => s.loadMdRules)
  const checkBackend = useStore(s => s.checkBackend)
  const initTheme = useStore(s => s.initTheme)

  useEffect(() => {
    initTheme()
    const init = async () => {
      await checkBackend()
      await loadBuiltinRules()
      loadMdRules()
    }
    init()
  }, [])

  return (
    <div className="flex flex-col h-screen overflow-hidden">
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
