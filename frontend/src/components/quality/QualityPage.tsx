import { useEffect, useState, useMemo } from 'react'
import { Link } from 'react-router-dom'
import { useStore } from '../../store'
import {
  RadarChart, PolarGrid, PolarAngleAxis, Radar,
  LineChart, Line, XAxis, YAxis, CartesianGrid, Tooltip,
  ResponsiveContainer,
} from 'recharts'
import {
  BarChart3, Clock, TrendingUp, TrendingDown, FileText,
  Search, Flame, Zap, Calendar, Target, ArrowRight,
} from 'lucide-react'
import clsx from 'clsx'
import { useChartTheme } from '../../utils/chartTheme'
import type { QualityGrade, ImprovementItem } from '../../types'

const GRADE_COLORS: Record<QualityGrade, string> = {
  S: 'text-green-600 bg-green-50 border-green-200 dark:bg-accent-900/30 dark:text-accent-400 dark:border-accent-800',
  A: 'text-blue-600 bg-blue-50 border-blue-200 dark:bg-brand-900/30 dark:text-brand-400 dark:border-brand-800',
  B: 'text-amber-600 bg-amber-50 border-amber-200 dark:bg-amber-900/30 dark:text-amber-400 dark:border-amber-800',
  C: 'text-orange-600 bg-orange-50 border-orange-200 dark:bg-orange-900/30 dark:text-orange-400 dark:border-orange-800',
  D: 'text-red-600 bg-red-50 border-red-200 dark:bg-red-900/30 dark:text-red-400 dark:border-red-800',
}

const EFFORT_CONFIG = {
  low: { label: '低', color: 'badge-success' },
  medium: { label: '中', color: 'badge-warning' },
  high: { label: '高', color: 'badge-error' },
}

const IMPACT_CONFIG = {
  low: { label: '低', color: 'badge-hint' },
  medium: { label: '中', color: 'badge-info' },
  high: { label: '高', color: 'badge-success' },
}

type ImprovementTab = 'quickWin' | 'this-week' | 'this-iteration'

