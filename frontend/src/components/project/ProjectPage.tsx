import { useEffect, useState, useCallback } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useStore } from '../../store'
import * as api from '../../services/api'
import type { FsEntry, FsListResponse } from '../../services/api'
import Modal from '../common/Modal'
import {
  FolderOpen, Search, Zap, Code2, Wrench, Files,
  Clock, ChevronRight, AlertCircle, Loader2, History,
  X, ArrowUp, HardDrive, Check, Folder, FileText,
  Clipboard, Trash2, Cpu, ArrowRight, Layers,
  ShieldCheck, RefreshCw, AlertTriangle, FileSearch,
} from 'lucide-react'
import clsx from 'clsx'
import type { ProjectInfo, QualityGrade } from '../../types'
import { getDesktopAPI } from '../../types/desktop'

/* ============================================================
   Constants
   ============================================================ */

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

const GRADE_STYLES: Record<QualityGrade, string> = {
  S: 'text-accent-600 dark:text-accent-400 bg-accent-50 dark:bg-accent-900/30 border-accent-200 dark:border-accent-700/30',
  A: 'text-brand-600 dark:text-brand-400 bg-brand-50 dark:bg-brand-900/30 border-brand-200 dark:border-brand-700/30',
  B: 'text-amber-600 dark:text-amber-400 bg-amber-50 dark:bg-amber-900/30 border-amber-200 dark:border-amber-700/30',
  C: 'text-orange-600 dark:text-orange-400 bg-orange-50 dark:bg-orange-900/30 border-orange-200 dark:border-orange-700/30',
  D: 'text-red-600 dark:text-red-400 bg-red-50 dark:bg-red-900/30 border-red-200 dark:border-red-700/30',
}

