import { useEffect, useState, useCallback } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useStore } from '../../store'
import * as api from '../../services/api'
import type { FsEntry, FsListResponse } from '../../services/api'
import Modal from '../common/Modal'
import {
  FolderOpen, Search, Zap, Code2, Wrench, Files,
  Clock, ChevronRight, AlertCircle, Loader2, History,
  X,   ArrowUp, HardDrive, Check, Folder, FileText,
  Clipboard, Trash2,
} from 'lucide-react'
import clsx from 'clsx'
import type { ProjectInfo, QualityGrade } from '../../types'

const FRAMEWORK_LABELS: Record<string, string> = {
  react: 'React',
  vue: 'Vue',
  angular: 'Angular',
  svelte: 'Svelte',
  miniprogram: '小程序',
  unknown: '未知',
}

const GRADE_COLORS: Record<QualityGrade, string> = {
  S: 'text-green-600 bg-green-50 dark:bg-accent-900/30 dark:text-accent-400',
  A: 'text-blue-600 bg-blue-50 dark:bg-brand-900/30 dark:text-brand-400',
  B: 'text-amber-600 bg-amber-50 dark:bg-amber-900/30 dark:text-amber-400',
  C: 'text-orange-600 bg-orange-50 dark:bg-orange-900/30 dark:text-orange-400',
  D: 'text-red-600 bg-red-50 dark:bg-red-900/30 dark:text-red-400',
}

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

