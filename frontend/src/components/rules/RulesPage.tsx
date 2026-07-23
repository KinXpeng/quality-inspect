import { useEffect, useState, useRef } from 'react'
import { useStore } from '../../store'
import * as api from '../../services/api'
import {
  ShieldCheck, FileText, Layers, Search, ChevronDown, ChevronRight,
  Upload, Trash2, Plus, X, Check, Loader2, FileCode, Calendar, Sparkles,
} from 'lucide-react'
import clsx from 'clsx'
import {
  RULE_CATEGORY_LABELS,
  type CheckRule, type RuleCategory, type Severity,
  type CheckProfile, type RuleDocument,
} from '../../types'

type TabId = 'builtin' | 'custom-md' | 'profiles'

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

const ALL_CATEGORIES = Object.keys(RULE_CATEGORY_LABELS) as RuleCategory[]
const ALL_SEVERITIES: Severity[] = ['error', 'warning', 'info', 'hint']

export default function RulesPage() {
  const [activeTab, setActiveTab] = useState<TabId>('builtin')
  const [search, setSearch] = useState('')

  const builtinRules = useStore(s => s.builtinRules)
  const customRules = useStore(s => s.customRules)
  const ruleDocuments = useStore(s => s.ruleDocuments)
  const toggleRule = useStore(s => s.toggleRule)
  const addMdRules = useStore(s => s.addMdRules)
  const deleteCustomRule = useStore(s => s.deleteCustomRule)
  const loadBuiltinRules = useStore(s => s.loadBuiltinRules)

  const profiles = useStore(s => s.profiles)
  const loadProfiles = useStore(s => s.loadProfiles)
  const saveProfile = useStore(s => s.saveProfile)
  const deleteProfile = useStore(s => s.deleteProfile)

  useEffect(() => {
    loadBuiltinRules()
    loadProfiles()
  }, [])

  const tabs: { id: TabId; label: string; icon: typeof ShieldCheck; count?: number }[] = [
    { id: 'builtin', label: '内置规则', icon: ShieldCheck, count: builtinRules.length },
    { id: 'custom-md', label: 'MD 自定义规则', icon: FileText, count: customRules.length },
    { id: 'profiles', label: '检查方案', icon: Layers, count: profiles.length },
  ]

  return (
    <div className="p-6 space-y-6">
      <div>
        <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">规则管理</h1>
        <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">管理内置规则、自定义 MD 规则和检查方案</p>
      </div>

      {/* Search bar */}
      <div className="relative max-w-md">
        <Search size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 dark:text-surface-500" />
        <input
          type="text"
          value={search}
          onChange={e => setSearch(e.target.value)}
          placeholder="搜索规则名称或关键词..."
          className="input pl-10"
        />
      </div>

      {/* Tabs */}
      <div className="flex gap-1 border-b border-surface-200 dark:border-surface-800">
        {tabs.map(tab => (
          <button
            key={tab.id}
            onClick={() => setActiveTab(tab.id)}
            className={clsx(
              'flex items-center gap-2 px-4 py-2.5 text-sm font-medium border-b-2 transition-colors -mb-px',
              activeTab === tab.id
                ? 'border-brand-600 text-brand-600 dark:border-brand-500 dark:text-brand-400'
                : 'border-transparent text-surface-500 hover:text-surface-700 dark:text-surface-400 dark:hover:text-surface-200'
            )}
          >
            <tab.icon size={16} />
            {tab.label}
            {tab.count !== undefined && (
              <span className={clsx(
                'px-1.5 py-0.5 rounded-full text-xs',
                activeTab === tab.id ? 'bg-brand-100 text-brand-700 dark:bg-brand-900/30 dark:text-brand-400' : 'bg-surface-100 text-surface-500 dark:bg-surface-800 dark:text-surface-400'
              )}>
                {tab.count}
              </span>
            )}
          </button>
        ))}
      </div>

      {/* Tab content — always render to preserve upload state across tab switches */}
      <div className={clsx(activeTab === 'builtin' ? '' : 'hidden')}>
        <BuiltinRulesTab
          rules={builtinRules}
          search={search}
          onToggle={toggleRule}
        />
      </div>
      <div className={clsx(activeTab === 'custom-md' ? '' : 'hidden')}>
        <CustomMdTab
          rules={customRules}
          documents={ruleDocuments}
          search={search}
          onToggle={toggleRule}
          onAddMdRules={addMdRules}
          onDeleteRule={deleteCustomRule}
        />
      </div>
      <div className={clsx(activeTab === 'profiles' ? '' : 'hidden')}>
        <ProfilesTab
          profiles={profiles}
          onSave={saveProfile}
          onDelete={deleteProfile}
        />
      </div>
    </div>
  )
}

