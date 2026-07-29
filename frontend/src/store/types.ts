// Store 类型定义 — 由 index.ts 作为 & 组合，供各切片类型引用
import type {
  ProjectInfo, CheckRule, ScanResult, ScanIssue,
  QualityReport, CheckProfile, ScanHistory,
  RuleDocument, ImprovementItem,
} from '../types'

export interface AppState {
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

  // UI / 主题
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
