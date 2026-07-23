import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useStore } from '../../store'
import {
  RadarChart, PolarGrid, PolarAngleAxis, Radar,
  ResponsiveContainer,
} from 'recharts'
import {
  Zap, FolderOpen,
  FileCode, AlertTriangle, Clock, Calendar, ArrowRight,
  Activity, TrendingUp,
  ScanSearch, ClipboardPen, FileChartColumn,
  BookOpen, Gauge, Sparkles,
  ChevronRight, Terminal, Cpu, Loader2, Trash2,
} from 'lucide-react'
import clsx from 'clsx'
import { useChartTheme } from '../../utils/chartTheme'
import type { QualityGrade, Severity } from '../../types'
import logoUrl from '../../assets/images/logo.png'

const GRADE_STYLE: Record<QualityGrade, string> = {
  S: 'from-accent-500 to-accent-600',
  A: 'from-brand-500 to-brand-600',
  B: 'from-amber-500 to-amber-600',
  C: 'from-orange-500 to-orange-600',
  D: 'from-red-500 to-red-600',
}

const GRADE_BG: Record<QualityGrade, string> = {
  S: 'bg-accent-50 text-accent-700 border-accent-200 dark:bg-accent-900/30 dark:text-accent-400 dark:border-accent-700/30',
  A: 'bg-brand-50 text-brand-700 border-brand-200 dark:bg-brand-900/30 dark:text-brand-400 dark:border-brand-700/30',
  B: 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-900/30 dark:text-amber-400 dark:border-amber-700/30',
  C: 'bg-orange-50 text-orange-700 border-orange-200 dark:bg-orange-900/30 dark:text-orange-400 dark:border-orange-700/30',
  D: 'bg-red-50 text-red-700 border-red-200 dark:bg-red-900/30 dark:text-red-400 dark:border-red-700/30',
}

const GRADE_GLOW: Record<QualityGrade, string> = {
  S: 'shadow-[0_0_20px_-5px_rgb(26_181_101_/_0.25)] dark:shadow-[0_0_25px_-5px_rgb(63_210_130_/_0.3)]',
  A: 'shadow-[0_0_20px_-5px_rgb(58_69_232_/_0.25)] dark:shadow-[0_0_25px_-5px_rgb(110_143_255_/_0.3)]',
  B: 'shadow-[0_0_20px_-5px_rgb(217_119_6_/_0.25)] dark:shadow-[0_0_25px_-5px_rgb(251_191_36_/_0.3)]',
  C: 'shadow-[0_0_20px_-5px_rgb(234_88_12_/_0.25)] dark:shadow-[0_0_25px_-5px_rgb(251_146_60_/_0.3)]',
  D: 'shadow-[0_0_20px_-5px_rgb(220_38_38_/_0.25)] dark:shadow-[0_0_25px_-5px_rgb(248_113_113_/_0.3)]',
}

