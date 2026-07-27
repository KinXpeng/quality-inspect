// API 服务层 — 与 Go 后端通信
import type {
  ScanRequest, ScanResult, CheckRule, QualityReport,
  ParseMdRulesRequest, ParseMdRulesResponse, ProjectInfo,
  ScanHistory, ImprovementItem, CheckProfile, AIConfig,
} from '../types'

/**
 * 动态计算 API base URL：
 * - 开发环境（vite dev server）：相对路径 /api，由 vite proxy 转发到 9527
 * - Electron 生产环境：从 electronAPI 读取后端实际端口（可能因 9527 被占用而变化）
 *
 * 在 Electron 环境下，如果后端因为端口占用自动切换了端口，
 * 前端必须用实际端口（而不是 9527）才能访问到后端。
 */
function getBaseUrl(): string {
  // 是否在 Electron 环境中
  const inElectron = typeof window !== 'undefined' && (window as any).electronAPI?.getBackendPort
  if (inElectron) {
    // Electron 环境：使用后端实际端口（异步读取，但 BASE_URL 需要在 request 同步获取）
    // 实际端口由 store 启动时同步获取并缓存到 localStorage / window 上
    const cached = (window as any).__BACKEND_PORT__
    if (cached && typeof cached === 'number') {
      return `http://127.0.0.1:${cached}/api`
    }
    return `http://127.0.0.1:9527/api`
  }
  // 开发环境：使用 vite proxy 转发
  return '/api'
}

// 缓存的 base url，避免每次 request 都重新计算
let cachedBaseUrl: string | null = null
function BASE_URL(): string {
  if (cachedBaseUrl === null) {
    cachedBaseUrl = getBaseUrl()
  }
  return cachedBaseUrl
}

/** 允许在 electron 端口变化时刷新缓存 */
export function refreshApiBaseUrl() {
  cachedBaseUrl = null
}

