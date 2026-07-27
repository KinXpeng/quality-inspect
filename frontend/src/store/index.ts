import { create } from 'zustand'
import type {
  ProjectInfo, CheckRule, ScanResult, ScanIssue,
  QualityReport, CheckProfile, ScanHistory,
  RuleDocument, ImprovementItem,
} from '../types'
import * as api from '../services/api'

interface AppState {
  // 当前项目
  project: ProjectInfo | null
  setProject: (p: ProjectInfo | null) => void

  // 规则
  builtinRules: CheckRule[]
  customRules: CheckRule[]
  ruleDocuments: RuleDocument[]
  loadBuiltinRules: () => Promise<void>
  loadMdRules: () => Promise<void>
  addMdRules: (rules: CheckRule[], doc: RuleDocument) => void
  deleteCustomRule: (id: string) => Promise<void>
  toggleRule: (ruleId: string) => void
  allRules: () => CheckRule[]
  enabledRules: () => CheckRule[]

  // 扫描
  scanResult: ScanResult | null
  isScanning: boolean
  scanError: string
  scan: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  scanAI: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  setScanError: (msg: string) => void
  clearScanError: () => void

  // 结果
  selectedIssue: ScanIssue | null
  setSelectedIssue: (issue: ScanIssue | null) => void

  // 质量分析
  qualityReport: QualityReport | null
  improvements: ImprovementItem[]
  loadQualityReport: (scanId: string) => Promise<void>

  // 检查方案
  profiles: CheckProfile[]
  loadProfiles: () => Promise<void>
  saveProfile: (profile: CheckProfile) => Promise<void>
  deleteProfile: (id: string) => Promise<void>

  // 历史
  history: ScanHistory[]
  allScanRecords: ScanHistory[]
  loadHistory: (projectPath: string) => Promise<void>
  loadAllScanRecords: () => Promise<void>
  deleteScanRecord: (scanId: string) => Promise<void>
  loadScanRecord: (scanId: string) => Promise<void>

  // UI
  sidebarOpen: boolean
  toggleSidebar: () => void
  theme: 'light' | 'dark' | 'system'
  darkMode: boolean
  setTheme: (t: 'light' | 'dark' | 'system') => void
  toggleDarkMode: () => void
  initTheme: () => void
  backendOnline: boolean
  checkBackend: () => Promise<void>
  // 扫描进度日志
  scanLogs: Array<{ time: number; level: 'info' | 'phase' | 'success' | 'warn'; text: string }>
  scanProgress: { current: number; total: number; phase: string } | null
  appendScanLog: (level: 'info' | 'phase' | 'success' | 'warn', text: string) => void
  setScanProgress: (p: { current: number; total: number; phase: string } | null) => void
  clearScanLogs: () => void
}

/* ---- 主题辅助 ---- */
function resolveDark(theme: 'light' | 'dark' | 'system'): boolean {
  if (theme === 'dark') return true
  if (theme === 'light') return false
  return window.matchMedia('(prefers-color-scheme: dark)').matches
}

function applyDarkClass(isDark: boolean, animate = false) {
  if (animate) {
    document.documentElement.classList.add('theme-transition')
    window.setTimeout(() => document.documentElement.classList.remove('theme-transition'), 300)
  }
  document.documentElement.classList.toggle('dark', isDark)
}

const THEME_KEY = 'quality-inspect-theme'

function readStoredTheme(): 'light' | 'dark' | 'system' {
  const raw = localStorage.getItem(THEME_KEY)
  if (raw === 'light' || raw === 'dark' || raw === 'system') return raw
  return 'system'
}

