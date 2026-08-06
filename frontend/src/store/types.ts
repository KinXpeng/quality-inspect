// Store 完整类型定义 — 所有切片的合并接口，供 index.ts 组合和各切片类型引用
import type {
  ProjectInfo, CheckRule, ScanResult, ScanIssue,
  QualityReport, CheckProfile, ScanHistory,
  RuleDocument, ImprovementItem,
} from '../types'

/** 全局应用状态接口，由 8 个 Zustand 切片组合而成 */
export interface AppState {
  // ========== 项目 ==========
  /** 当前选中的项目信息 */
  project: ProjectInfo | null
  /** 设置当前项目，切换项目时自动清空扫描结果和相关数据 */
  setProject: (p: ProjectInfo | null) => void

  // ========== 规则 ==========
  /** 内置的预定义检查规则 */
  builtinRules: CheckRule[]
  /** 用户自定义检查规则 */
  customRules: CheckRule[]
  /** 规则文档列表（从 Markdown 解析） */
  ruleDocuments: RuleDocument[]
  /** 从后端加载内置规则 */
  loadBuiltinRules: () => Promise<void>
  /** 从后端加载自定义规则和文档 */
  loadMdRules: () => Promise<void>
  /** 添加从 Markdown 解析出的新规则和对应文档 */
  addMdRules: (rules: CheckRule[], doc: RuleDocument) => void
  /** 删除指定 ID 的自定义规则 */
  deleteCustomRule: (id: string) => Promise<void>
  /** 切换规则的启用/禁用状态 */
  toggleRule: (ruleId: string) => void
  /** 获取全部规则（内置 + 自定义） */
  allRules: () => CheckRule[]
  /** 获取当前已启用的规则 */
  enabledRules: () => CheckRule[]

  // ========== 扫描 ==========
  /** 最近一次扫描的完整结果 */
  scanResult: ScanResult | null
  /** 是否正在执行扫描 */
  isScanning: boolean
  /** 扫描错误信息 */
  scanError: string
  /** 执行普通代码质量扫描 */
  scan: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  /** 执行 AI 增强代码质量扫描 */
  scanAI: (projectPath: string, ruleIds?: string[], profileId?: string) => Promise<void>
  /** 取消正在运行的扫描（前端用：调用 /api/scan/cancel，并清空 scanResult） */
  cancelScan: () => Promise<void>
  /** 设置扫描错误消息 */
  setScanError: (msg: string) => void
  /** 清除扫描错误 */
  clearScanError: () => void

  // ========== 结果 ==========
  /** 当前选中的代码问题条目 */
  selectedIssue: ScanIssue | null
  /** 设置选中的代码问题（用于详情面板） */
  setSelectedIssue: (issue: ScanIssue | null) => void

  // ========== 质量分析 ==========
  /** 质量分析报告 */
  qualityReport: QualityReport | null
  /** 改进建议列表 */
  improvements: ImprovementItem[]
  /** 加载指定扫描的质量报告和改进建议 */
  loadQualityReport: (scanId: string) => Promise<void>

  // ========== 检查方案 ==========
  /** 检查方案列表 */
  profiles: CheckProfile[]
  /** 从后端加载检查方案（失败时回退 localStorage） */
  loadProfiles: () => Promise<void>
  /** 保存或更新检查方案 */
  saveProfile: (profile: CheckProfile) => Promise<void>
  /** 删除指定 ID 的检查方案 */
  deleteProfile: (id: string) => Promise<void>

  // ========== 历史 ==========
  /** 当前项目的历史扫描记录 */
  history: ScanHistory[]
  /** 所有项目的全部扫描记录 */
  allScanRecords: ScanHistory[]
  /** 加载指定项目的历史记录 */
  loadHistory: (projectPath: string) => Promise<void>
  /** 加载所有项目的全部扫描记录 */
  loadAllScanRecords: () => Promise<void>
  /** 删除指定扫描 ID 的记录 */
  deleteScanRecord: (scanId: string) => Promise<void>
  /** 加载指定扫描的完整结果到 scanResult */
  loadScanRecord: (scanId: string) => Promise<void>

  // ========== UI / 主题 ==========
  /** 侧边栏展开/收起状态 */
  sidebarOpen: boolean
  /** 切换侧边栏 */
  toggleSidebar: () => void
  /** 主题模式 */
  theme: 'light' | 'dark' | 'system'
  /** 当前是否为暗色模式（根据 theme 和系统偏好计算） */
  darkMode: boolean
  /** 设置主题并持久化到 localStorage */
  setTheme: (t: 'light' | 'dark' | 'system') => void
  /** 切换亮/暗模式 */
  toggleDarkMode: () => void
  /** 初始化主题：读取存储 + 应用样式 + 监听系统变化 */
  initTheme: () => void
  /** 后端是否在线 */
  backendOnline: boolean
  /** 检测后端连通性（Electron 下还会刷新端口缓存） */
  checkBackend: () => Promise<void>
  /** 注册后端端口变化监听；端口变化时自动更新缓存并重新检测（仅在 Electron 下有效） */
  initBackendPortListener: () => () => void

  // ========== 扫描进度日志 ==========
  /** 扫描过程日志（最多保留 200 条） */
  scanLogs: Array<{ time: number; level: 'info' | 'phase' | 'success' | 'warn'; text: string }>
  /** 扫描进度信息 */
  scanProgress: { current: number; total: number; phase: string } | null
  /** 追加一条扫描日志 */
  appendScanLog: (level: 'info' | 'phase' | 'success' | 'warn', text: string) => void
  /** 更新扫描进度 */
  setScanProgress: (p: { current: number; total: number; phase: string } | null) => void
  /** 清空扫描日志和进度 */
  clearScanLogs: () => void
  /** 启动 SSE 日志订阅（由 store.scan/scanAI 调用，组件无需关心） */
  startScanLogStream: () => void
  /** 停止 SSE 日志订阅（由 store.cancelScan/扫描完成/出错时调用） */
  stopScanLogStream: () => void
}