const SEVERITY_STYLE: Record<Severity, { label: string; color: string; bg: string; dot: string }> = {
  error: { label: '错误', color: 'text-red-600', bg: 'bg-red-50', dot: 'bg-red-500' },
  warning: { label: '警告', color: 'text-amber-600', bg: 'bg-amber-50', dot: 'bg-amber-500' },
  info: { label: '提示', color: 'text-blue-600', bg: 'bg-blue-50', dot: 'bg-blue-500' },
  hint: { label: '建议', color: 'text-surface-500', bg: 'bg-surface-100', dot: 'bg-surface-400' },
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

/* ============================================
   小型辅助组件
   ============================================ */

/** 装饰角标 —— 四角 bracket 线条 */
function CornerBrackets({ className }: { className?: string }) {
  return (
    <>
      <span className={clsx('absolute top-0 left-0 w-3 h-3 border-t-2 border-l-2 border-brand-400/40 dark:border-brand-500/40 rounded-tl', className)} />
      <span className={clsx('absolute top-0 right-0 w-3 h-3 border-t-2 border-r-2 border-brand-400/40 dark:border-brand-500/40 rounded-tr', className)} />
      <span className={clsx('absolute bottom-0 left-0 w-3 h-3 border-b-2 border-l-2 border-brand-400/40 dark:border-brand-500/40 rounded-bl', className)} />
      <span className={clsx('absolute bottom-0 right-0 w-3 h-3 border-b-2 border-r-2 border-brand-400/40 dark:border-brand-500/40 rounded-br', className)} />
    </>
  )
}

/** 扫描线动画条 */
function ScanBeam() {
  return (
    <div className="absolute inset-0 pointer-events-none overflow-hidden rounded-inherit opacity-30 dark:opacity-40">
      <div className="absolute top-0 left-0 right-0 h-px bg-gradient-to-r from-transparent via-brand-400/50 to-transparent animate-scan-down" />
    </div>
  )
}

/** 数据面板容器 */
function DataPanel({ children, className, glow }: { children: React.ReactNode; className?: string; glow?: boolean }) {
  return (
    <div className={clsx(
      'card relative overflow-hidden transition-all duration-300',
      glow && 'hover:shadow-glow-brand',
      className,
    )}>
      <CornerBrackets />
      {children}
    </div>
  )
}

export default function DashboardPage() {
  const project = useStore(s => s.project)
  const scanResult = useStore(s => s.scanResult)
  const qualityReport = useStore(s => s.qualityReport)
  const history = useStore(s => s.history)
  const allScanRecords = useStore(s => s.allScanRecords)
  const loadHistory = useStore(s => s.loadHistory)
  const loadQualityReport = useStore(s => s.loadQualityReport)
  const loadAllScanRecords = useStore(s => s.loadAllScanRecords)
  const loadScanRecord = useStore(s => s.loadScanRecord)
  const deleteScanRecord = useStore(s => s.deleteScanRecord)
  const chart = useChartTheme()
  const navigate = useNavigate()

  const [deletingId, setDeletingId] = useState<string | null>(null)

  const handleViewHistory = async (scanId: string) => {
    await loadScanRecord(scanId)
    navigate('/results')
  }

  const handleDeleteHistory = async (e: React.MouseEvent, scanId: string) => {
    e.preventDefault()
    e.stopPropagation()
    setDeletingId(scanId)
    await deleteScanRecord(scanId)
    setDeletingId(null)
  }

  useEffect(() => { if (project) loadHistory(project.path) }, [project?.path])
  useEffect(() => { if (scanResult) loadQualityReport(scanResult.id) }, [scanResult?.id])
  useEffect(() => { loadAllScanRecords() }, [])

  const radarData = useMemo(() => {
    if (qualityReport?.dimensions?.length) {
      return qualityReport.dimensions.map(d => ({ subject: d.name, score: d.score }))
    }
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
  const hasScan = scanResult !== null

  const stats = [
    { label: '总文件数', value: totalFiles, icon: FileCode, color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30', dot: 'bg-brand-500' },
    { label: '总问题数', value: totalIssues, icon: AlertTriangle, color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30', dot: 'bg-amber-500' },
    { label: '扫描耗时', value: scanDuration ? `${(scanDuration / 1000).toFixed(1)}s` : '—', icon: Clock, color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30', dot: 'bg-purple-500' },
    { label: '最近扫描', value: formatTime(lastScanTime), icon: Calendar, color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30', dot: 'bg-accent-500' },
  ]

  const quickActions = [
    { to: '/rules', icon: ClipboardPen, title: '规则管理', desc: '配置检测规则与自定义方案', color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30', border: 'border-brand-100' },
    { to: '/scanner', icon: ScanSearch, title: '专项检查', desc: '选择规则进行定向扫描', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30', border: 'border-amber-100' },
    { to: '/reports', icon: FileChartColumn, title: '查看报告', desc: '导出多格式质量报告', color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30', border: 'border-accent-100' },
  ]

  // ========== 无项目欢迎页 ==========
  if (!project) {
    return (
      <div className="h-full flex items-center justify-center px-6 py-10 relative overflow-hidden bg-dot-matrix">
        {/* 背景光晕 */}
        <div className="absolute inset-0 pointer-events-none overflow-hidden">
          <div className="absolute -top-32 -right-32 w-[500px] h-[500px] rounded-full bg-gradient-to-br from-brand-400/10 via-brand-500/5 to-transparent blur-3xl animate-float" />
          <div className="absolute -bottom-40 -left-40 w-[400px] h-[400px] rounded-full bg-gradient-to-tr from-accent-400/10 via-accent-500/5 to-transparent blur-3xl animate-float" style={{ animationDelay: '3s' }} />
          <div className="absolute top-1/3 left-1/2 -translate-x-1/2 w-[600px] h-[600px] rounded-full bg-gradient-radial from-brand-400/[0.04] via-transparent to-transparent blur-2xl" />
        </div>

        <div className="max-w-4xl w-full relative z-10">
          {/* Logo + 标题 */}
          <div className="text-center mb-12">
            {/* Logo with glow ring */}
            <div className="relative inline-block mb-6">
              <div className="absolute inset-0 rounded-2xl bg-gradient-to-br from-brand-400 to-accent-400 blur-xl opacity-20 dark:opacity-30 animate-glow-pulse" />
              <div className="relative p-0.5 rounded-2xl bg-gradient-to-br from-brand-400/30 via-accent-400/20 to-brand-400/30">
                <img
                  src={logoUrl}
                  alt="QI Logo"
                  className="w-16 h-16 rounded-2xl object-contain bg-surface-50 dark:bg-surface-900"
                  draggable={false}
                />
              </div>
            </div>

            {/* 状态标签 */}
            <div className="inline-flex items-center gap-2 px-3 py-1.5 rounded-full mb-7
              bg-brand-50/80 border border-brand-100/60 text-brand-700 text-xs font-medium
              dark:bg-brand-900/30 dark:border-brand-700/30 dark:text-brand-400
              backdrop-blur-sm">
              <span className="relative flex h-2 w-2">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-brand-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-2 w-2 bg-brand-500" />
              </span>
              <span className="font-mono text-[10px] tracking-wider">SYSTEM.ONLINE</span>
            </div>

            <h1 className="text-4xl font-extrabold text-surface-900 tracking-tight mb-4 dark:text-surface-100">
              欢迎使用{' '}
              <span className="text-gradient-cyber">QI</span>
            </h1>
            <p className="text-base text-surface-500 max-w-md mx-auto leading-relaxed dark:text-surface-400">
              智能代码质量检测平台 — 支持 React / Vue / 小程序等主流框架，一键生成专业质量报告。
            </p>
          </div>

          {/* 主区域 */}
          <div className="grid grid-cols-1 lg:grid-cols-5 gap-6 items-start">
            {/* 左侧 CTA */}
            <div className="lg:col-span-2 flex flex-col items-center lg:items-start text-center lg:text-left">
              <div className="relative group">
                {/* CTA glow background */}
                <div className="absolute -inset-1 bg-gradient-to-r from-brand-500 to-accent-500 rounded-xl opacity-20 blur-lg group-hover:opacity-40 transition-opacity duration-500" />
                <Link
                  to="/project"
                  className="btn btn-primary btn-lg relative inline-flex shadow-lg shadow-brand-500/20 group-hover:shadow-brand-500/30 transition-shadow"
                >
                  <FolderOpen size={18} />
                  打开项目开始检测
                  <ChevronRight size={16} className="ml-1 group-hover:translate-x-0.5 transition-transform" />
                </Link>
              </div>
              <p className="mt-4 mb-6 font-mono text-[11px] text-surface-400 dark:text-surface-500 flex items-center gap-1.5">
                <Terminal size={11} />
                支持 Electron 原生选择 · 剪贴板路径 · 目录树浏览
              </p>

              {/* 能力数据 */}
              <div className="grid grid-cols-3 gap-4 w-full max-w-sm">
                {[
                  { num: '35+', label: '内置规则' },
                  { num: '8', label: '检测维度' },
                  { num: '5', label: '报告格式' },
                ].map(stat => (
                  <div key={stat.label} className="text-center lg:text-left">
                    <div className="font-mono text-2xl font-bold text-surface-900 dark:text-surface-100 tabular-nums">
                      {stat.num}
                    </div>
                    <div className="font-mono text-[10px] text-surface-400 mt-1 tracking-wider uppercase dark:text-surface-500">
                      {stat.label}
                    </div>
                  </div>
                ))}
              </div>
            </div>

            {/* 右侧特性卡片 */}
            <div className="lg:col-span-3 grid grid-cols-2 gap-3">
              {[
                { icon: ClipboardPen, title: '内置规则', desc: '36 条覆盖 HTML/CSS/JS/React/Vue', color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30', glow: 'hover:shadow-[0_0_20px_-5px_rgb(58_69_232_/_0.2)]' },
                { icon: BookOpen, title: 'MD 自定义', desc: '上传 Markdown 自动生成规则', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30', glow: 'hover:shadow-[0_0_20px_-5px_rgb(217_119_6_/_0.2)]' },
                { icon: Gauge, title: '质量评分', desc: '六维度雷达图 S/A/B/C/D 评级', color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30', glow: 'hover:shadow-[0_0_20px_-5px_rgb(26_181_101_/_0.2)]' },
                { icon: Sparkles, title: '改进建议', desc: '按投入产出比排序优化方案', color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30', glow: 'hover:shadow-[0_0_20px_-5px_rgb(147_51_234_/_0.2)]' },
              ].map((feature, idx) => (
                <div
                  key={idx}
                  className={clsx(
                    'group relative p-4 rounded-xl border border-surface-200 bg-white',
                    'hover:border-surface-300 hover:-translate-y-0.5',
                    'transition-all duration-300',
                    'dark:bg-surface-800 dark:border-surface-800 dark:hover:border-surface-600',
                    feature.glow, 'dark:hover:shadow-[0_0_25px_-5px_rgb(110_143_255_/_0.15)]',
                  )}
                >
                  {/* 左上角编号 */}
                  <span className="absolute top-3 right-3 font-mono text-[10px] text-surface-300 dark:text-surface-600">
                    {String(idx + 1).padStart(2, '0')}
                  </span>
                  <div className={clsx('w-9 h-9 rounded-lg flex items-center justify-center mb-3', feature.bg)}>
                    <feature.icon size={18} className={feature.color} />
                  </div>
                  <h4 className="text-sm font-semibold text-surface-800 mb-1 dark:text-surface-200">{feature.title}</h4>
                  <p className="text-xs text-surface-400 leading-relaxed dark:text-surface-500">{feature.desc}</p>
                </div>
              ))}
            </div>
          </div>

          {/* 历次扫描记录 */}
          {allScanRecords.length > 0 && (
            <div className="mt-10">
              <div className="flex items-center justify-between mb-4">
                <div className="flex items-center gap-2">
                  <Activity size={15} className="text-brand-500" />
                  <span className="font-mono text-[10px] text-surface-400 uppercase tracking-widest dark:text-surface-500">
                    Scan Records
                  </span>
                </div>
                <Link to="/project" className="flex items-center gap-1 text-xs font-medium text-brand-600 hover:text-brand-700 transition-colors dark:text-brand-400 dark:hover:text-brand-300">
                  查看全部 <ChevronRight size={12} />
                </Link>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                {allScanRecords.slice(0, 6).map((item) => (
                  <div
                    key={item.id}
                    onClick={() => handleViewHistory(item.id)}
                    className="group flex items-center justify-between p-3 rounded-lg bg-white border border-surface-200 hover:border-surface-300 hover:-translate-y-0.5 transition-all duration-200 cursor-pointer dark:bg-surface-800 dark:border-surface-800 dark:hover:border-surface-600"
                  >
                    <div className="flex items-center gap-3 min-w-0">
                      <div className={clsx(
                        'w-10 h-10 rounded-lg flex items-center justify-center text-xs font-bold font-mono border flex-shrink-0',
                        GRADE_BG[item.grade],
                      )}>
                        {item.grade}
                      </div>
                      <div className="min-w-0">
                        <div className="text-sm font-medium text-surface-800 truncate dark:text-surface-200">
                          {item.projectName || item.projectPath.split('/').pop() || item.projectPath}
                        </div>
                        <div className="flex items-center gap-2 mt-0.5">
                          <span className="font-mono text-xs tabular-nums text-surface-600 dark:text-surface-400">
                            {Number(item.overallScore).toFixed(1)} 分
                          </span>
                          <span className="text-surface-300 dark:text-surface-600">·</span>
                          <span className="text-xs text-surface-400 dark:text-surface-500">
                            {formatTime(item.timestamp)}
                          </span>
                        </div>
                      </div>
                    </div>
                    <div className="flex items-center gap-2 flex-shrink-0 ml-2">
                      <span className="text-xs text-surface-400 dark:text-surface-500 tabular-nums">
                        {item.totalIssues} 问题
                      </span>
                      <button
                        onClick={(e) => handleDeleteHistory(e, item.id)}
                        disabled={deletingId === item.id}
                        className="p-1 rounded-md text-surface-300 hover:text-red-500 hover:bg-red-50 opacity-0 group-hover:opacity-100 transition-all dark:text-surface-600 dark:hover:text-red-400 dark:hover:bg-red-900/20"
                        title="删除此记录"
                      >
                        {deletingId === item.id
                          ? <Loader2 size={13} className="animate-spin" />
                          : <Trash2 size={13} />
                        }
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* 底部快速入口 */}
          <div className="mt-10 pt-8 border-t border-surface-200/60 dark:border-surface-800/60">
            <div className="flex items-center justify-between flex-wrap gap-3">
              <span className="font-mono text-[10px] text-surface-400 uppercase tracking-widest dark:text-surface-500">
                Quick Access
              </span>
              <div className="flex items-center gap-1">
                {quickActions.map(action => (
                  <Link
                    key={action.to}
                    to={action.to}
                    className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg
                      text-xs font-medium text-surface-500 hover:text-brand-600 hover:bg-brand-50/60
                      transition-colors
                      dark:text-surface-400 dark:hover:text-brand-400 dark:hover:bg-brand-900/20"
                  >
                    <action.icon size={13} />
                    {action.title}
                  </Link>
                ))}
              </div>
            </div>
          </div>
        </div>
      </div>
    )
  }

  // ========== 已选项目仪表盘 ==========
  return (
    <div className="p-6 space-y-5 bg-dot-matrix">
      {/* 标题栏 */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <div className="w-8 h-8 rounded-lg bg-gradient-to-br from-brand-500 to-brand-600 flex items-center justify-center shadow-sm shadow-brand-500/20">
            <Cpu size={15} className="text-white" />
          </div>
          <div>
            <h1 className="text-lg font-bold text-surface-900 dark:text-surface-100 flex items-center gap-2">
              {project.name}
              <span className="font-mono text-[10px] px-1.5 py-0.5 rounded font-normal bg-surface-100 text-surface-400 dark:bg-surface-800 dark:text-surface-500">
                {project.framework === 'react' ? 'REACT' : project.framework === 'vue' ? 'VUE' : project.framework?.toUpperCase()}
              </span>
            </h1>
            <p className="font-mono text-[11px] text-surface-400 truncate max-w-lg dark:text-surface-500 flex items-center gap-1">
              <Terminal size={10} />
              {project.path}
            </p>
          </div>
        </div>
        <Link to="/scanner" className="btn btn-primary relative group overflow-hidden">
          {/* 按钮闪光 */}
          <span className="absolute inset-0 bg-gradient-to-r from-transparent via-white/20 to-transparent -translate-x-full group-hover:translate-x-full transition-transform duration-700" />
          <Zap size={15} className="relative" />
          <span className="relative">一键全量扫描</span>
        </Link>
      </div>

      {/* 评分卡 + 雷达图 */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-5">
        {/* 评分卡 —— 核心视觉焦点 */}
        <div className={clsx(
          'relative overflow-hidden rounded-xl bg-white border border-surface-200 p-6',
          'flex flex-col items-center justify-center',
          'dark:bg-surface-900 dark:border-surface-800',
          'transition-shadow duration-500',
          GRADE_GLOW[grade],
        )}>
          {/* 评分卡扫描线 */}
          <ScanBeam />
          {/* 渐变底纹 */}
          <div className="absolute inset-0 bg-gradient-to-b from-transparent via-transparent to-brand-50/20 pointer-events-none dark:to-brand-900/10" />
          {/* 装饰角标 */}
          <CornerBrackets />

          <span className="font-mono text-[10px] text-surface-400 uppercase tracking-[0.2em] mb-4 relative dark:text-surface-500">
            Quality Score
          </span>

          {/* 分数与光环 */}
          <div className="relative mb-3">
            {/* 呼吸光环 */}
            <div className="absolute inset-0 rounded-full bg-gradient-to-br from-brand-400/10 to-accent-400/10 blur-xl scale-150 animate-glow-pulse" />
            <div className={clsx(
              'relative w-28 h-28 rounded-full flex items-center justify-center',
              'bg-gradient-to-br from-brand-50 to-accent-50 border-2',
              'dark:from-brand-900/30 dark:to-accent-900/20',
              grade === 'S' && 'border-accent-300 dark:border-accent-600',
              grade === 'A' && 'border-brand-300 dark:border-brand-600',
              grade === 'B' && 'border-amber-300 dark:border-amber-600',
              grade === 'C' && 'border-orange-300 dark:border-orange-600',
              grade === 'D' && 'border-red-300 dark:border-red-600',
            )}>
              <div className="text-center">
                <span className="font-mono text-4xl font-extrabold text-surface-900 dark:text-surface-100 tabular-nums leading-none">
                  {Number(overallScore).toFixed(1)}
                </span>
              </div>
            </div>
          </div>

          {/* 满分参考 */}
          <span className="font-mono text-[10px] text-surface-400 mb-4 dark:text-surface-500">/ 100</span>

          {/* 评级徽章 */}
          <div className={clsx(
            'px-5 py-1.5 rounded-full border text-sm font-bold relative backdrop-blur-sm',
            GRADE_BG[grade],
          )}>
            <span className="font-mono">{grade}</span> 级
          </div>

          {qualityReport?.scoreChange !== undefined && qualityReport.scoreChange !== 0 && (
            <div className={clsx(
              'flex items-center gap-1 mt-3 text-xs font-medium relative',
              qualityReport.scoreChange >= 0 ? 'text-accent-600 dark:text-accent-400' : 'text-red-600 dark:text-red-400'
            )}>
              <TrendingUp size={13} className={qualityReport.scoreChange < 0 ? 'rotate-180' : ''} />
              <span className="font-mono tabular-nums">
                {qualityReport.scoreChange > 0 ? '+' : ''}{qualityReport.scoreChange}
              </span>
            </div>
          )}
        </div>

        {/* 雷达图 */}
        <DataPanel className="p-6 lg:col-span-2">
          <span className="font-mono text-[10px] text-surface-400 uppercase tracking-[0.15em] mb-4 block dark:text-surface-500">
            Dimension Analysis
          </span>
          <ResponsiveContainer width="100%" height={240}>
            <RadarChart data={radarData}>
              <PolarGrid stroke={chart.gridStroke} strokeWidth={0.5} strokeDasharray="3 3" />
              <PolarAngleAxis
                dataKey="subject"
                tick={{ fontSize: 11, fill: chart.axisTick, fontWeight: 500, fontFamily: 'inherit' }}
              />
              <Radar
                dataKey="score"
                stroke={chart.primary}
                fill={chart.primary}
                fillOpacity={0.1}
                strokeWidth={2}
                dot={{ r: 3, fill: chart.primary, strokeWidth: 0 }}
                activeDot={{ r: 5, stroke: chart.primary, strokeWidth: 2, fill: '#fff' }}
              />
            </RadarChart>
          </ResponsiveContainer>
        </DataPanel>
      </div>

      {/* 统计卡片 */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
        {stats.map((stat, i) => (
          <DataPanel key={stat.label} className="p-4" glow>
            <div className="relative">
              <div className="flex items-center justify-between mb-3">
                <span className="font-mono text-[10px] text-surface-400 uppercase tracking-wider dark:text-surface-500">
                  {stat.label}
                </span>
                <div className="flex items-center gap-1.5">
                  <span className={clsx('w-1.5 h-1.5 rounded-full', stat.dot)} />
                  <div className={clsx('w-7 h-7 rounded-md flex items-center justify-center', stat.bg)}>
                    <stat.icon size={13} className={stat.color} />
                  </div>
                </div>
              </div>
              <div className={clsx(
                'text-2xl font-bold text-surface-900 dark:text-surface-100',
                typeof stat.value === 'number' ? 'font-mono tabular-nums' : 'font-mono'
              )}>
                {stat.value}
              </div>
              {/* 底部进度条 — 纯装饰 */}
              <div className="mt-3 h-0.5 rounded-full bg-surface-100 dark:bg-surface-800 overflow-hidden">
                <div
                  className={clsx('h-full rounded-full transition-all duration-1000', stat.dot)}
                  style={{ width: `${Math.min(100, 15 + i * 25)}%` }}
                />
              </div>
            </div>
          </DataPanel>
        ))}
      </div>

      {/* 最近扫描 + 快捷操作 */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        {/* 最近扫描 */}
        <DataPanel className="p-6">
          <div className="flex items-center justify-between mb-5">
            <div className="flex items-center gap-2">
              <Activity size={15} className="text-brand-500" />
              <span className="font-mono text-[10px] text-surface-400 uppercase tracking-[0.15em] dark:text-surface-500">
                Recent Scans
              </span>
            </div>
            <Link to="/results" className="flex items-center gap-1 text-xs font-medium text-brand-600 hover:text-brand-700 transition-colors dark:text-brand-400 dark:hover:text-brand-300">
              查看全部 <ChevronRight size={12} />
            </Link>
          </div>
          {history.length === 0 ? (
            <div className="py-10 text-center">
              <Activity size={28} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
              <p className="text-sm text-surface-400 dark:text-surface-500">暂无扫描记录</p>
              <Link to="/scanner" className="btn btn-sm btn-primary mt-3">开始首次扫描</Link>
            </div>
          ) : (
            <div className="space-y-1">
              {history.slice(0, 5).map((item, idx) => (
                <div
                  key={item.id}
                  className="group flex items-center justify-between p-3 rounded-lg hover:bg-surface-50 transition-colors dark:hover:bg-surface-800/50"
                  style={{ animationDelay: `${idx * 80}ms` }}
                >
                  <div className="flex items-center gap-3">
                    <div className={clsx(
                      'w-10 h-10 rounded-lg flex items-center justify-center text-xs font-bold font-mono border',
                      GRADE_BG[item.grade],
                    )}>
                      {item.grade}
                    </div>
                    <div>
                      <div className="text-sm font-medium text-surface-800 dark:text-surface-200">
                        <span className="font-mono tabular-nums">{Number(item.overallScore).toFixed(1)}</span>
                        <span className="text-xs text-surface-400 font-normal ml-0.5">分</span>
                      </div>
                      <div className="text-[11px] text-surface-400 dark:text-surface-500 font-mono">
                        {formatTime(item.timestamp)} · {item.totalIssues} issues
                      </div>
                    </div>
                  </div>
                  <span className="font-mono text-[11px] text-surface-400 tabular-nums dark:text-surface-500">
                    {(item.duration / 1000).toFixed(1)}s
                  </span>
                </div>
              ))}
            </div>
          )}
        </DataPanel>

        {/* 快捷操作 */}
        <DataPanel className="p-6">
          <div className="flex items-center gap-2 mb-5">
            <Zap size={15} className="text-brand-500" />
            <span className="font-mono text-[10px] text-surface-400 uppercase tracking-[0.15em] dark:text-surface-500">
              Quick Actions
            </span>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            {quickActions.map((action, idx) => {
              const gradients = [
                'from-brand-500 to-brand-600',
                'from-amber-500 to-amber-600',
                'from-accent-500 to-accent-600',
              ]
              const iconBgs = ['bg-brand-50/60 dark:bg-brand-900/30', 'bg-amber-50/60 dark:bg-amber-900/30', 'bg-accent-50/60 dark:bg-accent-900/30']
              const glows = [
                'hover:shadow-[0_4px_20px_-5px_rgb(58_69_232_/_0.25)]',
                'hover:shadow-[0_4px_20px_-5px_rgb(217_119_6_/_0.25)]',
                'hover:shadow-[0_4px_20px_-5px_rgb(26_181_101_/_0.25)]',
              ]
              return (
                <Link
                  key={action.to}
                  to={action.to}
                  className={clsx(
                    'group relative overflow-hidden rounded-xl bg-white border border-surface-200',
                    'hover:-translate-y-0.5 transition-all duration-300 p-5',
                    'dark:bg-surface-800 dark:border-surface-800 dark:hover:border-surface-600',
                    glows[idx],
                    'dark:hover:shadow-[0_4px_25px_-5px_rgb(110_143_255_/_0.2)]',
                  )}
                >
                  {/* 顶部彩色渐变条 */}
                  <div className={clsx('absolute top-0 left-0 right-0 h-0.5 bg-gradient-to-r opacity-70 group-hover:opacity-100 transition-opacity', gradients[idx])} />
                  <div className="flex items-center gap-3 mb-3">
                    <div className={clsx('w-9 h-9 rounded-lg flex items-center justify-center', iconBgs[idx])}>
                      <action.icon size={18} className={action.color} />
                    </div>
                    <h4 className="text-sm font-semibold text-surface-800 dark:text-surface-200">{action.title}</h4>
                  </div>
                  <p className="text-[11px] text-surface-400 leading-relaxed dark:text-surface-500 font-mono">
                    {action.desc}
                  </p>
                  <div className="mt-4 flex items-center gap-1 text-[11px] font-medium font-mono text-surface-400 group-hover:text-brand-600 transition-colors dark:text-surface-500 dark:group-hover:text-brand-400">
                    cd /{action.to.replace('/', '')}
                    <ArrowRight size={10} className="group-hover:translate-x-0.5 transition-transform opacity-0 group-hover:opacity-100" />
                  </div>
                </Link>
              )
            })}
          </div>
        </DataPanel>
      </div>
    </div>
  )
}
