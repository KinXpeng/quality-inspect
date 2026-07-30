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

/** 获取后端 API 基础地址（缓存的 /api 根路径） */
export function BASE_URL(): string {
  if (cachedBaseUrl === null) {
    cachedBaseUrl = getBaseUrl()
  }
  return cachedBaseUrl
}

/** 清除缓存的 baseUrl，Electron 下端口变化后需调用以重新探测 */
export function refreshApiBaseUrl() {
  cachedBaseUrl = null
}

/** 请求取消异常，当用户通过 AbortController 中止 fetch 时抛出 */
export class CancelError extends Error {
  constructor(msg: string) {
    super(msg)
    this.name = 'CancelError'
  }
}

/**
 * 统一的通用请求函数，封装 fetch 调用。
 * 自动拼接 BASE_URL、设置 JSON Content-Type、处理异常和业务错误。
 * 支持通过 signal 参数取消请求，也支持通过 timeoutMs 设置超时。
 */
export async function request<T>(path: string, options?: RequestInit & { signal?: AbortSignal; timeoutMs?: number }): Promise<T> {
  const { timeoutMs, ...fetchOptions } = options || {}

  // 如果有 timeoutMs，通过 AbortSignal.timeout 实现超时
  let signal = fetchOptions.signal
  if (timeoutMs && timeoutMs > 0) {
    const timeoutSignal = AbortSignal.timeout(timeoutMs)
    signal = signal ? AbortSignal.any([signal, timeoutSignal]) : timeoutSignal
  }

  const res = await fetch(`${BASE_URL()}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...fetchOptions,
    signal,
  }).catch(err => {
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new CancelError(timeoutMs && timeoutMs > 0 ? '请求超时' : '已取消')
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
