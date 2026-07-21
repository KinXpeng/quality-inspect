import { useState, useMemo } from 'react'
import { Link } from 'react-router-dom'
import { useStore } from '../../store'
import {
  AlertTriangle, AlertCircle, Info, HelpCircle, Search,
  ChevronRight, ChevronLeft, FileText, BarChart3, Filter,
  FolderOpen, X,
} from 'lucide-react'
import clsx from 'clsx'
import {
  RULE_CATEGORY_LABELS,
  type Severity, type RuleCategory,
} from '../../types'

const PAGE_SIZE = 20

const SEVERITY_CONFIG: Record<
  Severity,
  { icon: typeof AlertTriangle; color: string; bg: string; label: string }
> = {
  error: { icon: AlertTriangle, color: 'text-red-600', bg: 'bg-red-50', label: 'Error' },
  warning: { icon: AlertCircle, color: 'text-amber-600', bg: 'bg-amber-50', label: 'Warning' },
  info: { icon: Info, color: 'text-blue-600', bg: 'bg-blue-50', label: 'Info' },
  hint: { icon: HelpCircle, color: 'text-surface-500', bg: 'bg-surface-50', label: 'Hint' },
}

export default function ResultsPage() {
  const scanResult = useStore(s => s.scanResult)
  const selectedIssue = useStore(s => s.selectedIssue)
  const setSelectedIssue = useStore(s => s.setSelectedIssue)

  const [severityFilters, setSeverityFilters] = useState<Set<Severity>>(new Set())
  const [searchQuery, setSearchQuery] = useState('')
  const [categoryFilter, setCategoryFilter] = useState<string>('')
  const [currentPage, setCurrentPage] = useState(0)

  const issues = scanResult?.issues ?? []

  // Filtered issues
  const filtered = useMemo(() => {
    return issues.filter(issue => {
      if (severityFilters.size > 0 && !severityFilters.has(issue.severity)) return false
      if (categoryFilter && issue.category !== categoryFilter) return false
      if (searchQuery) {
        const q = searchQuery.toLowerCase()
        if (
          !issue.message.toLowerCase().includes(q) &&
          !issue.file.toLowerCase().includes(q) &&
          !issue.ruleName.toLowerCase().includes(q)
        ) return false
      }
      return true
    })
  }, [issues, severityFilters, searchQuery, categoryFilter])

  // Pagination
  const totalPages = Math.ceil(filtered.length / PAGE_SIZE)
  const pageIssues = filtered.slice(currentPage * PAGE_SIZE, (currentPage + 1) * PAGE_SIZE)

  const toggleSeverity = (sev: Severity) => {
    setSeverityFilters(prev => {
      const next = new Set(prev)
      if (next.has(sev)) next.delete(sev)
      else next.add(sev)
      return next
    })
    setCurrentPage(0)
  }

  if (!scanResult) {
    return (
      <div className="p-6">
        <div className="max-w-md mx-auto mt-16">
          <div className="card p-10 text-center">
            <div className="w-16 h-16 rounded-2xl bg-surface-50 flex items-center justify-center mx-auto mb-4 dark:bg-surface-800">
              <Search size={32} className="text-surface-300 dark:text-surface-600" />
            </div>
            <h3 className="text-base font-medium text-surface-700 mb-2 dark:text-surface-300">暂无检测结果</h3>
            <p className="text-sm text-surface-400 mb-6 dark:text-surface-500">请先执行一次扫描以查看检测结果</p>
            <Link to="/scanner" className="btn btn-primary">
              <Search size={16} />
              前往扫描
            </Link>
          </div>
        </div>
      </div>
    )
  }

  const summary = scanResult.summary
  const severityCounts: { severity: Severity; count: number }[] = [
    { severity: 'error', count: summary.bySeverity.error || 0 },
    { severity: 'warning', count: summary.bySeverity.warning || 0 },
    { severity: 'info', count: summary.bySeverity.info || 0 },
    { severity: 'hint', count: summary.bySeverity.hint || 0 },
  ]

  // Categories present in results
  const resultCategories = Object.keys(summary.byCategory).filter(c => summary.byCategory[c] > 0)

  return (
    <div className="p-6 space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">检测结果</h1>
          <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">
            共 {summary.total} 个问题 · 扫描于 {new Date(scanResult.timestamp).toLocaleString('zh-CN')}
          </p>
        </div>
        <div className="flex gap-2">
          <Link to="/quality" className="btn btn-secondary btn-sm">
            <BarChart3 size={14} />
            查看质量分析
          </Link>
          <Link to="/reports" className="btn btn-primary btn-sm">
            <FileText size={14} />
            导出报告
          </Link>
        </div>
      </div>

      {/* Summary bar */}
      <div className="grid grid-cols-2 md:grid-cols-5 gap-4">
        <div className="card p-4 flex items-center gap-3">
          <div className="w-10 h-10 rounded-lg bg-surface-50 flex items-center justify-center dark:bg-surface-800">
            <AlertTriangle size={20} className="text-surface-600 dark:text-surface-400" />
          </div>
          <div>
            <div className="text-2xl font-bold text-surface-900 dark:text-surface-100">{summary.total}</div>
            <div className="text-xs text-surface-400 dark:text-surface-500">总问题数</div>
          </div>
        </div>
        {severityCounts.map(({ severity, count }) => {
          const config = SEVERITY_CONFIG[severity]
          return (
            <div key={severity} className="card p-4 flex items-center gap-3">
              <div className={clsx('w-10 h-10 rounded-lg flex items-center justify-center', config.bg, 'dark:bg-opacity-30')}>
                <config.icon size={20} className={config.color} />
              </div>
              <div>
                <div className={clsx('text-2xl font-bold', config.color)}>{count}</div>
                <div className="text-xs text-surface-400 dark:text-surface-500">{config.label}</div>
              </div>
            </div>
          )
        })}
      </div>

      {/* Filter bar */}
      <div className="card p-4 space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <Filter size={16} className="text-surface-400 dark:text-surface-500" />
          <span className="text-sm text-surface-500 mr-2 dark:text-surface-400">严重级别：</span>
          {(Object.keys(SEVERITY_CONFIG) as Severity[]).map(sev => {
            const config = SEVERITY_CONFIG[sev]
            const active = severityFilters.has(sev)
            return (
              <button
                key={sev}
                onClick={() => toggleSeverity(sev)}
                className={clsx(
                  'flex items-center gap-1.5 px-3 py-1 rounded-lg text-xs font-medium border transition-colors',
                  active
                    ? `${config.bg} ${config.color} border-current`
                    : 'bg-white text-surface-500 border-surface-200 hover:border-surface-300 dark:bg-surface-800 dark:text-surface-400 dark:border-surface-800 dark:hover:border-surface-600'
                )}
              >
                <config.icon size={12} />
                {config.label}
              </button>
            )
          })}
        </div>
        <div className="flex gap-3">
          <div className="flex-1 relative">
            <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 dark:text-surface-500" />
            <input
              type="text"
              value={searchQuery}
              onChange={e => { setSearchQuery(e.target.value); setCurrentPage(0) }}
              placeholder="搜索问题消息、文件路径或规则名..."
              className="input pl-9"
            />
            {searchQuery && (
              <button
                onClick={() => setSearchQuery('')}
                className="absolute right-3 top-1/2 -translate-y-1/2 text-surface-300 hover:text-surface-500 dark:text-surface-600 dark:hover:text-surface-400"
              >
                <X size={14} />
              </button>
            )}
          </div>
          <select
            value={categoryFilter}
            onChange={e => { setCategoryFilter(e.target.value); setCurrentPage(0) }}
            className="input w-auto"
          >
            <option value="">所有类别</option>
            {resultCategories.map(cat => (
              <option key={cat} value={cat}>
                {RULE_CATEGORY_LABELS[cat as RuleCategory] || cat}
              </option>
            ))}
          </select>
        </div>
      </div>

      {/* Issue list */}
      <div className="card overflow-hidden">
        {pageIssues.length === 0 ? (
          <div className="p-12 text-center">
            <Search size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
            <p className="text-sm text-surface-400 dark:text-surface-500">
              {filtered.length === 0 ? '未找到匹配的问题' : '本页无数据'}
            </p>
          </div>
        ) : (
          <div className="divide-y divide-surface-50 dark:divide-surface-800">
            {pageIssues.map(issue => {
              const config = SEVERITY_CONFIG[issue.severity]
              const isSelected = selectedIssue?.id === issue.id
              return (
                <IssueRow
                  key={issue.id}
                  issue={issue}
                  isSelected={isSelected}
                  onClick={() => setSelectedIssue(isSelected ? null : issue)}
                />
              )
            })}
          </div>
        )}

        {/* Pagination */}
        {totalPages > 1 && (
          <div className="flex items-center justify-between p-4 border-t border-surface-100 dark:border-surface-800">
            <span className="text-xs text-surface-400 dark:text-surface-500">
              第 {currentPage + 1} / {totalPages} 页 · 共 {filtered.length} 条
            </span>
            <div className="flex gap-2">
              <button
                onClick={() => setCurrentPage(p => Math.max(0, p - 1))}
                disabled={currentPage === 0}
                className="btn btn-sm btn-secondary"
              >
                <ChevronLeft size={14} />
                上一页
              </button>
              <button
                onClick={() => setCurrentPage(p => Math.min(totalPages - 1, p + 1))}
                disabled={currentPage >= totalPages - 1}
                className="btn btn-sm btn-secondary"
              >
                下一页
                <ChevronRight size={14} />
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

// ============================================================
// Issue Row (expandable)
// ============================================================

function IssueRow({
  issue, isSelected, onClick,
}: {
  issue: import('../../types').ScanIssue
  isSelected: boolean
  onClick: () => void
}) {
  const config = SEVERITY_CONFIG[issue.severity]
  const fileName = issue.file.split('/').pop() || issue.file

  return (
    <div>
      <button
        onClick={onClick}
        className={clsx(
          'flex items-start gap-3 w-full p-4 text-left transition-colors',
          isSelected ? 'bg-brand-50/50 dark:bg-brand-900/20' : 'hover:bg-surface-50/50 dark:hover:bg-surface-800/50'
        )}
      >
        <div className={clsx('w-8 h-8 rounded-lg flex items-center justify-center flex-shrink-0 mt-0.5', config.bg, 'dark:bg-opacity-30')}>
          <config.icon size={16} className={config.color} />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="text-sm font-medium text-surface-900 dark:text-surface-100">{issue.ruleName}</span>
            <span className={clsx('badge', `badge-${issue.severity === 'error' ? 'error' : issue.severity === 'warning' ? 'warning' : issue.severity === 'info' ? 'info' : 'hint'}`)}>
              {config.label}
            </span>
          </div>
          <div className="text-xs text-surface-400 mt-1 flex items-center gap-2 dark:text-surface-500">
            <FolderOpen size={12} />
            <span className="truncate" title={issue.file}>{issue.file}</span>
            <span>·</span>
            <span>行 {issue.line}:{issue.column}</span>
          </div>
          <p className="text-sm text-surface-600 mt-1 truncate dark:text-surface-300">{issue.message}</p>
        </div>
        <ChevronRight
          size={16}
          className={clsx(
            'text-surface-300 flex-shrink-0 mt-1 transition-transform dark:text-surface-600',
            isSelected && 'rotate-90'
          )}
        />
      </button>

      {/* Expanded detail */}
      {isSelected && (
        <div className="px-4 pb-4 pl-16 space-y-3">
          <div>
            <h4 className="text-xs font-semibold text-surface-500 uppercase mb-1 dark:text-surface-400">完整信息</h4>
            <p className="text-sm text-surface-700 dark:text-surface-300">{issue.message}</p>
          </div>
          <div>
            <h4 className="text-xs font-semibold text-surface-500 uppercase mb-1 dark:text-surface-400">代码片段</h4>
            <pre className="bg-surface-900 text-surface-100 rounded-lg p-3 text-xs font-mono overflow-x-auto dark:bg-surface-950">
              <span className="text-surface-500 dark:text-surface-400">{issue.line} │ </span>{issue.snippet}
            </pre>
          </div>
          {issue.suggestion && (
            <div>
              <h4 className="text-xs font-semibold text-green-600 uppercase mb-1 dark:text-green-400">修复建议</h4>
              <p className="text-sm text-surface-600 bg-green-50/50 rounded-lg p-3 dark:text-surface-300 dark:bg-green-900/20">{issue.suggestion}</p>
            </div>
          )}
          <div className="flex items-center gap-2 text-xs text-surface-400 dark:text-surface-500">
            <span>规则 ID: {issue.ruleId}</span>
            <span>·</span>
            <span>类别: {RULE_CATEGORY_LABELS[issue.category]}</span>
          </div>
        </div>
      )}
    </div>
  )
}
