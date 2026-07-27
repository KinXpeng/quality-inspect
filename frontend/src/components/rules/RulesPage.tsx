import { useEffect, useState, useRef, useMemo } from 'react'
import { useStore } from '../../store'
import * as api from '../../services/api'
import Modal from '../common/Modal'
import {
  ShieldCheck, FileText, Layers, Search, ChevronDown, ChevronRight,
  Upload, Trash2, Plus, X, Check, Loader2, FileCode, Calendar, Sparkles, BookOpen, Copy,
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
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">规则管理</h1>
          <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">管理内置规则、自定义 MD 规则和检查方案</p>
        </div>
      </div>

      {/* Tabs + Search */}
      <div className="flex flex-col sm:flex-row sm:items-center gap-4">
        <div className="flex items-center gap-1 p-1 rounded-xl bg-surface-100 dark:bg-surface-800 self-start">
          {tabs.map(tab => (
            <button
              key={tab.id}
              onClick={() => setActiveTab(tab.id)}
              className={clsx(
                'flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-medium transition-all duration-200',
                activeTab === tab.id
                  ? 'bg-white text-brand-700 shadow-sm dark:bg-surface-700 dark:text-brand-400 dark:shadow-md'
                  : 'text-surface-500 hover:text-surface-700 dark:text-surface-400 dark:hover:text-surface-200'
              )}
            >
              <tab.icon size={16} />
              <span>{tab.label}</span>
              {tab.count !== undefined && (
                <span className={clsx(
                  'min-w-[20px] h-5 rounded-full text-[11px] font-semibold flex items-center justify-center px-1.5',
                  activeTab === tab.id
                    ? 'bg-brand-100 text-brand-700 dark:bg-brand-500/20 dark:text-brand-400'
                    : 'bg-surface-200 text-surface-500 dark:bg-surface-600 dark:text-surface-400'
                )}>
                  {tab.count}
                </span>
              )}
            </button>
          ))}
        </div>
        <div className="relative flex-1 max-w-sm">
          <Search size={16} className="absolute left-3.5 top-1/2 -translate-y-1/2 text-surface-400 dark:text-surface-500" />
          <input
            type="text"
            value={search}
            onChange={e => setSearch(e.target.value)}
            placeholder="搜索规则名称或关键词..."
            className="input pl-10 text-sm"
          />
        </div>
      </div>

      {/* Tab content */}
      <div className={clsx(activeTab === 'builtin' ? '' : 'hidden')}>
        <BuiltinRulesTab rules={builtinRules} search={search} onToggle={toggleRule} />
      </div>
      <div className={clsx(activeTab === 'custom-md' ? '' : 'hidden')}>
        <CustomMdTab
          rules={customRules} documents={ruleDocuments} search={search}
          onToggle={toggleRule} onAddMdRules={addMdRules} onDeleteRule={deleteCustomRule}
        />
      </div>
      <div className={clsx(activeTab === 'profiles' ? '' : 'hidden')}>
        <ProfilesTab
          profiles={profiles}
          onSave={saveProfile}
          onDelete={deleteProfile}
          builtinRulesCount={builtinRules.filter(r => r.enabled).length}
          customRulesCount={customRules.filter(r => r.enabled).length}
          customRules={customRules.filter(r => r.enabled)}
        />
      </div>
    </div>
  )
}

/* ============================================================
   Tab 1: Builtin Rules
   ============================================================ */