const STAT_CARD_CONFIG = [
  { key: 'framework', label: '框架', icon: Code2, color: 'text-brand-600 dark:text-brand-400', bg: 'bg-brand-50 dark:bg-brand-900/30', barColor: 'bg-brand-500' },
  { key: 'languages', label: '语言', icon: Layers, color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30', barColor: 'bg-purple-500' },
  { key: 'buildTool', label: '构建工具', icon: Wrench, color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30', barColor: 'bg-amber-500' },
  { key: 'totalFiles', label: '文件数', icon: Files, color: 'text-accent-600 dark:text-accent-400', bg: 'bg-accent-50 dark:bg-accent-900/30', barColor: 'bg-accent-500' },
] as const

/* ============================================================
   Helpers
   ============================================================ */

function formatTime(ts: string) {
  const d = new Date(ts)
  const now = new Date()
  const diff = now.getTime() - d.getTime()
  if (diff < 60000) return '刚刚'
  if (diff < 3600000) return `${Math.floor(diff / 60000)} 分钟前`
  if (diff < 86400000) return `${Math.floor(diff / 3600000)} 小时前`
  return d.toLocaleString('zh-CN')
}

function pathToSegments(path: string): { name: string; path: string }[] {
  if (!path) return []
  const segments = path.split(/[/\\]/).filter(Boolean)
  const result: { name: string; path: string }[] = []
  let current = path.startsWith('/') ? '/' : ''
  for (let i = 0; i < segments.length; i++) {
    if (i === 0 && /^[A-Z]:$/.test(segments[i])) {
      current = segments[i] + '\\'
    } else {
      current = current.endsWith('\\') || current.endsWith('/')
        ? current + segments[i]
        : current + '/' + segments[i]
    }
    result.push({ name: segments[i], path: current })
  }
  return result
}

function extractDriveLetter(path: string): string {
  if (path && path.length >= 2 && path[1] === ':') return path[0].toUpperCase()
  return ''
}

/* ============================================================
   Component
   ============================================================ */

export default function ProjectPage() {
  const project = useStore(s => s.project)
  const setProject = useStore(s => s.setProject)
  const history = useStore(s => s.history)
  const loadHistory = useStore(s => s.loadHistory)
  const loadScanRecord = useStore(s => s.loadScanRecord)
  const deleteScanRecord = useStore(s => s.deleteScanRecord)

  const [pathInput, setPathInput] = useState('')
  const [detecting, setDetecting] = useState(false)
  const [error, setError] = useState('')
  const [recentProjects, setRecentProjects] = useState<string[]>([])
  const [successMsg, setSuccessMsg] = useState('')

  // 文件浏览器
  const [showBrowser, setShowBrowser] = useState(false)
  const [browserDrive, setBrowserDrive] = useState('')
  const [browserPath, setBrowserPath] = useState('')
  const [browserEntries, setBrowserEntries] = useState<FsEntry[]>([])
  const [browserParent, setBrowserParent] = useState('')
  const [browserLoading, setBrowserLoading] = useState(false)
  const [browserError, setBrowserError] = useState('')
  const [hasManifest, setHasManifest] = useState(false)
  const [availableDrives, setAvailableDrives] = useState<FsEntry[]>([])
  const [commonPaths, setCommonPaths] = useState<FsEntry[]>([])
  const [deletingId, setDeletingId] = useState<string | null>(null)
  const navigate = useNavigate()

  // history
  const handleViewHistory = async (scanId: string) => {
    await loadScanRecord(scanId)
    navigate('/results')
  }
  const handleDeleteHistory = async (e: React.MouseEvent, scanId: string) => {
    e.preventDefault(); e.stopPropagation()
    setDeletingId(scanId)
    await deleteScanRecord(scanId)
    setDeletingId(null)
  }

  // --- effects ---
  useEffect(() => {
    const stored = localStorage.getItem('qcheck-recent-projects')
    if (stored) try { setRecentProjects(JSON.parse(stored)) } catch { /* */ }
  }, [])
  useEffect(() => {
    if (project) { setPathInput(project.path); loadHistory(project.path) }
  }, [project?.path])

  // --- browser ---
  const loadRoots = useCallback(async () => {
    try {
      const [roots, common] = await Promise.all([api.getFsRoots(), api.getCommonPaths()])
      setAvailableDrives(roots); setCommonPaths(common)
      return { roots, common }
    } catch { return { roots: [] as FsEntry[], common: [] as FsEntry[] } }
  }, [])
  const browseTo = useCallback(async (path: string) => {
    setBrowserLoading(true); setBrowserError('')
    try {
      const result: FsListResponse = await api.listDirectory(path)
      setBrowserPath(result.path); setBrowserParent(result.parent); setBrowserEntries(result.entries)
      const manifests = ['package.json', 'pom.xml', 'go.mod', 'Cargo.toml']
      setHasManifest(result.entries.some(e => manifests.includes(e.name)))
      const drive = extractDriveLetter(result.path); if (drive) setBrowserDrive(drive)
    } catch (err) {
      setBrowserError(err instanceof Error ? err.message : '无法读取目录')
    } finally { setBrowserLoading(false) }
  }, [])
  const switchDrive = useCallback(async (letter: string) => {
    setBrowserDrive(letter)
    const drive = availableDrives.find(d => extractDriveLetter(d.path) === letter)
    if (drive) await browseTo(drive.path)
  }, [availableDrives, browseTo])
  const openBrowser = async (startPath?: string) => {
    await loadRoots()
    let start = startPath || pathInput
    if (!start) { try { start = await api.getCwd() } catch { start = '' } }
    setShowBrowser(true)
    if (start) { const drive = extractDriveLetter(start); if (drive) setBrowserDrive(drive); browseTo(start) }
  }

  // --- actions ---
  const handleSelectLocalProject = async () => {
    setError(''); setSuccessMsg('')
    const desktop = getDesktopAPI()
    if (desktop?.selectDirectory) {
      try {
        const dirPath = await desktop.selectDirectory()
        if (dirPath) { setPathInput(dirPath); await doDetect(dirPath) }
      } catch { /* cancelled */ }
    }
  }
  const handlePasteFromClipboard = async () => {
    setError(''); setSuccessMsg('')
    try {
      const text = await navigator.clipboard.readText()
      const trimmed = text.trim()
      if (trimmed) { setPathInput(trimmed); setSuccessMsg('已从剪贴板读取路径'); setTimeout(() => setSuccessMsg(''), 3000) }
    } catch { setError('无法读取剪贴板，请检查浏览器权限') }
  }
  const doDetect = async (path: string) => {
    setDetecting(true); setError('')
    try {
      const info = await api.detectProject(path)
      setProject(info); loadHistory(info.path)
      setRecentProjects(prev => {
        const next = [info.path, ...prev.filter(p => p !== info.path)].slice(0, 8)
        localStorage.setItem('qcheck-recent-projects', JSON.stringify(next)); return next
      })
    } catch (err) {
      setError(err instanceof Error ? err.message : '项目检测失败，请确认路径正确')
    } finally { setDetecting(false) }
  }
  const handleDetect = () => { if (pathInput.trim()) doDetect(pathInput.trim()) }
  const handleSelectFromBrowser = (path: string) => { setPathInput(path); setShowBrowser(false); doDetect(path) }
  const removeRecent = (path: string) => {
    setRecentProjects(prev => {
      const next = prev.filter(p => p !== path)
      localStorage.setItem('qcheck-recent-projects', JSON.stringify(next)); return next
    })
  }

  // 切换项目确认弹窗
  const [showSwitchConfirm, setShowSwitchConfirm] = useState(false)

  // --- derived ---
  const breadcrumb = pathToSegments(browserPath)
  const isDesktop = !!getDesktopAPI()

  const statValues: Record<string, string | number> = project ? {
    framework: FRAMEWORK_LABELS[project.framework] || project.framework,
    languages: project.languages.join(', ') || '—',
    buildTool: project.buildTool || '—',
    totalFiles: project.totalFiles,
  } : {}

  // ======== RENDER ========
  return (
    <div className="p-6 space-y-6 min-h-full">
      {/* 页面标题 */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">项目管理</h1>
          <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">选择本地项目目录，自动检测框架与技术栈</p>
        </div>
        {project && (
          <Link to="/scanner" className="btn btn-primary">
            <Zap size={16} /> 开始扫描
          </Link>
        )}
      </div>

      {/* ================================================================
          NO PROJECT: 项目选择区
          ================================================================ */}
      {!project && (
        <div className="grid grid-cols-1 lg:grid-cols-5 gap-6 items-start">
          {/* 左侧：主选择区域 */}
          <div className="lg:col-span-3 space-y-6">
            {/* 选择器卡片 */}
            <div className="card p-8">
              {isDesktop ? (
                /* --- 桌面端: 大按钮 + 步骤引导 --- */
                <div className="text-center py-4">
                  <div className="inline-flex items-center justify-center w-20 h-20 rounded-2xl bg-gradient-to-br from-brand-50 to-brand-100 dark:from-brand-500/10 dark:to-brand-500/5 border border-brand-200/60 dark:border-brand-500/20 mb-6">
                    <FolderOpen size={36} className="text-brand-600 dark:text-brand-400" />
                  </div>
                  <h2 className="text-lg font-bold text-surface-900 dark:text-surface-100 mb-1.5">
                    打开项目目录
                  </h2>
                  <p className="text-sm text-surface-500 dark:text-surface-400 mb-8 max-w-sm mx-auto leading-relaxed">
                    调用系统原生目录选择器，自动识别 React / Vue / 小程序 等前端框架，以及 Go / Python / Java 等后端项目
                  </p>

                  <button
                    onClick={handleSelectLocalProject}
                    disabled={detecting}
                    className="btn btn-primary btn-lg px-10 shadow-lg shadow-brand-500/20 hover:shadow-brand-500/25 transition-shadow"
                  >
                    {detecting ? (
                      <><Loader2 size={20} className="animate-spin" /> 检测中...</>
                    ) : (
                      <><FolderOpen size={20} /> 选择本地项目目录</>
                    )}
                  </button>

                  {/* 流程指示 */}
                  <div className="flex items-center justify-center gap-4 mt-8 text-xs text-surface-400 dark:text-surface-500">
                    <span className="flex items-center gap-1.5">
                      <span className="w-5 h-5 rounded-full bg-brand-600 text-white flex items-center justify-center text-[10px] font-bold font-mono">1</span>
                      选择目录
                    </span>
                    <ChevronRight size={12} />
                    <span className="flex items-center gap-1.5">
                      <span className="w-5 h-5 rounded-full bg-surface-200 dark:bg-surface-700 text-surface-500 flex items-center justify-center text-[10px] font-bold font-mono">2</span>
                      自动检测
                    </span>
                    <ChevronRight size={12} />
                    <span className="flex items-center gap-1.5">
                      <span className="w-5 h-5 rounded-full bg-surface-200 dark:bg-surface-700 text-surface-500 flex items-center justify-center text-[10px] font-bold font-mono">3</span>
                      开始扫描
                    </span>
                  </div>
                </div>
              ) : (
                /* --- Web: 剪贴板 + 目录树 --- */
                <div>
                  {/* 剪贴板卡片 */}
                  <div className="rounded-xl bg-brand-50/50 dark:bg-brand-500/5 border border-brand-200/60 dark:border-brand-500/20 p-5 mb-5">
                    <div className="flex items-start gap-3">
                      <div className="w-9 h-9 rounded-lg bg-brand-100 dark:bg-brand-500/20 flex items-center justify-center flex-shrink-0">
                        <Clipboard size={17} className="text-brand-600 dark:text-brand-400" />
                      </div>
                      <div className="flex-1 min-w-0">
                        <div className="text-sm font-semibold text-surface-900 dark:text-surface-100 mb-1">从剪贴板获取路径</div>
                        <ol className="text-xs text-surface-600 dark:text-surface-400 space-y-0.5 list-decimal list-inside leading-relaxed">
                          <li>资源管理器中 <kbd className="bg-white dark:bg-surface-800 px-1 py-0.5 rounded border border-surface-200 dark:border-surface-700 text-[11px] font-mono">Shift + 右键</kbd> → 复制为路径</li>
                          <li>点击按钮自动读取并检测</li>
                        </ol>
                        <button onClick={handlePasteFromClipboard} className="btn btn-primary btn-sm mt-3">
                          <Clipboard size={14} /> 从剪贴板读取
                        </button>
                      </div>
                    </div>
                  </div>

                  {/* or 分隔 */}
                  <div className="flex items-center gap-3 mb-5">
                    <div className="flex-1 h-px bg-surface-200 dark:bg-surface-800" />
                    <span className="text-[10px] text-surface-400 font-mono dark:text-surface-500">OR</span>
                    <div className="flex-1 h-px bg-surface-200 dark:bg-surface-800" />
                  </div>

                  {/* 目录树按钮 */}
                  <button
                    onClick={() => openBrowser()}
                    className="w-full flex items-center justify-center gap-2 p-4 rounded-xl border border-dashed border-surface-300 dark:border-surface-600 bg-surface-50/50 dark:bg-surface-800/30 hover:border-brand-300 dark:hover:border-brand-500 hover:bg-brand-50/30 dark:hover:bg-brand-500/5 transition-all"
                  >
                    <Search size={18} className="text-brand-600 dark:text-brand-400" />
                    <span className="text-sm font-medium text-surface-700 dark:text-surface-300">浏览目录树</span>
                    <ArrowRight size={14} className="text-surface-400" />
                  </button>
                </div>
              )}

              {/* 手动输入分隔 */}
              <div className="flex items-center gap-3 my-8">
                <div className="flex-1 h-px bg-surface-200 dark:bg-surface-800" />
                <span className="text-[10px] text-surface-400 font-mono dark:text-surface-500">OR</span>
                <div className="flex-1 h-px bg-surface-200 dark:bg-surface-800" />
              </div>

              {/* 手动输入 */}
              <div className="flex gap-3">
                <div className="relative flex-1">
                  <FolderOpen size={17} className="absolute left-3.5 top-1/2 -translate-y-1/2 text-surface-400 dark:text-surface-500" />
                  <input
                    type="text" value={pathInput}
                    onChange={e => setPathInput(e.target.value)}
                    onKeyDown={e => e.key === 'Enter' && handleDetect()}
                    placeholder="D:/Projects/my-app"
                    className="input pl-10 font-mono text-sm h-11"
                  />
                </div>
                <button onClick={handleDetect} disabled={detecting || !pathInput.trim()} className="btn btn-primary px-6">
                  {detecting ? <Loader2 size={16} className="animate-spin" /> : <Check size={16} />}
                  检测项目
                </button>
              </div>

              {/* 错误 / 成功 */}
              {error && (
                <div className="mt-4 flex items-start gap-2 text-sm text-red-600 bg-red-50 border border-red-200 rounded-lg p-3 dark:bg-red-900/20 dark:border-red-800 dark:text-red-400">
                  <AlertCircle size={16} className="flex-shrink-0 mt-0.5" /> <span className="font-medium">{error}</span>
                </div>
              )}
              {successMsg && (
                <div className="mt-4 flex items-center gap-2 text-sm text-accent-600 bg-accent-50 border border-accent-200 rounded-lg p-3 dark:bg-accent-900/20 dark:border-accent-800 dark:text-accent-400">
                  <Check size={16} /> {successMsg}
                </div>
              )}

              {/* 最近项目 */}
              {recentProjects.length > 0 && (
                <div className="mt-6 pt-6 border-t border-surface-100 dark:border-surface-800">
                  <div className="flex items-center gap-2 mb-3">
                    <History size={13} className="text-surface-400 dark:text-surface-500" />
                    <span className="text-[11px] font-semibold text-surface-500 uppercase tracking-wider dark:text-surface-400">最近打开</span>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {recentProjects.map(p => (
                      <div key={p} className="flex items-center gap-1 group">
                        <button
                          onClick={() => { setPathInput(p); doDetect(p) }}
                          className="text-[11px] text-surface-600 hover:text-brand-600 bg-surface-50 hover:bg-brand-50 px-2.5 py-1.5 rounded-md font-mono transition-colors dark:bg-surface-800 dark:text-surface-400 dark:hover:text-brand-400 dark:hover:bg-brand-500/10"
                        >
                          {p.length > 55 ? '...' + p.slice(-52) : p}
                        </button>
                        <button onClick={() => removeRecent(p)} className="text-surface-300 hover:text-red-500 opacity-0 group-hover:opacity-100 transition-all dark:text-surface-600 dark:hover:text-red-400">
                          <X size={11} />
                        </button>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          </div>

          {/* 右侧：信息面板 */}
          <div className="lg:col-span-2 space-y-6">
            {/* 能力一览 */}
            <div className="card p-6">
              <div className="flex items-center gap-2 mb-5">
                <Cpu size={16} className="text-brand-500" />
                <h3 className="text-sm font-semibold text-surface-800 dark:text-surface-200">检测能力</h3>
              </div>
              <div className="space-y-4">
                {[
                  { num: '67+', label: '内置规则' },
                  { num: '6', label: '检测维度' },
                  { num: '4', label: '报告格式' },
                  { num: '15+', label: '支持框架' },
                ].map(item => (
                  <div key={item.label} className="flex items-center justify-between">
                    <span className="text-sm text-surface-600 dark:text-surface-400">{item.label}</span>
                    <span className="font-mono text-lg font-bold text-surface-900 dark:text-surface-100 tabular-nums">{item.num}</span>
                  </div>
                ))}
              </div>
            </div>

            {/* 快捷操作 */}
            <div className="card p-6">
              <h3 className="text-sm font-semibold text-surface-800 dark:text-surface-200 mb-4">快捷操作</h3>
              <div className="space-y-2">
                {[
                  { to: '/rules', label: '管理检测规则', icon: ShieldCheck, desc: '配置内置规则与自定义方案' },
                  { to: '/scanner', label: '查看扫描页面', icon: Search, desc: '选择规则后一键扫描' },
                ].map(item => (
                  <Link
                    key={item.to} to={item.to}
                    className="flex items-center gap-3 p-3 rounded-lg hover:bg-surface-50 dark:hover:bg-surface-800 transition-colors group"
                  >
                    <div className="w-8 h-8 rounded-lg bg-surface-50 dark:bg-surface-800 flex items-center justify-center flex-shrink-0">
                      <item.icon size={15} className="text-surface-400 group-hover:text-brand-500 transition-colors" />
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className="text-[13px] font-medium text-surface-700 dark:text-surface-300">{item.label}</div>
                      <div className="text-[11px] text-surface-400 dark:text-surface-500">{item.desc}</div>
                    </div>
                    <ChevronRight size={14} className="text-surface-300 group-hover:text-brand-500 transition-colors" />
                  </Link>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* ================================================================
          PROJECT LOADED: 项目信息 + 扫描历史
          ================================================================ */}
      {project && (
        <>
          {/* 项目概览卡片 */}
          <div className="card p-6">
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 mb-6">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-brand-500 to-brand-700 flex items-center justify-center shadow-sm shadow-brand-500/20 flex-shrink-0">
                  <FolderOpen size={18} className="text-white" />
                </div>
                <div className="min-w-0">
                  <div className="flex items-center gap-2 mb-0.5">
                    <h2 className="text-base font-bold text-surface-900 dark:text-surface-100 truncate">{project.name}</h2>
                    {project.framework && project.framework !== 'unknown' && (
                      <span className="text-[10px] px-2 py-0.5 rounded-full bg-brand-50 text-brand-700 font-medium font-mono border border-brand-200/60 dark:bg-brand-500/10 dark:text-brand-400 dark:border-brand-500/30 flex-shrink-0">
                        {FRAMEWORK_LABELS[project.framework]}
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-surface-400 font-mono truncate dark:text-surface-500">{project.path}</p>
                </div>
              </div>
              <button
                onClick={() => setShowSwitchConfirm(true)}
                className="btn btn-secondary btn-sm flex-shrink-0"
              >
                <RefreshCw size={14} />
                切换项目
              </button>
            </div>

            {/* 统计卡片 */}
            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
              {STAT_CARD_CONFIG.map(({ key, label, icon: Icon, color, bg, barColor }) => (
                <div key={key} className="group relative overflow-hidden rounded-xl bg-surface-50 dark:bg-surface-800 p-4 hover:shadow-sm transition-shadow">
                  {/* 左侧色条 */}
                  <span className={clsx('absolute left-0 top-3 bottom-3 w-0.5 rounded-r-full transition-all group-hover:top-2 group-hover:bottom-2', barColor)} />
                  <div className="flex items-center justify-between mb-3">
                    <span className="text-[11px] font-medium text-surface-500 uppercase tracking-wider dark:text-surface-400">{label}</span>
                    <div className={clsx('w-7 h-7 rounded-lg flex items-center justify-center', bg)}>
                      <Icon size={13} className={color} />
                    </div>
                  </div>
                  <div className="text-lg font-bold text-surface-900 dark:text-surface-100 font-mono tabular-nums truncate">
                    {statValues[key] ?? '—'}
                  </div>
                </div>
              ))}
            </div>
          </div>

          {/* 扫描历史 */}
          <div className="card p-6">
            <div className="flex items-center justify-between mb-5">
              <div className="flex items-center gap-2.5">
                <div className="w-8 h-8 rounded-lg bg-surface-50 dark:bg-surface-800 flex items-center justify-center">
                  <History size={15} className="text-surface-500 dark:text-surface-400" />
                </div>
                <div>
                  <h2 className="text-sm font-semibold text-surface-900 dark:text-surface-100">扫描历史</h2>
                  <p className="text-[11px] text-surface-400 dark:text-surface-500">
                    {history.length > 0 ? `共 ${history.length} 次扫描` : '暂无扫描记录'}
                  </p>
                </div>
              </div>
            </div>

            {history.length === 0 ? (
              <div className="py-10 text-center">
                <Clock size={32} className="text-surface-300 mx-auto mb-3 dark:text-surface-600" />
                <p className="text-sm text-surface-500 dark:text-surface-400 mb-4">此项目暂无扫描记录</p>
                <Link to="/scanner" className="btn btn-primary btn-sm">
                  <Zap size={14} /> 开始首次扫描
                </Link>
              </div>
            ) : (
              <div className="space-y-1.5">
                {history.map((item) => (
                  <div
                    key={item.id}
                    onClick={() => handleViewHistory(item.id)}
                    className="flex items-center justify-between p-3.5 rounded-xl hover:bg-surface-50 dark:hover:bg-surface-800/60 transition-all cursor-pointer group border border-transparent hover:border-surface-200 dark:hover:border-surface-700"
                  >
                    <div className="flex items-center gap-3.5 min-w-0">
                      {/* 等级徽章 */}
                      <div className={clsx('w-10 h-10 rounded-xl flex items-center justify-center text-xs font-bold font-mono border flex-shrink-0', GRADE_STYLES[item.grade])}>
                        {item.grade}
                      </div>
                      <div className="min-w-0">
                        <div className="flex items-baseline gap-1.5">
                          <span className="font-mono text-sm font-semibold text-surface-900 dark:text-surface-100 tabular-nums">
                            {Number(item.overallScore).toFixed(1)}
                          </span>
                          <span className="text-[11px] text-surface-400 dark:text-surface-500">分</span>
                        </div>
                        <div className="flex items-center gap-2 mt-0.5">
                          <span className="text-[11px] text-surface-400 font-mono dark:text-surface-500">{formatTime(item.timestamp)}</span>
                          <span className="text-surface-200 dark:text-surface-700">·</span>
                          <span className="text-[11px] text-surface-500 dark:text-surface-400">{item.totalIssues} 问题</span>
                          <span className="text-surface-200 dark:text-surface-700">·</span>
                          <span className="text-[11px] text-surface-500 dark:text-surface-400 font-mono">{(item.duration / 1000).toFixed(1)}s</span>
                        </div>
                      </div>
                    </div>
                    <div className="flex items-center gap-2 flex-shrink-0">
                      <button
                        onClick={(e) => handleDeleteHistory(e, item.id)}
                        disabled={deletingId === item.id}
                        className="p-1.5 rounded-md text-surface-300 hover:text-red-500 hover:bg-red-50 opacity-0 group-hover:opacity-100 transition-all dark:text-surface-600 dark:hover:text-red-400 dark:hover:bg-red-900/20"
                      >
                        {deletingId === item.id ? <Loader2 size={13} className="animate-spin" /> : <Trash2 size={13} />}
                      </button>
                      <ChevronRight size={15} className="text-surface-300 group-hover:text-brand-500 transition-colors dark:text-surface-600" />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </>
      )}

      {/* ================================================================
          FILE BROWSER MODAL
          ================================================================ */}
      <Modal open={showBrowser} onClose={() => setShowBrowser(false)}>
        <div className="bg-white rounded-xl shadow-modal w-full max-w-3xl flex flex-col dark:bg-surface-900 animate-scale-in" style={{ maxHeight: 'calc(100vh - 2rem)' }}>
          {/* Header */}
          <div className="flex items-center justify-between px-5 py-3 border-b border-surface-200 flex-shrink-0 dark:border-surface-800">
            <div className="flex items-center gap-2">
              <FolderOpen size={18} className="text-brand-600 dark:text-brand-400" />
              <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">选择项目目录</h3>
            </div>
            <button onClick={() => setShowBrowser(false)} className="text-surface-400 hover:text-surface-600 dark:text-surface-500 dark:hover:text-surface-300">
              <X size={18} />
            </button>
          </div>

          {/* Drives */}
          {availableDrives.length > 0 && (
            <div className="px-5 py-2.5 border-b border-surface-100 flex items-center gap-2 flex-shrink-0 dark:border-surface-800">
              <HardDrive size={14} className="text-surface-400 dark:text-surface-500" />
              <span className="text-xs text-surface-500 dark:text-surface-400">磁盘:</span>
              {availableDrives.map(drive => {
                const letter = extractDriveLetter(drive.path)
                return (
                  <button key={drive.path} onClick={() => switchDrive(letter)}
                    className={clsx('text-xs px-3 py-1 rounded font-mono font-medium transition-colors',
                      browserDrive === letter
                        ? 'bg-brand-600 text-white'
                        : 'bg-surface-100 text-surface-600 hover:bg-surface-200 dark:bg-surface-800 dark:text-surface-400 dark:hover:bg-surface-600')}>
                    {drive.name}
                  </button>
                )
              })}
            </div>
          )}

          {/* Quick paths */}
          {commonPaths.length > 0 && (
            <div className="px-5 py-2 border-b border-surface-100 flex items-center gap-2 overflow-x-auto bg-surface-50/50 flex-shrink-0 dark:border-surface-800 dark:bg-surface-800/30">
              <span className="text-xs text-surface-400 flex-shrink-0 dark:text-surface-500">快捷:</span>
              {commonPaths.map(cp => (
                <button key={cp.path} onClick={() => browseTo(cp.path)}
                  className="text-xs text-brand-600 hover:text-brand-700 bg-white px-2 py-1 rounded border border-surface-200 hover:border-brand-300 flex-shrink-0 transition-colors dark:bg-surface-800 dark:text-brand-400 dark:border-surface-700 dark:hover:border-brand-500">
                  {cp.name}
                </button>
              ))}
            </div>
          )}

          {/* Breadcrumb */}
          <div className="px-5 py-2 border-b border-surface-100 flex items-center gap-1 overflow-x-auto flex-shrink-0 min-h-[36px] dark:border-surface-800">
            {breadcrumb.map((seg, i) => (
              <div key={i} className="flex items-center gap-1 flex-shrink-0">
                {i > 0 && <ChevronRight size={12} className="text-surface-300 dark:text-surface-600" />}
                <button onClick={() => browseTo(seg.path)} className="text-xs text-brand-600 hover:text-brand-700 font-mono hover:underline dark:text-brand-400 dark:hover:text-brand-300">
                  {seg.name}
                </button>
              </div>
            ))}
            {breadcrumb.length === 0 && browserPath && <span className="text-xs text-surface-600 font-mono dark:text-surface-300">{browserPath}</span>}
            {breadcrumb.length === 0 && !browserPath && !browserLoading && <span className="text-xs text-surface-400 dark:text-surface-500">请选择磁盘或快捷目录</span>}
          </div>

          {/* Actions */}
          <div className="px-5 py-2.5 border-b border-surface-100 flex items-center gap-2 flex-shrink-0 dark:border-surface-800">
            <button onClick={() => browserParent && browseTo(browserParent)} disabled={!browserParent || browserLoading} className="btn btn-sm btn-secondary">
              <ArrowUp size={14} /> 上一级
            </button>
            <button onClick={() => handleSelectFromBrowser(browserPath)} disabled={!browserPath} className="btn btn-sm btn-primary">
              <Check size={14} /> 选择此目录
            </button>
            {hasManifest && <span className="text-xs text-accent-600 flex items-center gap-1 ml-2 dark:text-accent-400"><Check size={12} /> 检测到项目文件</span>}
          </div>

          {/* File list */}
          <div className="flex-1 overflow-y-auto px-3 py-2 min-h-0">
            {browserLoading ? (
              <div className="flex items-center justify-center py-12"><Loader2 size={24} className="text-brand-500 animate-spin" /></div>
            ) : browserError ? (
              <div className="text-center py-12"><AlertCircle size={32} className="text-red-400 mx-auto mb-2" /><p className="text-sm text-red-600 dark:text-red-400">{browserError}</p></div>
            ) : browserEntries.length === 0 ? (
              <div className="text-center py-12"><Folder size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" /><p className="text-sm text-surface-400 dark:text-surface-500">{browserPath ? '此目录为空' : '请选择一个磁盘或快捷目录开始浏览'}</p></div>
            ) : (
              <div className="space-y-1">
                {browserEntries.map(entry => {
                  const isManifest = ['package.json', 'pom.xml', 'go.mod', 'Cargo.toml'].includes(entry.name)
                  return (
                    <div key={entry.path} onClick={() => entry.isDir && browseTo(entry.path)}
                      className={clsx('flex items-center gap-3 px-3 py-2 rounded-lg transition-colors group', entry.isDir && 'hover:bg-brand-50 cursor-pointer dark:hover:bg-brand-900/20', !entry.isDir && 'cursor-default')}>
                      {entry.isDir ? <Folder size={16} className="text-amber-500 flex-shrink-0" /> : <FileText size={16} className="text-surface-400 flex-shrink-0 dark:text-surface-500" />}
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2">
                          <span className={clsx('text-sm truncate', isManifest ? 'text-accent-600 font-medium dark:text-accent-400' : 'text-surface-700 dark:text-surface-300')}>{entry.name}</span>
                          {isManifest && <span className="badge badge-success text-[10px]">项目</span>}
                        </div>
                      </div>
                      {entry.isDir && <ChevronRight size={14} className="text-surface-300 group-hover:text-brand-500 flex-shrink-0 dark:text-surface-600" />}
                    </div>
                  )
                })}
              </div>
            )}
          </div>

          {/* Footer */}
          <div className="px-5 py-2.5 border-t border-surface-100 bg-surface-50 rounded-b-xl flex items-center justify-between flex-shrink-0 dark:border-surface-800 dark:bg-surface-800/30">
            <span className="text-xs text-surface-500 font-mono truncate max-w-md dark:text-surface-400">{browserPath || '未选择目录'}</span>
            <span className="text-xs text-surface-400 dark:text-surface-500">{browserEntries.filter(e => e.isDir).length} 个文件夹</span>
          </div>
        </div>
      </Modal>

      {/* 切换项目确认弹窗 */}
      <Modal open={showSwitchConfirm} onClose={() => setShowSwitchConfirm(false)}>
        <div className="bg-white dark:bg-surface-900 rounded-xl shadow-modal w-full max-w-md animate-scale-in overflow-hidden">
          <div className="h-1 bg-gradient-to-r from-amber-400 via-orange-500 to-amber-500" />
          <div className="px-6 pt-5 pb-2 flex items-center gap-3">
            <div className="w-10 h-10 rounded-full bg-amber-50 dark:bg-amber-500/10 flex items-center justify-center flex-shrink-0">
              <AlertTriangle size={20} className="text-amber-600 dark:text-amber-400" />
            </div>
            <div>
              <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">切换项目</h3>
              <p className="text-xs text-surface-500 dark:text-surface-400">清除当前选择，回到项目选择界面</p>
            </div>
          </div>
          <div className="px-6 pb-5 space-y-3">
            <p className="text-sm text-surface-600 dark:text-surface-400 leading-relaxed">
              将清除以下数据，确认切换吗？
            </p>
            <div className="rounded-lg bg-amber-50/60 dark:bg-amber-500/5 border border-amber-200/60 dark:border-amber-500/20 divide-y divide-amber-200/40 dark:divide-amber-500/15">
              {project && (
                <div className="flex items-center gap-3 px-3.5 py-2.5">
                  <FolderOpen size={14} className="text-amber-600 dark:text-amber-400 flex-shrink-0" />
                  <div className="flex-1 min-w-0">
                    <div className="text-sm font-medium text-amber-900 dark:text-amber-300 truncate">{project.name}</div>
                    <div className="text-[11px] text-amber-700/70 dark:text-amber-400/70 font-mono truncate">{project.path}</div>
                  </div>
                </div>
              )}
              <div className="flex items-center gap-3 px-3.5 py-2.5">
                <FileSearch size={14} className="text-amber-600 dark:text-amber-400 flex-shrink-0" />
                <div className="flex-1">
                  <div className="text-sm font-medium text-amber-900 dark:text-amber-300">扫描结果与历史</div>
                  <div className="text-[11px] text-amber-700/70 dark:text-amber-400/70">质量报告 / 雷达图 / 历史记录</div>
                </div>
              </div>
            </div>
            <div className="text-[11px] text-surface-400 dark:text-surface-500 px-1">
              内置规则、扫描方案和 AI 配置不会被清除
            </div>
          </div>
          <div className="flex items-center justify-end gap-2 px-6 py-3 border-t border-surface-100 dark:border-surface-800 bg-surface-50/50 dark:bg-surface-800/30">
            <button onClick={() => setShowSwitchConfirm(false)} className="btn btn-secondary btn-sm">
              取消
            </button>
            <button
              onClick={() => { setProject(null); setShowSwitchConfirm(false) }}
              className="btn btn-warning btn-sm"
              style={{ background: 'linear-gradient(135deg, #f59e0b 0%, #d97706 100%)', color: 'white' }}
            >
              <RefreshCw size={14} />
              确认切换
            </button>
          </div>
        </div>
      </Modal>
    </div>
  )
}



