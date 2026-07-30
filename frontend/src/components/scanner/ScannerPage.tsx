import { useState, useMemo, useEffect, useRef } from 'react'
import { Link } from 'react-router-dom'
import { useStore } from '../../store'
import {
  Search, Zap, Loader2, CheckCircle2, AlertCircle, ChevronDown,
  ChevronRight, ShieldCheck, Gauge, Atom, FolderOpen,
  CheckSquare, Square, Layers, FileCode, X, AlertTriangle, Sparkles, ListFilter, Check,
} from 'lucide-react'
import clsx from 'clsx'
import Modal from '../common/Modal'
import { TechEmptyState } from '../common'
import {
  RULE_CATEGORY_LABELS,
  type CheckProfile,
  type RuleCategory, type Severity,
} from '../../types'

type FilterChip = 'all' | 'error' | 'code-standard' | 'potential-defect' | 'performance' | 'security' | 'maintainability' | 'engineering' | 'custom'

const CHIPS: { id: FilterChip; label: string; icon: typeof Search }[] = [
  { id: 'all', label: '全部检查', icon: CheckSquare },
  { id: 'error', label: '仅 Error 级', icon: AlertCircle },
  { id: 'code-standard', label: '代码规范', icon: FileCode },
  { id: 'potential-defect', label: '潜在缺陷', icon: AlertTriangle },
  { id: 'performance', label: '性能', icon: Gauge },
  { id: 'security', label: '安全', icon: ShieldCheck },
  { id: 'maintainability', label: '可维护性', icon: Layers },
  { id: 'engineering', label: '工程化', icon: Atom },
  { id: 'custom', label: '自定义规则', icon: FileCode },
]

/** Check whether a rule with given projectType is applicable to the current project type. */
function matchesProjectType(ruleProjectType: string | undefined, currentProjectType: string): boolean {
  if (!ruleProjectType || ruleProjectType === 'unknown') return true
  if (currentProjectType === 'frontend') {
    return ruleProjectType === 'frontend' || ruleProjectType === 'backend' || ruleProjectType === 'fullstack'
  }
  if (currentProjectType === 'backend') {
    return ruleProjectType === 'backend' || ruleProjectType === 'fullstack'
  }
  return true
}

const SEVERITY_BADGE: Record<Severity, string> = {
  error: 'badge-error',
  warning: 'badge-warning',
  info: 'badge-info',
  hint: 'badge-hint',
}

const SEVERITY_LABELS: Record<Severity, string> = {
  error: 'Error',
  warning: 'Warning',
  info: 'Info',
  hint: 'Hint',
}

const FRAMEWORK_LABELS: Record<string, string> = {
  react: 'React',
  vue: 'Vue',
  angular: 'Angular',
  svelte: 'Svelte',
  miniprogram: '小程序',
  // Backend languages
  go: 'Go',
  python: 'Python',
  java: 'Java',
  kotlin: 'Kotlin',
  rust: 'Rust',
  ruby: 'Ruby',
  php: 'PHP',
  dotnet: '.NET',
  // Backend frameworks
  django: 'Django',
  flask: 'Flask',
  fastapi: 'FastAPI',
  'spring-boot': 'Spring Boot',
  rails: 'Rails',
  laravel: 'Laravel',
  express: 'Express',
  nestjs: 'NestJS',
  gin: 'Gin',
  unknown: '未知',
}

/* ============================================================
   自定义方案下拉 —— 替代浏览器原生 <select>
   ============================================================ */