// 提取盘符（兼容 D:、D:\、D:/、d:\ 等写法）
function extractDriveLetter(path: string): string {
  if (path && path.length >= 2 && path[1] === ':') {
    return path[0].toUpperCase()
  }
  return ''
}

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

  // 文件浏览器状态
  const [showBrowser, setShowBrowser] = useState(false)
  const [browserDrive, setBrowserDrive] = useState('')
  const [browserPath, setBrowserPath] = useState('')
  const [browserEntries, setBrowserEntries] = useState<FsEntry[]>([])
  const [browserParent, setBrowserParent] = useState('')
  const [browserLoading, setBrowserLoading] = useState(false)
  const [browserError, setBrowserError] = useState('')
  const [hasManifest, setHasManifest] = useState(false)
  const navigate = useNavigate()
  const [deletingId, setDeletingId] = useState<string | null>(null)

  // 点击历史记录项 → 加载完整结果并跳转
  const handleViewHistory = async (scanId: string) => {
    await loadScanRecord(scanId)
    navigate('/results')
  }

  // 删除历史记录
  const handleDeleteHistory = async (e: React.MouseEvent, scanId: string) => {
    e.preventDefault()
    e.stopPropagation()
    setDeletingId(scanId)
    await deleteScanRecord(scanId)
    setDeletingId(null)
  }

  const [availableDrives, setAvailableDrives] = useState<FsEntry[]>([])
  const [commonPaths, setCommonPaths] = useState<FsEntry[]>([])

  // Load recent projects
  useEffect(() => {
    const stored = localStorage.getItem('qcheck-recent-projects')
    if (stored) try { setRecentProjects(JSON.parse(stored)) } catch { /* ignore */ }
  }, [])

  useEffect(() => {
    if (project) {
      setPathInput(project.path)
      loadHistory(project.path)
    }
  }, [project?.path])

  // 加载驱动器和常用路径
  const loadRoots = useCallback(async () => {
    try {
      const [roots, common] = await Promise.all([
        api.getFsRoots(),
        api.getCommonPaths(),
      ])
      setAvailableDrives(roots)
      setCommonPaths(common)
      return { roots, common }
    } catch {
      return { roots: [] as FsEntry[], common: [] as FsEntry[] }
    }
  }, [])

  // 浏览目录
  const browseTo = useCallback(async (path: string) => {
    setBrowserLoading(true)
    setBrowserError('')
    try {
      const result: FsListResponse = await api.listDirectory(path)
      setBrowserPath(result.path)
      setBrowserParent(result.parent)
      setBrowserEntries(result.entries)
      const manifests = ['package.json', 'pom.xml', 'go.mod', 'Cargo.toml']
      setHasManifest(result.entries.some(e => manifests.includes(e.name)))
      // 自动同步当前盘符
      const drive = extractDriveLetter(result.path)
      if (drive) setBrowserDrive(drive)
    } catch (err) {
      setBrowserError(err instanceof Error ? err.message : '无法读取目录')
    } finally {
      setBrowserLoading(false)
    }
  }, [])

  // 切换到指定盘符
  const switchDrive = useCallback(async (driveLetter: string) => {
    setBrowserDrive(driveLetter)
    // 找到对应盘符的 path
    const drive = availableDrives.find(d => extractDriveLetter(d.path) === driveLetter)
    if (drive) await browseTo(drive.path)
  }, [availableDrives, browseTo])

  // 打开树浏览器
  const openBrowser = async (startPath?: string) => {
    await loadRoots()
    let start = startPath || pathInput
    if (!start) {
      try {
        start = await api.getCwd()
      } catch {
        start = ''
      }
    }
    setShowBrowser(true)
    if (start) {
      // 同步初始盘符
      const drive = extractDriveLetter(start)
      if (drive) setBrowserDrive(drive)
      browseTo(start)
    }
  }

  // ========== 核心：选择本地项目目录 ==========
  const handleSelectLocalProject = async () => {
    setError('')
    setSuccessMsg('')

    // Electron: 原生选择器
    if (window.electronAPI) {
      try {
        const dirPath = await window.electronAPI.selectDirectory()
        if (dirPath) {
          setPathInput(dirPath)
          await doDetect(dirPath)
        }
      } catch {
        // 用户取消
      }
      return
    }
  }

  // 从剪贴板读取
  const handlePasteFromClipboard = async () => {
    setError('')
    setSuccessMsg('')
    try {
      const text = await navigator.clipboard.readText()
      const trimmed = text.trim()
      if (trimmed) {
        setPathInput(trimmed)
        setSuccessMsg('已从剪贴板读取路径')
        setTimeout(() => setSuccessMsg(''), 3000)
      }
    } catch {
      setError('无法读取剪贴板，请检查浏览器权限')
    }
  }

  // 执行项目检测
  const doDetect = async (path: string) => {
    setDetecting(true)
    setError('')
    try {
      const info = await api.detectProject(path)
      setProject(info)
      loadHistory(info.path)
      setRecentProjects(prev => {
        const next = [info.path, ...prev.filter(p => p !== info.path)].slice(0, 8)
        localStorage.setItem('qcheck-recent-projects', JSON.stringify(next))
        return next
      })
    } catch (err) {
      setError(err instanceof Error ? err.message : '项目检测失败，请确认路径正确')
    } finally {
      setDetecting(false)
    }
  }

  const handleDetect = () => {
    if (!pathInput.trim()) return
    doDetect(pathInput.trim())
  }

  const handleSelectFromBrowser = (path: string) => {
    setPathInput(path)
    setShowBrowser(false)
    doDetect(path)
  }

  const removeRecent = (path: string) => {
    setRecentProjects(prev => {
      const next = prev.filter(p => p !== path)
      localStorage.setItem('qcheck-recent-projects', JSON.stringify(next))
      return next
    })
  }

  const infoCards: { label: string; value: string | number; icon: typeof Code2; color: string; bg: string }[] = project ? [
    { label: '框架', value: FRAMEWORK_LABELS[project.framework] || project.framework, icon: Code2, color: 'text-blue-600 dark:text-blue-400', bg: 'bg-blue-50 dark:bg-blue-900/30' },
    { label: '语言', value: project.languages.join(', ') || '—', icon: Search, color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30' },
    { label: '构建工具', value: project.buildTool || '—', icon: Wrench, color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
    { label: '文件数', value: project.totalFiles, icon: Files, color: 'text-green-600 dark:text-green-400', bg: 'bg-green-50 dark:bg-green-900/30' },
  ] : []

  const breadcrumb = pathToSegments(browserPath)
  const isElectron = typeof window !== 'undefined' && !!window.electronAPI

  return (
    <div className="p-6 space-y-6">
      <div>
        <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">项目管理</h1>
        <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">选择本地项目目录，自动检测框架与技术栈</p>
      </div>

      {/* === 选择项目区域 === */}
      <div className="card p-8">
        {isElectron ? (
          /* ===== Electron 桌面端：原生目录选择器 ===== */
          <div className="text-center">
            <button
              onClick={handleSelectLocalProject}
              disabled={detecting}
              className="btn btn-primary px-8 py-4 text-base shadow-lg shadow-brand-200 dark:shadow-brand-900/30"
            >
              {detecting ? (
                <>
                  <Loader2 size={22} className="animate-spin" />
                  检测中...
                </>
              ) : (
                <>
                  <FolderOpen size={22} />
                  选择本地项目目录
                </>
              )}
            </button>
            <p className="text-xs text-surface-400 mt-3 dark:text-surface-500">
              将调用系统原生目录选择器，直接获取绝对路径
            </p>
          </div>
        ) : (
          /* ===== Web 预览端：剪贴板 + 目录树 ===== */
          <div>
            {/* 剪贴板读取区域 */}
            <div className="bg-blue-50 border border-blue-100 rounded-lg p-4 mb-5 dark:bg-blue-900/20 dark:border-blue-800">
              <div className="flex items-start gap-2">
                <Clipboard size={16} className="text-blue-600 flex-shrink-0 mt-0.5 dark:text-blue-400" />
                <div className="flex-1">
                  <div className="text-sm font-medium text-blue-900 dark:text-blue-200">获取本地项目路径</div>
                  <ol className="text-xs text-blue-700 mt-2 space-y-1 list-decimal list-inside dark:text-blue-300">
                    <li>在 Windows 资源管理器中 <kbd className="bg-white px-1.5 rounded border border-blue-200 dark:bg-surface-800 dark:border-surface-700">Shift + 右键</kbd> 点击项目文件夹</li>
                    <li>选择 <strong>「复制为路径」</strong></li>
                    <li>点击下方按钮，自动从剪贴板读取并检测</li>
                  </ol>
                  <button
                    onClick={handlePasteFromClipboard}
                    className="btn btn-primary mt-3"
                  >
                    <Clipboard size={16} />
                    从剪贴板读取路径并检测
                  </button>
                </div>
              </div>
            </div>

            {/* 分隔线 */}
            <div className="flex items-center gap-3 mb-5">
              <div className="flex-1 border-t border-surface-200 dark:border-surface-800" />
              <span className="text-xs text-surface-400 dark:text-surface-500">或通过目录浏览器选择</span>
              <div className="flex-1 border-t border-surface-200 dark:border-surface-800" />
            </div>

            {/* 目录树入口 */}
            <div className="text-center">
              <button
                onClick={() => openBrowser()}
                className="btn btn-secondary px-6 py-3 text-base"
              >
                <Search size={20} />
                浏览目录树
              </button>
              <p className="text-xs text-surface-400 mt-2 dark:text-surface-500">
                通过后端代理浏览服务器文件系统，支持 C:/ D:/ E: 等所有磁盘
              </p>
            </div>
          </div>
        )}

        {/* 分隔线 */}
        <div className="flex items-center gap-3 my-6">
          <div className="flex-1 border-t border-surface-200 dark:border-surface-800" />
          <span className="text-xs text-surface-400 dark:text-surface-500">或手动输入路径</span>
          <div className="flex-1 border-t border-surface-200 dark:border-surface-800" />
        </div>

        {/* 手动输入路径 */}
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
          <div className="relative">
            <FolderOpen size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 dark:text-surface-500" />
            <input
              type="text"
              value={pathInput}
              onChange={e => setPathInput(e.target.value)}
              onKeyDown={e => e.key === 'Enter' && handleDetect()}
              placeholder="D:/Projects/my-app"
              className="input pl-10 font-mono h-10"
            />
          </div>
          <button
            onClick={handleDetect}
            disabled={detecting || !pathInput.trim()}
            className="btn btn-primary"
          >
            {detecting ? (
              <Loader2 size={16} className="animate-spin" />
            ) : (
              <Check size={16} />
            )}
            检测项目
          </button>
        </div>

        {/* 错误/成功 */}
        {error && (
          <div className="mt-4 flex items-start gap-2 text-sm text-red-600 bg-red-50 border border-red-100 rounded-lg p-3 dark:bg-red-900/20 dark:border-red-800 dark:text-red-400">
            <AlertCircle size={16} className="flex-shrink-0 mt-0.5" />
            <div className="font-medium">{error}</div>
          </div>
        )}
        {successMsg && (
          <div className="mt-4 flex items-center gap-2 text-sm text-green-600 bg-green-50 border border-green-100 rounded-lg p-3 dark:bg-green-900/20 dark:border-green-800 dark:text-green-400">
            <Check size={16} />
            {successMsg}
          </div>
        )}

        {/* 最近项目 */}
        {recentProjects.length > 0 && (
          <div className="mt-4 pt-4 border-t border-surface-100 dark:border-surface-800">
            <div className="flex items-center gap-2 mb-2">
              <History size={14} className="text-surface-400 dark:text-surface-500" />
              <span className="text-xs font-medium text-surface-600 dark:text-surface-400">最近打开</span>
            </div>
            <div className="flex flex-wrap gap-2">
              {recentProjects.map(path => (
                <div key={path} className="flex items-center gap-1">
                  <button
                    onClick={() => { setPathInput(path); doDetect(path) }}
                    className="text-xs text-surface-600 hover:text-brand-600 bg-surface-50 hover:bg-brand-50 px-2.5 py-1 rounded-md font-mono transition-colors dark:bg-surface-800 dark:text-surface-300 dark:hover:text-brand-400 dark:hover:bg-brand-900/30"
                  >
                    {path.length > 60 ? '...' + path.slice(-57) : path}
                  </button>
                  <button
                    onClick={() => removeRecent(path)}
                    className="text-surface-300 hover:text-red-500 dark:text-surface-500 dark:hover:text-red-400"
                  >
                    <X size={12} />
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* === 目录树浏览器 Modal === */}
      <Modal open={showBrowser} onClose={() => setShowBrowser(false)}>
        <div
          className="bg-white rounded-xl shadow-modal w-full max-w-3xl flex flex-col dark:bg-surface-900 animate-scale-in"
          style={{ maxHeight: 'calc(100vh - 2rem)' }}
        >
            {/* Header */}
            <div className="flex items-center justify-between px-5 py-3 border-b border-surface-200 flex-shrink-0 dark:border-surface-800">
              <div className="flex items-center gap-2">
                <FolderOpen size={18} className="text-brand-600 dark:text-brand-400" />
                <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">选择项目目录</h3>
              </div>
              <button
                onClick={() => setShowBrowser(false)}
                className="text-surface-400 hover:text-surface-600 dark:text-surface-500 dark:hover:text-surface-300"
              >
                <X size={18} />
              </button>
            </div>

            {/* 驱动器切换器 */}
            {availableDrives.length > 0 && (
              <div className="px-5 py-2.5 border-b border-surface-100 flex items-center gap-2 flex-shrink-0 dark:border-surface-800">
                <HardDrive size={14} className="text-surface-400 dark:text-surface-500" />
                <span className="text-xs text-surface-500 dark:text-surface-400">磁盘:</span>
                {availableDrives.map(drive => {
                  const letter = extractDriveLetter(drive.path)
                  const active = browserDrive === letter
                  return (
                    <button
                      key={drive.path}
                      onClick={() => switchDrive(letter)}
                      className={clsx(
                        'text-xs px-3 py-1 rounded font-mono font-medium transition-colors',
                        active
                          ? 'bg-brand-600 text-white'
                          : 'bg-surface-100 text-surface-600 hover:bg-surface-200 dark:bg-surface-800 dark:text-surface-400 dark:hover:bg-surface-600'
                      )}
                    >
                      {drive.name}
                    </button>
                  )
                })}
              </div>
            )}

            {/* 快捷跳转 */}
            {commonPaths.length > 0 && (
              <div className="px-5 py-2 border-b border-surface-100 flex items-center gap-2 overflow-x-auto bg-surface-50/50 flex-shrink-0 dark:border-surface-800 dark:bg-surface-800/30">
                <span className="text-xs text-surface-400 flex-shrink-0 dark:text-surface-500">快捷:</span>
                {commonPaths.map(cp => (
                  <button
                    key={cp.path}
                    onClick={() => browseTo(cp.path)}
                    className="text-xs text-brand-600 hover:text-brand-700 bg-white px-2 py-1 rounded border border-surface-200 hover:border-brand-300 flex-shrink-0 transition-colors dark:bg-surface-800 dark:text-brand-400 dark:border-surface-700 dark:hover:border-brand-500"
                  >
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
                  <button
                    onClick={() => browseTo(seg.path)}
                    className="text-xs text-brand-600 hover:text-brand-700 font-mono hover:underline dark:text-brand-400 dark:hover:text-brand-300"
                  >
                    {seg.name}
                  </button>
                </div>
              ))}
              {breadcrumb.length === 0 && browserPath && (
                <span className="text-xs text-surface-600 font-mono dark:text-surface-300">{browserPath}</span>
              )}
              {breadcrumb.length === 0 && !browserPath && !browserLoading && (
                <span className="text-xs text-surface-400 dark:text-surface-500">请选择磁盘或快捷目录</span>
              )}
            </div>

            {/* Action bar */}
            <div className="px-5 py-2.5 border-b border-surface-100 flex items-center gap-2 flex-shrink-0 dark:border-surface-800">
              <button
                onClick={() => browserParent && browseTo(browserParent)}
                disabled={!browserParent || browserLoading}
                className="btn btn-sm btn-secondary"
              >
                <ArrowUp size={14} />
                上一级
              </button>
              <button
                onClick={() => handleSelectFromBrowser(browserPath)}
                disabled={!browserPath}
                className="btn btn-sm btn-primary"
              >
                <Check size={14} />
                选择此目录
              </button>
              {hasManifest && (
                <span className="text-xs text-green-600 flex items-center gap-1 ml-2 dark:text-green-400">
                  <Check size={12} />
                  检测到项目文件
                </span>
              )}
            </div>

            {/* File list (唯一可滚动区域) */}
            <div className="flex-1 overflow-y-auto px-3 py-2 min-h-0">
              {browserLoading ? (
                <div className="flex items-center justify-center py-12">
                  <Loader2 size={24} className="text-brand-500 animate-spin" />
                </div>
              ) : browserError ? (
                <div className="text-center py-12">
                  <AlertCircle size={32} className="text-red-400 mx-auto mb-2" />
                  <p className="text-sm text-red-600 dark:text-red-400">{browserError}</p>
                </div>
              ) : browserEntries.length === 0 ? (
                <div className="text-center py-12">
                  <Folder size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
                  <p className="text-sm text-surface-400 dark:text-surface-500">
                    {browserPath ? '此目录为空' : '请选择一个磁盘或快捷目录开始浏览'}
                  </p>
                </div>
              ) : (
                <div className="space-y-1">
                  {browserEntries.map(entry => {
                    const isManifest = ['package.json', 'pom.xml', 'go.mod', 'Cargo.toml'].includes(entry.name)
                    return (
                      <div
                        key={entry.path}
                        onClick={() => entry.isDir && browseTo(entry.path)}
                        className={clsx(
                          'flex items-center gap-3 px-3 py-2 rounded-lg transition-colors group',
                          entry.isDir && 'hover:bg-brand-50 cursor-pointer dark:hover:bg-brand-900/20',
                          !entry.isDir && 'cursor-default'
                        )}
                      >
                        {entry.isDir ? (
                          <Folder size={16} className="text-amber-500 flex-shrink-0" />
                        ) : (
                          <FileText size={16} className="text-surface-400 flex-shrink-0 dark:text-surface-500" />
                        )}
                        <div className="flex-1 min-w-0">
                          <div className="flex items-center gap-2">
                            <span className={clsx(
                              'text-sm truncate',
                              isManifest ? 'text-green-600 font-medium dark:text-green-400' : 'text-surface-700 dark:text-surface-300'
                            )}>
                              {entry.name}
                            </span>
                            {isManifest && (
                              <span className="badge badge-success text-[10px]">项目</span>
                            )}
                          </div>
                        </div>
                        {entry.isDir && (
                          <ChevronRight size={14} className="text-surface-300 group-hover:text-brand-500 flex-shrink-0 dark:text-surface-600" />
                        )}
                      </div>
                    )
                  })}
                </div>
              )}
            </div>

            {/* Footer */}
            <div className="px-5 py-2.5 border-t border-surface-100 bg-surface-50 rounded-b-xl flex items-center justify-between flex-shrink-0 dark:border-surface-800 dark:bg-surface-800/30">
              <span className="text-xs text-surface-500 font-mono truncate max-w-md dark:text-surface-400">{browserPath || '未选择目录'}</span>
              <span className="text-xs text-surface-400 dark:text-surface-500">
                {browserEntries.filter(e => e.isDir).length} 个文件夹
              </span>
            </div>
          </div>
      </Modal>

      {/* No project loaded */}
      {!project && !detecting && (
        <div className="card p-12 text-center">
          <div className="w-16 h-16 rounded-2xl bg-surface-50 flex items-center justify-center mx-auto mb-4 dark:bg-surface-800">
            <FolderOpen size={32} className="text-surface-300 dark:text-surface-600" />
          </div>
          <h3 className="text-base font-medium text-surface-700 mb-2 dark:text-surface-300">尚未打开项目</h3>
          <p className="text-sm text-surface-400 dark:text-surface-500">
            点击上方「选择本地项目目录」开始
          </p>
        </div>
      )}

      {/* Project info */}
      {project && (
        <>
          <div className="card p-6">
            <div className="flex items-center justify-between mb-4">
              <div>
                <h2 className="text-base font-semibold text-surface-900 dark:text-surface-100">{project.name}</h2>
                <p className="text-xs text-surface-400 mt-0.5 font-mono dark:text-surface-500">{project.path}</p>
              </div>
              <Link to="/scanner" className="btn btn-primary">
                <Zap size={16} />
                开始扫描
              </Link>
            </div>
            <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
              {infoCards.map(card => (
                <div key={card.label} className="p-4 rounded-lg bg-surface-50 dark:bg-surface-800">
                  <div className="flex items-center gap-2 mb-2">
                    <div className={clsx('w-7 h-7 rounded-lg flex items-center justify-center', card.bg)}>
                      <card.icon size={14} className={card.color} />
                    </div>
                    <span className="text-xs text-surface-500 dark:text-surface-400">{card.label}</span>
                  </div>
                  <div className="text-sm font-semibold text-surface-900 truncate dark:text-surface-100">
                    {card.value}
                  </div>
                </div>
              ))}
            </div>
          </div>

          {/* Scan history */}
          <div className="card p-6">
            <div className="flex items-center gap-2 mb-4">
              <History size={18} className="text-surface-400 dark:text-surface-500" />
              <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">扫描历史</h2>
            </div>
            {history.length === 0 ? (
              <div className="py-8 text-center">
                <Clock size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
                <p className="text-sm text-surface-400 dark:text-surface-500">该项目暂无扫描记录</p>
                <Link to="/scanner" className="btn btn-sm btn-primary mt-3">
                  开始首次扫描
                </Link>
              </div>
            ) : (
              <div className="space-y-2">
                {history.map(item => (
                  <div
                    key={item.id}
                    onClick={() => handleViewHistory(item.id)}
                    className="flex items-center justify-between p-3 rounded-lg hover:bg-surface-50 transition-colors group cursor-pointer dark:hover:bg-surface-800"
                  >
                    <div className="flex items-center gap-3">
                      <div className={clsx(
                        'w-10 h-10 rounded-lg flex items-center justify-center text-sm font-bold',
                        GRADE_COLORS[item.grade]
                      )}>
                        {item.grade}
                      </div>
                      <div>
                        <div className="text-sm font-medium text-surface-900 dark:text-surface-100">{item.overallScore} 分</div>
                        <div className="text-xs text-surface-400 dark:text-surface-500">
                          {formatTime(item.timestamp)}
                        </div>
                      </div>
                    </div>
                    <div className="flex items-center gap-3">
                      <span className="text-xs text-surface-400 dark:text-surface-500">
                        {item.totalIssues} 个问题 · {(item.duration / 1000).toFixed(1)}s
                      </span>
                      <button
                        onClick={(e) => handleDeleteHistory(e, item.id)}
                        disabled={deletingId === item.id}
                        className="p-1.5 rounded-md text-surface-300 hover:text-red-500 hover:bg-red-50 opacity-0 group-hover:opacity-100 transition-all dark:text-surface-600 dark:hover:text-red-400 dark:hover:bg-red-900/20"
                        title="删除此记录"
                      >
                        {deletingId === item.id
                          ? <Loader2 size={14} className="animate-spin" />
                          : <Trash2 size={14} />
                        }
                      </button>
                      <ChevronRight size={16} className="text-surface-300 group-hover:text-brand-500 dark:text-surface-600" />
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </>
      )}
    </div>
  )
}