async function request<T>(path: string, options?: RequestInit & { signal?: AbortSignal }): Promise<T> {
  const res = await fetch(`${BASE_URL()}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  }).catch(err => {
    // 用户主动取消 → 抛出可识别的 CancelError，让上层能区分取消 vs 故障
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new CancelError('已取消')
    }
    throw err
  })
  if (!res.ok) {
    let text = ''
    try {
      const json = await res.clone().json()
      if (json && json.error) {
        text = json.error
      } else {
        text = JSON.stringify(json)
      }
    } catch {
      text = await res.text()
    }
    if (!text || text.trim() === '') {
      text = '服务器未返回详细错误信息，请检查后端日志'
    }
    throw new Error(`API ${res.status}: ${text}`)
  }
  return res.json()
}

/** CancelError is thrown when the user aborts a fetch via AbortController. */
export class CancelError extends Error {
  constructor(msg: string) {
    super(msg)
    this.name = 'CancelError'
  }
}

// ---- 扫描 ----

export async function scanProject(params: ScanRequest): Promise<ScanResult> {
  return request('/scan', { method: 'POST', body: JSON.stringify(params) })
}

// ---- 项目 ----

export async function detectProject(path: string): Promise<ProjectInfo> {
  return request(`/project/detect?path=${encodeURIComponent(path)}`)
}

// ---- 规则 ----

export async function getBuiltinRules(): Promise<CheckRule[]> {
  return request('/rules/builtin')
}

export async function parseMdRules(params: ParseMdRulesRequest, signal?: AbortSignal): Promise<ParseMdRulesResponse> {
  return request('/rules/parse-md', { method: 'POST', body: JSON.stringify(params), signal })
}

export async function optimizeMdRules(params: ParseMdRulesRequest, signal?: AbortSignal): Promise<ParseMdRulesResponse> {
  return request('/rules/optimize-md', { method: 'POST', body: JSON.stringify(params), signal })
}

// 获取后端存储的所有自定义规则
export async function getCustomRules(): Promise<CheckRule[]> {
  return request('/rules/custom')
}

// 删除单条自定义规则
export async function deleteCustomRule(id: string): Promise<void> {
  return request(`/rules/custom/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export async function updateRule(rule: Partial<CheckRule> & { id: string }): Promise<void> {
  return request('/rules/update', { method: 'PUT', body: JSON.stringify(rule) })
}

// 重命名规则组
export async function renameRuleDoc(oldName: string, newName: string): Promise<{ updated: number }> {
  return request('/rules/rename-doc', { method: 'POST', body: JSON.stringify({ oldName, newName }) })
}

// 重置数据库
export async function resetDatabase(): Promise<{ message: string }> {
  return request('/db/reset', { method: 'POST' })
}

// ---- 质量分析 ----

export async function getQualityReport(scanId: string): Promise<QualityReport> {
  return request(`/quality/report?scanId=${scanId}`)
}

// ---- 改进建议 ----

export async function getImprovements(scanId: string): Promise<ImprovementItem[]> {
  return request(`/quality/improvements?scanId=${scanId}`)
}

// ---- 历史 ----

export async function getScanHistory(projectPath: string): Promise<ScanHistory[]> {
  return request(`/history?projectPath=${encodeURIComponent(projectPath)}`)
}

// 获取单次扫描的完整结果（从 DB 加载）
export async function getScanRecord(scanId: string): Promise<ScanResult> {
  return request(`/scan/record?id=${scanId}`)
}

// 删除扫描记录
export async function deleteScanRecord(scanId: string): Promise<void> {
  return request(`/scan/record?id=${scanId}`, { method: 'DELETE' })
}

// 获取所有项目的扫描记录（给仪表盘首页用）
export async function getAllScanRecords(): Promise<ScanHistory[]> {
  return request('/scan/records')
}

// ---- 报告导出 ----

export async function exportReport(scanId: string, format: string): Promise<{ blob: Blob; filename: string }> {
  const url = `${BASE_URL()}/report/export?scanId=${encodeURIComponent(scanId)}&format=${encodeURIComponent(format)}`
  const res = await fetch(url, { method: 'POST' })
  if (!res.ok) {
    let msg = `导出失败 (${res.status})`
    try {
      const json = await res.clone().json()
      if (json?.error) msg = json.error
    } catch {
      const text = await res.text().catch(() => '')
      if (text) msg = text
    }
    throw new Error(msg)
  }
  const blob = await res.blob()
  // 从 Content-Disposition header 获取文件名
  const disposition = res.headers.get('Content-Disposition') || ''
  const match = disposition.match(/filename="?(.+?)"?$/)
  const filename = match ? match[1] : `qcheck-report.${format}`
  return { blob, filename }
}

// ---- 检查方案 ----

export async function getCheckProfiles(): Promise<CheckProfile[]> {
  return request('/profiles')
}

export async function saveCheckProfile(profile: CheckProfile): Promise<void> {
  return request('/profiles', { method: 'POST', body: JSON.stringify(profile) })
}

export async function deleteCheckProfile(id: string): Promise<void> {
  return request(`/profiles/${id}`, { method: 'DELETE' })
}

// ---- 文件系统浏览（后端代理，替代浏览器原生选择器） ----

export interface FsEntry {
  name: string
  path: string
  isDir: boolean
  size?: number
  modTime?: string
}

export interface FsListResponse {
  path: string
  parent: string
  entries: FsEntry[]
}

export async function listDirectory(path: string): Promise<FsListResponse> {
  return request(`/fs/list?path=${encodeURIComponent(path)}`)
}

export async function getCwd(): Promise<string> {
  const r = await request<{ cwd: string }>('/fs/cwd')
  return r.cwd
}

export async function getFsRoots(): Promise<FsEntry[]> {
  const r = await request<{ roots: FsEntry[] }>('/fs/roots')
  return r.roots
}

export async function getCommonPaths(): Promise<FsEntry[]> {
  const r = await request<{ common: FsEntry[] }>('/fs/common')
  return r.common
}

export async function locateDirectory(name: string): Promise<string | null> {
  try {
    const r = await request<{ path: string }>(`/fs/locate?name=${encodeURIComponent(name)}`)
    return r.path
  } catch {
    return null
  }
}

// ---- AI 配置 ----

export async function getAIConfig(): Promise<AIConfig> {
  return request('/config/ai')
}

export async function saveAIConfig(config: AIConfig): Promise<AIConfig> {
  return request('/config/ai', { method: 'POST', body: JSON.stringify(config) })
}

// 获取所有供应商的已保存配置（用于切换供应商时恢复）
export async function getAllProviderConfigs(): Promise<Record<string, AIConfig>> {
  const r = await request<{ providers: Record<string, AIConfig> }>('/config/ai/providers')
  return r.providers || {}
}

// 删除指定供应商的已保存配置
export async function deleteProviderConfig(name: string): Promise<{ message: string; provider: string }> {
  return request<{ message: string; provider: string }>(
    `/config/ai/provider/${encodeURIComponent(name)}`,
    { method: 'DELETE' }
  )
}

export async function testAIConnection(config: AIConfig): Promise<void> {
  return request('/config/ai/test', { method: 'POST', body: JSON.stringify(config) })
}

export async function listAIModels(config: AIConfig): Promise<{ models: string[]; endpoint: string }> {
  return request('/config/ai/models', { method: 'POST', body: JSON.stringify(config) })
}

// ---- 读文件上下文（用于检测结果"查看代码"） ----

export interface CodeLine {
  num: number
  text: string
  focus: boolean
}

export async function readFileContext(
  project: string,
  file: string,
  line: number,
  context = 5
): Promise<{ project: string; file: string; line: number; entries: CodeLine[] }> {
  const q = new URLSearchParams({ project, file, line: String(line), context: String(context) })
  return request(`/fs/read?${q.toString()}`)
}

// ---- AI 扫描 ----

export async function scanProjectAI(params: ScanRequest): Promise<ScanResult> {
  return request('/scan/ai', { method: 'POST', body: JSON.stringify(params) })
}