export default function QualityPage() {
  const scanResult = useStore(s => s.scanResult)
  const qualityReport = useStore(s => s.qualityReport)
  const improvements = useStore(s => s.improvements)
  const history = useStore(s => s.history)
  const loadQualityReport = useStore(s => s.loadQualityReport)
  const chart = useChartTheme()
  const [improvementTab, setImprovementTab] = useState<ImprovementTab>('quickWin')

  useEffect(() => {
    if (scanResult) {
      loadQualityReport(scanResult.id)
    }
  }, [scanResult?.id])

  // Radar chart data
  const radarData = useMemo(() => {
    if (qualityReport?.dimensions?.length) {
      return qualityReport.dimensions.map(d => ({
        subject: d.name,
        score: d.score,
      }))
    }
    return [
      { subject: '代码规范', score: 0 },
      { subject: '潜在缺陷', score: 0 },
      { subject: '性能', score: 0 },
      { subject: '安全', score: 0 },
      { subject: '可维护性', score: 0 },
      { subject: '工程化', score: 0 },
    ]
  }, [qualityReport])

  // Trend data from history or mock
  const trendData = useMemo(() => {
    if (history.length > 0) {
      return [...history]
        .reverse()
        .slice(-10)
        .map(h => ({
          date: new Date(h.timestamp).toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' }),
          score: h.overallScore,
        }))
    }
    return [
      { date: '初始', score: 0 },
    ]
  }, [history])

  // File heatmap — top 5 files with most issues
  const fileHeatmap = useMemo(() => {
    if (!scanResult) return []
    const fileCounts: Record<string, number> = {}
    scanResult.issues.forEach(issue => {
      const file = issue.file.split('/').pop() || issue.file
      fileCounts[file] = (fileCounts[file] || 0) + 1
    })
    return Object.entries(fileCounts)
      .sort((a, b) => b[1] - a[1])
      .slice(0, 5)
      .map(([file, count]) => ({ file, count }))
  }, [scanResult])

  const maxFileCount = fileHeatmap[0]?.count || 1

  // Filtered improvements
  const filteredImprovements = useMemo(() => {
    if (improvements.length === 0) {
      // Mock data
      const mock: ImprovementItem[] = [
        { id: 'm1', priority: 'immediate', title: '修复 Error 级别问题', description: '处理所有 Error 级别的代码缺陷，这些可能导致运行时崩溃', effort: 'medium', impact: 'high', affectedFiles: 5, quickWin: true },
        { id: 'm2', priority: 'this-week', title: '移除未使用的依赖', description: '清理 package.json 中未引用的 npm 包，减少包体积', effort: 'low', impact: 'medium', affectedFiles: 3, quickWin: true },
        { id: 'm3', priority: 'this-week', title: '统一代码格式化', description: '引入 Prettier + ESLint 统一代码风格', effort: 'low', impact: 'medium', affectedFiles: 42, quickWin: false },
        { id: 'm4', priority: 'this-iteration', title: '重构大型组件', description: '拆分超过 300 行的组件，提高可维护性', effort: 'high', impact: 'high', affectedFiles: 8, quickWin: false },
        { id: 'm5', priority: 'this-iteration', title: '添加单元测试', description: '为核心工具函数和组件添加测试用例', effort: 'high', impact: 'high', affectedFiles: 20, quickWin: false },
      ]
      if (improvementTab === 'quickWin') return mock.filter(i => i.quickWin)
      if (improvementTab === 'this-week') return mock.filter(i => i.priority === 'this-week')
      return mock.filter(i => i.priority === 'this-iteration')
    }
    if (improvementTab === 'quickWin') return improvements.filter(i => i.quickWin)
    if (improvementTab === 'this-week') return improvements.filter(i => i.priority === 'this-week')
    return improvements.filter(i => i.priority === 'this-iteration')
  }, [improvements, improvementTab])

  if (!scanResult) {
    return (
      <div className="p-6">
        <div className="max-w-md mx-auto mt-16">
          <div className="card p-10 text-center">
            <div className="w-16 h-16 rounded-2xl bg-surface-50 flex items-center justify-center mx-auto mb-4 dark:bg-surface-800">
              <BarChart3 size={32} className="text-surface-300 dark:text-surface-600" />
            </div>
            <h3 className="text-base font-medium text-surface-700 mb-2 dark:text-surface-300">暂无质量分析数据</h3>
            <p className="text-sm text-surface-400 mb-6 dark:text-surface-500">请先执行一次扫描以查看质量分析</p>
            <Link to="/scanner" className="btn btn-primary">
              <Search size={16} />
              前往扫描
            </Link>
          </div>
        </div>
      </div>
    )
  }

  const score = qualityReport?.overallScore ?? 0
  const grade = qualityReport?.grade ?? 'B'
  const scoreChange = qualityReport?.scoreChange
  const techDebt = qualityReport?.techDebtHours ?? 0

  return (
    <div className="p-6 space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">质量分析</h1>
          <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">代码质量综合评估与改进建议</p>
        </div>
        <Link to="/reports" className="btn btn-primary btn-sm">
          <FileText size={14} />
          导出质量报告
        </Link>
      </div>

      {/* Top row: score + radar */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        {/* Score card */}
        <div className="card p-6 flex flex-col items-center justify-center">
          <span className="text-sm text-surface-500 mb-2 dark:text-surface-400">综合质量评分</span>
          <div className="flex items-baseline gap-2">
            <span className="text-5xl font-bold text-surface-900 dark:text-surface-100">{Number(score).toFixed(1)}</span>
            <span className="text-lg text-surface-400 dark:text-surface-500">/ 100</span>
          </div>
          <div className={clsx(
            'mt-3 px-4 py-1 rounded-full border text-lg font-bold',
            GRADE_COLORS[grade]
          )}>
            {grade} 级
          </div>
          {scoreChange !== undefined && (
            <div className={clsx(
              'flex items-center gap-1 mt-3 text-sm font-medium',
              scoreChange >= 0 ? 'text-green-600 dark:text-green-400' : 'text-red-600 dark:text-red-400'
            )}>
              {scoreChange >= 0 ? <TrendingUp size={16} /> : <TrendingDown size={16} />}
              {scoreChange >= 0 ? '+' : ''}{scoreChange} 分 vs 上次
            </div>
          )}
        </div>

        {/* Radar chart */}
        <div className="card p-6 lg:col-span-2">
          <h2 className="text-sm font-semibold text-surface-700 mb-4 dark:text-surface-300">质量维度雷达图</h2>
          <ResponsiveContainer width="100%" height={280}>
            <RadarChart data={radarData}>
              <PolarGrid stroke={chart.gridStroke} />
              <PolarAngleAxis dataKey="subject" tick={{ fontSize: 12, fill: chart.axisTick }} />
              <Radar
                dataKey="score"
                stroke={chart.primary}
                fill={chart.primary}
                fillOpacity={0.15}
                strokeWidth={2}
              />
            </RadarChart>
          </ResponsiveContainer>
        </div>
      </div>

      {/* Mid row: tech debt + trend */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
        {/* Tech debt */}
        <div className="card p-6">
          <div className="flex items-center gap-2 mb-4">
            <div className="w-9 h-9 rounded-lg bg-purple-50 dark:bg-purple-900/30 flex items-center justify-center">
              <Clock size={18} className="text-purple-600 dark:text-purple-400" />
            </div>
            <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">技术债务</h2>
          </div>
          <div className="text-3xl font-bold text-surface-900 dark:text-surface-100">
            {techDebt}<span className="text-base text-surface-400 ml-1 dark:text-surface-500">小时</span>
          </div>
          <p className="text-xs text-surface-400 mt-2 dark:text-surface-500">
            预估修复所有问题所需的时间
          </p>
          <div className="mt-4 space-y-2">
            {qualityReport?.dimensions?.map(d => (
              <div key={d.name} className="flex items-center justify-between text-xs">
                <span className="text-surface-500 dark:text-surface-400">{d.name}</span>
                <span className={clsx(
                  'font-medium',
                  d.score >= 80 ? 'text-green-600 dark:text-green-400' : d.score >= 60 ? 'text-amber-600 dark:text-amber-400' : 'text-red-600 dark:text-red-400'
                )}>
                  {Number(d.score).toFixed(1)}
                </span>
              </div>
            ))}
          </div>
        </div>

        {/* Trend chart */}
        <div className="card p-6 lg:col-span-2">
          <h2 className="text-sm font-semibold text-surface-700 mb-4 dark:text-surface-300">质量趋势</h2>
          <ResponsiveContainer width="100%" height={220}>
            <LineChart data={trendData}>
              <CartesianGrid strokeDasharray="3 3" stroke={chart.gridDash} />
              <XAxis dataKey="date" tick={{ fontSize: 11, fill: chart.axisTick }} />
              <YAxis domain={[0, 100]} tick={{ fontSize: 11, fill: chart.axisTick }} />
              <Tooltip
                contentStyle={{
                  borderRadius: '8px',
                  border: `1px solid ${chart.tooltipBorder}`,
                  background: chart.tooltipBg,
                  color: chart.tooltipText,
                  fontSize: '12px',
                }}
              />
              <Line
                type="monotone"
                dataKey="score"
                stroke={chart.primary}
                strokeWidth={2}
                dot={{ r: 4, fill: chart.primary }}
                activeDot={{ r: 6 }}
              />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </div>

      {/* File heatmap */}
      <div className="card p-6">
        <div className="flex items-center gap-2 mb-4">
          <Flame size={18} className="text-orange-500" />
          <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">问题热点文件</h2>
        </div>
        {fileHeatmap.length === 0 ? (
          <div className="py-8 text-center">
            <Flame size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
            <p className="text-sm text-surface-400 dark:text-surface-500">暂无问题数据</p>
          </div>
        ) : (
          <div className="space-y-3">
            {fileHeatmap.map((item, idx) => (
              <div key={item.file} className="flex items-center gap-3">
                <span className="text-xs text-surface-400 w-6 text-right dark:text-surface-500">{idx + 1}</span>
                <div className="flex-1">
                  <div className="flex items-center justify-between mb-1">
                    <span className="text-sm text-surface-700 truncate font-mono dark:text-surface-300">{item.file}</span>
                    <span className="text-xs font-medium text-surface-500 ml-2 dark:text-surface-400">{item.count} 个问题</span>
                  </div>
                  <div className="h-2 bg-surface-100 rounded-full overflow-hidden dark:bg-surface-800">
                    <div
                      className={clsx(
                        'h-full rounded-full transition-all',
                        item.count / maxFileCount > 0.66
                          ? 'bg-red-500'
                          : item.count / maxFileCount > 0.33
                            ? 'bg-amber-500'
                            : 'bg-blue-500'
                      )}
                      style={{ width: `${(item.count / maxFileCount) * 100}%` }}
                    />
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Improvement suggestions */}
      <div className="card p-6">
        <div className="flex items-center justify-between mb-4">
          <div className="flex items-center gap-2">
            <Target size={18} className="text-brand-600 dark:text-brand-400" />
            <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">改进建议</h2>
          </div>
          <button className="btn btn-sm btn-secondary">
            <FileText size={14} />
            导出改进计划
          </button>
        </div>

        {/* Improvement tabs */}
        <div className="flex gap-1 mb-4 border-b border-surface-100 dark:border-surface-800">
          {([
            { id: 'quickWin' as const, label: '快速见效', icon: Zap },
            { id: 'this-week' as const, label: '本周修复', icon: Calendar },
            { id: 'this-iteration' as const, label: '本月计划', icon: Target },
          ]).map(tab => (
            <button
              key={tab.id}
              onClick={() => setImprovementTab(tab.id)}
              className={clsx(
                'flex items-center gap-1.5 px-3 py-2 text-sm font-medium border-b-2 transition-colors -mb-px',
                improvementTab === tab.id
                  ? 'border-brand-600 text-brand-600 dark:border-brand-500 dark:text-brand-400'
                  : 'border-transparent text-surface-500 hover:text-surface-700 dark:text-surface-400 dark:hover:text-surface-200'
              )}
            >
              <tab.icon size={14} />
              {tab.label}
            </button>
          ))}
        </div>

        {/* Improvement items */}
        {filteredImprovements.length === 0 ? (
          <div className="py-8 text-center">
            <Target size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
            <p className="text-sm text-surface-400 dark:text-surface-500">该分类下暂无改进建议</p>
          </div>
        ) : (
          <div className="space-y-3">
            {filteredImprovements.map(item => (
              <div
                key={item.id}
                className="flex items-start gap-3 p-4 rounded-lg border border-surface-100 hover:border-brand-200 hover:bg-brand-50/20 transition-all dark:border-surface-800 dark:hover:border-brand-700 dark:hover:bg-brand-900/20"
              >
                <div className="flex-1">
                  <div className="flex items-center gap-2 mb-1">
                    <h4 className="text-sm font-medium text-surface-900 dark:text-surface-100">{item.title}</h4>
                    {item.quickWin && (
                      <span className="badge badge-success">
                        <Zap size={10} className="mr-0.5" />
                        Quick Win
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-surface-500 dark:text-surface-400">{item.description}</p>
                  <div className="flex items-center gap-3 mt-2">
                    <span className="text-xs text-surface-400 dark:text-surface-500">
                      影响 {item.affectedFiles} 个文件
                    </span>
                    <span className={EFFORT_CONFIG[item.effort].color}>
                      工作量: {EFFORT_CONFIG[item.effort].label}
                    </span>
                    <span className={IMPACT_CONFIG[item.impact].color}>
                      影响: {IMPACT_CONFIG[item.impact].label}
                    </span>
                  </div>
                </div>
                <ArrowRight size={16} className="text-surface-300 mt-1 dark:text-surface-600" />
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