// ============================================================
// Tab 1: Builtin Rules
// ============================================================

function BuiltinRulesTab({
  rules, search, onToggle,
}: {
  rules: CheckRule[]
  search: string
  onToggle: (id: string) => void
}) {
  const [collapsedCats, setCollapsedCats] = useState<Set<string>>(new Set())

  const filtered = rules.filter(r =>
    !search ||
    r.name.toLowerCase().includes(search.toLowerCase()) ||
    r.description.toLowerCase().includes(search.toLowerCase()) ||
    r.message.toLowerCase().includes(search.toLowerCase())
  )

  // Group by category
  const grouped = ALL_CATEGORIES.reduce((acc, cat) => {
    const catRules = filtered.filter(r => r.category === cat)
    if (catRules.length > 0) acc[cat] = catRules
    return acc
  }, {} as Record<string, CheckRule[]>)

  const toggleCat = (cat: string) => {
    setCollapsedCats(prev => {
      const next = new Set(prev)
      if (next.has(cat)) next.delete(cat)
      else next.add(cat)
      return next
    })
  }

  const toggleAllInCat = (cat: string, rules: CheckRule[]) => {
    const allEnabled = rules.every(r => r.enabled)
    rules.forEach(r => {
      if (allEnabled === r.enabled) onToggle(r.id)
    })
  }

  if (filtered.length === 0) {
    return (
      <div className="card p-12 text-center">
        <ShieldCheck size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
        <p className="text-sm text-surface-400 dark:text-surface-500">
          {search ? '未找到匹配的规则' : '暂无内置规则，请检查后端服务'}
        </p>
      </div>
    )
  }

  return (
    <div className="space-y-3">
      {ALL_CATEGORIES.map(cat => {
        const catRules = grouped[cat]
        if (!catRules) return null
        const collapsed = collapsedCats.has(cat)
        const allEnabled = catRules.every(r => r.enabled)
        const enabledCount = catRules.filter(r => r.enabled).length

        return (
          <div key={cat} className="card overflow-hidden">
            <div className="flex items-center justify-between p-4 hover:bg-surface-50 transition-colors dark:hover:bg-surface-800">
              <button
                onClick={() => toggleCat(cat)}
                className="flex items-center gap-2 flex-1 text-left"
              >
                {collapsed ? <ChevronRight size={18} className="text-surface-400 dark:text-surface-500" /> : <ChevronDown size={18} className="text-surface-400 dark:text-surface-500" />}
                <span className="text-sm font-semibold text-surface-900 dark:text-surface-100">
                  {RULE_CATEGORY_LABELS[cat as RuleCategory]}
                </span>
                <span className="text-xs text-surface-400 dark:text-surface-500">
                  {enabledCount}/{catRules.length}
                </span>
              </button>
              <button
                onClick={() => toggleAllInCat(cat, catRules)}
                className="btn btn-sm btn-ghost"
              >
                {allEnabled ? '全部禁用' : '全部启用'}
              </button>
            </div>
            {!collapsed && (
              <div className="divide-y divide-surface-50 dark:divide-surface-800">
                {catRules.map(rule => (
                  <RuleRow key={rule.id} rule={rule} onToggle={onToggle} />
                ))}
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}

// ============================================================
// Tab 2: Custom MD Rules
// ============================================================

function CustomMdTab({
  rules, documents, search, onToggle, onAddMdRules, onDeleteRule,
}: {
  rules: CheckRule[]
  documents: RuleDocument[]
  search: string
  onToggle: (id: string) => void
  onAddMdRules: (rules: CheckRule[], doc: RuleDocument) => void
  onDeleteRule: (id: string) => Promise<void>
}) {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const [uploading, setUploading] = useState(false)
  const [uploadingAI, setUploadingAI] = useState(false)
  const [error, setError] = useState('')
  const [useAI, setUseAI] = useState(false)
  // AI 上传耗时（秒）
  const [elapsed, setElapsed] = useState(0)
  // 待回退文件
  const [pendingFile, setPendingFile] = useState<{ name: string; content: string } | null>(null)
  // 文件大小提示: > 50KB 提示截断, > 5MB 拒绝
  const [sizeNotice, setSizeNotice] = useState('')
  // 上传成功后短暂显示 green 提示
  const [success, setSuccess] = useState('')

  // 计时器
  useEffect(() => {
    if (!uploading) { setElapsed(0); return }
    const start = Date.now()
    const id = setInterval(() => setElapsed(Math.floor((Date.now() - start) / 1000)), 500)
    return () => clearInterval(id)
  }, [uploading])

  const filtered = rules.filter(r =>
    !search ||
    r.name.toLowerCase().includes(search.toLowerCase()) ||
    r.description.toLowerCase().includes(search.toLowerCase())
  )

  const handleFileUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    await runUpload(file, useAI)
  }

  const cancelUpload = () => {
    abortRef.current?.abort()
  }

  const runUpload = async (file: File, ai: boolean) => {
    // 文档大小检查: 最大 5 MB
    const kb = file.size / 1024
    if (kb > 5120) {
      setError(`文件过大 (${(kb / 1024).toFixed(1)} MB)，单次上传限制为 5 MB。请将文档拆分后分批上传。`)
      if (fileInputRef.current) fileInputRef.current.value = ''
      return
    }

    const content = await file.text()
    const chars = content.length
    const mb = chars / (1024 * 1024)

    // AI 单次处理上限 1MB (1,000,000 字符)。超过此值后端会按 ##/### 章节自动拆分并行处理
    const singleCallLimit = 1_000_000
    const willChunk = ai && chars > singleCallLimit

    if (ai) {
      if (willChunk) {
        setSizeNotice(
          `文档大小 ${mb.toFixed(2)} MB (${chars.toLocaleString()} 字符)，已超过 1 MB — AI 将按 ##/### 章节自动拆分并行处理。`
        )
      } else {
        setSizeNotice(`文档大小 ${mb.toFixed(2)} MB (${chars.toLocaleString()} 字符)，AI 整体解析。`)
      }
    } else {
      setSizeNotice(`文档大小 ${mb.toFixed(2)} MB (${chars.toLocaleString()} 字符)。`)
    }

    setPendingFile({ name: file.name, content })

    // 创建新的 AbortController 用于本次请求
    const ctrl = new AbortController()
    abortRef.current = ctrl

    setUploading(true)
    setUploadingAI(ai)
    setError('')
    setSuccess('')

    try {
      const resp = ai
        ? await api.optimizeMdRules({ content, name: file.name }, ctrl.signal)
        : await api.parseMdRules({ content, name: file.name }, ctrl.signal)
      if (resp.success && resp.rules.length > 0) {
        const doc: RuleDocument = {
          id: `doc-${Date.now()}`,
          name: file.name,
          content,
          rules: resp.rules,
          parsedAt: new Date().toISOString(),
          version: 1,
        }
        onAddMdRules(resp.rules, doc)
        setPendingFile(null)
        if (resp.heuristic) {
          setSuccess(`已根据文档内容生成 ${resp.rules.length} 条通用规则（AI 未能精确识别，建议点击规则手动完善）`)
        } else {
          setSuccess(
            willChunk
              ? `成功提取 ${resp.rules.length} 条规则（来自多个章节的合并结果）`
              : `成功提取 ${resp.rules.length} 条规则`
          )
        }
        setTimeout(() => setSuccess(''), 4000)
      } else if (resp.success && resp.rules.length === 0) {
        setError(resp.errors?.join('; ') || 'AI 未从该文档中识别出可提取的规则')
      } else {
        setError(resp.errors?.join('; ') || '未能解析出任何规则')
      }
    } catch (err) {
      if (err instanceof api.CancelError) {
        setError('已取消上传')
        return
      }
      const msg = err instanceof Error ? err.message : (ai ? 'AI 优化失败' : '上传解析失败')
      setError(msg)
    } finally {
      setUploading(false)
      setUploadingAI(false)
      abortRef.current = null
      if (fileInputRef.current) fileInputRef.current.value = ''
    }
  }

  const fallbackToParse = async () => {
    if (!pendingFile) return
    const blob = new File([pendingFile.content], pendingFile.name, { type: 'text/markdown' })
    setError('')
    await runUpload(blob, false)
  }

  return (
    <div className="space-y-4">
      {/* Upload area */}
      <div className="card p-6">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-sm font-semibold text-surface-900 dark:text-surface-100">上传 MD 规则文档</h3>
            <p className="text-xs text-surface-400 mt-1 dark:text-surface-500">
              支持 Markdown 格式的规则文档，最大 5 MB
              {useAI ? ' — AI 智能优化，大于 1 MB 自动按章节分块处理' : ' — 系统将自动解析为可执行的检测规则'}
            </p>
          </div>
          <div className="flex items-center gap-3">
            {/* AI 优化开关 */}
            <label
              className={clsx(
                'flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[11px] font-medium cursor-pointer transition-all select-none border',
                useAI
                  ? 'bg-purple-50 border-purple-300 text-purple-700 dark:bg-purple-900/30 dark:border-purple-500 dark:text-purple-400'
                  : 'bg-surface-50 border-surface-200 text-surface-500 hover:border-surface-300 dark:bg-surface-800 dark:border-surface-700 dark:text-surface-400'
              )}
            >
              <input
                type="checkbox"
                checked={useAI}
                onChange={e => setUseAI(e.target.checked)}
                className="sr-only"
                disabled={uploading}
              />
              <Sparkles size={12} className={useAI ? 'animate-pulse-soft' : ''} />
              <span className="whitespace-nowrap">AI 优化规则</span>
            </label>
            <input
              ref={fileInputRef}
              type="file"
              accept=".md"
              onChange={handleFileUpload}
              className="hidden"
            />
            <button
              onClick={() => fileInputRef.current?.click()}
              disabled={uploading}
              className={clsx(
                'btn',
                useAI
                  ? 'bg-purple-600 text-white hover:bg-purple-700 disabled:opacity-60'
                  : 'bg-brand-600 text-white hover:bg-brand-700 disabled:opacity-60'
              )}
            >
              {uploading ? (
                <span className="flex items-center gap-2">
                  <Loader2 size={16} className="animate-spin" />
                  {uploadingAI ? `AI 优化中 (${elapsed}s)` : `解析中 (${elapsed}s)`}
                </span>
              ) : (
                <><Upload size={16} /> {useAI ? 'AI 上传并优化' : '上传规则文档'}</>
              )}
            </button>
          </div>
        </div>

        {/* 上传中的状态面板 — 显示文件大小、耗时、进度动画、取消按钮 */}
        {uploading && (
          <div className="mt-4 p-4 rounded-lg bg-purple-50 dark:bg-purple-900/20 border border-purple-200 dark:border-purple-700/50">
            <div className="flex items-center justify-between mb-2">
              <span className="text-sm font-semibold text-purple-800 dark:text-purple-300">
                {uploadingAI ? '正在通过 AI 分析规则文档...' : '正在解析规则文档...'}
              </span>
              <button
                onClick={cancelUpload}
                className="text-xs px-3 py-1 rounded-full bg-red-100 text-red-700 hover:bg-red-200 transition-colors font-medium dark:bg-red-900/30 dark:text-red-400 dark:hover:bg-red-900/50"
              >
                <X size={14} className="inline mr-1" />
                取消
              </button>
            </div>
            {/* 进度动画条 */}
            <div className="h-1.5 rounded-full bg-purple-200 dark:bg-purple-800/50 mb-3 overflow-hidden">
              <div
                className="h-full rounded-full bg-gradient-to-r from-purple-500 to-purple-700 animate-pulse"
                style={{
                  width: `${Math.min(elapsed * 2, 95)}%`,
                  transition: 'width 0.5s ease'
                }}
              />
            </div>
            {/* 信息行 */}
            <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-purple-700 dark:text-purple-400">
              <span className="flex items-center gap-1">
                <Loader2 size={10} className="animate-spin" />
                已耗时 {elapsed} 秒
              </span>
              {sizeNotice && <span>· {sizeNotice}</span>}
            </div>
          </div>
        )}

        {/* 成功提示 */}
        {success && (
          <div className="mt-3 text-sm text-green-600 dark:text-green-400 font-medium flex items-center gap-1.5 animate-fade-in">
            <Check size={14} /> {success}
          </div>
        )}

        {/* 文件大小提示 — 非上传中时显示当前选中文件信息 */}
        {sizeNotice && !uploading && !success && !error && (
          <div className="mt-3 text-xs text-surface-400 dark:text-surface-500 flex items-center gap-1.5">
            <FileText size={12} />
            <span>{sizeNotice}</span>
          </div>
        )}

        {/* 错误 */}
        {error && (
          <div className="mt-3 text-sm text-red-600 dark:text-red-400 break-all space-y-2">
            <div>{error}</div>
            {/* AI 失败时一键回退到普通解析 */}
            {!uploading && pendingFile && error !== '已取消上传' && (
              <button onClick={fallbackToParse} className="btn btn-sm btn-secondary">
                <Upload size={14} />
                回退到普通解析（不需要 AI）
              </button>
            )}
          </div>
        )}
      </div>

      {/* Uploaded documents */}
      {documents.length > 0 && (
        <div className="card p-6">
          <h3 className="text-sm font-semibold text-surface-700 mb-3 dark:text-surface-300">已上传文档</h3>
          <div className="space-y-2">
            {documents.map(doc => (
              <div key={doc.id} className="flex items-center justify-between p-3 rounded-lg bg-surface-50 dark:bg-surface-800">
                <div className="flex items-center gap-3">
                  <div className="w-9 h-9 rounded-lg bg-blue-50 flex items-center justify-center dark:bg-blue-900/30">
                    <FileCode size={18} className="text-blue-600 dark:text-blue-400" />
                  </div>
                  <div>
                    <div className="text-sm font-medium text-surface-900 dark:text-surface-100">{doc.name}</div>
                    <div className="text-xs text-surface-400 flex items-center gap-2 dark:text-surface-500">
                      <Calendar size={12} />
                      {new Date(doc.parsedAt).toLocaleDateString('zh-CN')}
                      <span>·</span>
                      {doc.rules.length} 条规则
                    </div>
                  </div>
                </div>
                <button
                  onClick={async () => {
                    // 删除该文档下的所有规则（调用后端 API）
                    for (const rule of doc.rules) {
                      await onDeleteRule(rule.id)
                    }
                  }}
                  className="btn btn-sm btn-ghost text-red-500 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/30"
                >
                  <Trash2 size={14} />
                  删除
                </button>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Custom rules list */}
      <div className="card p-6">
        <h3 className="text-sm font-semibold text-surface-700 mb-3 dark:text-surface-300">
          自定义规则 ({filtered.length})
        </h3>
        {filtered.length === 0 ? (
          <div className="py-8 text-center">
            <FileText size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
            <p className="text-sm text-surface-400 dark:text-surface-500">
              {search ? '未找到匹配的规则' : '上传 MD 文档后将在此显示解析出的规则'}
            </p>
          </div>
        ) : (
          <div className="divide-y divide-surface-50 dark:divide-surface-800">
            {filtered.map(rule => (
              <RuleRow key={rule.id} rule={rule} onToggle={onToggle} showSource onDelete={onDeleteRule} />
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

// ============================================================
// Tab 3: Check Profiles
// ============================================================

function ProfilesTab({
  profiles, onSave, onDelete,
}: {
  profiles: CheckProfile[]
  onSave: (p: CheckProfile) => Promise<void>
  onDelete: (id: string) => Promise<void>
}) {
  const [showForm, setShowForm] = useState(false)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [selectedCats, setSelectedCats] = useState<Set<RuleCategory>>(new Set())
  const [selectedSevs, setSelectedSevs] = useState<Set<Severity>>(new Set())
  const [saving, setSaving] = useState(false)

  const handleSave = async () => {
    if (!name.trim()) return
    setSaving(true)
    const profile: CheckProfile = {
      id: `profile-${Date.now()}`,
      name: name.trim(),
      description: description.trim(),
      ruleIds: [],
      categoryFilter: Array.from(selectedCats),
      severityFilter: Array.from(selectedSevs),
      createdAt: new Date().toISOString(),
    }
    await onSave(profile)
    setSaving(false)
    setShowForm(false)
    setName('')
    setDescription('')
    setSelectedCats(new Set())
    setSelectedSevs(new Set())
  }

  const toggleCat = (cat: RuleCategory) => {
    setSelectedCats(prev => {
      const next = new Set(prev)
      if (next.has(cat)) next.delete(cat)
      else next.add(cat)
      return next
    })
  }

  const toggleSev = (sev: Severity) => {
    setSelectedSevs(prev => {
      const next = new Set(prev)
      if (next.has(sev)) next.delete(sev)
      else next.add(sev)
      return next
    })
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h3 className="text-sm font-semibold text-surface-700 dark:text-surface-300">检查方案列表</h3>
        <button
          onClick={() => setShowForm(!showForm)}
          className="btn btn-primary btn-sm"
        >
          {showForm ? <X size={14} /> : <Plus size={14} />}
          {showForm ? '取消' : '新建方案'}
        </button>
      </div>

      {/* Inline form */}
      {showForm && (
        <div className="card p-6 space-y-4">
          <div>
            <label className="text-sm font-medium text-surface-700 mb-1 block dark:text-surface-300">方案名称</label>
            <input
              type="text"
              value={name}
              onChange={e => setName(e.target.value)}
              placeholder="例如：上线前全量检查"
              className="input"
            />
          </div>
          <div>
            <label className="text-sm font-medium text-surface-700 mb-1 block dark:text-surface-300">方案描述</label>
            <input
              type="text"
              value={description}
              onChange={e => setDescription(e.target.value)}
              placeholder="简要描述方案用途"
              className="input"
            />
          </div>
          <div>
            <label className="text-sm font-medium text-surface-700 mb-2 block dark:text-surface-300">检查类别</label>
            <div className="flex flex-wrap gap-2">
              {ALL_CATEGORIES.map(cat => (
                <button
                  key={cat}
                  onClick={() => toggleCat(cat)}
                  className={clsx(
                    'px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors',
                    selectedCats.has(cat)
                      ? 'bg-brand-600 text-white border-brand-600'
                      : 'bg-white text-surface-600 border-surface-200 hover:border-brand-300 dark:bg-surface-800 dark:text-surface-400 dark:border-surface-800 dark:hover:border-brand-400'
                  )}
                >
                  {RULE_CATEGORY_LABELS[cat]}
                </button>
              ))}
            </div>
          </div>
          <div>
            <label className="text-sm font-medium text-surface-700 mb-2 block dark:text-surface-300">严重级别</label>
            <div className="flex gap-2">
              {ALL_SEVERITIES.map(sev => (
                <button
                  key={sev}
                  onClick={() => toggleSev(sev)}
                  className={clsx(
                    'px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors',
                    selectedSevs.has(sev)
                      ? 'bg-brand-600 text-white border-brand-600'
                      : 'bg-white text-surface-600 border-surface-200 hover:border-brand-300 dark:bg-surface-800 dark:text-surface-400 dark:border-surface-800 dark:hover:border-brand-400'
                  )}
                >
                  {SEVERITY_LABELS[sev]}
                </button>
              ))}
            </div>
          </div>
          <div className="flex gap-2">
            <button
              onClick={handleSave}
              disabled={saving || !name.trim()}
              className="btn btn-primary"
            >
              {saving ? <Loader2 size={16} className="animate-spin" /> : <Check size={16} />}
              保存方案
            </button>
            <button onClick={() => setShowForm(false)} className="btn btn-secondary">
              取消
            </button>
          </div>
        </div>
      )}

      {/* Profile list */}
      {profiles.length === 0 && !showForm ? (
        <div className="card p-12 text-center">
          <Layers size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
          <p className="text-sm text-surface-400 mb-4 dark:text-surface-500">暂无检查方案</p>
          <button onClick={() => setShowForm(true)} className="btn btn-sm btn-primary">
            <Plus size={14} />
            创建第一个方案
          </button>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {profiles.map(p => (
            <div key={p.id} className="card p-5">
              <div className="flex items-start justify-between mb-3">
                <div>
                  <h4 className="text-sm font-semibold text-surface-900 dark:text-surface-100">{p.name}</h4>
                  <p className="text-xs text-surface-400 mt-0.5 dark:text-surface-500">{p.description || '无描述'}</p>
                </div>
                <button
                  onClick={() => onDelete(p.id)}
                  className="text-surface-300 hover:text-red-500 transition-colors p-1 dark:text-surface-500 dark:hover:text-red-400"
                >
                  <Trash2 size={16} />
                </button>
              </div>
              <div className="flex flex-wrap gap-1 mb-3">
                {p.categoryFilter.map(cat => (
                  <span key={cat} className="badge badge-info">
                    {RULE_CATEGORY_LABELS[cat]}
                  </span>
                ))}
                {p.severityFilter.map(sev => (
                  <span key={sev} className={SEVERITY_BADGE[sev]}>
                    {SEVERITY_LABELS[sev]}
                  </span>
                ))}
              </div>
              <div className="text-xs text-surface-400 dark:text-surface-500">
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

// ============================================================
// Shared: Rule Row
// ============================================================

function RuleRow({
  rule, onToggle, showSource, onDelete,
}: {
  rule: CheckRule
  onToggle: (id: string) => void
  showSource?: boolean
  onDelete?: (id: string) => Promise<void>
}) {
  const [expanded, setExpanded] = useState(false)

  return (
    <div className="border-b border-surface-50 dark:border-surface-800 last:border-0">
      <div className="flex items-start justify-between p-4 hover:bg-surface-50/50 transition-colors dark:hover:bg-surface-800/50">
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <button
              onClick={() => setExpanded(!expanded)}
              className="flex items-center gap-1 text-surface-400 hover:text-surface-700 dark:hover:text-surface-300"
            >
              {expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
            </button>
            <span className="text-sm font-medium text-surface-900 dark:text-surface-100">{rule.name}</span>
            <span className={SEVERITY_BADGE[rule.severity]}>
              {SEVERITY_LABELS[rule.severity]}
            </span>
            {showSource && rule.sourceDoc && (
              <span className="badge badge-hint">{rule.sourceDoc}</span>
            )}
            {rule.source === 'custom-md' && (
              <span className="badge badge-brand">自定义</span>
            )}
          </div>
          <p className="text-xs text-surface-400 mt-1 dark:text-surface-500">{rule.description}</p>
          {rule.suggestion && (
            <p className="text-xs text-surface-500 mt-1 italic dark:text-surface-400">建议：{rule.suggestion}</p>
          )}
        </div>
        <div className="flex items-center gap-2 flex-shrink-0">
          {onDelete && rule.source === 'custom-md' && (
            <button
              onClick={() => onDelete(rule.id)}
              className="text-surface-300 hover:text-red-500 transition-colors dark:text-surface-600 dark:hover:text-red-400"
              title="删除规则"
            >
              <Trash2 size={14} />
            </button>
          )}
          <ToggleSwitch checked={rule.enabled} onChange={() => onToggle(rule.id)} />
        </div>
      </div>

      {/* 展开的规则详情 */}
      {expanded && (
        <div className="px-4 pb-4 pl-12 space-y-2 animate-fade-in">
          {/* 正则模式 */}
          {rule.pattern && (
            <div className="flex items-start gap-2">
              <span className="text-xs font-medium text-surface-400 w-20 flex-shrink-0 dark:text-surface-500">匹配模式</span>
              <code className="text-xs font-mono text-brand-600 bg-brand-50 dark:bg-brand-900/20 dark:text-brand-400 px-2 py-0.5 rounded">
                {rule.pattern}
              </code>
            </div>
          )}
          {/* 适用文件 */}
          {rule.files && rule.files.length > 0 && (
            <div className="flex items-start gap-2">
              <span className="text-xs font-medium text-surface-400 w-20 flex-shrink-0 dark:text-surface-500">适用文件</span>
              <div className="flex flex-wrap gap-1">
                {rule.files.map((f, i) => (
                  <span key={i} className="text-xs font-mono text-surface-600 bg-surface-100 dark:bg-surface-800 dark:text-surface-400 px-1.5 py-0.5 rounded">
                    {f}
                  </span>
                ))}
              </div>
            </div>
          )}
          {/* 错误消息 */}
          {rule.message && rule.message !== rule.description && (
            <div className="flex items-start gap-2">
              <span className="text-xs font-medium text-surface-400 w-20 flex-shrink-0 dark:text-surface-500">提示消息</span>
              <span className="text-xs text-surface-600 dark:text-surface-400">{rule.message}</span>
            </div>
          )}
          {/* 规则 ID */}
          <div className="flex items-start gap-2">
            <span className="text-xs font-medium text-surface-400 w-20 flex-shrink-0 dark:text-surface-500">规则 ID</span>
            <code className="text-xs font-mono text-surface-500 dark:text-surface-400">{rule.id}</code>
          </div>
          {/* 分类 */}
          <div className="flex items-start gap-2">
            <span className="text-xs font-medium text-surface-400 w-20 flex-shrink-0 dark:text-surface-500">分类</span>
            <span className="text-xs text-surface-600 dark:text-surface-400">
              {RULE_CATEGORY_LABELS[rule.category] || rule.category}
            </span>
          </div>
          {/* 错误示例 */}
          {rule.badExample && (
            <div className="mt-2">
              <span className="text-xs font-medium text-red-500 dark:text-red-400">错误示例</span>
              <pre className="mt-1 text-xs font-mono bg-surface-900 text-red-300 rounded-lg p-2 overflow-x-auto dark:bg-surface-950">
                {rule.badExample}
              </pre>
            </div>
          )}
          {/* 正确示例 */}
          {rule.goodExample && (
            <div className="mt-2">
              <span className="text-xs font-medium text-green-500 dark:text-green-400">正确示例</span>
              <pre className="mt-1 text-xs font-mono bg-surface-900 text-green-300 rounded-lg p-2 overflow-x-auto dark:bg-surface-950">
                {rule.goodExample}
              </pre>
            </div>
          )}
        </div>
      )}
    </div>
  )
}

// ============================================================
// Shared: Toggle Switch
// ============================================================

function ToggleSwitch({ checked, onChange }: { checked: boolean; onChange: () => void }) {
  return (
    <button
      onClick={onChange}
      className={clsx(
        'relative inline-flex h-5 w-9 flex-shrink-0 items-center rounded-full transition-colors',
        checked ? 'bg-brand-600' : 'bg-surface-300 dark:bg-surface-600'
      )}
    >
      <span
        className={clsx(
          'inline-block h-3.5 w-3.5 transform rounded-full bg-white transition-transform dark:bg-surface-200',
          checked ? 'translate-x-4' : 'translate-x-1'
        )}
      />
    </button>
  )
}
