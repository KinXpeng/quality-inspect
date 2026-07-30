import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useStore } from '../../store'
import {
  RadarChart, PolarGrid, PolarAngleAxis, Radar,
  ResponsiveContainer,
} from 'recharts'
import {
  Zap, FolderOpen, FileCode, AlertTriangle, Clock, Calendar, ArrowRight,
  Activity, TrendingUp, ScanSearch, ClipboardPen, FileChartColumn,
  BookOpen, Gauge, ChevronRight, Terminal, Cpu, Loader2, Trash2, Check, CheckSquare,
} from 'lucide-react'
import clsx from 'clsx'
import { useChartTheme } from '../../utils/chartTheme'
import type { QualityGrade, Severity } from '../../types'

const GRADE_STYLES: Record<QualityGrade, string> = {
  S: 'text-accent-600 dark:text-accent-400 bg-accent-50 dark:bg-accent-900/30 border-accent-200 dark:border-accent-700/30',
  A: 'text-brand-600 dark:text-brand-400 bg-brand-50 dark:bg-brand-900/30 border-brand-200 dark:border-brand-700/30',
  B: 'text-amber-600 dark:text-amber-400 bg-amber-50 dark:bg-amber-900/30 border-amber-200 dark:border-amber-700/30',
  C: 'text-orange-600 dark:text-orange-400 bg-orange-50 dark:bg-orange-900/30 border-orange-200 dark:border-orange-700/30',
  D: 'text-red-600 dark:text-red-400 bg-red-50 dark:bg-red-900/30 border-red-200 dark:border-red-700/30',
}

const GRADE_SCORE_BORDER: Record<QualityGrade, string> = {
  S: 'border-accent-300 dark:border-accent-600',
  A: 'border-brand-300 dark:border-brand-600',
  B: 'border-amber-300 dark:border-amber-600',
  C: 'border-orange-300 dark:border-orange-600',
  D: 'border-red-300 dark:border-red-600',
}

const FRAMEWORK_LABELS: Record<string, string> = {
  react: 'React',
  vue: 'Vue',
  angular: 'Angular',
  svelte: 'Svelte',
  miniprogram: '小程序',
  unknown: '未知',
}

const GRADE_SCORE_GLOW: Record<QualityGrade, string> = {
  S: 'shadow-[0_0_25px_-5px_rgb(26_181_101_/_0.2)]',
  A: 'shadow-[0_0_25px_-5px_rgb(79_107_255_/_0.2)]',
  B: 'shadow-[0_0_25px_-5px_rgb(217_119_6_/_0.2)]',
  C: 'shadow-[0_0_25px_-5px_rgb(234_88_12_/_0.2)]',
  D: 'shadow-[0_0_25px_-5px_rgb(220_38_38_/_0.2)]',
}

function formatTime(ts?: string) {
  if (!ts) return '暂无'
  const d = new Date(ts)
  const now = new Date()
  const diff = now.getTime() - d.getTime()
  if (diff < 60000) return '刚刚'
  if (diff < 3600000) return `${Math.floor(diff / 60000)} 分钟前`
  if (diff < 86400000) return `${Math.floor(diff / 3600000)} 小时前`
  return d.toLocaleDateString('zh-CN')
}