function ProfileSelect({
  profiles, value, onChange,
}: {
  profiles: CheckProfile[]
  value: string
  onChange: (id: string) => void
}) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const handler = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', handler)
    return () => document.removeEventListener('mousedown', handler)
  }, [open])

  const current = value ? profiles.find(p => p.id === value) : null
  const label = current?.name ?? '不使用检查方案（手动选择规则）'

  return (
    <div ref={ref} className="relative flex-1 min-w-0">
      <button
        type="button"
        onClick={() => setOpen(o => !o)}
        className={clsx(
          'w-full flex items-center gap-2 px-3.5 h-10 rounded-lg text-sm text-left',
          'bg-white dark:bg-surface-900 border border-surface-200 dark:border-surface-800',
          'hover:border-surface-300 dark:hover:border-surface-600',
          'focus:outline-none focus:border-brand-400 focus:ring-[3px] focus:ring-brand-100',
          'transition-all duration-150',
          current && 'border-brand-300 dark:border-brand-500/40',
        )}
      >
        <Layers size={15} className="text-surface-400 flex-shrink-0 dark:text-surface-500" />
        <span className={clsx('flex-1 truncate', current ? 'text-surface-800 dark:text-surface-200' : 'text-surface-400 dark:text-surface-500')}>
          {label}
        </span>
        {current && (
          <span className="text-[10px] font-mono text-surface-400 dark:text-surface-500 flex-shrink-0">
            {current.categoryFilter.length}类 · {current.severityFilter.length}级
          </span>
        )}
        <ChevronDown size={15} className={clsx('text-surface-400 flex-shrink-0 transition-transform duration-200', open && 'rotate-180')} />
      </button>

      {open && (
        <div className="absolute z-50 left-0 right-0 top-full mt-1.5 rounded-lg overflow-hidden border border-surface-200 dark:border-surface-700 bg-white dark:bg-surface-900 shadow-xl shadow-surface-900/10 dark:shadow-black/30 animate-fade-in">
          <div className="max-h-72 overflow-y-auto py-1">
            <button
              type="button"
              onClick={() => { onChange(''); setOpen(false) }}
              className={clsx(
                'w-full flex items-center gap-2.5 px-3 py-2 text-sm text-left transition-colors',
                !value
                  ? 'bg-brand-50/80 text-brand-700 dark:bg-brand-500/15 dark:text-brand-400'
                  : 'text-surface-600 dark:text-surface-300 hover:bg-surface-50 dark:hover:bg-surface-800'
              )}
            >
              <div className={clsx('w-4 h-4 rounded-full border-2 flex items-center justify-center flex-shrink-0',
                !value ? 'border-brand-500 bg-brand-500' : 'border-surface-300 dark:border-surface-600')}>
                {!value && <span className="w-1.5 h-1.5 rounded-full bg-white" />}
              </div>
              <span className="flex-1">不使用检查方案（手动选择规则）</span>
            </button>
            {profiles.length === 0 ? (
              <div className="px-3 py-3 text-xs text-surface-400 text-center dark:text-surface-500">
                暂无检查方案，请到规则管理创建
              </div>
            ) : profiles.map(p => {
              const active = value === p.id
              return (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => { onChange(p.id); setOpen(false) }}
                  className={clsx(
                    'w-full flex items-center gap-2.5 px-3 py-2 text-sm text-left transition-colors',
                    active
                      ? 'bg-brand-50/80 text-brand-700 dark:bg-brand-500/15 dark:text-brand-400'
                      : 'text-surface-700 dark:text-surface-300 hover:bg-surface-50 dark:hover:bg-surface-800'
                  )}
                >
                  <div className={clsx('w-4 h-4 rounded-full border-2 flex items-center justify-center flex-shrink-0',
                    active ? 'border-brand-500 bg-brand-500' : 'border-surface-300 dark:border-surface-600')}>
                    {active && <Check size={10} className="text-white" strokeWidth={3} />}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="truncate font-medium">{p.name}</div>
                    {p.description && <div className="text-[11px] text-surface-400 dark:text-surface-500 truncate mt-0.5">{p.description}</div>}
                  </div>
                  <span className="text-[10px] font-mono text-surface-400 dark:text-surface-500 flex-shrink-0">
                    {p.categoryFilter.length || '全'}类 · {p.severityFilter.length || '全'}级
                  </span>
                </button>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}

export default function ScannerPage() {
  const project = useStore(s => s.project)
  const allRules = useStore(s => s.allRules())
  const builtinRules = useStore(s => s.builtinRules)
  const customRules = useStore(s => s.customRules)
  const profiles = useStore(s => s.profiles)
  const loadProfiles = useStore(s => s.loadProfiles)
  const isScanning = useStore(s => s.isScanning)
  const scanResult = useStore(s => s.scanResult)
  const scanError = useStore(s => s.scanError)
  const scan = useStore(s => s.scan)
  const scanAI = useStore(s => s.scanAI)
  const clearScanError = useStore(s => s.clearScanError)
  const setScanError = useStore(s => s.setScanError)
  const loadQualityReport = useStore(s => s.loadQualityReport)

  const [activeChip, setActiveChip] = useState<FilterChip>('all')
  const [selectedRuleIds, setSelectedRuleIds] = useState<Set<string>>(new Set())
  const [collapsedCats, setCollapsedCats] = useState<Set<string>>(new Set())
  const [selectedProfileId, setSelectedProfileId] = useState('')
  const [showConfirm, setShowConfirm] = useState(false)

  useEffect(() => {
    loadProfiles()
  }, [])

  // Project type for filtering applicable rules
  const projectType = project?.projectType ?? 'unknown'

  // Preselect all enabled rules matching current project type on mount
  useEffect(() => {
    if (!project || builtinRules.length === 0) return
    const matchingIds = new Set(
      [...builtinRules, ...customRules]
        .filter(r => r.enabled && matchesProjectType(r.projectType, projectType))
        .map(r => r.id)
    )
    setSelectedRuleIds(matchingIds)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectType, builtinRules.length, customRules.length])

  // Filtered rules based on chip + project type
  const filteredRules = useMemo(() => {
    let rules = allRules

    // Filter by chip
    switch (activeChip) {
      case 'error':
        rules = rules.filter(r => r.severity === 'error')
        break
      case 'code-standard':
        rules = rules.filter(r => r.category === 'code-standard')
        break
      case 'potential-defect':
        rules = rules.filter(r => r.category === 'potential-defect')
        break
      case 'performance':
        rules = rules.filter(r => r.category === 'performance')
        break
      case 'security':
        rules = rules.filter(r => r.category === 'security')
        break
      case 'maintainability':
        rules = rules.filter(r => r.category === 'maintainability')
        break
      case 'engineering':
        rules = rules.filter(r => r.category === 'engineering')
        break
      case 'custom':
        rules = rules.filter(r => r.source === 'custom-md')
        break
      default:
        // 'all' - filter by project type
        break
    }

    // Filter by project type: frontend projects show frontend+both rules, backend shows backend+both
    rules = rules.filter(r => matchesProjectType(r.projectType, projectType))

    return rules
  }, [activeChip, allRules, projectType])

  // Group filtered rules by category
  const grouped = useMemo(() => {
    const map: Record<string, typeof allRules> = {}
    filteredRules.forEach(r => {
      if (!map[r.category]) map[r.category] = []
      map[r.category].push(r)
    })
    return map
  }, [filteredRules])

  const toggleRule = (id: string) => {
    setSelectedRuleIds(prev => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  const toggleAllFiltered = () => {
    const allSelected = filteredRules.every(r => selectedRuleIds.has(r.id))
    setSelectedRuleIds(prev => {
      const next = new Set(prev)
      if (allSelected) {
        filteredRules.forEach(r => next.delete(r.id))
      } else {
        filteredRules.forEach(r => next.add(r.id))
      }
      return next
    })
  }

  const toggleCat = (cat: string) => {
    setCollapsedCats(prev => {
      const next = new Set(prev)
      if (next.has(cat)) next.delete(cat)
      else next.add(cat)
      return next
    })
  }

  // 统计已选规则的来源分布
  const selectedRulesBreakdown = useMemo(() => {
    const selected = allRules.filter(r => selectedRuleIds.has(r.id))
    return {
      total: selected.length,
      builtin: selected.filter(r => r.source === 'builtin').length,
      custom: selected.filter(r => r.source === 'custom-md').length,
      errors: selected.filter(r => r.severity === 'error').length,
    }
  }, [allRules, selectedRuleIds])

  // 方案统计：若选中了方案，按其筛选条件预估应用规则数（前端只做粗略统计）
  const profileStats = useMemo(() => {
    if (!selectedProfileId) return null
    const p = profiles.find(pp => pp.id === selectedProfileId)
    if (!p) return null
    const matched = allRules.filter(r => {
      if (!r.enabled) return false
      if (r.source !== 'builtin') return false
      if (p.categoryFilter.length > 0 && !p.categoryFilter.includes(r.category)) return false
      if (p.severityFilter.length > 0 && !p.severityFilter.includes(r.severity)) return false
      return true
    })
    // 兼容旧数据：boolean
    const legacyBool = (p as any).includeCustomRules
    const mode: 'all' | 'none' | 'specific' = legacyBool === false ? 'none'
      : legacyBool === true ? 'all'
      : (p.includeCustomRules || 'all')

    let customCount = 0
    if (mode === 'all') {
      customCount = allRules.filter(r => r.enabled && r.source === 'custom-md').length
    } else if (mode === 'specific') {
      const ids = new Set(p.customRuleIds || [])
      customCount = allRules.filter(r => r.enabled && r.source === 'custom-md' && ids.has(r.id)).length
    }
    return {
      name: p.name,
      builtin: matched.length,
      custom: customCount,
      total: matched.length + customCount,
      hasFilter: p.categoryFilter.length > 0 || p.severityFilter.length > 0,
    }
  }, [selectedProfileId, profiles, allRules])

  const handleScan = () => {
    if (!project) return
    // 校验：必须勾选至少一条规则（或选择了方案）才能扫描
    if (selectedRuleIds.size === 0 && !selectedProfileId) {
      setScanError('请先勾选至少一条检查规则，或选择一个检查方案')
      return
    }
    setShowConfirm(true)
  }

  const handleConfirmScan = async () => {
    if (!project) return
    // 二次校验：即使从其他途径进入扫描，也要再次确认有规则
    if (selectedRuleIds.size === 0 && !selectedProfileId) {
      setScanError('请先勾选至少一条检查规则，或选择一个检查方案')
      setShowConfirm(false)
      return
    }
    setShowConfirm(false)
    const ruleIds = Array.from(selectedRuleIds)
    // 后端统一为 AI 智能扫描，自动根据规则动态化生成 prompt，
    // 避免普通正则模式的生硬匹配和误判
    await scan(project.path, ruleIds.length > 0 ? ruleIds : undefined, selectedProfileId || undefined)
  }

  // Load quality report when scan completes
  useEffect(() => {
    if (scanResult) {
      loadQualityReport(scanResult.id)
    }
  }, [scanResult?.id])

  // No project loaded
  if (!project) {
    return (
      <div className="p-6 bg-dot-matrix min-h-full">
        <TechEmptyState
          icon={FolderOpen}
          badge="READY · SCANNER.STANDBY"
          title="请先打开项目"
          description="扫描前需要先在项目管理页面打开或选择一个项目目录，系统将自动识别框架类型与代码规模。"
          primaryAction={{ to: '/project', label: '前往项目管理', icon: FolderOpen }}
          steps={[
            { num: '01', label: '打开项目', state: 'active' },
            { num: '02', label: '勾选规则', state: 'pending' },
            { num: '03', label: '执行扫描', state: 'pending' },
          ]}
          tip="TIP · 支持 React / Vue / 小程序 / 原生 JS"
        />
      </div>
    )
  }

  // Scanning state
  if (isScanning) {
    return <ScanningView projectName={project.name} />
  }

  // Scan complete
  if (scanResult) {
    // 防御性处理：用 ?? 兼容 undefined，用 Array.isArray 兼容 null，
    // 避免后端返回不完整字段时 .filter 崩溃
    const summary = scanResult.summary ?? { total: 0, bySeverity: {} as Record<Severity, number>, byCategory: {} }
    const fileReports = Array.isArray(scanResult.fileReports) ? scanResult.fileReports : []
    const severityItems: { severity: Severity; count: number; color: string; bg: string }[] = [
      { severity: 'error', count: summary.bySeverity?.error || 0, color: 'text-red-600 dark:text-red-400', bg: 'bg-red-50 dark:bg-red-900/30' },
      { severity: 'warning', count: summary.bySeverity?.warning || 0, color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
      { severity: 'info', count: summary.bySeverity?.info || 0, color: 'text-blue-600 dark:text-blue-400', bg: 'bg-blue-50 dark:bg-blue-900/30' },
      { severity: 'hint', count: summary.bySeverity?.hint || 0, color: 'text-surface-500 dark:text-surface-400', bg: 'bg-surface-50 dark:bg-surface-800' },
    ] 

    // Files with issues (sorted by issue count desc)
    const filesWithIssues = fileReports
      .filter(fr => fr.issuesFound > 0)
      .sort((a, b) => b.issuesFound - a.issuesFound)

    // Files with no issues
    const cleanFiles = fileReports.filter(fr => fr.issuesFound === 0 && !fr.error)

    // Files with errors
    const errorFiles = fileReports.filter(fr => fr.error)

    // Skipped rules (aggregated)
    const allSkippedRules = fileReports.flatMap(fr => fr.skippedRules || [])
    const uniqueSkippedRules = [...new Set(allSkippedRules)]

    return (
      <div className="p-6 space-y-6">
        {/* 扫描完成概览 */}
        <div className="card p-8">
          <div className="flex items-center justify-center mb-6">
            <div className="w-16 h-16 rounded-full bg-green-50 flex items-center justify-center dark:bg-green-900/30">
              <CheckCircle2 size={36} className="text-green-600 dark:text-green-400" />
            </div>
          </div>
          <h2 className="text-lg font-semibold text-surface-900 text-center mb-1 dark:text-surface-100">扫描完成</h2>
          <p className="text-sm text-surface-400 text-center mb-6 dark:text-surface-500">
            共扫描 {scanResult.scannedFiles}/{scanResult.totalFiles} 个文件，应用 {scanResult.appliedRules || 0} 条规则，耗时 {(scanResult.duration / 1000).toFixed(1)} 秒
          </p>

          <div className="grid grid-cols-2 md:grid-cols-5 gap-4 max-w-2xl mx-auto">
            <div className="text-center p-4 rounded-lg bg-surface-50 dark:bg-surface-800">
              <div className="text-2xl font-bold text-surface-900 dark:text-surface-100">{summary.total}</div>
              <div className="text-xs text-surface-400 mt-1 dark:text-surface-500">总问题数</div>
            </div>
            {severityItems.map(item => (
              <div key={item.severity} className={clsx('text-center p-4 rounded-lg', item.bg)}>
                <div className={clsx('text-2xl font-bold', item.color)}>{item.count}</div>
                <div className="text-xs text-surface-400 mt-1 dark:text-surface-500">{SEVERITY_LABELS[item.severity]}</div>
              </div>
            ))}
          </div>

          <div className="flex items-center justify-center gap-3 mt-8">
            <Link to="/results" className="btn btn-primary">
              <Search size={16} />
              查看检测结果
            </Link>
            <Link to="/quality" className="btn btn-secondary">
              <Gauge size={16} />
              查看质量分析
            </Link>
            <button
              onClick={() => { useStore.setState({ scanResult: null }); clearScanError() }}
              className="btn btn-ghost"
            >
              重新扫描
            </button>
          </div>
        </div>

        {/* 检查过程明细 */}
        <div className="card p-6">
          <div className="flex items-center justify-between mb-4">
            <div className="flex items-center gap-2">
              <FileCode size={18} className="text-brand-600 dark:text-brand-400" />
              <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">检查过程明细</h2>
            </div>
            <div className="flex items-center gap-3 text-xs text-surface-400 dark:text-surface-500">
              <span>问题文件 <strong className="text-red-600 dark:text-red-400">{filesWithIssues.length}</strong></span>
              <span>·</span>
              <span>无问题文件 <strong className="text-green-600 dark:text-green-400">{cleanFiles.length}</strong></span>
              {errorFiles.length > 0 && (
                <>
                  <span>·</span>
                  <span>读取失败 <strong className="text-amber-600 dark:text-amber-400">{errorFiles.length}</strong></span>
                </>
              )}
            </div>
          </div>

          {/* 问题文件列表 */}
          {filesWithIssues.length > 0 && (
            <div className="space-y-1.5 mb-4">
              <div className="text-xs font-medium text-surface-500 dark:text-surface-400 mb-2">发现问题的文件</div>
              {filesWithIssues.map(fr => {
                const fileName = fr.path.split('/').pop() || fr.path
                const dir = fr.path.includes('/') ? fr.path.substring(0, fr.path.lastIndexOf('/')) : ''
                return (
                  <div key={fr.path} className="flex items-center gap-3 p-3 rounded-lg bg-surface-50 dark:bg-surface-800 hover:bg-surface-100 dark:hover:bg-surface-700 transition-colors">
                    <div className={clsx(
                      'w-9 h-9 rounded-lg flex items-center justify-center flex-shrink-0',
                      fr.issuesFound > 5 ? 'bg-red-50 dark:bg-red-900/30' : 'bg-amber-50 dark:bg-amber-900/30'
                    )}>
                      <AlertCircle size={16} className={fr.issuesFound > 5 ? 'text-red-600 dark:text-red-400' : 'text-amber-600 dark:text-amber-400'} />
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-medium text-surface-800 dark:text-surface-200 truncate">{fileName}</span>
                        <span className="badge badge-error text-[10px]">{fr.issuesFound} 个问题</span>
                      </div>
                      <div className="text-xs text-surface-400 dark:text-surface-500 truncate font-mono">{dir}</div>
                    </div>
                    <div className="flex items-center gap-1.5 flex-shrink-0">
                      {(fr.bySeverity.error || 0) > 0 && (
                        <span className="text-xs font-medium text-red-600 dark:text-red-400">E:{fr.bySeverity.error}</span>
                      )}
                      {(fr.bySeverity.warning || 0) > 0 && (
                        <span className="text-xs font-medium text-amber-600 dark:text-amber-400">W:{fr.bySeverity.warning}</span>
                      )}
                      {(fr.bySeverity.info || 0) > 0 && (
                        <span className="text-xs font-medium text-blue-600 dark:text-blue-400">I:{fr.bySeverity.info}</span>
                      )}
                      {(fr.bySeverity.hint || 0) > 0 && (
                        <span className="text-xs font-medium text-surface-500 dark:text-surface-400">H:{fr.bySeverity.hint}</span>
                      )}
                    </div>
                  </div>
                )
              })}
            </div>
          )}

          {/* 跳过的规则 */}
          {uniqueSkippedRules.length > 0 && (
            <div className="mb-4 p-4 rounded-lg bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-800">
              <div className="flex items-center gap-2 mb-2">
                <AlertTriangle size={14} className="text-amber-600 dark:text-amber-400" />
                <span className="text-xs font-semibold text-amber-700 dark:text-amber-400">
                  以下规则因正则编译失败或文件类型不匹配被跳过（{uniqueSkippedRules.length} 条）
                </span>
              </div>
              <div className="space-y-1">
                {uniqueSkippedRules.slice(0, 5).map((rule, idx) => (
                  <div key={idx} className="text-xs text-amber-600 dark:text-amber-500 font-mono pl-6">{rule}</div>
                ))}
                {uniqueSkippedRules.length > 5 && (
                  <div className="text-xs text-amber-500 dark:text-amber-600 pl-6">...还有 {uniqueSkippedRules.length - 5} 条</div>
                )}
              </div>
            </div>
          )}

          {/* 读取失败的文件 */}
          {errorFiles.length > 0 && (
            <div className="mb-4 p-4 rounded-lg bg-red-50 dark:bg-red-900/20 border border-red-200 dark:border-red-800">
              <div className="flex items-center gap-2 mb-2">
                <AlertCircle size={14} className="text-red-600 dark:text-red-400" />
                <span className="text-xs font-semibold text-red-700 dark:text-red-400">读取失败的文件（{errorFiles.length}）</span>
              </div>
              <div className="space-y-1">
                {errorFiles.map(fr => (
                  <div key={fr.path} className="text-xs text-red-600 dark:text-red-500 font-mono pl-6">
                    {fr.path}: {fr.error}
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* 无问题文件摘要 */}
          {cleanFiles.length > 0 && (
            <div className="p-4 rounded-lg bg-green-50 dark:bg-green-900/20 border border-green-200 dark:border-green-800">
              <div className="flex items-center gap-2">
                <CheckCircle2 size={14} className="text-green-600 dark:text-green-400" />
                <span className="text-xs font-semibold text-green-700 dark:text-green-400">
                  {cleanFiles.length} 个文件未发现问题，检查规则均正常匹配
                </span>
              </div>
            </div>
          )}
        </div>
      </div>
    )
  }

  // Scan error
  if (scanError) {
    return (
      <div className="p-6">
        <div className="card p-10 text-center max-w-lg mx-auto mt-8">
          <div className="w-16 h-16 rounded-full bg-red-50 flex items-center justify-center mx-auto mb-4 dark:bg-red-900/30">
            <AlertCircle size={32} className="text-red-600 dark:text-red-400" />
          </div>
          <h3 className="text-base font-medium text-surface-900 mb-2 dark:text-surface-100">扫描失败</h3>
          <p className="text-sm text-surface-500 mb-2 break-all dark:text-surface-400">{scanError}</p>
          <div className="text-xs text-surface-400 mb-6 space-y-1 dark:text-surface-500">
            <p>请检查：</p>
            <ul className="list-disc list-inside text-left inline-block">
              <li>Go 后端是否已启动（端口 9527）</li>
              <li>项目路径是否正确</li>
              <li>浏览器控制台是否有 CORS 错误</li>
            </ul>
          </div>
          <div className="flex items-center justify-center gap-3">
            <button onClick={clearScanError} className="btn btn-secondary">
              返回
            </button>
            <button onClick={handleScan} className="btn btn-primary">
              重试扫描
            </button>
          </div>
        </div>
      </div>
    )
  }

  // Default: scan configuration
  return (
    <div className="p-6 space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">扫描检测</h1>
          <div className="flex items-center gap-2 mt-1">
            <span className="badge badge-info">
              {FRAMEWORK_LABELS[project.framework] || project.framework}
            </span>
            <span className="text-xs text-surface-400 dark:text-surface-500">{project.name}</span>
          </div>
        </div>
      </div>

      {/* Filter chips */}
      <div className="card p-4">
        <div className="flex flex-wrap gap-2">
          {CHIPS.map(chip => (
            <button
              key={chip.id}
              onClick={() => setActiveChip(chip.id)}
              className={clsx(
                'flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm font-medium transition-colors',
                activeChip === chip.id
                  ? 'bg-brand-600 text-white'
                  : 'bg-surface-50 text-surface-600 hover:bg-surface-100 dark:bg-surface-800 dark:text-surface-400 dark:hover:bg-surface-800'
              )}
            >
              <chip.icon size={14} />
              {chip.label}
            </button>
          ))}
        </div>
      </div>

      {/* Profile selector + scan button */}
      <div className="card p-4 flex items-center gap-4 flex-wrap">
        <div className="flex items-center gap-2 flex-1 min-w-[280px]">
          <ProfileSelect profiles={profiles} value={selectedProfileId} onChange={setSelectedProfileId} />
        </div>
        <div className="flex items-center gap-3 flex-shrink-0 flex-wrap">
          {/* 规则来源统计 —— 选方案时按方案统计，否则按手动选择统计 */}
          <div className="flex items-center gap-2 text-xs whitespace-nowrap px-3 py-1.5 rounded-lg bg-surface-50 dark:bg-surface-800/60 border border-surface-100 dark:border-surface-700/50">
            <ListFilter size={12} className="text-surface-400 dark:text-surface-500" />
            {profileStats ? (
              <>
                <span className="flex items-center gap-1 text-surface-500 dark:text-surface-400">
                  <span className="font-semibold text-brand-600 dark:text-brand-400 tabular-nums">{profileStats.builtin}</span>
                  内置
                </span>
                {profileStats.custom > 0 && (
                  <span className="flex items-center gap-1 text-surface-500 dark:text-surface-400">
                    <span className="font-semibold text-purple-600 dark:text-purple-400 tabular-nums">{profileStats.custom}</span>
                    自定义
                  </span>
                )}
                <span className="text-surface-300 dark:text-surface-600">|</span>
                <span className="flex items-center gap-1 text-surface-500 dark:text-surface-400">
                  共 <span className="font-semibold text-surface-700 dark:text-surface-200 tabular-nums">{profileStats.total}</span> 条
                </span>
              </>
            ) : (
              <>
                <span className="flex items-center gap-1 text-surface-500 dark:text-surface-400">
                  <span className="font-semibold text-brand-600 dark:text-brand-400 tabular-nums">{selectedRulesBreakdown.builtin}</span>
                  内置
                </span>
                {selectedRulesBreakdown.custom > 0 && (
                  <span className="flex items-center gap-1 text-surface-500 dark:text-surface-400">
                    <span className="font-semibold text-purple-600 dark:text-purple-400 tabular-nums">{selectedRulesBreakdown.custom}</span>
                    自定义
                  </span>
                )}
                <span className="text-surface-300 dark:text-surface-600">|</span>
                <span className="flex items-center gap-1 text-surface-500 dark:text-surface-400">
                  共 <span className="font-semibold text-surface-700 dark:text-surface-200 tabular-nums">{selectedRulesBreakdown.total}</span> 条
                </span>
              </>
            )}
          </div>

          {/* AI 模式标识（统一为 AI 智能扫描） */}
          <span className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border bg-purple-50 border-purple-300 text-purple-700 dark:bg-purple-900/30 dark:border-purple-400 dark:text-purple-400">
            <Sparkles size={14} className="animate-pulse-soft" />
            AI 智能扫描
          </span>

          <button
            onClick={handleScan}
            disabled={isScanning}
            className="btn bg-purple-600 text-white hover:bg-purple-700"
          >
            <Zap size={18} />
            确认并扫描
          </button>
        </div>
      </div>

      {/* Rule selection */}
      <div className="card overflow-hidden">
        <div className="flex items-center justify-between p-4 border-b border-surface-100 dark:border-surface-800">
          <h3 className="text-sm font-semibold text-surface-700 dark:text-surface-300">
            检查项 ({filteredRules.length})
          </h3>
          <button
            onClick={toggleAllFiltered}
            className="btn btn-sm btn-ghost"
          >
            {filteredRules.every(r => selectedRuleIds.has(r.id)) ? '全不选' : '全选'}
          </button>
        </div>

        {filteredRules.length === 0 ? (
          <div className="p-12 text-center">
            <Search size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
            <p className="text-sm text-surface-400 dark:text-surface-500">当前筛选条件下无规则</p>
          </div>
        ) : (
          <div className="divide-y divide-surface-50 dark:divide-surface-800">
            {Object.entries(grouped).map(([cat, rules]) => {
              const collapsed = collapsedCats.has(cat)
              const catSelected = rules.filter(r => selectedRuleIds.has(r.id)).length
              return (
                <div key={cat}>
                  <button
                    onClick={() => toggleCat(cat)}
                    className="flex items-center gap-2 w-full p-3 hover:bg-surface-50 transition-colors text-left dark:hover:bg-surface-800"
                  >
                    {collapsed ? <ChevronRight size={16} className="text-surface-400 dark:text-surface-500" /> : <ChevronDown size={16} className="text-surface-400 dark:text-surface-500" />}
                    <span className="text-sm font-medium text-surface-700 dark:text-surface-300">
                      {RULE_CATEGORY_LABELS[cat as RuleCategory]}
                    </span>
                    <span className="text-xs text-surface-400 dark:text-surface-500">
                      {catSelected}/{rules.length}
                    </span>
                  </button>
                  {!collapsed && (
                    <div className="bg-surface-50/30 dark:bg-surface-800/30">
                      {rules.map(rule => (
                        <button
                          key={rule.id}
                          onClick={() => toggleRule(rule.id)}
                          className="flex items-center gap-3 w-full px-6 py-2.5 hover:bg-surface-50 transition-colors text-left dark:hover:bg-surface-800"
                        >
                          {selectedRuleIds.has(rule.id) ? (
                            <CheckSquare size={16} className="text-brand-600 flex-shrink-0" />
                          ) : (
                            <Square size={16} className="text-surface-300 flex-shrink-0 dark:text-surface-500" />
                          )}
                          <div className="flex-1 min-w-0">
                            <div className="flex items-center gap-2">
                              <span className="text-sm text-surface-700 dark:text-surface-300">{rule.name}</span>
                              <span className={SEVERITY_BADGE[rule.severity]}>
                                {SEVERITY_LABELS[rule.severity]}
                              </span>
                              {rule.source === 'custom-md' && (
                                <span className="badge badge-brand">
                                  <FileCode size={9} />
                                  自定义
                                </span>
                              )}
                            </div>
                            <p className="text-xs text-surface-400 truncate dark:text-surface-500">{rule.description}</p>
                          </div>
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </div>

      {/* 自定义规则组 —— 按文档分组，可整组选择 */}
      {(() => {
        const documents = useStore.getState().ruleDocuments
        const customIds = new Set(selectedRuleIds)
        if (documents.length === 0) return null
        return (
          <div className="card overflow-hidden">
            <div className="flex items-center justify-between px-4 py-3 bg-purple-50/40 dark:bg-purple-500/[0.05] border-b border-surface-100 dark:border-surface-800">
              <div className="flex items-center gap-2">
                <FileCode size={15} className="text-purple-600 dark:text-purple-400" />
                <h3 className="text-sm font-semibold text-surface-700 dark:text-surface-300">
                  自定义规则组 ({documents.length})
                </h3>
              </div>
              <span className="text-[11px] text-surface-400 dark:text-surface-500">
                可整组或按条选择
              </span>
            </div>
            {documents.map((doc, idx) => {
              const docRuleIds = new Set(doc.rules.map(r => r.id))
              const pickedCount = doc.rules.filter(r => selectedRuleIds.has(r.id)).length
              const allPicked = doc.rules.length > 0 && doc.rules.every(r => selectedRuleIds.has(r.id))
              const toggleGroup = () => {
                if (allPicked) {
                  setSelectedRuleIds(prev => { const n = new Set(prev); docRuleIds.forEach(id => n.delete(id)); return n })
                } else {
                  setSelectedRuleIds(prev => { const n = new Set(prev); docRuleIds.forEach(id => n.add(id)); return n })
                }
              }
              return (
                <div key={doc.id} className="border-b border-surface-100 dark:border-surface-800 last:border-b-0">
                  <div className="flex items-center gap-2 px-4 py-2.5 bg-surface-50/30 dark:bg-surface-800/20 cursor-pointer hover:bg-surface-50 dark:hover:bg-surface-800/40"
                    onClick={toggleGroup}>
                    <span className={clsx('w-4 h-4 rounded border-2 flex items-center justify-center flex-shrink-0',
                      allPicked ? 'bg-purple-600 border-purple-600' : 'border-surface-300 dark:border-surface-600')}>
                      {allPicked && <Check size={10} className="text-white" strokeWidth={3} />}
                    </span>
                    <span className="text-xs font-medium text-surface-700 dark:text-surface-300 flex-1">{doc.name}</span>
                    <span className="text-[10px] font-mono text-surface-400 dark:text-surface-500">{pickedCount}/{doc.rules.length}</span>
                    <span className="text-[10px] text-purple-600 dark:text-purple-400 font-medium">
                      {allPicked ? '全不选' : '全选组'}
                    </span>
                  </div>
                  <div className="bg-white dark:bg-surface-900 divide-y divide-surface-100 dark:divide-surface-800">
                    {doc.rules.map(rule => (
                      <button
                        key={rule.id}
                        onClick={() => toggleRule(rule.id)}
                        className="flex items-center gap-2.5 w-full px-6 py-2 text-left hover:bg-surface-50/60 dark:hover:bg-surface-800/40 transition-colors"
                      >
                        {selectedRuleIds.has(rule.id) ? (
                          <CheckSquare size={14} className="text-purple-600 flex-shrink-0" />
                        ) : (
                          <Square size={14} className="text-surface-300 flex-shrink-0 dark:text-surface-500" />
                        )}
                        <span className="text-xs text-surface-700 dark:text-surface-300 truncate flex-1">{rule.name}</span>
                        <span className={clsx(SEVERITY_BADGE[rule.severity], 'text-[10px]')}>{SEVERITY_LABELS[rule.severity]}</span>
                      </button>
                    ))}
                  </div>
                </div>
              )
            })}
          </div>
        )
      })()}

      {/* 扫描确认弹窗 */}
      <Modal open={showConfirm} onClose={() => setShowConfirm(false)}>
        <div className="bg-white dark:bg-surface-900 rounded-xl shadow-modal w-full max-w-md animate-scale-in">
            {/* Header */}
            <div className="flex items-center justify-between px-5 py-4 border-b border-surface-200 dark:border-surface-800">
              <div className="flex items-center gap-2">
                <div className="w-8 h-8 rounded-lg bg-brand-50 dark:bg-brand-900/30 flex items-center justify-center">
                  <Zap size={16} className="text-brand-600 dark:text-brand-400" />
                </div>
                <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">确认扫描</h3>
              </div>
              <button
                onClick={() => setShowConfirm(false)}
                className="text-surface-400 hover:text-surface-600 dark:text-surface-500 dark:hover:text-surface-300"
              >
                <X size={18} />
              </button>
            </div>

            {/* Body */}
            <div className="px-5 py-4 space-y-4">
              {/* 项目信息 */}
              <div className="flex items-center gap-2 text-sm">
                <FolderOpen size={14} className="text-surface-400" />
                <span className="text-surface-500 dark:text-surface-400">目标项目：</span>
                <span className="font-medium text-surface-800 dark:text-surface-200">{project.name}</span>
              </div>

              {/* 规则统计 */}
              <div className="grid grid-cols-3 gap-3">
                <div className="text-center p-3 rounded-lg bg-surface-50 dark:bg-surface-800">
                  <div className="text-xl font-bold text-surface-900 dark:text-surface-100">{selectedRulesBreakdown.total}</div>
                  <div className="text-xs text-surface-400 dark:text-surface-500 mt-0.5">已选规则</div>
                </div>
                <div className="text-center p-3 rounded-lg bg-brand-50 dark:bg-brand-900/30">
                  <div className="text-xl font-bold text-brand-600 dark:text-brand-400">{selectedRulesBreakdown.builtin}</div>
                  <div className="text-xs text-surface-400 dark:text-surface-500 mt-0.5">内置规则</div>
                </div>
                <div className="text-center p-3 rounded-lg bg-purple-50 dark:bg-purple-900/30">
                  <div className="text-xl font-bold text-purple-600 dark:text-purple-400">{selectedRulesBreakdown.custom}</div>
                  <div className="text-xs text-surface-400 dark:text-surface-500 mt-0.5">自定义规则</div>
                </div>
              </div>

              {/* === AI 智能检测说明（统一启用，不可关闭） === */}
              <div className="p-3.5 rounded-lg border bg-purple-50 border-purple-400 dark:bg-purple-900/20 dark:border-purple-500">
                <div className="flex items-center gap-1.5">
                  <Sparkles size={13} className="text-purple-600 dark:text-purple-400" />
                  <span className="text-sm font-medium text-purple-700 dark:text-purple-300">
                    AI 智能扫描（已启用）
                  </span>
                </div>
                <p className="text-xs text-surface-400 mt-1 dark:text-surface-500 leading-relaxed">
                  根据每条规则动态化生成 AI 提示词，AI 智能判断违规、给出具体证据和修复建议，
                  避免普通正则的生硬匹配和误报。
                </p>
                {selectedRulesBreakdown.custom > 0 && (
                  <p className="text-[11px] text-purple-600 dark:text-purple-400 mt-1 font-medium">
                    AI 将对 {selectedRulesBreakdown.custom} 条自定义规则进行智能识别
                  </p>
                )}
              </div>

              {/* 检查方案 */}
              {selectedProfileId && (
                <div className="flex items-center gap-2 text-sm">
                  <Layers size={14} className="text-surface-400" />
                  <span className="text-surface-500 dark:text-surface-400">检查方案：</span>
                  <span className="font-medium text-surface-800 dark:text-surface-200">
                    {profiles.find(p => p.id === selectedProfileId)?.name}
                  </span>
                </div>
              )}

              {/* AI 智能扫描说明（统一启用） */}
              <div className="flex items-start gap-2 p-2.5 rounded-lg bg-purple-50 dark:bg-purple-900/20 border border-purple-200 dark:border-purple-800">
                <Sparkles size={14} className="text-purple-600 dark:text-purple-400 flex-shrink-0 mt-0.5 animate-pulse-soft" />
                <div className="text-xs text-purple-700 dark:text-purple-400">
                  AI 将基于<strong>每条规则动态生成审查 prompt</strong>，对文件进行<strong>上下文感知的智能识别</strong>，避免生硬正则的误报
                </div>
              </div>

              {/* 未选规则警告 — 默认不勾选任何规则时阻止扫描 */}
              {selectedRulesBreakdown.total === 0 && !selectedProfileId && (
                <div className="flex items-start gap-2 p-3 rounded-lg bg-red-50 dark:bg-red-900/30 border border-red-200 dark:border-red-800">
                  <AlertTriangle size={16} className="text-red-600 dark:text-red-400 flex-shrink-0 mt-0.5" />
                  <div className="text-xs text-red-700 dark:text-red-400">
                    <strong>未选择任何规则，无法开始扫描</strong>。请关闭弹窗，回到规则列表至少勾选 1 条规则（或选择一个检查方案）。
                  </div>
                </div>
              )}

              {/* 自定义规则提示 — AI 已默认启用，不再需要"建议开启"的提示 */}
              {selectedRulesBreakdown.custom > 0 && (
                <div className="flex items-start gap-2 p-3 rounded-lg bg-purple-50 dark:bg-purple-900/20 border border-purple-200 dark:border-purple-800">
                  <FileCode size={16} className="text-purple-600 dark:text-purple-400 flex-shrink-0 mt-0.5" />
                  <div className="text-xs text-purple-700 dark:text-purple-400">
                    已包含 <strong>{selectedRulesBreakdown.custom}</strong> 条自定义规则，AI 将根据规则描述智能识别违规。
                  </div>
                </div>
              )}
            </div>

            {/* Footer */}
            <div className="flex items-center justify-end gap-2 px-5 py-4 border-t border-surface-200 dark:border-surface-800">
              <button onClick={() => setShowConfirm(false)} className="btn btn-secondary">
                返回修改
              </button>
              <button
                onClick={handleConfirmScan}
                disabled={selectedRulesBreakdown.total === 0 && !selectedProfileId}
                className="btn bg-purple-600 text-white hover:bg-purple-700 disabled:opacity-50 disabled:cursor-not-allowed"
              >
                <Zap size={16} />
                开始 AI 智能扫描
              </button>
            </div>
          </div>
      </Modal>
    </div>
  )
}

// ============================================================
// 扫描中视图 — 实时日志面板（SSE）
// ============================================================

function ScanningView({ projectName }: { projectName: string }) {
  const logs = useStore(s => s.scanLogs)
  const progress = useStore(s => s.scanProgress)
  const appendScanLog = useStore(s => s.appendScanLog)
  const setScanProgress = useStore(s => s.setScanProgress)
  const clearScanLogs = useStore(s => s.clearScanLogs)
  const cancelScan = useStore(s => s.cancelScan)
  const logEndRef = useRef<HTMLDivElement>(null)
  const [cancelling, setCancelling] = useState(false)
  const [showCancelConfirm, setShowCancelConfirm] = useState(false)

  // 打开 SSE 流
  useEffect(() => {
    clearScanLogs()
    appendScanLog('phase', `开始扫描项目：${projectName}`)
    setScanProgress({ current: 0, total: 0, phase: 'init' })

    const es = new EventSource('/api/scan/progress')

    es.onmessage = (e) => {
      try {
        const ev = JSON.parse(e.data)
        if (ev.type === 'phase') {
          appendScanLog('phase', ev.message || ev.phase)
          setScanProgress({ current: ev.current || 0, total: ev.total || 0, phase: ev.phase || '' })
        } else if (ev.type === 'file') {
          // Regex 扫描：显示文件 + 发现的问题数
          const fileName = ev.file ? ev.file.split('/').pop() : ''
          if (ev.issuesFound > 0) {
            appendScanLog('warn', `扫描 ${ev.current}/${ev.total}: ${fileName} (发现 ${ev.issuesFound} 个问题)`)
          } else if (ev.current % Math.max(1, Math.floor(ev.total / 10)) === 0 || ev.current === ev.total) {
            appendScanLog('info', `扫描 ${ev.current}/${ev.total}: ${fileName}`)
          }
          setScanProgress({ current: ev.current, total: ev.total, phase: 'regex' })
        } else if (ev.type === 'ai-start') {
          // AI 审查开始
          appendScanLog('phase', `🤖 ${ev.message || '开始 AI 智能审查'}`)
          setScanProgress({ current: 0, total: ev.total || 0, phase: 'ai' })
        } else if (ev.type === 'ai-file') {
          // 后端 ai-file 事件根据 aiStatus 区分：calling / success / failed
          // 这是 AI 阶段的主要进度来源，之前前端没匹配导致日志一直停在第一条
          const fileName = ev.currentFile ? ev.currentFile.split('/').pop() : ''
          const total = ev.total || 0
          const current = ev.current || 0
          if (ev.aiStatus === 'calling') {
            appendScanLog('info', `🔍 审查中 (${current}/${total}): ${fileName}`)
          } else if (ev.aiStatus === 'success') {
            // AI 审查完成需要看是否有违规：
            // - 若 "N 个违规" 中 N > 0，用 warn 级别（橙色），避免误导用户以为"全绿=没问题"
            // - 若 0 个违规或消息不含违规计数，用 success 级别（绿色）
            const violationMatch = /\((\d+)\s*个违规\)/.exec(ev.message || '')
            const hasIssues = violationMatch && parseInt(violationMatch[1], 10) > 0
            const level = hasIssues ? 'warn' : 'success'
            const icon = hasIssues ? '⚠' : '✓'
            appendScanLog(level, `${icon} 完成 (${current}/${total}): ${fileName} — ${ev.message || ''}`)
          } else if (ev.aiStatus === 'failed') {
            appendScanLog('warn', `⚠ 失败 (${current}/${total}): ${fileName} — ${ev.message || ''}`)
          } else if (ev.aiStatus === 'parsing') {
            // 预留状态（暂时跟 calling 同处理）
            appendScanLog('info', `🔍 解析中 (${current}/${total}): ${fileName}`)
          }
          setScanProgress({ current, total, phase: 'ai' })
        } else if (ev.type === 'ai-progress') {
          // 兼容旧版进度事件
          appendScanLog('info', ev.message || `AI 审查进度 ${ev.current}/${ev.total}`)
          setScanProgress({ current: ev.current, total: ev.total, phase: 'ai' })
        } else if (ev.type === 'cancelled') {
          // 用户取消事件
          appendScanLog('warn', `🚫 ${ev.message || '扫描已取消'}`)
        } else if (ev.type === 'done') {
          appendScanLog('success', ev.message || '阶段完成')
        } else if (ev.type === 'complete') {
          appendScanLog('success', '✓ 扫描全部完成')
          setScanProgress({ current: 1, total: 1, phase: 'done' })
        }
      } catch { /* ignore */ }
    }

    es.onerror = () => {
      appendScanLog('warn', '日志流连接异常，将在扫描完成时自动结束')
    }

    return () => {
      es.close()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // 自动滚动到底部
  useEffect(() => {
    logEndRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [logs])

  const phaseLabel = (phase: string) => {
    switch (phase) {
      case 'ai': return 'AI 智能扫描'
      case 'triage': return 'AI 分诊'
      case 'init': return '准备中'
      case '': return '处理中'
      default: return phase
    }
  }

  const pct = progress && progress.total > 0 ? Math.round((progress.current / progress.total) * 100) : 0

  return (
    <div className="p-6">
      <div className="max-w-3xl mx-auto space-y-4">
        {/* 状态卡片 */}
        <div className="card p-8 text-center relative">
          <div className="relative w-20 h-20 mx-auto mb-4">
            <div className="absolute inset-0 rounded-full border-4 border-brand-100 dark:border-brand-900/40" />
            <div className="absolute inset-0 rounded-full border-4 border-brand-600 border-t-transparent animate-spin" />
            <Search size={28} className="absolute inset-0 m-auto text-brand-600" />
          </div>
          {/* 取消按钮 —— 右上角红色 ghost，hover 时凸显，可一键中断当前扫描 */}
          <button
            type="button"
            onClick={() => setShowCancelConfirm(true)}
            disabled={cancelling}
            className={clsx(
              'absolute top-3 right-3 inline-flex items-center gap-1 px-2.5 py-1.5 rounded-md text-xs font-medium',
              'border border-surface-200 dark:border-surface-700',
              'text-surface-500 dark:text-surface-400',
              'hover:text-red-600 hover:border-red-200 hover:bg-red-50',
              'dark:hover:text-red-400 dark:hover:border-red-700/50 dark:hover:bg-red-900/20',
              'transition-colors disabled:opacity-50 disabled:cursor-not-allowed',
            )}
            title="取消当前扫描"
          >
            {cancelling ? (
              <>
                <Loader2 size={12} className="animate-spin" />
                取消中…
              </>
            ) : (
              <>
                <X size={12} />
                取消扫描
              </>
            )}
          </button>
          <h2 className="text-lg font-semibold text-surface-900 mb-1 dark:text-surface-100">
            正在扫描<span className="animate-pulse">…</span>
          </h2>
          <p className="text-sm text-surface-400 dark:text-surface-500">
            分析 <span className="font-medium text-surface-700 dark:text-surface-300">{projectName}</span>
            {progress && progress.total > 0 && (
              <> · {phaseLabel(progress.phase)} {progress.current}/{progress.total}</>
            )}
            {progress?.phase === 'ai' && (
              <> · AI 智能复核中</>
            )}
          </p>
          {progress && progress.total > 0 && progress.phase !== 'ai' && (
            <div className="mt-4 max-w-xs mx-auto">
              <div className="h-1.5 rounded-full bg-surface-100 dark:bg-surface-800 overflow-hidden">
                <div
                  className="h-full bg-gradient-to-r from-brand-500 to-brand-600 transition-all duration-300"
                  style={{ width: `${pct}%` }}
                />
              </div>
              <div className="text-[11px] text-surface-400 mt-1">{pct}%</div>
            </div>
          )}
          {progress?.phase === 'ai' && (
            <div className="mt-4 max-w-xs mx-auto">
              <div className="h-1.5 rounded-full bg-surface-100 dark:bg-surface-800 overflow-hidden relative">
                <div
                  className="h-full bg-gradient-to-r from-purple-500 to-purple-600 transition-all duration-500"
                  style={{ width: `${pct}%` }}
                />
                <div className="absolute inset-y-0 left-0 w-1/4 bg-gradient-to-r from-transparent via-white/30 to-transparent animate-pulse-soft" style={{ width: `${pct}%` }} />
              </div>
              <div className="text-[11px] text-purple-600 dark:text-purple-400 mt-1 flex items-center justify-center gap-1">
                <Sparkles size={11} className="animate-pulse-soft" /> AI 复核中 {pct}%
              </div>
            </div>
          )}
        </div>

        {/* 实时日志面板 */}
        <div className="card overflow-hidden">
          <div className="flex items-center justify-between px-4 py-2.5 border-b border-surface-100 dark:border-surface-800">
            <div className="flex items-center gap-2">
              <span className="w-2 h-2 rounded-full bg-green-500 animate-pulse" />
              <span className="text-xs font-semibold text-surface-700 dark:text-surface-300">实时日志</span>
              <span className="text-[11px] text-surface-400">({logs.length} 条)</span>
            </div>
          </div>
          <div className="bg-surface-950 dark:bg-surface-950 max-h-80 overflow-y-auto p-3 font-mono text-[12px]">
            {logs.length === 0 ? (
              <div className="text-surface-500 italic">等待后端进度事件…</div>
            ) : (
              logs.map((log, idx) => {
                const time = new Date(log.time).toLocaleTimeString('zh-CN', { hour12: false })
                const colorClass =
                  log.level === 'phase' ? 'text-brand-400' :
                  log.level === 'success' ? 'text-green-400' :
                  log.level === 'warn' ? 'text-amber-400' :
                  'text-surface-300'
                return (
                  <div key={idx} className="flex gap-2 leading-5">
                    <span className="text-surface-600 flex-shrink-0">{time}</span>
                    <span className={clsx('flex-shrink-0', colorClass)}>
                      {log.level === 'phase' ? '▶' : log.level === 'success' ? '✓' : log.level === 'warn' ? '⚠' : '·'}
                    </span>
                    <span className={clsx('flex-1 break-words', colorClass)}>{log.text}</span>
                  </div>
                )
              })
            )}
            <div ref={logEndRef} />
          </div>
        </div>
      </div>

      {/* 取消扫描确认 Modal —— 避免误触，点击确认后调用 store.cancelScan() */}
      <Modal open={showCancelConfirm} onClose={() => !cancelling && setShowCancelConfirm(false)}>
        <div className="bg-white dark:bg-surface-900 rounded-xl shadow-modal w-full max-w-sm animate-scale-in overflow-hidden">
          <div className="h-1 bg-gradient-to-r from-red-400 via-red-500 to-orange-500" />
          <div className="px-6 pt-5 pb-3 flex items-center gap-3">
            <div className="w-10 h-10 rounded-full bg-red-50 dark:bg-red-500/10 flex items-center justify-center flex-shrink-0">
              <AlertTriangle size={20} className="text-red-600 dark:text-red-400" />
            </div>
            <div>
              <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">取消扫描？</h3>
              <p className="text-xs text-surface-500 dark:text-surface-400">当前 AI 分析将立即中止</p>
            </div>
          </div>
          <div className="px-6 pb-5">
            <p className="text-sm text-surface-600 dark:text-surface-400 leading-relaxed">
              取消后已分析的文件会保留结果，未分析的文件将被跳过。是否继续？
            </p>
          </div>
          <div className="flex items-center justify-end gap-2 px-6 py-3 border-t border-surface-100 dark:border-surface-800 bg-surface-50/50 dark:bg-surface-800/30">
            <button
              type="button"
              onClick={() => setShowCancelConfirm(false)}
              disabled={cancelling}
              className="btn btn-secondary btn-sm"
            >
              继续扫描
            </button>
            <button
              type="button"
              onClick={async () => {
                if (cancelling) return
                setCancelling(true)
                appendScanLog('warn', '正在请求取消扫描…')
                try {
                  await cancelScan()
                } finally {
                  setCancelling(false)
                  setShowCancelConfirm(false)
                }
              }}
              disabled={cancelling}
              className="btn btn-danger btn-sm"
            >
              {cancelling ? <Loader2 size={14} className="animate-spin" /> : <X size={14} />}
              {cancelling ? '取消中…' : '确认取消'}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  )
}