export const useStore = create<AppState>((set, get) => ({
  project: null,
  setProject: (project) => {
    const prev = get().project
    // 切换项目时清理上一个项目的扫描结果
    if (project && (!prev || prev.path !== project.path)) {
      set({ project, scanResult: null, qualityReport: null, improvements: [], selectedIssue: null })
      return
    }
    // 清除当前项目（设为 null）时也清空所有相关数据
    if (project === null) {
      set({ project: null, scanResult: null, qualityReport: null, improvements: [], selectedIssue: null, history: [] })
      return
    }
    set({ project })
  },

  builtinRules: [],
  customRules: [],
  ruleDocuments: [],
  loadBuiltinRules: async () => {
    try {
      const rules = await api.getBuiltinRules()
      set({ builtinRules: rules })
    } catch (err) {
      console.error('[Quality Inspect] Failed to load builtin rules:', err)
      // 后端未连接时不留空数组，避免按钮被禁用
    }
  },
  loadMdRules: async () => {
    // 从后端加载已持久化的自定义规则
    try {
      const rules = await api.getCustomRules()
      // 按 sourceDoc 分组为 RuleDocument
      const docMap = new Map<string, RuleDocument>()
      for (const rule of rules) {
        const docName = rule.sourceDoc || '未命名文档'
        if (!docMap.has(docName)) {
          docMap.set(docName, {
            id: `doc-${docName}`,
            name: docName,
            content: '',
            rules: [],
            parsedAt: new Date().toISOString(),
            version: 1,
          })
        }
        docMap.get(docName)!.rules.push(rule)
      }
      set({
        customRules: rules,
        ruleDocuments: Array.from(docMap.values()),
      })
    } catch {
      // 后端未连接时保持空数组
    }
  },
  addMdRules: (rules, doc) => {
    // 规则已由后端持久化存储，前端只需更新状态
    const docs = [...get().ruleDocuments, doc]
    set({
      ruleDocuments: docs,
      customRules: [...get().customRules, ...rules],
    })
  },
  deleteCustomRule: async (id: string) => {
    try {
      await api.deleteCustomRule(id)
      const customRules = get().customRules.filter(r => r.id !== id)
      const ruleDocuments = get().ruleDocuments.map(d => ({
        ...d,
        rules: d.rules.filter(r => r.id !== id),
      })).filter(d => d.rules.length > 0)
      set({ customRules, ruleDocuments })
    } catch (err) {
      console.error('[Quality Inspect] Failed to delete custom rule:', err)
    }
  },
  toggleRule: (ruleId) => {
    const update = (rules: CheckRule[]) =>
      rules.map(r => r.id === ruleId ? { ...r, enabled: !r.enabled } : r)
    set({
      builtinRules: update(get().builtinRules),
      customRules: update(get().customRules),
    })
  },
  allRules: () => [...get().builtinRules, ...get().customRules],
  enabledRules: () => {
    return [...get().builtinRules, ...get().customRules].filter(r => r.enabled)
  },

  scanResult: null,
  isScanning: false,
  scanError: '',
  scan: async (projectPath, ruleIds, profileId) => {
    set({ isScanning: true, scanResult: null, scanError: '' })
    try {
      // 自定义规则已存储在后端，只需传 ruleIds 即可
      const result = await api.scanProject({ projectPath, ruleIds, profileId })
      set({ scanResult: result, isScanning: false })
    } catch (err) {
      const msg = err instanceof Error ? err.message : '扫描失败，请检查项目路径和后端服务是否正常运行'
      console.error('[Quality Inspect] Scan failed:', msg)
      set({ isScanning: false, scanError: msg })
    }
  },
  scanAI: async (projectPath, ruleIds, profileId) => {
    set({ isScanning: true, scanResult: null, scanError: '' })
    try {
      const result = await api.scanProjectAI({ projectPath, ruleIds, profileId })
      set({ scanResult: result, isScanning: false })
    } catch (err) {
      const msg = err instanceof Error ? err.message : 'AI 扫描失败，请检查 AI 配置是否正确'
      console.error('[Quality Inspect] AI scan failed:', msg)
      set({ isScanning: false, scanError: msg })
    }
  },
  clearScanError: () => set({ scanError: '' }),
  setScanError: (msg: string) => set({ scanError: msg }),

  selectedIssue: null,
  setSelectedIssue: (issue) => set({ selectedIssue: issue }),

  qualityReport: null,
  improvements: [],
  loadQualityReport: async (scanId) => {
    try {
      const [report, improvements] = await Promise.all([
        api.getQualityReport(scanId),
        api.getImprovements(scanId),
      ])
      set({ qualityReport: report, improvements })
    } catch {
      // ignore
    }
  },

  profiles: [],
  loadProfiles: async () => {
    try {
      const profiles = await api.getCheckProfiles()
      set({ profiles })
    } catch {
      const stored = localStorage.getItem('quality-inspect-profiles')
      if (stored) set({ profiles: JSON.parse(stored) })
    }
  },
  saveProfile: async (profile) => {
    const profiles = [...get().profiles.filter(p => p.id !== profile.id), profile]
    set({ profiles })
    localStorage.setItem('quality-inspect-profiles', JSON.stringify(profiles))
    try { await api.saveCheckProfile(profile) } catch { /* ignore */ }
  },
  deleteProfile: async (id) => {
    const profiles = get().profiles.filter(p => p.id !== id)
    set({ profiles })
    localStorage.setItem('quality-inspect-profiles', JSON.stringify(profiles))
    try { await api.deleteCheckProfile(id) } catch { /* ignore */ }
  },

  history: [],
  allScanRecords: [],
  loadHistory: async (projectPath) => {
    try {
      const history = await api.getScanHistory(projectPath)
      set({ history })
    } catch { /* ignore */ }
  },
  loadAllScanRecords: async () => {
    try {
      const records = await api.getAllScanRecords()
      set({ allScanRecords: records })
    } catch { /* ignore */ }
  },
  deleteScanRecord: async (scanId) => {
    try {
      await api.deleteScanRecord(scanId)
      const projectPath = get().project?.path || '/'
      // 重新加载历史列表
      const history = await api.getScanHistory(projectPath)
      set({ history })
      // 同时刷新全量记录列表
      try {
        const allRecords = await api.getAllScanRecords()
        set({ allScanRecords: allRecords })
      } catch { /* ignore */ }
      // 如果删除的是当前正在查看的结果，清理
      if (get().scanResult?.id === scanId) {
        set({ scanResult: null, qualityReport: null, improvements: [] })
      }
    } catch (err) {
      console.error('[Quality Inspect] Failed to delete scan record:', err)
    }
  },
  loadScanRecord: async (scanId) => {
    try {
      const result = await api.getScanRecord(scanId)
      set({ scanResult: result })
      // 同时加载质量报告
      await get().loadQualityReport(scanId)
    } catch (err) {
      console.error('[Quality Inspect] Failed to load scan record:', err)
    }
  },

  sidebarOpen: true,
  toggleSidebar: () => set(s => ({ sidebarOpen: !s.sidebarOpen })),
  theme: readStoredTheme(),
  darkMode: resolveDark(readStoredTheme()),
  setTheme: (t) => {
    localStorage.setItem(THEME_KEY, t)
    const isDark = resolveDark(t)
    applyDarkClass(isDark, true)
    set({ theme: t, darkMode: isDark })
  },
  toggleDarkMode: () => {
    const next = !get().darkMode
    const t = next ? 'dark' : 'light'
    localStorage.setItem(THEME_KEY, t)
    applyDarkClass(next, true)
    set({ theme: t, darkMode: next })
  },
  initTheme: () => {
    const t = readStoredTheme()
    const isDark = resolveDark(t)
    applyDarkClass(isDark)
    set({ theme: t, darkMode: isDark })
    // 跟随系统主题变化
    if (t === 'system') {
      const mq = window.matchMedia('(prefers-color-scheme: dark)')
      mq.addEventListener('change', (e) => {
        applyDarkClass(e.matches, true)
        set({ darkMode: e.matches })
      })
    }
  },
  backendOnline: false,
  checkBackend: async () => {
    // 如果在 Electron 环境中，先获取后端实际端口（可能因 9527 被占用而变化）
    const electronAPI = (typeof window !== 'undefined' ? (window as any).electronAPI : null)
    if (electronAPI?.getBackendPort) {
      try {
        const port = await electronAPI.getBackendPort()
        if (port && typeof port === 'number') {
          (window as any).__BACKEND_PORT__ = port
          // 端口变化后刷新 api.ts 的 BASE_URL 缓存
          api.refreshApiBaseUrl()
        }
      } catch (e) {
        console.warn('[Quality Inspect] Failed to get backend port from electron:', e)
      }
    }

    try {
      await api.getBuiltinRules()
      set({ backendOnline: true })
    } catch {
      set({ backendOnline: false })
    }
  },

  // 扫描进度日志
  scanLogs: [],
  scanProgress: null,
  appendScanLog: (level, text) => {
    const entry = { time: Date.now(), level, text }
    set(s => ({ scanLogs: [...s.scanLogs.slice(-200), entry] }))
  },
  setScanProgress: (p) => set({ scanProgress: p }),
  clearScanLogs: () => set({ scanLogs: [], scanProgress: null }),
}))