export default function DashboardPage() {
  const project = useStore(s => s.project)
  const scanResult = useStore(s => s.scanResult)
  const qualityReport = useStore(s => s.qualityReport)
  const history = useStore(s => s.history)
  const allScanRecords = useStore(s => s.allScanRecords)
  const builtinRules = useStore(s => s.builtinRules)
  const loadHistory = useStore(s => s.loadHistory)
  const loadQualityReport = useStore(s => s.loadQualityReport)
  const loadAllScanRecords = useStore(s => s.loadAllScanRecords)
  const loadScanRecord = useStore(s => s.loadScanRecord)
  const deleteScanRecord = useStore(s => s.deleteScanRecord)
  const loadBuiltinRules = useStore(s => s.loadBuiltinRules)
  const chart = useChartTheme()
  const navigate = useNavigate()
  const [deletingId, setDeletingId] = useState<string | null>(null)
  const [showAllRecords, setShowAllRecords] = useState(false)

  const handleViewHistory = async (scanId: string) => { await loadScanRecord(scanId); navigate('/results') }
  const handleDeleteHistory = async (e: React.MouseEvent, scanId: string) => {
    e.preventDefault(); e.stopPropagation()
    setDeletingId(scanId); await deleteScanRecord(scanId); setDeletingId(null)
  }

  useEffect(() => { if (project) loadHistory(project.path) }, [project?.path])
  useEffect(() => { if (scanResult) loadQualityReport(scanResult.id) }, [scanResult?.id])
  useEffect(() => { loadAllScanRecords() }, [])
  useEffect(() => { loadBuiltinRules() }, [])

  const radarData = useMemo(() => {
    if (qualityReport?.dimensions?.length) return qualityReport.dimensions.map(d => ({ subject: d.name, score: d.score }))
    return [
      { subject: '代码规范', score: 0 }, { subject: '潜在缺陷', score: 0 },
      { subject: '性能', score: 0 }, { subject: '安全', score: 0 },
      { subject: '可维护性', score: 0 }, { subject: '工程化', score: 0 },
    ]
  }, [qualityReport])

  const totalFiles = scanResult?.totalFiles ?? project?.totalFiles ?? 0
  const totalIssues = scanResult?.summary.total ?? 0
  const scanDuration = scanResult?.duration ?? 0
  const lastScanTime = scanResult?.timestamp ?? history[0]?.timestamp
  const overallScore = qualityReport?.overallScore ?? 0
  const grade: QualityGrade = qualityReport?.grade ?? 'B'

  const stats = [
    { label: '总文件数', value: totalFiles, icon: FileCode, color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30', barColor: 'bg-brand-500' },
    { label: '总问题数', value: totalIssues, icon: AlertTriangle, color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30', barColor: 'bg-amber-500' },
    { label: '扫描耗时', value: scanDuration ? `${(scanDuration / 1000).toFixed(1)}s` : '—', icon: Clock, color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30', barColor: 'bg-purple-500' },
    { label: '最近扫描', value: formatTime(lastScanTime), icon: Calendar, color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30', barColor: 'bg-accent-500' },
  ]

  // Builtin rules count applicable to current project type
  const totalBuiltin = builtinRules.length
  const applicableCount = useMemo(() => {
    if (!project) return totalBuiltin
    const pt = project.projectType ?? 'unknown'
    if (pt === 'frontend' || pt === 'fullstack' || pt === 'unknown') {
      // Show all: frontend + backend + both
      return builtinRules.filter(r =>
        r.projectType === 'frontend' || r.projectType === 'backend' || r.projectType === 'fullstack' || r.projectType === 'unknown'
      ).length
    }
    // Backend: show only backend + fullstack + unknown
    return builtinRules.filter(r =>
      r.projectType === 'backend' || r.projectType === 'fullstack' || r.projectType === 'unknown'
    ).length
  }, [builtinRules, project])

  // 仪表盘内置规则卡片的尾标：反映当前项目能应用的规则占比
  // 未选择项目时显示「全栈」，强调工具本身覆盖前后端
  const projectTypeLabel = project
    ? (project.projectType === 'backend' ? '后端'
      : project.projectType === 'fullstack' ? '全栈'
      : '前端')
    : '全栈'

  const featureCards = [
    { icon: ClipboardPen, title: '内置规则', desc: builtinRules.length > 0 ? `${applicableCount}/${totalBuiltin} 条 · 6 维度 · ${projectTypeLabel}` : '加载中...', color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30' },
    { icon: BookOpen, title: 'MD 自定义', desc: '上传 Markdown 自动生成规则', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
    { icon: Gauge, title: '质量评分', desc: '六维度雷达图 S/A/B/C/D 评级', color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30' },
    { icon: Zap, title: '一键扫描', desc: 'AI 驱动的高精度代码检查', color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30' },
  ]

  // ========== 无项目欢迎页 ==========
  if (!project) {
    return (
      <div className="px-6 lg:px-10 py-8 relative overflow-hidden bg-dot-matrix min-h-full">
        {/* 背景光晕 */}
        <div className="absolute inset-0 pointer-events-none overflow-hidden">
          <div className="absolute top-1/4 -right-32 w-[480px] h-[480px] rounded-full bg-gradient-to-br from-brand-400/8 to-transparent blur-3xl" />
          <div className="absolute bottom-1/4 -left-32 w-[480px] h-[480px] rounded-full bg-gradient-to-tr from-accent-400/8 to-transparent blur-3xl" />
        </div>

        <div className="max-w-5xl mx-auto relative z-10">
          {/* 左右两栏布局 */}
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-10 lg:gap-16 items-center">
            {/* 左侧：欢迎语 */}
            <div className="text-center lg:text-left">
              <h1 className="text-3xl lg:text-4xl font-extrabold text-surface-900 dark:text-surface-100 tracking-tight mb-4 leading-tight">
                欢迎使用 <span className="text-gradient-cyber">Quality Inspect</span>
              </h1>
              <p className="text-[15px] text-surface-500 dark:text-surface-400 leading-relaxed mb-8 max-w-md mx-auto lg:mx-0">
                AI 驱动的<strong className="font-semibold text-surface-700 dark:text-surface-200">全栈代码质量审查平台</strong>——原生支持<strong className="font-semibold text-brand-600 dark:text-brand-400">前端</strong>（React / Vue / Angular / Svelte / 小程序）与<strong className="font-semibold text-purple-600 dark:text-purple-400">后端</strong>（Go / Python / Java / Rust / PHP / Ruby / .NET）共 100+ 项规则，基于上下文感知自动定位违规、给出可执行的修复建议与六维度质量评分。
              </p>

              <Link
                to="/project"
                className="btn btn-primary btn-lg px-8 shadow-lg shadow-brand-500/20 hover:shadow-brand-500/25 transition-shadow mb-6"
              >
                <FolderOpen size={18} />
                打开项目开始检测
                <ChevronRight size={16} className="ml-1" />
              </Link>

              {/* 能力数据 — 横向三列 */}
              <div className="flex items-center justify-center lg:justify-start gap-6 mt-2">
                {[
                  { num: '67+', label: '内置规则' },
                  { num: '6', label: '检测维度' },
                  { num: '4', label: '报告格式' },
                ].map((s, i) => (
                  <div key={s.label} className="flex items-center gap-6">
                    {i > 0 && <span className="w-px h-8 bg-surface-200 dark:bg-surface-800" />}
                    <div className="text-left">
                      <div className="font-mono text-xl font-bold text-surface-900 dark:text-surface-100 tabular-nums">{s.num}</div>
                      <div className="text-[10px] text-surface-400 dark:text-surface-500 uppercase tracking-wider font-mono">{s.label}</div>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            {/* 右侧：特性卡片 2x2 */}
            <div className="grid grid-cols-2 gap-4">
              {featureCards.map(f => (
                <div key={f.title} className="group p-5 rounded-2xl bg-white dark:bg-surface-800 border border-surface-200/80 dark:border-surface-700/80 hover:border-brand-200 dark:hover:border-brand-500/30 hover:shadow-md hover:-translate-y-0.5 transition-all duration-200">
                  <div className={clsx('w-10 h-10 rounded-xl flex items-center justify-center mb-3', f.bg)}>
                    <f.icon size={18} className={f.color} />
                  </div>
                  <h4 className="text-sm font-semibold text-surface-800 dark:text-surface-200 mb-1">{f.title}</h4>
                  <p className="text-xs text-surface-400 dark:text-surface-500 leading-relaxed">{f.desc}</p>
                </div>
              ))}
            </div>
          </div>

          {/* ============ 工作流程：四步引导 ============ */}
          <div className="mt-14">
            <div className="text-center mb-6">
              <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-surface-100/80 dark:bg-surface-800/60 border border-surface-200/60 dark:border-surface-700/40 mb-3">
                <span className="w-1.5 h-1.5 rounded-full bg-brand-500 animate-pulse" />
                <span className="text-[10px] font-mono font-semibold text-surface-500 dark:text-surface-400 tracking-widest">HOW IT WORKS</span>
              </div>
              <h2 className="text-lg font-bold text-surface-900 dark:text-surface-100">四步完成项目质量检测</h2>
            </div>
            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
              {[
                { num: '01', icon: FolderOpen, title: '选择项目', desc: '本地目录 / 剪贴板 / 目录树', color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30' },
                { num: '02', icon: CheckSquare, title: '勾选规则', desc: '内置规则 + MD 自定义', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
                { num: '03', icon: Zap, title: 'AI 智能扫描', desc: '正则 + AI 上下文复核', color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30' },
                { num: '04', icon: Gauge, title: '查看报告', desc: '雷达图 / 改进建议 / 导出', color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30' },
              ].map((s, i, arr) => (
                <div key={s.num} className="relative">
                  <div className="relative p-5 rounded-2xl bg-white dark:bg-surface-800 border border-surface-200/80 dark:border-surface-700/80 h-full">
                    <div className="flex items-center gap-2 mb-3">
                      <span className="font-mono text-[10px] font-bold text-surface-400 dark:text-surface-500 tracking-wider">{s.num}</span>
                      <div className={clsx('w-9 h-9 rounded-xl flex items-center justify-center', s.bg)}>
                        <s.icon size={16} className={s.color} />
                      </div>
                    </div>
                    <h3 className="text-sm font-semibold text-surface-800 dark:text-surface-200 mb-1">{s.title}</h3>
                    <p className="text-xs text-surface-400 dark:text-surface-500 leading-relaxed">{s.desc}</p>
                  </div>
                  {i < arr.length - 1 && (
                    <ChevronRight size={14} className="hidden md:block absolute top-1/2 -right-2.5 -translate-y-1/2 text-surface-300 dark:text-surface-700 z-10" />
                  )}
                </div>
              ))}
            </div>
          </div>

          {/* 全局扫描记录 */}
          {allScanRecords.length > 0 && (
            <div className="mt-12 pt-8 border-t border-surface-200/60 dark:border-surface-800/60">
              <div className="flex items-center justify-between mb-4">
                <div className="flex items-center gap-2">
                  <Activity size={14} className="text-brand-500" />
                  <span className="text-xs font-semibold text-surface-500 uppercase tracking-wider dark:text-surface-400">Scan Records</span>
                  <span className="text-[10px] text-surface-400 dark:text-surface-500">· 共 {allScanRecords.length} 条</span>
                </div>
                {allScanRecords.length > 6 && (
                  <button
                    type="button"
                    onClick={() => setShowAllRecords(v => !v)}
                    className="text-xs font-medium text-brand-600 hover:text-brand-700 dark:text-brand-400 dark:hover:text-brand-300 flex items-center gap-1"
                  >
                    {showAllRecords ? '收起' : '查看全部'}
                    <ChevronRight size={12} className={clsx('transition-transform', showAllRecords && 'rotate-90')} />
                  </button>
                )}
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-2 text-left">
                {(showAllRecords ? allScanRecords : allScanRecords.slice(0, 6)).map(item => (
                  <div key={item.id} onClick={() => handleViewHistory(item.id)}
                    className="group flex items-center justify-between p-3 rounded-xl bg-white border border-surface-200 hover:border-brand-200 dark:hover:border-brand-500/30 transition-all cursor-pointer dark:bg-surface-800 dark:border-surface-700">
                    <div className="flex items-center gap-3 min-w-0">
                      <div className={clsx('w-10 h-10 rounded-xl flex items-center justify-center text-xs font-bold font-mono border flex-shrink-0', GRADE_STYLES[item.grade])}>{item.grade}</div>
                      <div className="min-w-0">
                        <div className="text-sm font-medium text-surface-800 dark:text-surface-200 truncate">{item.projectName || item.projectPath.split('/').pop() || item.projectPath}</div>
                        <div className="flex items-center gap-2 mt-0.5">
                          <span className="font-mono text-xs text-surface-600 dark:text-surface-400 tabular-nums">{Number(item.overallScore).toFixed(1)} 分</span>
                          <span className="text-surface-300">·</span>
                          <span className="text-xs text-surface-400 dark:text-surface-500">{formatTime(item.timestamp)}</span>
                        </div>
                      </div>
                    </div>
                    <div className="flex items-center gap-2 flex-shrink-0 ml-2">
                      <span className="text-xs text-surface-400 dark:text-surface-500">{item.totalIssues} 问题</span>
                      <button onClick={(e) => handleDeleteHistory(e, item.id)} disabled={deletingId === item.id}
                        className="p-1 rounded-md text-surface-300 hover:text-red-500 hover:bg-red-50 dark:hover:bg-red-900/20 opacity-0 group-hover:opacity-100 transition-all">
                        {deletingId === item.id ? <Loader2 size={13} className="animate-spin" /> : <Trash2 size={13} />}
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    )
  }

  // ========== 项目已选但未扫描 — 空状态 ==========
  if (!scanResult) {
    return (
      <div className="h-full flex flex-col items-center justify-center px-6 py-8 relative overflow-hidden bg-dot-matrix">
        <div className="absolute inset-0 pointer-events-none overflow-hidden">
          <div className="absolute -top-20 -right-20 w-[480px] h-[480px] rounded-full bg-gradient-to-br from-brand-400/8 to-transparent blur-3xl" />
          <div className="absolute -bottom-32 -left-32 w-[480px] h-[480px] rounded-full bg-gradient-to-tr from-purple-400/8 to-transparent blur-3xl" />
        </div>

        <div className="max-w-xl w-full relative z-10">
          {/* 项目标识 */}
          <div className="flex items-center justify-center gap-2 mb-6 text-[11px] text-surface-500 dark:text-surface-400 font-mono">
            <Cpu size={12} className="text-brand-500" />
            <span className="text-surface-700 dark:text-surface-200 font-medium">{project.name}</span>
            <span className="text-surface-300 dark:text-surface-700">·</span>
            <span>{FRAMEWORK_LABELS[project.framework] || project.framework}</span>
            <span className="text-surface-300 dark:text-surface-700">·</span>
            <span>{project.totalFiles} 文件</span>
          </div>

          {/* Hero 空状态 */}
          <div className="text-center mb-8">
            <div className="relative inline-block mb-6">
              <div className="absolute inset-0 rounded-3xl bg-gradient-to-br from-brand-400/20 to-purple-400/15 blur-xl opacity-60 dark:opacity-80 animate-glow-pulse" />
              <div className="relative w-20 h-20 rounded-2xl bg-gradient-to-br from-surface-50 to-surface-100 dark:from-surface-800 dark:to-surface-900 border border-surface-200 dark:border-surface-700 flex items-center justify-center">
                <ScanSearch size={36} className="text-brand-500 dark:text-brand-400" />
              </div>
            </div>
            <h2 className="text-2xl font-bold text-surface-900 dark:text-surface-100 mb-2 tracking-tight">
              尚未开始扫描
            </h2>
            <p className="text-sm text-surface-500 dark:text-surface-400 max-w-sm mx-auto leading-relaxed">
              {project.name} 项目已就绪，前往扫描检测页面运行首次扫描，获取代码质量评分、雷达图分析与改进建议。
            </p>
          </div>

          <div className="flex items-center justify-center gap-3 flex-wrap">
            <Link to="/scanner" className="btn btn-primary btn-lg px-8 shadow-lg shadow-brand-500/20 hover:shadow-brand-500/25 transition-shadow">
              <Zap size={18} />
              开始首次扫描
              <ChevronRight size={16} className="ml-1" />
            </Link>
            <Link to="/project" className="btn btn-secondary btn-lg">
              <FolderOpen size={18} />
              切换项目
            </Link>
          </div>

          {/* 步骤流程 */}
          <div className="flex items-center justify-center gap-6 mt-10 text-xs text-surface-400 dark:text-surface-500">
            {[
              { num: '01', label: '选择项目', state: 'done' as const },
              { num: '02', label: '运行扫描', state: 'active' as const },
              { num: '03', label: '查看结果', state: 'pending' as const },
            ].map((s, i) => (
              <div key={s.num} className="flex items-center gap-3">
                {i > 0 && <ChevronRight size={12} className="text-surface-300 dark:text-surface-700" />}
                <div className="flex items-center gap-1.5">
                  <span className={clsx(
                    'w-5 h-5 rounded-full flex items-center justify-center text-[10px] font-bold font-mono',
                    s.state === 'done' && 'bg-accent-500 text-white',
                    s.state === 'active' && 'bg-brand-600 text-white shadow-sm shadow-brand-500/30',
                    s.state === 'pending' && 'bg-surface-100 dark:bg-surface-800 text-surface-400'
                  )}>
                    {s.state === 'done' ? <Check size={10} strokeWidth={3} /> : s.num}
                  </span>
                  <span className={s.state === 'active' ? 'text-brand-600 dark:text-brand-400 font-medium' : ''}>{s.label}</span>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    )
  }

  // ========== 项目仪表盘 ==========
  return (
    <div className="p-6 space-y-6 bg-dot-matrix min-h-full">
      {/* 标题栏 */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex items-center gap-3 min-w-0">
          <div className="w-9 h-9 rounded-xl bg-gradient-to-br from-brand-500 to-brand-700 flex items-center justify-center shadow-sm shadow-brand-500/20 flex-shrink-0">
            <Cpu size={16} className="text-white" />
          </div>
          <div className="min-w-0">
            <h1 className="text-lg font-bold text-surface-900 dark:text-surface-100 flex items-center gap-2">
              <span className="truncate">{project.name}</span>
              <span className="font-mono text-[10px] px-2 py-0.5 rounded-full bg-brand-50 text-brand-700 font-medium border border-brand-200/60 dark:bg-brand-500/10 dark:text-brand-400 dark:border-brand-500/30 flex-shrink-0">
                {project.framework === 'react' ? 'REACT' : project.framework === 'vue' ? 'VUE' : project.framework?.toUpperCase()}
              </span>
            </h1>
            <p className="font-mono text-[11px] text-surface-400 truncate max-w-lg dark:text-surface-500 flex items-center gap-1 mt-0.5">
              <Terminal size={10} /> {project.path}
            </p>
          </div>
        </div>
        <Link to="/scanner" className="btn btn-primary relative group overflow-hidden flex-shrink-0">
          <span className="absolute inset-0 bg-gradient-to-r from-transparent via-white/20 to-transparent -translate-x-full group-hover:translate-x-full transition-transform duration-700" />
          <Zap size={15} className="relative" />
          <span className="relative">一键全量扫描</span>
        </Link>
      </div>

      {/* 评分卡 + 雷达图 */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-5">
        {/* 评分卡 */}
        <div className={clsx(
          'relative overflow-hidden rounded-xl bg-white dark:bg-surface-900 border border-surface-200 dark:border-surface-800',
          'flex flex-col items-center justify-center p-6 transition-shadow duration-500',
          GRADE_SCORE_GLOW[grade],
        )}>
          <span className="font-mono text-[10px] text-surface-400 uppercase tracking-[0.15em] mb-4 dark:text-surface-500">Overall Score</span>

          <div className="relative mb-3">
            <div className={clsx(
              'relative w-28 h-28 rounded-full flex items-center justify-center border-2',
              'bg-gradient-to-br from-brand-50 to-cyber-50/50 dark:from-brand-500/10 dark:to-cyber-500/5',
              GRADE_SCORE_BORDER[grade],
            )}>
              <span className="font-mono text-4xl font-extrabold text-surface-900 dark:text-surface-100 tabular-nums leading-none">
                {Number(overallScore).toFixed(1)}
              </span>
            </div>
          </div>

          <span className="font-mono text-[10px] text-surface-400 mb-4 dark:text-surface-500">/ 100</span>

          <div className={clsx('px-5 py-1.5 rounded-full border text-sm font-bold', GRADE_STYLES[grade])}>
            <span className="font-mono">{grade}</span> 级
          </div>

          {qualityReport?.scoreChange !== undefined && qualityReport.scoreChange !== 0 && (
            <div className={clsx('flex items-center gap-1 mt-3 text-xs font-medium',
              qualityReport.scoreChange >= 0 ? 'text-accent-600 dark:text-accent-400' : 'text-red-600 dark:text-red-400')}>
              <TrendingUp size={13} className={qualityReport.scoreChange < 0 ? 'rotate-180' : ''} />
              <span className="font-mono tabular-nums">{qualityReport.scoreChange > 0 ? '+' : ''}{qualityReport.scoreChange}</span>
            </div>
          )}
        </div>

        {/* 雷达图 */}
        <div className="lg:col-span-2 card p-6">
          <span className="font-mono text-[10px] text-surface-400 uppercase tracking-[0.12em] mb-4 block dark:text-surface-500">Dimension Analysis</span>
          <ResponsiveContainer width="100%" height={240}>
            <RadarChart data={radarData}>
              <PolarGrid stroke={chart.gridStroke} strokeWidth={0.5} strokeDasharray="3 3" />
              <PolarAngleAxis dataKey="subject" tick={{ fontSize: 11, fill: chart.axisTick, fontWeight: 500 }} />
              <Radar dataKey="score" stroke={chart.primary} fill={chart.primary} fillOpacity={0.12} strokeWidth={2}
                dot={{ r: 3, fill: chart.primary, strokeWidth: 0 }}
                activeDot={{ r: 5, stroke: chart.primary, strokeWidth: 2, fill: '#fff' }} />
            </RadarChart>
          </ResponsiveContainer>
        </div>
      </div>

      {/* 统计卡片 */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
        {stats.map((stat, i) => (
          <div key={stat.label} className="card p-5 hover:shadow-sm transition-shadow">
            <div className="flex items-center justify-between mb-3">
              <span className="text-[11px] font-semibold text-surface-500 uppercase tracking-wider dark:text-surface-400">{stat.label}</span>
              <div className={clsx('w-7 h-7 rounded-lg flex items-center justify-center', stat.bg)}>
                <stat.icon size={13} className={stat.color} />
              </div>
            </div>
            <div className="text-2xl font-bold text-surface-900 dark:text-surface-100 font-mono tabular-nums">{stat.value}</div>
            <div className="mt-3 h-0.5 rounded-full bg-surface-100 dark:bg-surface-800 overflow-hidden">
              <div className={clsx('h-full rounded-full transition-all duration-1000', stat.barColor)} style={{ width: `${Math.min(100, 20 + i * 20)}%` }} />
            </div>
          </div>
        ))}
      </div>

      {/* 最近扫描 + 快捷操作 */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        {/* 最近扫描 */}
        <div className="card p-6">
          <div className="flex items-center justify-between mb-5">
            <div className="flex items-center gap-2">
              <div className="w-7 h-7 rounded-lg bg-brand-50 dark:bg-brand-900/30 flex items-center justify-center">
                <Activity size={14} className="text-brand-600 dark:text-brand-400" />
              </div>
              <span className="text-sm font-semibold text-surface-700 dark:text-surface-300">最近扫描</span>
            </div>
            <Link to="/results" className="text-xs font-medium text-brand-600 hover:text-brand-700 dark:text-brand-400 dark:hover:text-brand-300 flex items-center gap-1">查看全部 <ChevronRight size={12} /></Link>
          </div>
          {history.length === 0 ? (
            <div className="py-10 text-center">
              <Activity size={28} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
              <p className="text-sm text-surface-400 dark:text-surface-500 mb-3">暂无扫描记录</p>
              <Link to="/scanner" className="btn btn-primary btn-sm">开始首次扫描</Link>
            </div>
          ) : (
            <div className="space-y-1.5">
              {history.slice(0, 5).map((item, idx) => (
                <div key={item.id}
                  className="group flex items-center justify-between p-3 rounded-xl hover:bg-surface-50 dark:hover:bg-surface-800/60 transition-all cursor-pointer border border-transparent hover:border-surface-200 dark:hover:border-surface-700"
                  style={{ animationDelay: `${idx * 60}ms` }}>
                  <div className="flex items-center gap-3">
                    <div className={clsx('w-10 h-10 rounded-xl flex items-center justify-center text-xs font-bold font-mono border flex-shrink-0', GRADE_STYLES[item.grade])}>{item.grade}</div>
                    <div>
                      <div className="flex items-baseline gap-1">
                        <span className="font-mono text-sm font-semibold text-surface-800 dark:text-surface-200 tabular-nums">{Number(item.overallScore).toFixed(1)}</span>
                        <span className="text-xs text-surface-400 dark:text-surface-500">分</span>
                      </div>
                      <div className="text-[11px] text-surface-400 dark:text-surface-500 font-mono">{formatTime(item.timestamp)} · {item.totalIssues} issues</div>
                    </div>
                  </div>
                  <span className="font-mono text-[11px] text-surface-400 tabular-nums dark:text-surface-500">{(item.duration / 1000).toFixed(1)}s</span>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* 快捷操作 */}
        <div className="card p-6">
          <div className="flex items-center gap-2 mb-5">
            <div className="w-7 h-7 rounded-lg bg-brand-50 dark:bg-brand-900/30 flex items-center justify-center">
              <Zap size={14} className="text-brand-600 dark:text-brand-400" />
            </div>
            <span className="text-sm font-semibold text-surface-700 dark:text-surface-300">快捷操作</span>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            {[
              { to: '/rules', icon: ClipboardPen, title: '规则管理', desc: '配置检测规则', color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30', barColor: 'bg-brand-500' },
              { to: '/scanner', icon: ScanSearch, title: '专项检查', desc: '选择规则扫描', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30', barColor: 'bg-amber-500' },
              { to: '/reports', icon: FileChartColumn, title: '查看报告', desc: '导出质量报告', color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30', barColor: 'bg-accent-500' },
            ].map(action => (
              <Link key={action.to} to={action.to}
                className="group relative overflow-hidden rounded-xl bg-surface-50 dark:bg-surface-800 border border-surface-100 dark:border-surface-700 hover:-translate-y-0.5 hover:shadow-sm transition-all p-4">
                <span className={clsx('absolute top-0 left-0 right-0 h-0.5 opacity-70 group-hover:opacity-100 transition-opacity', action.barColor)} />
                <div className={clsx('w-8 h-8 rounded-lg flex items-center justify-center mb-3', action.bg)}>
                  <action.icon size={16} className={action.color} />
                </div>
                <h4 className="text-sm font-semibold text-surface-800 dark:text-surface-200">{action.title}</h4>
                <div className="flex items-center gap-1 mt-2 text-[11px] font-medium text-surface-400 group-hover:text-brand-600 transition-colors dark:text-surface-500 dark:group-hover:text-brand-400">
                  {action.desc} <ArrowRight size={10} className="group-hover:translate-x-0.5 transition-transform" />
                </div>
              </Link>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}
