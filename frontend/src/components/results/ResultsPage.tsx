import { useState, useMemo, useRef, useEffect } from 'react'
import { Link } from 'react-router-dom'
import { useStore } from '../../store'
import * as api from '../../services/api'
import Modal from '../common/Modal'
import { TechEmptyState } from '../common'
import {
  AlertTriangle, AlertCircle, Info, HelpCircle, Search,
  ChevronDown, ChevronRight, FileText, BarChart3, Filter,
  FolderOpen, X, Layers, LayoutList, Copy, Eye, Check, Code2, Loader2, Activity,
} from 'lucide-react'
import clsx from 'clsx'
import { Pagination } from '../common'
import {
  RULE_CATEGORY_LABELS,
  type Severity, type RuleCategory, type ScanIssue,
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

const getSeverityConfig = (sev: Severity | string | undefined) =>
  SEVERITY_CONFIG[(sev as Severity) || 'warning'] ?? SEVERITY_CONFIG.warning

type ViewMode = 'grouped' | 'list'

/** 按 ruleId 归类的问题组 */
interface IssueGroup {
  ruleId: string
  ruleName: string
  category: RuleCategory
  severity: Severity
  /** 该规则最常见的 message（用作卡片摘要） */
  message: string
  suggestion: string
  occurrences: Array<{
    file: string
    line: number
    column: number
    snippet: string
    message: string
    suggestion: string
  }>
  /** 受影响的去重文件数 */
  fileCount: number
  /** 出现总次数 */
  count: number
}

/** 文件内单行问题项，含独立的 message/suggestion */
interface LineEntry {
  num: number
  message: string
  suggestion: string
}

export default function ResultsPage() {
  const scanResult = useStore(s => s.scanResult)
  const selectedIssue = useStore(s => s.selectedIssue)
  const setSelectedIssue = useStore(s => s.setSelectedIssue)
  const project = useStore(s => s.project)

  // 优先使用 scanResult 自带的项目路径（从历史记录加载时没有当前 project）
  const projectPath = scanResult?.projectPath || project?.path || ''

  const [severityFilters, setSeverityFilters] = useState<Set<Severity>>(new Set())
  const [searchQuery, setSearchQuery] = useState('')
  const [categoryFilter, setCategoryFilter] = useState<string>('')
  const [viewMode, setViewMode] = useState<ViewMode>('grouped')
  const [currentPage, setCurrentPage] = useState(0)
  const [codePreview, setCodePreview] = useState<{
    file: string
    line: number
    project: string
    entries: api.CodeLine[]
    ruleName: string
    message: string
    suggestion: string
    severity: Severity
  } | null>(null)
  const [toast, setToast] = useState<string>('')

  const issues = scanResult?.issues ?? []

  // Filtered issues (先按搜索/分类/严重级过滤，再聚合)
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

  /** 分组视图：按 ruleId 归类 */
  const grouped = useMemo<IssueGroup[]>(() => {
    const map = new Map<string, IssueGroup>()
    for (const issue of filtered) {
      const existing = map.get(issue.ruleId)
      if (existing) {
        existing.occurrences.push({
          file: issue.file,
          line: issue.line,
          column: issue.column,
          snippet: issue.snippet,
          message: issue.message,
          suggestion: issue.suggestion || '',
        })
        existing.count++
        if (!existing.suggestion && issue.suggestion) existing.suggestion = issue.suggestion
      } else {
        map.set(issue.ruleId, {
          ruleId: issue.ruleId,
          ruleName: issue.ruleName,
          category: issue.category,
          severity: issue.severity,
          message: issue.message,
          suggestion: issue.suggestion || '',
          occurrences: [{
            file: issue.file,
            line: issue.line,
            column: issue.column,
            snippet: issue.snippet,
            message: issue.message,
            suggestion: issue.suggestion || '',
          }],
          fileCount: 1,
          count: 1,
        })
      }
    }
    // 计算 fileCount + 按 count 降序
    const groups = Array.from(map.values())
    for (const g of groups) {
      g.fileCount = new Set(g.occurrences.map(o => o.file)).size
    }
    return groups.sort((a, b) => b.count - a.count)
  }, [filtered])

  // 分页
  const totalItems = viewMode === 'grouped' ? grouped.length : filtered.length
  const totalPages = Math.max(1, Math.ceil(totalItems / PAGE_SIZE))
  const pageGroups = grouped.slice(currentPage * PAGE_SIZE, (currentPage + 1) * PAGE_SIZE)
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
      <div className="p-6 bg-dot-matrix min-h-full">
        <TechEmptyState
          icon={Activity}
          badge="READY · RESULTS.STANDBY"
          title="暂无检测结果"
          description="请先在扫描检测页面执行一次扫描，系统将自动按规则分组展示所有检测到的问题。"
          primaryAction={{ to: '/scanner', label: '前往扫描检测', icon: Search }}
          steps={[
            { num: '01', label: '扫描项目', state: 'active' },
            { num: '02', label: '查看结果', state: 'pending' },
            { num: '03', label: '分析导出', state: 'pending' },
          ]}
          tip="TIP · 支持按规则/文件/严重级多维度筛选"
        />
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

  const resultCategories = Object.keys(summary.byCategory).filter(c => summary.byCategory[c] > 0)

  return (
    <div className="p-6 space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">检测结果</h1>
          <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">
            共 {summary.total} 个问题{viewMode === 'grouped' && ` · ${grouped.length} 条规则`} · 扫描于 {new Date(scanResult.timestamp).toLocaleString('zh-CN')}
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
          const config = getSeverityConfig(severity)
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

          <div className="flex-1" />

          {/* 视图模式切换 */}
          <div className="inline-flex items-center gap-0.5 p-0.5 rounded-lg bg-surface-100 dark:bg-surface-800">
            <button
              onClick={() => { setViewMode('grouped'); setCurrentPage(0) }}
              className={clsx(
                'flex items-center gap-1 px-2.5 py-1 rounded text-xs font-medium transition-colors',
                viewMode === 'grouped'
                  ? 'bg-white text-brand-700 shadow-sm dark:bg-surface-900 dark:text-brand-400'
                  : 'text-surface-500 dark:text-surface-400'
              )}
              title="按规则归类（推荐）"
            >
              <Layers size={12} /> 分组
            </button>
            <button
              onClick={() => { setViewMode('list'); setCurrentPage(0) }}
              className={clsx(
                'flex items-center gap-1 px-2.5 py-1 rounded text-xs font-medium transition-colors',
                viewMode === 'list'
                  ? 'bg-white text-brand-700 shadow-sm dark:bg-surface-900 dark:text-brand-400'
                  : 'text-surface-500 dark:text-surface-400'
              )}
              title="按问题逐条列出"
            >
              <LayoutList size={12} /> 列表
            </button>
          </div>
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
          {viewMode === 'grouped' ? (
          pageGroups.length === 0 ? (
            <div className="p-12 text-center">
              <Search size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
              <p className="text-sm text-surface-400 dark:text-surface-500">未找到匹配的规则</p>
            </div>
          ) : (
            <div className="divide-y divide-surface-50 dark:divide-surface-800">
              {pageGroups.map((group) => (
                <GroupedIssueRow
                  key={group.ruleId}
                  group={group}
                  onSelectIssue={setSelectedIssue}
                  selectedIssue={selectedIssue}
                  projectPath={projectPath}
                  onShowCode={(file, line, ruleName, message, suggestion, severity) => {
                    if (!projectPath) {
                      setToast('缺少项目路径，无法加载代码上下文')
                      return
                    }
                    setCodePreview({ file, line, project: projectPath, entries: [], ruleName, message, suggestion, severity })
                    api.readFileContext(projectPath, file, line, 8)
                      .then(res => setCodePreview(prev => prev && prev.file === file && prev.line === line ? { ...prev, entries: res.entries } : prev))
                      .catch(err => setToast('读取文件失败: ' + (err instanceof Error ? err.message : String(err))))
                  }}
                  onCopy={(text) => {
                    navigator.clipboard?.writeText(text).then(() => {
                      setToast('已复制到剪贴板: ' + text)
                    }).catch(() => setToast('复制失败'))
                  }}
                />
              ))}
            </div>
          )
        ) : (
          pageIssues.length === 0 ? (
            <div className="p-12 text-center">
              <Search size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
              <p className="text-sm text-surface-400 dark:text-surface-500">
                {filtered.length === 0 ? '未找到匹配的问题' : '本页无数据'}
              </p>
            </div>
          ) : (
            <div className="divide-y divide-surface-50 dark:divide-surface-800">
              {pageIssues.map((issue, idx) => {
                const compositeKey = `${issue.id}-${issue.file}-${issue.line}-${idx}`
                return (
                  <FlatIssueRow
                    key={compositeKey}
                    issue={issue}
                    onClick={() => setSelectedIssue(issue)}
                  />
                )
              })}
            </div>
          )
        )}

        <Pagination
          currentPage={currentPage}
          totalPages={totalPages}
          totalItems={totalItems}
          onPageChange={setCurrentPage}
        />
      </div>

      {/* Toast 提示 */}
      {toast && (
        <Toast message={toast} onClose={() => setToast('')} />
      )}

      {/* 代码预览模态框 */}
      {codePreview && (
        <CodePreviewModal
          {...codePreview}
          onClose={() => setCodePreview(null)}
        />
      )}
    </div>
  )
}

// ============================================================
// Toast
// ============================================================

function Toast({ message, onClose }: { message: string; onClose: () => void }) {
  useEffect(() => {
    const t = setTimeout(onClose, 2000)
    return () => clearTimeout(t)
  }, [message, onClose])
  return (
    <div className="fixed bottom-6 left-1/2 -translate-x-1/2 z-50 px-4 py-2.5 rounded-lg bg-surface-900 text-white text-xs font-medium shadow-lg animate-fade-in dark:bg-surface-100 dark:text-surface-900">
      <div className="flex items-center gap-2">
        <Check size={14} />
        <span className="max-w-md truncate">{message}</span>
      </div>
    </div>
  )
}

// ============================================================
// 代码预览模态框
// ============================================================

function CodePreviewModal({
  file, line, project, entries, ruleName, message, suggestion, severity, onClose,
}: {
  file: string
  line: number
  project: string
  entries: api.CodeLine[]
  ruleName: string
  message: string
  suggestion: string
  severity: Severity
  onClose: () => void
}) {
  const config = getSeverityConfig(severity)
  const fileName = file.split('/').pop() || file

  return (
    <Modal open={true} onClose={onClose}>
      <div
        className="bg-white dark:bg-surface-900 rounded-xl shadow-modal w-full max-w-3xl max-h-[85vh] flex flex-col animate-scale-in"
        onClick={e => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-surface-200 dark:border-surface-800">
          <div className="flex items-center gap-2 min-w-0">
            <div className={clsx('w-8 h-8 rounded-lg flex items-center justify-center flex-shrink-0', config.bg, 'dark:bg-opacity-30')}>
              <config.icon size={16} className={config.color} />
            </div>
            <div className="min-w-0">
              <div className="text-sm font-semibold text-surface-900 dark:text-surface-100 truncate">{ruleName}</div>
              <div className="text-xs text-surface-500 dark:text-surface-400 flex items-center gap-1.5 truncate">
                <FolderOpen size={11} />
                <span className="truncate" title={file}>{fileName}</span>
                <span>·</span>
                <span>行 {line}</span>
              </div>
            </div>
          </div>
          <button
            onClick={onClose}
            className="text-surface-400 hover:text-surface-600 dark:text-surface-500 dark:hover:text-surface-300"
          >
            <X size={18} />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {/* 规则说明 */}
          <div>
            <div className="text-xs font-semibold text-surface-500 uppercase mb-1.5 dark:text-surface-400">规则说明</div>
            <p className="text-sm text-surface-700 dark:text-surface-300">{message}</p>
          </div>

          {/* 代码上下文 */}
          <div>
            <div className="text-xs font-semibold text-surface-500 uppercase mb-1.5 dark:text-surface-400">代码上下文</div>
            <div className="bg-surface-950 text-surface-100 rounded-lg overflow-hidden text-xs font-mono">
              {entries.length === 0 ? (
                <div className="p-6 text-center text-surface-500">
                  <Loader2 className="inline animate-spin mr-2" size={14} />
                  加载中…
                </div>
              ) : (
                <pre className="overflow-x-auto">
                  {entries.map(e => (
                    <div
                      key={e.num}
                      className={clsx(
                        'flex px-3 py-0.5',
                        e.focus && 'bg-amber-900/40 border-l-2 border-amber-400 -ml-0.5 pl-[calc(0.75rem-2px)]'
                      )}
                    >
                      <span className={clsx(
                        'w-12 text-right pr-3 flex-shrink-0 select-none',
                        e.focus ? 'text-amber-300' : 'text-surface-600'
                      )}>{e.num}</span>
                      <span className={clsx(
                        'flex-shrink-0 mr-2',
                        e.focus ? 'text-amber-400' : 'text-surface-700'
                      )}>│</span>
                      <span className={clsx(
                        'whitespace-pre',
                        e.focus ? 'text-amber-50' : 'text-surface-200'
                      )}>{e.text || ' '}</span>
                    </div>
                  ))}
                </pre>
              )}
            </div>
          </div>

          {/* 修复建议 */}
          {suggestion && (
            <div>
              <div className="text-xs font-semibold text-green-600 uppercase mb-1.5 dark:text-green-400">修复建议</div>
              <p className="text-sm text-surface-700 bg-green-50/50 rounded-lg p-3 dark:text-surface-300 dark:bg-green-900/20">{suggestion}</p>
            </div>
          )}
        </div>
      </div>
    </Modal>
  )
}

// ============================================================
// 分组视图的 Issue 行（按规则归类）
// ============================================================

function GroupedIssueRow({
  group, onSelectIssue, selectedIssue, projectPath, onShowCode, onCopy,
}: {
  group: IssueGroup
  onSelectIssue: (i: ScanIssue | null) => void
  selectedIssue: ScanIssue | null
  projectPath: string
  onShowCode: (file: string, line: number, ruleName: string, message: string, suggestion: string, severity: Severity) => void
  onCopy: (text: string) => void
}) {
  const severity = (group.severity || 'warning') as Severity
  const config = getSeverityConfig(severity)
  const [expanded, setExpanded] = useState(false) // 默认折叠

  // 按文件去重并计算每个文件的命中行（含每行独立的 message/suggestion）
  const fileMap = new Map<string, { count: number; lines: LineEntry[] }>()
  for (const occ of group.occurrences) {
    const existing = fileMap.get(occ.file)
    if (existing) {
      existing.count++
      existing.lines.push({ num: occ.line, message: occ.message, suggestion: occ.suggestion || group.suggestion })
    } else {
      fileMap.set(occ.file, { count: 1, lines: [{ num: occ.line, message: occ.message, suggestion: occ.suggestion || group.suggestion }] })
    }
  }
  const fileEntries = Array.from(fileMap.entries())
    .map(([file, info]) => ({
      file,
      count: info.count,
      lines: info.lines.sort((a, b) => a.num - b.num),
    }))
    .sort((a, b) => b.count - a.count)

  return (
    <div>
      {/* 主行：规则 + 统计 — 整行可点击展开 */}
      <button
        onClick={() => setExpanded(!expanded)}
        className="flex items-start gap-3 p-4 w-full text-left hover:bg-surface-50/50 dark:hover:bg-surface-800/50 transition-colors"
      >
        <div className={clsx('w-9 h-9 rounded-lg flex items-center justify-center flex-shrink-0 mt-0.5', config.bg, 'dark:bg-opacity-30')}>
          <config.icon size={18} className={config.color} />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="text-sm font-semibold text-surface-900 dark:text-surface-100">{group.ruleName}</span>
            <span className={clsx('badge', `badge-${severity === 'error' ? 'error' : severity === 'warning' ? 'warning' : severity === 'info' ? 'info' : 'hint'}`)}>
              {config.label}
            </span>
            <span className="badge badge-brand">
              {group.count} 次 · {fileEntries.length} 文件
            </span>
          </div>
          <p className="text-sm text-surface-600 mt-1 dark:text-surface-300 line-clamp-2">{group.message}</p>
          <div className="text-xs text-surface-400 mt-1.5 flex items-center gap-2 dark:text-surface-500">
            <span>规则 ID: {group.ruleId}</span>
            <span>·</span>
            <span>类别: {RULE_CATEGORY_LABELS[group.category] ?? group.category ?? '未知'}</span>
          </div>
        </div>
        <div className="flex-shrink-0 mt-1">
          {expanded
            ? <ChevronDown size={16} className="text-surface-400" />
            : <ChevronRight size={16} className="text-surface-400" />}
        </div>
      </button>

      {/* 文件清单（展开后才显示） */}
      {expanded && (
        <div className="px-4 pb-4 pl-16 space-y-1.5">
          {fileEntries.map((entry) => {
            const fileName = entry.file.split('/').pop() || entry.file
            const dir = entry.file.includes('/') ? entry.file.substring(0, entry.file.lastIndexOf('/')) : ''
            return (
              <FileOccurrenceRow
                key={entry.file}
                file={entry.file}
                fileName={fileName}
                dir={dir}
                lines={entry.lines}
                count={entry.count}
                severity={severity}
                ruleName={group.ruleName}
                ruleId={group.ruleId}
                isSelected={selectedIssue?.ruleId === group.ruleId && selectedIssue?.file === entry.file}
                onSelectIssue={onSelectIssue}
                onShowCode={onShowCode}
                onCopy={onCopy}
              />
            )
          })}
        </div>
      )}
    </div>
  )
}

// 文件级：显示一行行号列表，点击展开代码片段（每行有独立的 message/suggestion）
function FileOccurrenceRow({
  file, fileName, dir, lines, count, severity, ruleName, ruleId,
  isSelected, onSelectIssue, onShowCode, onCopy,
}: {
  file: string
  fileName: string
  dir: string
  lines: LineEntry[]
  count: number
  severity: Severity
  ruleName: string
  ruleId: string
  isSelected: boolean
  onSelectIssue: (i: ScanIssue | null) => void
  onShowCode: (file: string, line: number, ruleName: string, message: string, suggestion: string, severity: Severity) => void
  onCopy: (text: string) => void
}) {
  const [expanded, setExpanded] = useState(false)
  const config = getSeverityConfig(severity)
  const lineSummary = summarizeLines(lines.map(l => l.num))

  const copyAllLines = () => {
    onCopy(`${file}:${lineSummary}`)
  }

  return (
    <div className={clsx(
      'rounded-lg border transition-colors',
      isSelected
        ? 'border-brand-300 bg-brand-50/50 dark:border-brand-700 dark:bg-brand-900/20'
        : 'border-surface-100 dark:border-surface-800'
    )}>
      <button
        onClick={() => setExpanded(!expanded)}
        className="w-full flex items-center gap-2.5 p-2.5 text-left hover:bg-surface-50 dark:hover:bg-surface-800/50 rounded-lg"
      >
        {expanded
          ? <ChevronDown size={14} className="text-surface-400 flex-shrink-0" />
          : <ChevronRight size={14} className="text-surface-400 flex-shrink-0" />}
        <FolderOpen size={13} className="text-surface-400 flex-shrink-0" />
        <div className="flex-1 min-w-0">
          <div className="text-xs font-medium text-surface-800 dark:text-surface-200 truncate">{fileName}</div>
          <div className="text-[11px] text-surface-400 truncate font-mono">{dir}</div>
        </div>
        <span className="text-[11px] text-surface-500 dark:text-surface-400 font-mono whitespace-nowrap">
          {lineSummary}
        </span>
        <span className={clsx('text-[11px] font-semibold px-1.5 py-0.5 rounded flex-shrink-0', config.bg, config.color, 'dark:bg-opacity-30')}>
          ×{count}
        </span>
      </button>
      {expanded && (
        <div className="px-2.5 pb-2.5 space-y-1.5">
          <div className="flex items-center gap-2 text-[11px] text-surface-500 dark:text-surface-400 px-2">
            <span>点击行号复制单行位置</span>
            <span className="text-surface-300">|</span>
            <span>查看代码可看上下文</span>
            <button
              onClick={copyAllLines}
              className="ml-auto inline-flex items-center gap-1 px-1.5 py-0.5 rounded hover:bg-surface-100 dark:hover:bg-surface-800 text-brand-600 dark:text-brand-400"
            >
              <Copy size={10} />
              复制全部
            </button>
          </div>
          {lines.map((entry, idx) => (
            <div
              key={idx}
              className="flex items-center gap-1 px-1 rounded text-[11px] font-mono text-surface-600 dark:text-surface-300 hover:bg-surface-100 dark:hover:bg-surface-800 transition-colors"
            >
              <button
                onClick={(e) => {
                  e.stopPropagation()
                  onCopy(`${file}:${entry.num}`)
                }}
                className="w-16 py-1.5 px-2 text-left flex-shrink-0 hover:text-brand-600 dark:hover:text-brand-400"
                title="复制文件:行号"
              >
                <span className="text-surface-400 dark:text-surface-500">L{entry.num}</span>
              </button>
              <span className="text-surface-300 dark:text-surface-600 flex-shrink-0">│</span>
              <button
                onClick={() => onShowCode(file, entry.num, ruleName, entry.message, entry.suggestion, severity)}
                className="flex-1 py-1.5 px-2 text-left truncate text-surface-600 dark:text-surface-400 hover:text-brand-600 dark:hover:text-brand-400 flex items-center gap-1.5 min-w-0"
                title="查看代码上下文"
              >
                <Eye size={11} className="flex-shrink-0" />
                <span className="truncate">查看上下文</span>
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

// 把连续行号折叠显示，如 [1,2,3,5,7,8,9] → "L1-3, L5, L7-9"
function summarizeLines(lines: number[]): string {
  if (lines.length === 0) return ''
  if (lines.length <= 6) return 'L' + lines.join(', L')
  const ranges: string[] = []
  let start = lines[0]
  let prev = lines[0]
  for (let i = 1; i < lines.length; i++) {
    if (lines[i] === prev + 1) {
      prev = lines[i]
    } else {
      ranges.push(start === prev ? `L${start}` : `L${start}-${prev}`)
      start = lines[i]
      prev = lines[i]
    }
  }
  ranges.push(start === prev ? `L${start}` : `L${start}-${prev}`)
  return ranges.join(', ')
}

// ============================================================
// 列表视图的 Issue 行（保留原行为作 fallback）
// ============================================================

function FlatIssueRow({
  issue, onClick,
}: {
  issue: ScanIssue
  onClick: () => void
}) {
  const config = getSeverityConfig(issue.severity)
  const fileName = issue.file.split('/').pop() || issue.file

  return (
    <button
      onClick={onClick}
      className="flex items-start gap-3 w-full p-4 text-left hover:bg-surface-50/50 dark:hover:bg-surface-800/50 transition-colors"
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
          <span className="truncate" title={issue.file}>{fileName}</span>
          <span>·</span>
          <span>行 {issue.line}:{issue.column}</span>
        </div>
        <p className="text-sm text-surface-600 mt-1 truncate dark:text-surface-300">{issue.message}</p>
      </div>
    </button>
  )
}
