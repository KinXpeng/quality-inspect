// API 服务层 — 基础请求设施
// 被所有业务模块内部引用，不直接对外暴露

/**
 * 动态计算 API base URL：
 * - 开发环境（vite dev server）：相对路径 /api，由 vite proxy 转发到 9527
 * - Electron 生产环境：从 electronAPI 读取后端实际端口（可能因 9527 被占用而变化）
 */
function getBaseUrl(): string {
  const inElectron = typeof window !== 'undefined' && (window as any).electronAPI?.getBackendPort
  if (inElectron) {
    const cached = (window as any).__BACKEND_PORT__
    if (cached && typeof cached === 'number') {
      return `http://127.0.0.1:${cached}/api`
    }
    return `http://127.0.0.1:9527/api`
  }
  return '/api'
}

let cachedBaseUrl: string | null = null
export function BASE_URL(): string {
  if (cachedBaseUrl === null) {
    cachedBaseUrl = getBaseUrl()
  }
  return cachedBaseUrl
}

/** 允许在 electron 端口变化时刷新缓存 */
export function refreshApiBaseUrl() {
  cachedBaseUrl = null
}

/** CancelError is thrown when the user aborts a fetch via AbortController. */
export class CancelError extends Error {
  constructor(msg: string) {
    super(msg)
    this.name = 'CancelError'
  }
}

export async function request<T>(path: string, options?: RequestInit & { signal?: AbortSignal }): Promise<T> {
  const res = await fetch(`${BASE_URL()}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  }).catch(err => {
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
