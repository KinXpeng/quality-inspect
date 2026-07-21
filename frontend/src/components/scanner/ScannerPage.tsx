import { useState, useMemo, useEffect } from 'react'
import { Link } from 'react-router-dom'
import { useStore } from '../../store'
import {
  Search, Zap, Loader2, CheckCircle2, AlertCircle, ChevronDown,
  ChevronRight, ShieldCheck, Gauge, Atom, Component, FolderOpen,
  CheckSquare, Square, Layers,
} from 'lucide-react'
import clsx from 'clsx'
import {
  RULE_CATEGORY_LABELS,
  type RuleCategory, type Severity,
} from '../../types'

type FilterChip = 'all' | 'error' | 'security' | 'performance' | 'react' | 'vue'

const CHIPS: { id: FilterChip; label: string; icon: typeof Search }[] = [
  { id: 'all', label: '全部检查', icon: CheckSquare },
  { id: 'error', label: '仅 Error 级', icon: AlertCircle },
  { id: 'security', label: '安全审计', icon: ShieldCheck },
  { id: 'performance', label: '性能检查', icon: Gauge },
  { id: 'react', label: 'React 专项', icon: Atom },
  { id: 'vue', label: 'Vue 专项', icon: Component },
]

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
  unknown: '未知',
}

export default function ScannerPage() {
  const project = useStore(s => s.project)
  const allRules = useStore(s => s.allRules())
  const profiles = useStore(s => s.profiles)
  const loadProfiles = useStore(s => s.loadProfiles)
  const isScanning = useStore(s => s.isScanning)
  const scanResult = useStore(s => s.scanResult)
  const scanError = useStore(s => s.scanError)
  const scan = useStore(s => s.scan)
  const clearScanError = useStore(s => s.clearScanError)
  const loadQualityReport = useStore(s => s.loadQualityReport)

  const [activeChip, setActiveChip] = useState<FilterChip>('all')
  const [selectedRuleIds, setSelectedRuleIds] = useState<Set<string>>(new Set())
  const [collapsedCats, setCollapsedCats] = useState<Set<string>>(new Set())
  const [selectedProfileId, setSelectedProfileId] = useState('')

  useEffect(() => {
    loadProfiles()
  }, [])

  // Initialize selected rules when allRules load
  useEffect(() => {
    if (allRules.length > 0 && selectedRuleIds.size === 0) {
      setSelectedRuleIds(new Set(allRules.filter(r => r.enabled).map(r => r.id)))
    }
  }, [allRules.length])

  // Filtered rules based on chip
  const filteredRules = useMemo(() => {
    switch (activeChip) {
      case 'error':
        return allRules.filter(r => r.severity === 'error')
      case 'security':
        return allRules.filter(r => r.category === 'security')
      case 'performance':
        return allRules.filter(r => r.category === 'css-performance' || r.category === 'quality')
      case 'react':
        return allRules.filter(r => r.category === 'react')
      case 'vue':
        return allRules.filter(r => r.category === 'vue')
      default:
        return allRules
    }
  }, [activeChip, allRules])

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

  const handleScan = async () => {
    if (!project) return
    const ruleIds = Array.from(selectedRuleIds)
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
      <div className="p-6">
        <div className="max-w-md mx-auto mt-16">
          <div className="card p-10 text-center">
            <div className="w-16 h-16 rounded-2xl bg-surface-50 flex items-center justify-center mx-auto mb-4 dark:bg-surface-800">
              <FolderOpen size={32} className="text-surface-300 dark:text-surface-600" />
            </div>
            <h3 className="text-base font-medium text-surface-700 mb-2 dark:text-surface-300">请先打开项目</h3>
            <p className="text-sm text-surface-400 mb-6 dark:text-surface-500">
              扫描前需要先在项目管理页面打开项目目录
            </p>
            <Link to="/project" className="btn btn-primary">
              <FolderOpen size={16} />
              前往项目管理
            </Link>
          </div>
        </div>
      </div>
    )
  }

  // Scanning state
  if (isScanning) {
    return (
      <div className="p-6">
        <div className="card p-16 text-center">
          <div className="relative w-20 h-20 mx-auto mb-6">
            <div className="absolute inset-0 rounded-full border-4 border-brand-100 dark:border-brand-900/40" />
            <div className="absolute inset-0 rounded-full border-4 border-brand-600 border-t-transparent animate-spin" />
            <Search size={28} className="absolute inset-0 m-auto text-brand-600" />
          </div>
          <h2 className="text-lg font-semibold text-surface-900 mb-2 dark:text-surface-100">正在扫描<span className="animate-pulse">...</span></h2>
          <p className="text-sm text-surface-400 dark:text-surface-500">
            正在分析 {project.name} 中的代码文件
          </p>
          <div className="flex items-center justify-center gap-1 mt-4">
            <span className="w-2 h-2 rounded-full bg-brand-400 animate-bounce" style={{ animationDelay: '0ms' }} />
            <span className="w-2 h-2 rounded-full bg-brand-400 animate-bounce" style={{ animationDelay: '150ms' }} />
            <span className="w-2 h-2 rounded-full bg-brand-400 animate-bounce" style={{ animationDelay: '300ms' }} />
          </div>
        </div>
      </div>
    )
  }

  // Scan complete
  if (scanResult) {
    const { summary } = scanResult
    const severityItems: { severity: Severity; count: number; color: string; bg: string }[] = [
      { severity: 'error', count: summary.bySeverity.error || 0, color: 'text-red-600 dark:text-red-400', bg: 'bg-red-50 dark:bg-red-900/30' },
      { severity: 'warning', count: summary.bySeverity.warning || 0, color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
      { severity: 'info', count: summary.bySeverity.info || 0, color: 'text-blue-600 dark:text-blue-400', bg: 'bg-blue-50 dark:bg-blue-900/30' },
      { severity: 'hint', count: summary.bySeverity.hint || 0, color: 'text-surface-500 dark:text-surface-400', bg: 'bg-surface-50 dark:bg-surface-800' },
    ]

    return (
      <div className="p-6 space-y-6">
        <div className="card p-8">
          <div className="flex items-center justify-center mb-6">
            <div className="w-16 h-16 rounded-full bg-green-50 flex items-center justify-center dark:bg-green-900/30">
              <CheckCircle2 size={36} className="text-green-600 dark:text-green-400" />
            </div>
          </div>
          <h2 className="text-lg font-semibold text-surface-900 text-center mb-1 dark:text-surface-100">扫描完成</h2>
          <p className="text-sm text-surface-400 text-center mb-6 dark:text-surface-500">
            共扫描 {scanResult.scannedFiles}/{scanResult.totalFiles} 个文件，耗时 {(scanResult.duration / 1000).toFixed(1)} 秒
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
      <div className="card p-4 flex items-center gap-4">
        <div className="flex-1 flex items-center gap-2">
          <Layers size={18} className="text-surface-400 flex-shrink-0 dark:text-surface-500" />
          <select
            value={selectedProfileId}
            onChange={e => setSelectedProfileId(e.target.value)}
            className="input flex-1"
          >
            <option value="">不使用检查方案（手动选择规则）</option>
            {profiles.map(p => (
              <option key={p.id} value={p.id}>{p.name}</option>
            ))}
          </select>
        </div>
        <div className="flex items-center gap-2">
          <span className="text-sm text-surface-500 dark:text-surface-400">
            已选择 <span className="font-semibold text-brand-600">{selectedRuleIds.size}</span> 条规则
          </span>
          <button
            onClick={handleScan}
            disabled={isScanning}
            className="btn btn-primary"
          >
            <Zap size={18} />
            {selectedRuleIds.size > 0 ? `开始扫描 (${selectedRuleIds.size} 条规则)` : '使用全部规则扫描'}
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
    </div>
  )
}
