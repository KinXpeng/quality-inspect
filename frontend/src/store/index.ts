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
  toggleRule: (ruleId: string) => void
  allRules: () => CheckRule[]
  enabledRules: () => CheckRule[]

  // 扫描
  scanResult: ScanResult | null
  isScanning: boolean
  scanError: string
  scan: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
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
  loadHistory: (projectPath: string) => Promise<void>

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

const THEME_KEY = 'qcheck-theme'

function readStoredTheme(): 'light' | 'dark' | 'system' {
  const raw = localStorage.getItem(THEME_KEY)
  if (raw === 'light' || raw === 'dark' || raw === 'system') return raw
  return 'system'
}

export const useStore = create<AppState>((set, get) => ({
  project: null,
  setProject: (project) => set({ project }),

  builtinRules: [],
  customRules: [],
  ruleDocuments: [],
  loadBuiltinRules: async () => {
    try {
      const rules = await api.getBuiltinRules()
      set({ builtinRules: rules })
    } catch (err) {
      console.error('[QCheck] Failed to load builtin rules:', err)
      // 后端未连接时不留空数组，避免按钮被禁用
    }
  },
  loadMdRules: async () => {
    // 从本地存储加载 MD 规则
    const stored = localStorage.getItem('qcheck-rule-docs')
    if (stored) {
      const docs: RuleDocument[] = JSON.parse(stored)
      const rules = docs.flatMap(d => d.rules)
      set({ ruleDocuments: docs, customRules: rules })
    }
  },
  addMdRules: (rules, doc) => {
    const docs = [...get().ruleDocuments, doc]
    localStorage.setItem('qcheck-rule-docs', JSON.stringify(docs))
    set({
      ruleDocuments: docs,
      customRules: [...get().customRules, ...rules],
    })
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
      const result = await api.scanProject({ projectPath, ruleIds, profileId })
      set({ scanResult: result, isScanning: false })
    } catch (err) {
      const msg = err instanceof Error ? err.message : '扫描失败，请检查项目路径和后端服务是否正常运行'
      console.error('[QCheck] Scan failed:', msg)
      set({ isScanning: false, scanError: msg })
    }
  },
  clearScanError: () => set({ scanError: '' }),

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
      const stored = localStorage.getItem('qcheck-profiles')
      if (stored) set({ profiles: JSON.parse(stored) })
    }
  },
  saveProfile: async (profile) => {
    const profiles = [...get().profiles.filter(p => p.id !== profile.id), profile]
    set({ profiles })
    localStorage.setItem('qcheck-profiles', JSON.stringify(profiles))
    try { await api.saveCheckProfile(profile) } catch { /* ignore */ }
  },
  deleteProfile: async (id) => {
    const profiles = get().profiles.filter(p => p.id !== id)
    set({ profiles })
    localStorage.setItem('qcheck-profiles', JSON.stringify(profiles))
    try { await api.deleteCheckProfile(id) } catch { /* ignore */ }
  },

  history: [],
  loadHistory: async (projectPath) => {
    try {
      const history = await api.getScanHistory(projectPath)
      set({ history })
    } catch { /* ignore */ }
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
    try {
      await api.getBuiltinRules()
      set({ backendOnline: true })
    } catch {
      set({ backendOnline: false })
    }
  },
}))