function BuiltinRulesTab({ rules, search, onToggle }: {
  rules: CheckRule[]; search: string; onToggle: (id: string) => void
}) {
  // 默认折叠所有分类
  const [collapsedCats, setCollapsedCats] = useState<Set<string>>(() => {
    const all = new Set<string>()
    for (const cat of Object.keys(RULE_CATEGORY_LABELS)) all.add(cat)
    return all
  })

  const filtered = rules.filter(r =>
    !search || r.name.toLowerCase().includes(search.toLowerCase()) ||
    r.description.toLowerCase().includes(search.toLowerCase()) ||
    r.message.toLowerCase().includes(search.toLowerCase())
  )

  const grouped = ALL_CATEGORIES.reduce((acc, cat) => {
    const catRules = filtered.filter(r => r.category === cat)
    if (catRules.length > 0) acc[cat] = catRules
    return acc
  }, {} as Record<string, CheckRule[]>)

  const toggleCat = (cat: string) => setCollapsedCats(prev => {
    const next = new Set(prev); next.has(cat) ? next.delete(cat) : next.add(cat); return next
  })
  const toggleAllInCat = (cat: string, catRules: CheckRule[]) => {
    const allEnabled = catRules.every(r => r.enabled)
    catRules.forEach(r => { if (allEnabled === r.enabled) onToggle(r.id) })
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
    <div className="space-y-4">
      {ALL_CATEGORIES.map(cat => {
        const catRules = grouped[cat]
        if (!catRules) return null
        const collapsed = collapsedCats.has(cat)
        const allEnabled = catRules.every(r => r.enabled)
        const enabledCount = catRules.filter(r => r.enabled).length
        const severityCounts = { error: 0, warning: 0, info: 0, hint: 0 }
        catRules.forEach(r => { severityCounts[r.severity]++ })

        return (
          <div key={cat} className="card overflow-hidden">
            {/* 类别头部 */}
            <div
              onClick={() => toggleCat(cat)}
              className="flex items-center justify-between px-5 py-4 cursor-pointer hover:bg-surface-50/80 dark:hover:bg-surface-800/50 transition-colors"
            >
              <div className="flex items-center gap-3 min-w-0">
                <button className="flex-shrink-0 w-7 h-7 rounded-lg bg-surface-100 dark:bg-surface-800 flex items-center justify-center">
                  {collapsed ? <ChevronRight size={15} className="text-surface-400" /> : <ChevronDown size={15} className="text-surface-400" />}
                </button>
                <div className="min-w-0">
                  <h3 className="text-sm font-semibold text-surface-900 dark:text-surface-100">
                    {RULE_CATEGORY_LABELS[cat as RuleCategory]}
                  </h3>
                  <div className="flex items-center gap-2 mt-0.5">
                    <span className="text-xs text-surface-400 dark:text-surface-500">
                      {enabledCount}/{catRules.length} 条启用
                    </span>
                    {['error', 'warning', 'info', 'hint'].map(sev => {
                      const count = severityCounts[sev as keyof typeof severityCounts]
                      if (!count) return null
                      const badge = SEVERITY_BADGE[sev as Severity]
                      return <span key={sev} className={clsx(badge, 'text-[10px]')}>{count}</span>
                    })}
                  </div>
                </div>
              </div>
              <button
                onClick={(e) => { e.stopPropagation(); toggleAllInCat(cat, catRules) }}
                className="btn btn-sm btn-ghost flex-shrink-0"
              >
                {allEnabled ? '全部禁用' : '全部启用'}
              </button>
            </div>

            {/* 规则列表 */}
            {!collapsed && (
              <div className="divide-y divide-surface-100 dark:divide-surface-800 border-t border-surface-100 dark:border-surface-800">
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

/* ============================================================
   Tab 2: Custom MD Rules
   ============================================================ */

function CustomMdTab({ rules, documents, search, onToggle, onAddMdRules, onDeleteRule }: {
  rules: CheckRule[]; documents: RuleDocument[]; search: string
  onToggle: (id: string) => void
  onAddMdRules: (rules: CheckRule[], doc: RuleDocument) => void
  onDeleteRule: (id: string) => Promise<void>
}) {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const editInputRef = useRef<HTMLInputElement>(null)
  const uploadSeqRef = useRef(documents.length + 1)
  const [groupName, setGroupName] = useState('')
  const [uploading, setUploading] = useState(false)
  const [uploadingAI, setUploadingAI] = useState(false)
  const [error, setError] = useState('')
  const [useAI, setUseAI] = useState(false)
  const [elapsed, setElapsed] = useState(0)
  const [pendingFile, setPendingFile] = useState<{ name: string; content: string } | null>(null)
  const [sizeNotice, setSizeNotice] = useState('')
  const [success, setSuccess] = useState('')
  // 行内重命名
  const [editingDocId, setEditingDocId] = useState<string | null>(null)
  const [editName, setEditName] = useState('')
  // 示例弹窗
  const [showExample, setShowExample] = useState(false)

  useEffect(() => {
    if (!uploading) { setElapsed(0); return }
    const start = Date.now()
    const id = setInterval(() => setElapsed(Math.floor((Date.now() - start) / 1000)), 500)
    return () => clearInterval(id)
  }, [uploading])
  // 同步已有文档数，保证命名序号递增
  useEffect(() => { uploadSeqRef.current = documents.length + 1 }, [documents.length])

  const filtered = rules.filter(r =>
    !search || r.name.toLowerCase().includes(search.toLowerCase()) || r.description.toLowerCase().includes(search.toLowerCase())
  )

  const handleFileUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]; if (!file) return
    await runUpload(file, useAI)
  }
  const cancelUpload = () => abortRef.current?.abort()

  // 行内重命名规则组
  const startRename = (doc: RuleDocument) => {
    setEditingDocId(doc.id)
    setEditName(doc.name)
    setTimeout(() => editInputRef.current?.focus(), 50)
  }
  const confirmRename = () => {
    if (!editingDocId || !editName.trim()) { setEditingDocId(null); return }
    const newName = editName.trim()
    const s = useStore.getState()
    const oldDoc = s.ruleDocuments.find(d => d.id === editingDocId)
    if (!oldDoc) { setEditingDocId(null); return }
    const oldName = oldDoc.name
    // 立即更新 store（乐观更新）
    const updatedDocs = s.ruleDocuments.map(d =>
      d.id === editingDocId ? { ...d, name: newName } : d
    )
    const updatedRules = s.customRules.map(r =>
      r.source === 'custom-md' && r.sourceDoc === oldName
        ? { ...r, sourceDoc: newName }
        : r
    )
    useStore.setState({ ruleDocuments: updatedDocs, customRules: updatedRules })
    setEditingDocId(null)
    // 同步到后端
    api.renameRuleDoc(oldName, newName).catch(() => {
      // 回滚
      useStore.setState({ ruleDocuments: s.ruleDocuments, customRules: s.customRules })
    })
  }
  const cancelRename = () => setEditingDocId(null)

  const runUpload = async (file: File, ai: boolean) => {
    const kb = file.size / 1024
    if (kb > 5120) { setError(`文件过大 (${(kb / 1024).toFixed(1)} MB)，单次上传限制为 5 MB。`); if (fileInputRef.current) fileInputRef.current.value = ''; return }
    const content = await file.text()
    const chars = content.length
    const mb = chars / (1024 * 1024)
    const singleCallLimit = 1_000_000
    const willChunk = ai && chars > singleCallLimit
    if (ai) {
      setSizeNotice(willChunk
        ? `文档大小 ${mb.toFixed(2)} MB (${chars.toLocaleString()} 字符)，AI 将按章节自动拆分并行处理。`
        : `文档大小 ${mb.toFixed(2)} MB (${chars.toLocaleString()} 字符)，AI 整体解析。`)
    } else { setSizeNotice(`文档大小 ${mb.toFixed(2)} MB (${chars.toLocaleString()} 字符)。`) }
    // 生成默认组名
    const docName = groupName.trim() || `自定义规则${uploadSeqRef.current}`
    uploadSeqRef.current++
    setGroupName('')
    setPendingFile({ name: file.name, content })
    const ctrl = new AbortController(); abortRef.current = ctrl
    setUploading(true); setUploadingAI(ai); setError(''); setSuccess('')
    try {
      const resp = ai
        ? await api.optimizeMdRules({ content, name: file.name }, ctrl.signal)
        : await api.parseMdRules({ content, name: file.name }, ctrl.signal)
      if (resp.success && resp.rules.length > 0) {
        // 将每条规则的 sourceDoc 指向组名，保证后续按组区分
        const namedRules = resp.rules.map(r => ({ ...r, sourceDoc: docName }))
        const doc: RuleDocument = { id: `doc-${Date.now()}`, name: docName, content, rules: namedRules, parsedAt: new Date().toISOString(), version: 1 }
        onAddMdRules(namedRules, doc); setPendingFile(null)
        setSuccess(resp.heuristic
          ? `已根据文档内容生成 ${resp.rules.length} 条通用规则（AI 未能精确识别，建议手动完善）`
          : (willChunk ? `成功提取 ${resp.rules.length} 条规则（来自多个章节的合并结果）` : `成功提取 ${resp.rules.length} 条规则`))
        setTimeout(() => setSuccess(''), 4000)
      } else if (resp.success && resp.rules.length === 0) {
        setError(resp.errors?.join('; ') || 'AI 未从该文档中识别出可提取的规则')
      } else { setError(resp.errors?.join('; ') || '未能解析出任何规则') }
    } catch (err) {
      if (err instanceof api.CancelError) { setError('已取消上传'); return }
      setError(err instanceof Error ? err.message : (ai ? 'AI 优化失败' : '上传解析失败'))
    } finally { setUploading(false); setUploadingAI(false); abortRef.current = null; if (fileInputRef.current) fileInputRef.current.value = '' }
  }

  const fallbackToParse = async () => {
    if (!pendingFile) return
    const blob = new File([pendingFile.content], pendingFile.name, { type: 'text/markdown' })
    setError(''); await runUpload(blob, false)
  }

  return (
    <div className="space-y-5">
      {/* 上传区域 */}
      <div className="card">
        <div className="p-6">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 mb-1">
            <div>
              <div className="flex items-center gap-2 mb-1">
                <div className="w-8 h-8 rounded-lg bg-brand-50 dark:bg-brand-900/30 flex items-center justify-center">
                  <Upload size={15} className="text-brand-600 dark:text-brand-400" />
                </div>
                <h3 className="text-sm font-semibold text-surface-900 dark:text-surface-100">上传 MD 规则文档</h3>
                <button
                  type="button"
                  onClick={() => setShowExample(true)}
                  className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium text-brand-600 dark:text-brand-400 bg-brand-50/60 dark:bg-brand-500/10 hover:bg-brand-100/80 dark:hover:bg-brand-500/20 border border-brand-200/60 dark:border-brand-500/30 transition-colors"
                >
                  <BookOpen size={11} />
                  查看示例与规范
                </button>
              </div>
              <p className="text-xs text-surface-400 dark:text-surface-500 ml-10">
                {useAI
                  ? 'AI 智能优化，大于 1 MB 自动分块'
                  : '非 AI 模式下，按 ## 规则标题 + 字段列表（匹配文件/匹配模式/分类/等级/修复建议）解析'}
              </p>
            </div>
            <div className="flex items-center gap-2">
              {/* 规则组命名 */}
              <input
                type="text"
                value={groupName}
                onChange={e => setGroupName(e.target.value)}
                onKeyDown={e => e.key === 'Enter' && fileInputRef.current?.click()}
                placeholder={`自定义规则${documents.length + 1}`}
                disabled={uploading}
                className="input w-36 !h-9 text-xs text-center"
                title="为本次上传的规则组命名"
              />
              <label className={clsx(
                'flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium cursor-pointer transition-all border',
                useAI ? 'bg-purple-50 border-purple-300 text-purple-700 dark:bg-purple-500/10 dark:border-purple-500/40 dark:text-purple-400'
                      : 'bg-surface-50 border-surface-200 text-surface-500 hover:border-surface-300 dark:bg-surface-800 dark:border-surface-700 dark:text-surface-400'
              )}>
                <input type="checkbox" checked={useAI} onChange={e => setUseAI(e.target.checked)} className="sr-only" disabled={uploading} />
                <Sparkles size={12} className={useAI ? 'animate-pulse-soft' : ''} />
                AI 优化
              </label>
              <input ref={fileInputRef} type="file" accept=".md" onChange={handleFileUpload} className="hidden" />
              <button
                onClick={() => fileInputRef.current?.click()}
                disabled={uploading}
                className={clsx('btn', useAI
                  ? 'bg-purple-600 text-white hover:bg-purple-700 disabled:opacity-60'
                  : 'bg-brand-600 text-white hover:bg-brand-700 disabled:opacity-60')}
              >
                {uploading ? <><Loader2 size={15} className="animate-spin" /> {uploadingAI ? `AI 优化中 ${elapsed}s` : `解析中 ${elapsed}s`}</>
                           : <><Upload size={15} /> {useAI ? 'AI 上传优化' : '上传文档'}</>}
              </button>
            </div>
          </div>
        </div>

        {uploading && (
          <div className="mx-6 mb-4 p-4 rounded-lg bg-purple-50 dark:bg-purple-500/10 border border-purple-200 dark:border-purple-500/20">
            <div className="flex items-center justify-between mb-2">
              <span className="text-sm font-semibold text-purple-800 dark:text-purple-300">{uploadingAI ? 'AI 分析文档中...' : '解析文档中...'}</span>
              <button onClick={cancelUpload} className="text-xs px-3 py-1 rounded-full bg-red-100 text-red-700 hover:bg-red-200 font-medium dark:bg-red-900/30 dark:text-red-400">取消</button>
            </div>
            <div className="h-1.5 rounded-full bg-purple-200 dark:bg-purple-800/50 mb-3 overflow-hidden">
              <div className="h-full rounded-full bg-gradient-to-r from-purple-500 to-purple-700" style={{ width: `${Math.min(elapsed * 2, 95)}%`, transition: 'width 0.5s ease' }} />
            </div>
            <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-purple-700 dark:text-purple-400">
              <span className="flex items-center gap-1"><Loader2 size={10} className="animate-spin" />已耗时 {elapsed} 秒</span>
              {sizeNotice && <span>· {sizeNotice}</span>}
            </div>
          </div>
        )}

        {success && <div className="mx-6 mb-4 text-sm text-accent-600 dark:text-accent-400 font-medium flex items-center gap-1.5 animate-fade-in"><Check size={14} /> {success}</div>}
        {sizeNotice && !uploading && !success && !error && <div className="mx-6 mb-4 text-xs text-surface-400 dark:text-surface-500 flex items-center gap-1.5"><FileText size={12} />{sizeNotice}</div>}
        {error && (
          <div className="mx-6 mb-4 text-sm text-red-600 dark:text-red-400 space-y-2">
            <div>{error}</div>
            {!uploading && pendingFile && error !== '已取消上传' && (
              <button onClick={fallbackToParse} className="btn btn-sm btn-secondary"><Upload size={14} /> 回退到普通解析</button>
            )}
          </div>
        )}
      </div>

      {/* 文档列表 */}
      {documents.length > 0 && (
        <div className="card p-6">
          <div className="flex items-center gap-2 mb-4">
            <FileCode size={16} className="text-surface-400 dark:text-surface-500" />
            <h3 className="text-sm font-semibold text-surface-700 dark:text-surface-300">已上传规则组 ({documents.length})</h3>
          </div>
          <div className="space-y-2">
            {documents.map((doc, idx) => {
              // 每组不同颜色以视觉区分上传批次
              const colors = [
                'bg-blue-50 dark:bg-blue-500/10 text-blue-600 dark:text-blue-400',
                'bg-purple-50 dark:bg-purple-500/10 text-purple-600 dark:text-purple-400',
                'bg-amber-50 dark:bg-amber-500/10 text-amber-600 dark:text-amber-400',
                'bg-accent-50 dark:bg-accent-500/10 text-accent-600 dark:text-accent-400',
              ]
              const c = colors[idx % colors.length]
              return (
                <div key={doc.id} className="flex items-center justify-between p-3.5 rounded-xl bg-surface-50 dark:bg-surface-800 border border-surface-100/80 dark:border-surface-700/50">
                  <div className="flex items-center gap-3 min-w-0 flex-1">
                    <div className={clsx('w-9 h-9 rounded-lg flex items-center justify-center flex-shrink-0', c)}>
                      <span className="font-mono font-bold text-xs">#{idx + 1}</span>
                    </div>
                    <div className="min-w-0 flex-1">
                      {editingDocId === doc.id ? (
                        <input
                          ref={editInputRef}
                          type="text"
                          value={editName}
                          onChange={e => setEditName(e.target.value)}
                          onKeyDown={e => { if (e.key === 'Enter') confirmRename(); if (e.key === 'Escape') cancelRename() }}
                          onBlur={confirmRename}
                          className="w-full text-sm font-medium bg-white dark:bg-surface-700 border border-brand-300 dark:border-brand-500/40 rounded-md px-2 py-0.5 outline-none focus:ring-2 focus:ring-brand-100"
                        />
                      ) : (
                        <div
                          className="text-sm font-medium text-surface-900 dark:text-surface-100 truncate cursor-pointer hover:text-brand-600 dark:hover:text-brand-400 transition-colors group"
                          onClick={() => startRename(doc)}
                          title="点击重命名"
                        >
                          {doc.name}
                          <span className="inline-block ml-1.5 opacity-0 group-hover:opacity-100 text-surface-400 dark:text-surface-500">
                            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="inline-block -mt-0.5">
                              <path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/><path d="m15 5 4 4"/>
                            </svg>
                          </span>
                        </div>
                      )}
                      <div className="text-xs text-surface-400 dark:text-surface-500 flex items-center gap-2 mt-0.5">
                        <Calendar size={11} /> {new Date(doc.parsedAt).toLocaleDateString('zh-CN')}
                        <span>·</span> {doc.rules.length} 条规则
                      </div>
                    </div>
                  </div>
                  <button
                    onClick={async () => { for (const rule of doc.rules) await onDeleteRule(rule.id) }}
                    className="text-xs text-surface-400 hover:text-red-500 flex items-center gap-1 hover:bg-red-50 px-2 py-1 rounded-md transition-colors dark:text-surface-500 dark:hover:text-red-400 dark:hover:bg-red-500/10 flex-shrink-0 ml-2"
                  >
                    <Trash2 size={13} /> 删除规则组
                  </button>
                </div>
              )
            })}
          </div>
        </div>
      )}

      {/* 规则列表 */}
      <div className="card">
        <div className="p-6 pb-3">
          <h3 className="text-sm font-semibold text-surface-900 dark:text-surface-100">自定义规则 ({filtered.length})</h3>
        </div>
        {filtered.length === 0 ? (
          <div className="p-12 text-center">
            <FileText size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
            <p className="text-sm text-surface-400 dark:text-surface-500">{search ? '未找到匹配的规则' : '上传 MD 文档后将在此显示解析出的规则'}</p>
          </div>
        ) : (
          <div className="divide-y divide-surface-100 dark:divide-surface-800">
            {filtered.map(rule => <RuleRow key={rule.id} rule={rule} onToggle={onToggle} showSource onDelete={onDeleteRule} />)}
          </div>
        )}
      </div>

      {/* MD 规范示例弹窗 */}
      <MdSpecModal open={showExample} onClose={() => setShowExample(false)} />
    </div>
  )
}

/* ============================================================
   MD 规范示例弹窗
   ============================================================ */

const MD_SPEC_SAMPLE = `# 前端代码质量检查规则

> 按照以下格式编写 Markdown 文档，上传后系统会按"## 规则标题 + 字段列表"自动解析为可执行规则。
> 字段名支持中英文别名，大小写不敏感；省略字段时使用默认值。

## [ERROR] MD-001: 禁止使用 console.log

- **匹配文件**: *.tsx, *.jsx, *.ts, *.js, *.vue
- **匹配模式**: console\\.(log|debug|info)\\s*\\(
- **分类**: quality
- **等级**: error
- **说明**: 生产代码中不应使用 console.log，应使用统一的日志工具
- **修复建议**: 移除 console.log 或替换为项目统一的 logger

错误示例：
\`\`\`javascript
console.log("debug info");
console.debug("test");
\`\`\`

正确示例：
\`\`\`javascript
logger.debug("debug info");
\`\`\`

## [WARNING] MD-002: 禁止使用 var 声明变量

- **匹配文件**: *.tsx, *.jsx, *.ts, *.js, *.vue
- **匹配模式**: \\bvar\\s+
- **分类**: quality
- **等级**: warning
- **说明**: 使用 let 或 const 替代 var，避免变量提升导致的问题
- **修复建议**: 将 var 替换为 let（可变变量）或 const（不可变变量）

错误示例：
\`\`\`javascript
var count = 0;
var name = "test";
\`\`\`

正确示例：
\`\`\`javascript
let count = 0;
const name = "test";
\`\`\`

## [INFO] MD-003: 检测硬编码密码

- **匹配文件**: *.ts, *.js
- **匹配模式**: (password|secret|token)\\s*[:=]\\s*['"][^'"]+['"]
- **分类**: security
- **等级**: error
- **说明**: 禁止在源码中硬编码密码、令牌等敏感信息
- **修复建议**: 将敏感信息移至环境变量或配置中心
`

function MdSpecModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [copied, setCopied] = useState(false)
  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(MD_SPEC_SAMPLE)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // ignore
    }
  }
  return (
    <Modal open={open} onClose={onClose}>
      <div className="bg-white dark:bg-surface-900 rounded-xl shadow-modal w-full max-w-2xl max-h-[85vh] flex flex-col animate-scale-in overflow-hidden">
        <div className="h-1 bg-gradient-to-r from-brand-400 via-brand-500 to-cyber-400" />
        <div className="px-6 py-4 flex items-center justify-between border-b border-surface-200 dark:border-surface-800">
          <div className="flex items-center gap-2">
            <div className="w-8 h-8 rounded-lg bg-brand-50 dark:bg-brand-900/30 flex items-center justify-center">
              <BookOpen size={15} className="text-brand-600 dark:text-brand-400" />
            </div>
            <div>
              <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">MD 规则文档规范</h3>
              <p className="text-[11px] text-surface-500 dark:text-surface-400">非 AI 模式按以下格式解析规则</p>
            </div>
          </div>
          <button onClick={onClose} className="text-surface-400 hover:text-surface-600 dark:text-surface-500 dark:hover:text-surface-300">
            <X size={18} />
          </button>
        </div>

        <div className="px-6 py-4 overflow-y-auto flex-1 space-y-4">
          {/* 解析规则说明 */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800/60 border border-surface-100 dark:border-surface-700/50">
              <div className="text-xs font-semibold text-surface-700 dark:text-surface-300 mb-1.5">① 规则标题</div>
              <div className="text-[11px] text-surface-500 dark:text-surface-400 leading-relaxed">
                二级或三级标题 <code className="px-1 py-0.5 rounded bg-surface-200/60 dark:bg-surface-700 text-[10px]">##</code>，可选前缀
                <code className="px-1 py-0.5 rounded bg-surface-200/60 dark:bg-surface-700 text-[10px]">[ERROR]</code>
                / <code className="px-1 py-0.5 rounded bg-surface-200/60 dark:bg-surface-700 text-[10px]">MD-001</code>：
              </div>
            </div>
            <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800/60 border border-surface-100 dark:border-surface-700/50">
              <div className="text-xs font-semibold text-surface-700 dark:text-surface-300 mb-1.5">② 字段列表</div>
              <div className="text-[11px] text-surface-500 dark:text-surface-400 leading-relaxed">
                每行一个字段：<code className="px-1 py-0.5 rounded bg-surface-200/60 dark:bg-surface-700 text-[10px]">- 字段: 值</code>，
                支持中英文别名（如 匹配模式 / pattern）
              </div>
            </div>
            <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800/60 border border-surface-100 dark:border-surface-700/50">
              <div className="text-xs font-semibold text-surface-700 dark:text-surface-300 mb-1.5">③ 代码块示例</div>
              <div className="text-[11px] text-surface-500 dark:text-surface-400 leading-relaxed">
                使用 <code className="px-1 py-0.5 rounded bg-surface-200/60 dark:bg-surface-700 text-[10px]">\`\`\`</code> 包裹错误示例 / 正确示例，会被提取为 bad/good example
              </div>
            </div>
            <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800/60 border border-surface-100 dark:border-surface-700/50">
              <div className="text-xs font-semibold text-surface-700 dark:text-surface-300 mb-1.5">④ 默认值</div>
              <div className="text-[11px] text-surface-500 dark:text-surface-400 leading-relaxed">
                省略 <code className="px-1 py-0.5 rounded bg-surface-200/60 dark:bg-surface-700 text-[10px]">等级</code> 默认 warning；
                省略 <code className="px-1 py-0.5 rounded bg-surface-200/60 dark:bg-surface-700 text-[10px]">分类</code> 默认 quality
              </div>
            </div>
          </div>

          {/* 字段别名速查表 */}
          <div className="rounded-lg border border-surface-200 dark:border-surface-700 overflow-hidden">
            <div className="px-3 py-2 bg-surface-50 dark:bg-surface-800/60 text-xs font-semibold text-surface-700 dark:text-surface-300">字段别名速查</div>
            <table className="w-full text-[11px]">
              <tbody className="divide-y divide-surface-100 dark:divide-surface-800">
                {[
                  { name: '匹配模式', aliases: '匹配模式 / pattern / regex / 正则' },
                  { name: '匹配文件', aliases: '匹配文件 / files / 适用文件 / 检查文件' },
                  { name: '分类',     aliases: '分类 / category / 类型 / 类别（可填中文：html、css、js、react、vue、安全、工程化、质量）' },
                  { name: '等级',     aliases: '等级 / severity / 级别 / 严重性（error / warning / info / hint 或 错误/警告/提示/建议）' },
                  { name: '说明',     aliases: '说明 / 描述 / description / desc / 详情' },
                  { name: '修复建议', aliases: '修复建议 / suggestion / 修复 / 建议' },
                ].map(row => (
                  <tr key={row.name}>
                    <td className="px-3 py-1.5 font-mono font-semibold text-brand-600 dark:text-brand-400 w-20 align-top">{row.name}</td>
                    <td className="px-3 py-1.5 text-surface-500 dark:text-surface-400">{row.aliases}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {/* 示例 MD 文档 */}
          <div>
            <div className="flex items-center justify-between mb-2">
              <div className="text-xs font-semibold text-surface-700 dark:text-surface-300">示例 MD 文档（可复制后修改上传）</div>
              <button onClick={handleCopy} className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] font-medium text-brand-600 dark:text-brand-400 hover:bg-brand-50 dark:hover:bg-brand-500/10 border border-brand-200/60 dark:border-brand-500/30 transition-colors">
                {copied ? <><Check size={11} /> 已复制</> : <><Copy size={11} /> 复制示例</>}
              </button>
            </div>
            <pre className="rounded-lg bg-surface-950 dark:bg-surface-950 p-4 overflow-x-auto text-[11px] leading-relaxed font-mono text-surface-200 max-h-72 overflow-y-auto">
              <code>{MD_SPEC_SAMPLE}</code>
            </pre>
          </div>
        </div>

        <div className="px-6 py-3 border-t border-surface-200 dark:border-surface-800 bg-surface-50/50 dark:bg-surface-800/30 flex items-center justify-between">
          <span className="text-[11px] text-surface-400 dark:text-surface-500">解析失败时，勾选「AI 优化」可借助 AI 自动识别规则</span>
          <button onClick={onClose} className="btn btn-secondary btn-sm">关闭</button>
        </div>
      </div>
    </Modal>
  )
}

/* ============================================================
   Tab 3: Profiles
   ============================================================ */

function ProfilesTab({ profiles, onSave, onDelete, builtinRulesCount, customRulesCount, customRules }: {
  profiles: CheckProfile[]; onSave: (p: CheckProfile) => Promise<void>; onDelete: (id: string) => Promise<void>
  builtinRulesCount: number; customRulesCount: number
  customRules: CheckRule[]
}) {
  const [showForm, setShowForm] = useState(false)
  const [name, setName] = useState(''); const [description, setDescription] = useState('')
  const [selectedCats, setSelectedCats] = useState<Set<RuleCategory>>(new Set())
  const [selectedSevs, setSelectedSevs] = useState<Set<Severity>>(new Set())
  const [pickedCustomRuleIds, setPickedCustomRuleIds] = useState<Set<string>>(new Set())
  const [saving, setSaving] = useState(false)
  const [collapsedDocs, setCollapsedDocs] = useState<Set<string>>(new Set())

  // 把自定义规则按 MD 文档分组
  const customByDoc = useMemo(() => {
    const map = new Map<string, CheckRule[]>()
    for (const r of customRules) {
      const key = r.sourceDoc || '未分类'
      if (!map.has(key)) map.set(key, [])
      map.get(key)!.push(r)
    }
    return Array.from(map.entries()).sort(([a], [b]) => a.localeCompare(b))
  }, [customRules])

  const allCustomRuleIds = useMemo(() => new Set(customRules.map(r => r.id)), [customRules])

  const handleSave = async () => {
    if (!name.trim()) return; setSaving(true)
    // 自动判断 customMode：0=不应用 / 全部=all / 部分=specific
    const pickedCount = pickedCustomRuleIds.size
    const totalCount = customRules.length
    let mode: 'all' | 'none' | 'specific' = 'specific'
    if (pickedCount === 0) mode = 'none'
    else if (pickedCount >= totalCount) mode = 'all'
    const profile: CheckProfile = {
      id: `profile-${Date.now()}`, name: name.trim(), description: description.trim(),
      ruleIds: [], categoryFilter: Array.from(selectedCats), severityFilter: Array.from(selectedSevs),
      includeCustomRules: mode,
      customRuleIds: mode === 'specific' ? Array.from(pickedCustomRuleIds) : [],
      createdAt: new Date().toISOString(),
    }
    await onSave(profile); setSaving(false); setShowForm(false)
    setName(''); setDescription(''); setSelectedCats(new Set()); setSelectedSevs(new Set())
    setPickedCustomRuleIds(new Set()); setCollapsedDocs(new Set())
  }
  const toggleCat = (cat: RuleCategory) => setSelectedCats(prev => { const n = new Set(prev); n.has(cat) ? n.delete(cat) : n.add(cat); return n })
  const toggleSev = (sev: Severity) => setSelectedSevs(prev => { const n = new Set(prev); n.has(sev) ? n.delete(sev) : n.add(sev); return n })
  const toggleCustomRule = (id: string) => setPickedCustomRuleIds(prev => { const n = new Set(prev); n.has(id) ? n.delete(id) : n.add(id); return n })
  const toggleAllInDoc = (docName: string) => {
    const rules = customByDoc.find(([n]) => n === docName)?.[1] ?? []
    const allOn = rules.every(r => pickedCustomRuleIds.has(r.id))
    setPickedCustomRuleIds(prev => {
      const n = new Set(prev)
      rules.forEach(r => allOn ? n.delete(r.id) : n.add(r.id))
      return n
    })
  }
  const selectAllCustom = () => setPickedCustomRuleIds(new Set(allCustomRuleIds))
  const clearAllCustom = () => setPickedCustomRuleIds(new Set())
  const toggleDocCollapsed = (docName: string) => setCollapsedDocs(prev => { const n = new Set(prev); n.has(docName) ? n.delete(docName) : n.add(docName); return n })

  const pickedCustomCount = pickedCustomRuleIds.size
  const customMode: 'all' | 'none' | 'specific' =
    pickedCustomCount === 0 ? 'none'
    : pickedCustomCount >= customRules.length ? 'all'
    : 'specific'

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between">
        <div>
          <h3 className="text-sm font-semibold text-surface-900 dark:text-surface-100">检查方案 ({profiles.length})</h3>
          <p className="text-xs text-surface-400 mt-0.5 dark:text-surface-500">按类别和严重级别筛选规则组合</p>
        </div>
        <button onClick={() => setShowForm(!showForm)} className="btn btn-primary btn-sm">
          {showForm ? <><X size={14} /> 取消</> : <><Plus size={14} /> 新建方案</>}
        </button>
      </div>

      {showForm && (
        <div className="card p-6 space-y-5 animate-fade-in">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label className="text-sm font-medium text-surface-700 dark:text-surface-300 mb-1.5 block">方案名称</label>
              <input type="text" value={name} onChange={e => setName(e.target.value)} placeholder="例如：上线前全量检查" className="input" />
            </div>
            <div>
              <label className="text-sm font-medium text-surface-700 dark:text-surface-300 mb-1.5 block">方案描述</label>
              <input type="text" value={description} onChange={e => setDescription(e.target.value)} placeholder="简要描述方案用途" className="input" />
            </div>
          </div>
          {/* 检查类别 —— 内置规则 + 自定义规则统一分组 */}
          <div>
            <div className="flex items-center justify-between mb-2">
              <label className="text-sm font-medium text-surface-700 dark:text-surface-300">检查类别</label>
              {customRulesCount > 0 && (
                <span className="text-[11px] text-surface-400 dark:text-surface-500">
                  内置 <span className="font-mono">{ALL_CATEGORIES.length}</span> 类 + 自定义 <span className="font-mono">{customRulesCount}</span> 条
                </span>
              )}
            </div>

            {/* 内置类别 */}
            <div className="flex flex-wrap gap-2">
              {ALL_CATEGORIES.map(cat => (
                <button key={cat} onClick={() => toggleCat(cat)}
                  className={clsx('px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors',
                    selectedCats.has(cat) ? 'bg-brand-600 text-white border-brand-600 dark:bg-brand-500 dark:border-brand-500'
                                           : 'bg-white text-surface-600 border-surface-200 hover:border-brand-300 dark:bg-surface-800 dark:text-surface-400 dark:border-surface-700 dark:hover:border-brand-400')}>
                  {RULE_CATEGORY_LABELS[cat]}
                </button>
              ))}
            </div>

            {/* 自定义规则 —— 按 MD 文档分组 */}
            {customRulesCount > 0 && (
              <div className="mt-4 rounded-xl border border-purple-200/70 dark:border-purple-500/20 bg-purple-50/30 dark:bg-purple-500/[0.03] overflow-hidden">
                {/* 分组标题 */}
                <div className="flex items-center justify-between px-4 py-2.5 border-b border-purple-200/60 dark:border-purple-500/15 bg-purple-50/50 dark:bg-purple-500/[0.05]">
                  <div className="flex items-center gap-2">
                    <FileText size={13} className="text-purple-600 dark:text-purple-400" />
                    <span className="text-[11px] font-bold text-purple-700 dark:text-purple-400 tracking-wider uppercase">自定义 MD 规则</span>
                    <span className="text-[10px] font-mono text-surface-500 dark:text-surface-400">
                      已选 <span className="text-purple-600 dark:text-purple-400 font-bold">{pickedCustomCount}</span> / {customRulesCount}
                    </span>
                    {/* 自动识别的模式徽章 */}
                    {customMode === 'all' && <span className="badge badge-success text-[9px]">全部</span>}
                    {customMode === 'none' && <span className="badge badge-hint text-[9px]">不应用</span>}
                    {customMode === 'specific' && <span className="badge badge-brand text-[9px]">指定 {pickedCustomCount} 条</span>}
                  </div>
                  <div className="flex items-center gap-1.5">
                    <button type="button" onClick={selectAllCustom}
                      className="text-[10px] font-medium text-purple-600 dark:text-purple-400 hover:underline">
                      全选
                    </button>
                    <span className="text-surface-300">·</span>
                    <button type="button" onClick={clearAllCustom}
                      className="text-[10px] font-medium text-surface-500 dark:text-surface-400 hover:underline">
                      全不选
                    </button>
                  </div>
                </div>

                {/* 文档分组列表 */}
                <div className="divide-y divide-surface-100 dark:divide-surface-800">
                  {customByDoc.map(([docName, rules]) => {
                    const collapsed = collapsedDocs.has(docName)
                    const pickedCount = rules.filter(r => pickedCustomRuleIds.has(r.id)).length
                    return (
                      <div key={docName}>
                        {/* 文档头 */}
                        <div
                          onClick={() => toggleDocCollapsed(docName)}
                          className="flex items-center gap-2 px-4 py-2 cursor-pointer hover:bg-surface-50/80 dark:hover:bg-surface-800/40 transition-colors"
                        >
                          {collapsed ? <ChevronRight size={13} className="text-surface-400 flex-shrink-0" /> : <ChevronDown size={13} className="text-surface-400 flex-shrink-0" />}
                          <span className="text-[11px] font-medium text-surface-800 dark:text-surface-200 flex-1 truncate">{docName}</span>
                          <span className="text-[10px] font-mono text-surface-400 dark:text-surface-500 flex-shrink-0">
                            {pickedCount}/{rules.length}
                          </span>
                          <button
                            type="button"
                            onClick={(e) => { e.stopPropagation(); toggleAllInDoc(docName) }}
                            className="text-[10px] font-medium text-purple-600 dark:text-purple-400 hover:underline flex-shrink-0 ml-1"
                          >
                            {pickedCount === rules.length ? '全不选' : '全选'}
                          </button>
                        </div>
                        {/* 规则列表 */}
                        {!collapsed && (
                          <div className="bg-white dark:bg-surface-900 divide-y divide-surface-100 dark:divide-surface-800 pb-1">
                            {rules.map(rule => {
                              const picked = pickedCustomRuleIds.has(rule.id)
                              return (
                                <label
                                  key={rule.id}
                                  className={clsx(
                                    'flex items-center gap-2.5 px-4 py-1.5 cursor-pointer transition-colors',
                                    picked
                                      ? 'bg-purple-50/40 dark:bg-purple-500/5'
                                      : 'hover:bg-surface-50/60 dark:hover:bg-surface-800/40'
                                  )}
                                >
                                  <input
                                    type="checkbox"
                                    checked={picked}
                                    onChange={() => toggleCustomRule(rule.id)}
                                    className="sr-only"
                                  />
                                  <span className={clsx('w-3.5 h-3.5 rounded border-2 flex items-center justify-center flex-shrink-0 transition-colors',
                                    picked
                                      ? 'bg-purple-600 border-purple-600'
                                      : 'border-surface-300 dark:border-surface-600')}>
                                    {picked && <Check size={9} className="text-white" strokeWidth={3} />}
                                  </span>
                                  <div className="flex-1 min-w-0 flex items-center gap-1.5">
                                    <span className={clsx(SEVERITY_BADGE[rule.severity], 'text-[9px] flex-shrink-0')}>{SEVERITY_LABELS[rule.severity]}</span>
                                    <span className="text-[11px] text-surface-800 dark:text-surface-200 truncate">{rule.name}</span>
                                  </div>
                                </label>
                              )
                            })}
                          </div>
                        )}
                      </div>
                    )
                  })}
                </div>
              </div>
            )}
          </div>

          {/* 严重级别 */}
          <div>
            <label className="text-sm font-medium text-surface-700 dark:text-surface-300 mb-2 block">严重级别</label>
            <div className="flex gap-2">
              {ALL_SEVERITIES.map(sev => (
                <button key={sev} onClick={() => toggleSev(sev)}
                  className={clsx('px-3 py-1.5 rounded-lg text-xs font-medium border transition-colors',
                    selectedSevs.has(sev) ? 'bg-brand-600 text-white border-brand-600 dark:bg-brand-500 dark:border-brand-500'
                                           : 'bg-white text-surface-600 border-surface-200 hover:border-brand-300 dark:bg-surface-800 dark:text-surface-400 dark:border-surface-700 dark:hover:border-brand-400')}>
                  {SEVERITY_LABELS[sev]}
                </button>
              ))}
            </div>
          </div>
          <div className="flex gap-2 pt-1">
            <button onClick={handleSave} disabled={saving || !name.trim()} className="btn btn-primary">
              {saving ? <Loader2 size={15} className="animate-spin" /> : <Check size={15} />} 保存方案
            </button>
            <button onClick={() => setShowForm(false)} className="btn btn-secondary">取消</button>
          </div>
        </div>
      )}

      {profiles.length === 0 && !showForm ? (
        <div className="card p-12 text-center">
          <Layers size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
          <p className="text-sm text-surface-400 mb-4 dark:text-surface-500">暂无检查方案</p>
          <button onClick={() => setShowForm(true)} className="btn btn-primary btn-sm"><Plus size={14} /> 创建第一个方案</button>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {profiles.map(p => {
            // 兼容旧数据
            const legacyBool = (p as any).includeCustomRules
            const mode: 'all' | 'none' | 'specific' = legacyBool === false ? 'none'
              : legacyBool === true ? 'all'
              : (p.includeCustomRules || 'all')
            const customCount = mode === 'none' ? 0
              : mode === 'all' ? customRulesCount
              : (p.customRuleIds?.length ?? 0)
            return (
              <div key={p.id} className="card group hover:shadow-md transition-shadow">
                <div className="p-5">
                  <div className="flex items-start justify-between mb-3">
                    <div className="min-w-0">
                      <h4 className="text-sm font-semibold text-surface-900 dark:text-surface-100 truncate">{p.name}</h4>
                      {p.description && <p className="text-xs text-surface-400 mt-0.5 dark:text-surface-500 line-clamp-2">{p.description}</p>}
                    </div>
                    <button onClick={() => onDelete(p.id)} className="text-surface-300 hover:text-red-500 transition-colors p-1 opacity-0 group-hover:opacity-100 flex-shrink-0 dark:text-surface-500">
                      <Trash2 size={15} />
                    </button>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {p.categoryFilter.map(cat => <span key={cat} className="badge badge-brand text-[10px]">{RULE_CATEGORY_LABELS[cat]}</span>)}
                    {p.severityFilter.map(sev => <span key={sev} className={clsx(SEVERITY_BADGE[sev], 'text-[10px]')}>{SEVERITY_LABELS[sev]}</span>)}
                  </div>
                  {/* 规则统计行 */}
                  <div className="mt-3 pt-3 border-t border-surface-100 dark:border-surface-800 flex items-center gap-2 text-[11px] flex-wrap">
                    {p.categoryFilter.length > 0 || p.severityFilter.length > 0 ? (
                      <span className="text-surface-400 dark:text-surface-500">内置按筛选匹配</span>
                    ) : (
                      <span className="text-surface-500 dark:text-surface-400">内置 <span className="font-mono font-semibold text-brand-600 dark:text-brand-400">{builtinRulesCount}</span> 条</span>
                    )}
                    {mode === 'none' ? (
                      <span className="text-surface-400 dark:text-surface-500">不应用自定义规则</span>
                    ) : mode === 'specific' ? (
                      <span className="text-surface-500 dark:text-surface-400">自定义 <span className="font-mono font-semibold text-purple-600 dark:text-purple-400">{customCount}</span> 条（指定）</span>
                    ) : (
                      <span className="text-surface-500 dark:text-surface-400">+ 自定义 <span className="font-mono font-semibold text-purple-600 dark:text-purple-400">{customCount}</span> 条（全部）</span>
                    )}
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}

/* ============================================================
   Shared: Rule Row
   ============================================================ */

function RuleRow({ rule, onToggle, showSource, onDelete }: {
  rule: CheckRule; onToggle: (id: string) => void; showSource?: boolean; onDelete?: (id: string) => Promise<void>
}) {
  const [expanded, setExpanded] = useState(false)

  return (
    <div>
      <div className="flex items-start justify-between px-5 py-4 hover:bg-surface-50/60 dark:hover:bg-surface-800/40 transition-colors">
        <div className="flex-1 min-w-0 pr-4">
          <div className="flex items-center gap-2 flex-wrap">
            <button onClick={() => setExpanded(!expanded)} className="flex-shrink-0 w-5 h-5 rounded flex items-center justify-center text-surface-400 hover:text-surface-700 dark:hover:text-surface-300 hover:bg-surface-100 dark:hover:bg-surface-800 transition-colors">
              {expanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
            </button>
            <span className="text-sm font-medium text-surface-900 dark:text-surface-100">{rule.name}</span>
            <span className={SEVERITY_BADGE[rule.severity]}>{SEVERITY_LABELS[rule.severity]}</span>
            {showSource && rule.sourceDoc && <span className="badge badge-hint">{rule.sourceDoc}</span>}
            {rule.source === 'custom-md' && <span className="badge badge-brand">自定义</span>}
          </div>
          <p className="text-xs text-surface-400 mt-1 dark:text-surface-500 line-clamp-2">{rule.description}</p>
          {rule.suggestion && !expanded && (
            <p className="text-xs text-surface-500 mt-1 dark:text-surface-400 line-clamp-1"><span className="font-medium">建议：</span>{rule.suggestion}</p>
          )}
        </div>
        <div className="flex items-center gap-2 flex-shrink-0 pt-0.5">
          {onDelete && rule.source === 'custom-md' && (
            <button onClick={() => onDelete(rule.id)} className="text-surface-300 hover:text-red-500 transition-colors p-1 dark:text-surface-600 dark:hover:text-red-400" title="删除规则">
              <Trash2 size={14} />
            </button>
          )}
          <ToggleSwitch checked={rule.enabled} onChange={() => onToggle(rule.id)} />
        </div>
      </div>

      {expanded && (
        <div className="px-4 pb-4 ml-12 mr-5 space-y-3 animate-fade-in bg-surface-50/40 dark:bg-surface-800/20 rounded-xl p-4 mb-1">
          {rule.pattern && (
            <div className="flex items-start gap-2">
              <span className="text-xs font-medium text-surface-400 w-[72px] flex-shrink-0 dark:text-surface-500">匹配模式</span>
              <code className="text-xs font-mono text-brand-600 bg-brand-50 dark:bg-brand-500/10 dark:text-brand-400 px-2 py-0.5 rounded">{rule.pattern}</code>
            </div>
          )}
          {rule.files && rule.files.length > 0 && (
            <div className="flex items-start gap-2">
              <span className="text-xs font-medium text-surface-400 w-[72px] flex-shrink-0 dark:text-surface-500">适用文件</span>
              <div className="flex flex-wrap gap-1">
                {rule.files.map((f, i) => (
                  <span key={i} className="text-xs font-mono text-surface-600 bg-surface-100 dark:bg-surface-800 dark:text-surface-400 px-1.5 py-0.5 rounded">{f}</span>
                ))}
              </div>
            </div>
          )}
          {rule.message && rule.message !== rule.description && (
            <div className="flex items-start gap-2">
              <span className="text-xs font-medium text-surface-400 w-[72px] flex-shrink-0 dark:text-surface-500">提示消息</span>
              <span className="text-xs text-surface-600 dark:text-surface-400">{rule.message}</span>
            </div>
          )}
          {rule.suggestion && (
            <div className="flex items-start gap-2">
              <span className="text-xs font-medium text-surface-400 w-[72px] flex-shrink-0 dark:text-surface-500">建议</span>
              <span className="text-xs text-surface-600 dark:text-surface-400">{rule.suggestion}</span>
            </div>
          )}
          <div className="flex items-start gap-2">
            <span className="text-xs font-medium text-surface-400 w-[72px] flex-shrink-0 dark:text-surface-500">规则 ID</span>
            <code className="text-xs font-mono text-surface-500 dark:text-surface-400">{rule.id}</code>
          </div>
          <div className="flex items-start gap-2">
            <span className="text-xs font-medium text-surface-400 w-[72px] flex-shrink-0 dark:text-surface-500">分类</span>
            <span className="text-xs text-surface-600 dark:text-surface-400">{RULE_CATEGORY_LABELS[rule.category] || rule.category}</span>
          </div>
          {rule.badExample && (
            <div>
              <span className="text-xs font-medium text-red-500 dark:text-red-400">错误示例</span>
              <pre className="mt-1 text-xs font-mono bg-surface-900 text-red-300 rounded-lg p-3 overflow-x-auto dark:bg-surface-950">{rule.badExample}</pre>
            </div>
          )}
          {rule.goodExample && (
            <div>
              <span className="text-xs font-medium text-green-500 dark:text-green-400">正确示例</span>
              <pre className="mt-1 text-xs font-mono bg-surface-900 text-green-300 rounded-lg p-3 overflow-x-auto dark:bg-surface-950">{rule.goodExample}</pre>
            </div>
          )}
        </div>
      )}
    </div>
  )
}

/* ============================================================
   Shared: Toggle Switch
   ============================================================ */

function ToggleSwitch({ checked, onChange }: { checked: boolean; onChange: () => void }) {
  return (
    <button
      onClick={onChange}
      className={clsx(
        'relative inline-flex h-5 w-9 flex-shrink-0 items-center rounded-full transition-colors duration-200',
        checked ? 'bg-brand-600 shadow-sm shadow-brand-500/30' : 'bg-surface-300 dark:bg-surface-600'
      )}
    >
      <span className={clsx(
        'inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-sm transition-transform duration-200',
        checked ? 'translate-x-[18px]' : 'translate-x-1'
      )} />
    </button>
  )
}
