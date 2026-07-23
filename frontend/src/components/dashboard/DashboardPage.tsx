import { useEffect, useMemo } from 'react'
import { Link } from 'react-router-dom'
import { useStore } from '../../store'
import {
  RadarChart, PolarGrid, PolarAngleAxis, Radar,
  ResponsiveContainer,
} from 'recharts'
import {
  Zap, FolderOpen, BarChart3,
  FileCode, AlertTriangle, Clock, Calendar, ArrowRight,
  Activity, TrendingUp,
  ScanSearch, ClipboardPen, FileChartColumn,
  BookOpen, Gauge, Sparkles,
} from 'lucide-react'
import clsx from 'clsx'
import { useChartTheme } from '../../utils/chartTheme'
import type { QualityGrade, Severity } from '../../types'
// 项目 logo 图片
import logoUrl from '../../assets/images/logo.png'

const GRADE_STYLE: Record<QualityGrade, string> = {
  S: 'from-accent-500 to-accent-600',
  A: 'from-brand-500 to-brand-600',
  B: 'from-amber-500 to-amber-600',
  C: 'from-orange-500 to-orange-600',
  D: 'from-red-500 to-red-600',
}

const GRADE_BG: Record<QualityGrade, string> = {
  S: 'bg-accent-50 text-accent-700 border-accent-200 dark:bg-accent-900/30 dark:text-accent-400',
  A: 'bg-brand-50 text-brand-700 border-brand-200 dark:bg-brand-900/30 dark:text-brand-400',
  B: 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-900/30 dark:text-amber-400',
  C: 'bg-orange-50 text-orange-700 border-orange-200 dark:bg-orange-900/30 dark:text-orange-400',
  D: 'bg-red-50 text-red-700 border-red-200 dark:bg-red-900/30 dark:text-red-400',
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

export default function DashboardPage() {
  const project = useStore(s => s.project)
  const scanResult = useStore(s => s.scanResult)
  const qualityReport = useStore(s => s.qualityReport)
  const history = useStore(s => s.history)
  const loadHistory = useStore(s => s.loadHistory)
  const loadQualityReport = useStore(s => s.loadQualityReport)
  const chart = useChartTheme()

  useEffect(() => { if (project) loadHistory(project.path) }, [project?.path])
  useEffect(() => { if (scanResult) loadQualityReport(scanResult.id) }, [scanResult?.id])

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
    { label: '总文件数', value: totalFiles, icon: FileCode, color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30' },
    { label: '总问题数', value: totalIssues, icon: AlertTriangle, color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
    { label: '扫描耗时', value: scanDuration ? `${(scanDuration / 1000).toFixed(1)}s` : '—', icon: Clock, color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30' },
    { label: '最近扫描', value: formatTime(lastScanTime), icon: Calendar, color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30' },
  ]

  const quickActions = [
    { to: '/rules', icon: ClipboardPen, title: '规则管理', desc: '配置检测规则与自定义方案', color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30', border: 'border-brand-100' },
    { to: '/scanner', icon: ScanSearch, title: '专项检查', desc: '选择规则进行定向扫描', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30', border: 'border-amber-100' },
    { to: '/reports', icon: FileChartColumn, title: '查看报告', desc: '导出多格式质量报告', color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30', border: 'border-accent-100' },
  ]

  // 无项目
  if (!project) {
    return (
      <div className="h-full flex items-center justify-center px-6 py-10 relative overflow-hidden">
        {/* 背景装饰 */}
        <div className="absolute inset-0 pointer-events-none">
          <div className="absolute -top-40 -right-40 w-96 h-96 rounded-full bg-gradient-to-br from-brand-100/30 to-brand-50/10 blur-3xl dark:from-brand-900/30 dark:to-brand-900/10" />
          <div className="absolute -bottom-32 -left-32 w-80 h-80 rounded-full bg-gradient-to-tr from-accent-100/25 to-brand-50/5 blur-3xl dark:from-accent-900/20 dark:to-brand-900/5" />
        </div>

        <div className="max-w-4xl w-full relative">
          {/* 顶部：Logo + 标题 */}
          <div className="text-center mb-12">
            {/* 项目 Logo */}
            <img
              src={logoUrl}
              alt="QI Logo"
              className="w-16 h-16 mx-auto mb-5 rounded-2xl object-contain shadow-lg shadow-brand-500/10"
              draggable={false}
            />
            <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full
              bg-brand-50 border border-brand-100/60 text-brand-700 text-xs font-medium mb-6
              dark:bg-brand-900/30 dark:text-brand-400">
              <span className="w-1.5 h-1.5 rounded-full bg-brand-500 animate-pulse" />
              质量检测 · 全栈覆盖
            </div>
            <h1 className="text-4xl font-extrabold text-surface-900 tracking-tight mb-3 dark:text-surface-100">
              欢迎使用 <span className="bg-gradient-to-r from-brand-600 to-brand-700 bg-clip-text text-transparent dark:from-brand-400 dark:to-brand-300">QI</span>
            </h1>
            <p className="text-base text-surface-500 max-w-md mx-auto leading-relaxed dark:text-surface-400">
              智能代码质量检测平台 — 支持 React / Vue / 小程序等主流框架，
              一键生成专业质量报告。
            </p>
          </div>

          {/* 主区域：CTA + 功能特性 */}
          <div className="grid grid-cols-1 lg:grid-cols-5 gap-6 items-center">
            {/* 左侧：CTA */}
            <div className="lg:col-span-2 flex flex-col items-center lg:items-start text-center lg:text-left">
              <Link to="/project" className="btn btn-primary btn-lg inline-flex mb-3 shadow-lg shadow-brand-500/20">
                <FolderOpen size={18} />
                打开项目开始检测
              </Link>
              <p className="text-xs text-surface-400 mb-6 dark:text-surface-500">
                支持 <span className="text-surface-600 font-medium dark:text-surface-400">Electron 原生选择</span> · 剪贴板路径 · 目录树浏览
              </p>

              {/* 数据 */}
              <div className="grid grid-cols-3 gap-3 w-full max-w-sm">
                {[
                  { num: '35+', label: '内置规则' },
                  { num: '8', label: '检测维度' },
                  { num: '5', label: '报告格式' },
                ].map(stat => (
                  <div key={stat.label} className="text-center lg:text-left">
                    <div className="text-2xl font-bold text-surface-900 dark:text-surface-100">{stat.num}</div>
                    <div className="text-xs text-surface-400 mt-0.5 dark:text-surface-500">{stat.label}</div>
                  </div>
                ))}
              </div>
            </div>

            {/* 右侧：核心功能特性 */}
            <div className="lg:col-span-3 grid grid-cols-2 gap-3">
              {[
                { icon: ClipboardPen, title: '内置规则', desc: '36 条覆盖 HTML/CSS/JS/React/Vue', color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30' },
                { icon: BookOpen, title: 'MD 自定义', desc: '上传 Markdown 自动生成规则', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
                { icon: Gauge, title: '质量评分', desc: '六维度雷达图 S/A/B/C/D 评级', color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30' },
                { icon: Sparkles, title: '改进建议', desc: '按投入产出比排序优化方案', color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30' },
              ].map((feature, idx) => (
                <div
                  key={idx}
                  className="group p-4 rounded-xl border border-surface-200 bg-white
                    hover:border-surface-300 hover:shadow-card-hover
                    transition-all duration-200
                    dark:bg-surface-800 dark:border-surface-800 dark:hover:border-surface-600"
                >
                  <div className={clsx('w-9 h-9 rounded-lg flex items-center justify-center mb-3', feature.bg)}>
                    <feature.icon size={18} className={feature.color} />
                  </div>
                  <h4 className="text-sm font-semibold text-surface-800 mb-1 dark:text-surface-200">{feature.title}</h4>
                  <p className="text-xs text-surface-400 leading-relaxed dark:text-surface-500">{feature.desc}</p>
                </div>
              ))}
            </div>
          </div>

          {/* 底部：快速入口 */}
          <div className="mt-10 pt-8 border-t border-surface-200 dark:border-surface-800">
            <div className="flex items-center justify-between flex-wrap gap-3">
              <span className="text-xs text-surface-400 dark:text-surface-500">其他入口</span>
              <div className="flex items-center gap-2">
                {quickActions.map(action => (
                  <Link
                    key={action.to}
                    to={action.to}
                    className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg
                      text-xs text-surface-600 hover:text-brand-700 hover:bg-brand-50
                      transition-colors
                      dark:text-surface-400 dark:hover:text-brand-400 dark:hover:bg-brand-900/30"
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

  return (
    <div className="p-6 space-y-6">
      {/* 标题 + 扫描按钮 */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">{project.name}</h1>
          <div className="flex items-center gap-2 mt-1">
            <span className="badge badge-brand text-[10px] px-2">
              {project.framework === 'react' ? 'React' : project.framework === 'vue' ? 'Vue' : project.framework}
            </span>
            <span className="text-xs text-surface-400 font-mono dark:text-surface-500">{project.path}</span>
          </div>
        </div>
        <Link to="/scanner" className="btn btn-primary">
          <Zap size={16} />
          一键全量扫描
        </Link>
      </div>

      {/* 评分卡 + 雷达图 */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-5">
        {/* 评分 */}
        <div className="card p-6 flex flex-col items-center justify-center relative overflow-hidden">
          <div className="absolute inset-0 bg-gradient-to-b from-transparent via-transparent to-brand-50/30 pointer-events-none dark:to-brand-900/20" />
          <span className="text-xs text-surface-400 uppercase tracking-wider mb-3 relative dark:text-surface-500">质量评分</span>
          <div className="flex items-baseline gap-1.5 relative">
            <span className="text-5xl font-extrabold text-surface-900 tracking-tight dark:text-surface-100">
              {Number(overallScore).toFixed(1)}
            </span>
            <span className="text-sm text-surface-400 dark:text-surface-500">/ 100</span>
          </div>
          <div className={clsx(
            'mt-4 px-4 py-1.5 rounded-full border text-sm font-bold relative',
            GRADE_BG[grade]
          )}>
            {grade} 级
          </div>
          {qualityReport?.scoreChange !== undefined && qualityReport.scoreChange !== 0 && (
            <div className={clsx(
              'flex items-center gap-1 mt-3 text-xs font-medium relative',
              qualityReport.scoreChange >= 0 ? 'text-accent-600 dark:text-accent-400' : 'text-red-600 dark:text-red-400'
            )}>
              <TrendingUp size={14} className={qualityReport.scoreChange < 0 ? 'rotate-180' : ''} />
              {qualityReport.scoreChange > 0 ? '+' : ''}{qualityReport.scoreChange}
            </div>
          )}
        </div>

        {/* 雷达图 */}
        <div className="card p-6 lg:col-span-2">
          <h3 className="text-xs text-surface-400 uppercase tracking-wider mb-4 dark:text-surface-500">质量维度分析</h3>
          <ResponsiveContainer width="100%" height={240}>
            <RadarChart data={radarData}>
              <PolarGrid stroke={chart.gridStroke} strokeWidth={0.5} />
              <PolarAngleAxis dataKey="subject" tick={{ fontSize: 12, fill: chart.axisTick, fontWeight: 500 }} />
              <Radar dataKey="score" stroke={chart.primary} fill={chart.primary} fillOpacity={0.08} strokeWidth={2} />
            </RadarChart>
          </ResponsiveContainer>
        </div>
      </div>

      {/* 统计卡片 */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
        {stats.map(stat => (
          <div key={stat.label} className="card p-4">
            <div className="flex items-center justify-between mb-3">
              <span className="text-xs text-surface-400 dark:text-surface-500">{stat.label}</span>
              <div className={clsx('w-8 h-8 rounded-lg flex items-center justify-center', stat.bg)}>
                <stat.icon size={15} className={stat.color} />
              </div>
            </div>
            <div className="text-xl font-bold text-surface-900 dark:text-surface-100">{stat.value}</div>
          </div>
        ))}
      </div>

      {/* 最近扫描 + 快捷操作 */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        {/* 最近扫描 */}
        <div className="card p-6">
          <div className="flex items-center justify-between mb-4">
            <h3 className="text-sm font-semibold text-surface-800 dark:text-surface-200">最近扫描</h3>
            <Link to="/results" className="text-xs text-brand-600 hover:text-brand-700 flex items-center gap-1 font-medium dark:text-brand-400 dark:hover:text-brand-300">
              查看全部 <ArrowRight size={12} />
            </Link>
          </div>
          {history.length === 0 ? (
            <div className="py-10 text-center">
              <Activity size={28} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
              <p className="text-sm text-surface-400 dark:text-surface-500">暂无扫描记录</p>
              <Link to="/scanner" className="btn btn-sm btn-primary mt-3">开始首次扫描</Link>
            </div>
          ) : (
            <div className="space-y-1.5">
              {history.slice(0, 5).map(item => (
                <div key={item.id} className="flex items-center justify-between p-3 rounded-lg hover:bg-surface-50 transition-colors dark:hover:bg-surface-800">
                  <div className="flex items-center gap-3">
                    <div className={clsx(
                      'w-10 h-10 rounded-lg flex items-center justify-center text-xs font-bold',
                      GRADE_BG[item.grade]
                    )}>
                      {item.grade}
                    </div>
                    <div>
                      <div className="text-sm font-medium text-surface-800 dark:text-surface-200">{Number(item.overallScore).toFixed(1)} 分</div>
                      <div className="text-xs text-surface-400 dark:text-surface-500">{formatTime(item.timestamp)} · {item.totalIssues} 个问题</div>
                    </div>
                  </div>
                  <span className="text-xs text-surface-400 dark:text-surface-500">{(item.duration / 1000).toFixed(1)}s</span>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* 快捷操作 */}
        <div className="card p-6">
          <h3 className="text-sm font-semibold text-surface-800 mb-4 dark:text-surface-200">快捷操作</h3>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            {quickActions.map((action, idx) => {
              const gradients = [
                'from-brand-500 to-brand-600',
                'from-amber-500 to-amber-600',
                'from-accent-500 to-accent-600',
              ]
              const iconBgs = ['bg-brand-50/60 dark:bg-brand-900/30', 'bg-amber-50/60 dark:bg-amber-900/30', 'bg-accent-50/60 dark:bg-accent-900/30']
              return (
                <Link
                  key={action.to}
                  to={action.to}
                  className="group relative overflow-hidden rounded-xl bg-white border border-surface-200
                    hover:shadow-card-hover hover:border-surface-300 transition-all duration-200 p-5
                    dark:bg-surface-800 dark:border-surface-800 dark:hover:border-surface-600"
                >
                  {/* 顶部彩色条 */}
                  <div className={clsx('absolute top-0 left-0 right-0 h-1 bg-gradient-to-r', gradients[idx])} />
                  <div className="flex items-center gap-3 mb-3">
                    <div className={clsx('w-10 h-10 rounded-lg flex items-center justify-center', iconBgs[idx])}>
                      <action.icon size={20} className={action.color} />
                    </div>
                    <h4 className="text-sm font-semibold text-surface-800 dark:text-surface-200">{action.title}</h4>
                  </div>
                  <p className="text-xs text-surface-400 leading-relaxed dark:text-surface-500">{action.desc}</p>
                  <div className="mt-3 flex items-center gap-1 text-xs font-medium text-surface-400 group-hover:text-brand-600 transition-colors dark:text-surface-500 dark:group-hover:text-brand-400">
                    前往
                    <ArrowRight size={11} className="group-hover:translate-x-0.5 transition-transform" />
                  </div>
                </Link>
              )
            })}
          </div>
        </div>
      </div>
    </div>
  )
}
