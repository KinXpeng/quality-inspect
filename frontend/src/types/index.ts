// ============================================================
// 共享类型定义 — 前后端数据契约
// ============================================================

// ---- AI 配置 ----

export interface AIConfig {
  /**
   * 供应商标识：可以是预设的 openai/deepseek/glm，也可以是任意自定义名称
   * （如 "ollama-local"、"anthropic-prod"、"qwen-turbo" 等）
   * 该名称作为 ai_provider_configs 表的主键，存储用户的所有配置
   */
  provider: string
  endpoint: string
  apiKey: string
  model: string
  /** endpoint 是否是完整 API 路径（含 /v1/chat/completions 或 /v1/messages 等），
   *  勾上后系统不再追加任何路径 */
  useFullPath?: boolean
  /** AI 深度审查最多处理的文件数，默认 100，必须 >= 1 */
  maxDeepFiles?: number
  /** 是否启用 AI 单文件超时，默认关闭 */
  timeoutEnabled?: boolean
  /** AI 单文件超时秒数，开启后默认 60，范围 10-600 */
  timeoutSeconds?: number
}

// ---- 检查规则 ----

export type Severity = 'error' | 'warning' | 'info' | 'hint'

export interface CheckRule {
  id: string
  name: string
  category: RuleCategory
  severity: Severity
  description: string
  /** 适用文件 glob 模式 */
  files: string[]
  /** 正则或 AST 模式 */
  pattern: string
  /** 错误消息模板 */
  message: string
  /** 修复建议（可选） */
  suggestion?: string
  /** 错误示例（可选） */
  badExample?: string
  /** 正确示例（可选） */
  goodExample?: string
  enabled: boolean
  /** 规则来源：builtin | custom-md */
  source: 'builtin' | 'custom-md'
  /** MD 规则文档名（仅 source=custom-md） */
  sourceDoc?: string
}

export type RuleCategory =
  | 'html-semantic'
  | 'html-a11y'
  | 'html-seo'
  | 'css-style'
  | 'css-performance'
  | 'css-responsive'
  | 'js-ts'
  | 'react'
  | 'vue'
  | 'engineering'
  | 'security'
  | 'quality'

export const RULE_CATEGORY_LABELS: Record<RuleCategory, string> = {
  'html-semantic': 'HTML 语义化',
  'html-a11y': '可访问性',
  'html-seo': 'SEO 基础',
  'css-style': 'CSS 规范',
  'css-performance': 'CSS 性能',
  'css-responsive': '响应式',
  'js-ts': 'JS/TS 规范',
  'react': 'React 专项',
  'vue': 'Vue 专项',
  'engineering': '工程化',
  'security': '安全',
  'quality': '质量',
}

// ---- 扫描结果 ----

export interface ScanIssue {
  id: string
  ruleId: string
  ruleName: string
  category: RuleCategory
  severity: Severity
  file: string
  line: number
  column: number
  message: string
  snippet: string
  suggestion?: string
}

// ---- 项目信息 ----

export interface ProjectInfo {
  name: string
  path: string
  framework: 'react' | 'vue' | 'angular' | 'svelte' | 'miniprogram' | 'unknown'
  languages: string[]
  buildTool: string
  totalFiles: number
  scannedFiles: number
}

// ---- 扫描结果 ----

export interface ScanResult {
  id: string
  projectPath: string
  timestamp: string
  duration: number
  totalFiles: number
  scannedFiles: number
  appliedRules: number
  issues: ScanIssue[]
  fileReports: FileReport[]
  summary: IssueSummary
  aiStatus?: string  // "success" | "partial" | "unavailable"
  aiFiles?: number   // AI 实际审查的文件数
  aiFailed?: number  // AI 审查失败的文件数
}

export interface FileReport {
  path: string
  rulesApplied: number
  issuesFound: number
  bySeverity: Partial<Record<Severity, number>>
  skippedRules: string[]
  error?: string
}

export interface IssueSummary {
  total: number
  bySeverity: Record<Severity, number>
  byCategory: Record<string, number>
}

// ---- 质量分析 ----

export type QualityGrade = 'S' | 'A' | 'B' | 'C' | 'D'

export interface QualityDimension {
  name: string
  score: number
  weight: number
  details: string
}

export interface QualityReport {
  overallScore: number
  grade: QualityGrade
  dimensions: QualityDimension[]
  techDebtHours: number
  previousScore?: number
  scoreChange?: number
}

// ---- 检查方案 ----

export interface CheckProfile {
  id: string
  name: string
  description: string
  ruleIds: string[]
  categoryFilter: RuleCategory[]
  severityFilter: Severity[]
  /** 自定义规则应用方式：all=全部 / none=不应用 / specific=仅指定 ID */
  includeCustomRules: 'all' | 'none' | 'specific'
  /** 当 includeCustomRules=specific 时生效，指定要应用的自定义规则 ID */
  customRuleIds: string[]
  createdAt: string
}

// ---- MD 规则文档 ----

export interface RuleDocument {
  id: string
  name: string
  content: string
  rules: CheckRule[]
  parsedAt: string
  version: number
}

// ---- 改进建议 ----

export interface ImprovementItem {
  id: string
  priority: 'immediate' | 'this-week' | 'this-iteration'
  title: string
  description: string
  effort: 'low' | 'medium' | 'high'
  impact: 'low' | 'medium' | 'high'
  affectedFiles: number
  quickWin: boolean
}

// ---- API 请求/响应 ----

export interface ScanRequest {
  projectPath: string
  fileFilter?: string[]
  ruleIds?: string[]
  profileId?: string
}

export interface ParseMdRulesRequest {
  content: string
  name: string
}

export interface ParseMdRulesResponse {
  success: boolean
  rules: CheckRule[]
  errors: string[]
  heuristic?: boolean // true if rules were generated locally because AI returned nothing usable
}

// ---- 历史记录 ----

export interface ScanHistory {
  id: string
  projectPath: string
  projectName?: string
  timestamp: string
  duration: number
  totalIssues: number
  overallScore: number
  grade: QualityGrade
  aiStatus?: string
  appliedRules?: number
}
