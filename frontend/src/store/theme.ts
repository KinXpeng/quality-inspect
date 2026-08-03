// 主题 / UI 切片 — 暗色模式、侧边栏和后端连通性管理
import type { AppState } from './types'
import * as api from '../services/api'

/** 根据主题设置判断当前是否为暗色模式 */
function resolveDark(theme: 'light' | 'dark' | 'system'): boolean {
  if (theme === 'dark') return true
  if (theme === 'light') return false
  return window.matchMedia('(prefers-color-scheme: dark)').matches
}

/** 在 <html> 上切换 dark 类名，可选动画过渡 */
function applyDarkClass(isDark: boolean, animate = false) {
  if (animate) {
    document.documentElement.classList.add('theme-transition')
    window.setTimeout(() => document.documentElement.classList.remove('theme-transition'), 300)
  }
  document.documentElement.classList.toggle('dark', isDark)
}

/** localStorage 主题存储键 */
const THEME_KEY = 'quality-inspect-theme'

/** 从 localStorage 读取已保存的主题，无效值回退 system */
function readStoredTheme(): 'light' | 'dark' | 'system' {
  const raw = localStorage.getItem(THEME_KEY)
  if (raw === 'light' || raw === 'dark' || raw === 'system') return raw
  return 'system'
}

/** 后端端口探测范围（与 Go 后端 findAvailablePort 保持一致：9527 ~ 9527+19） */
const PORT_PROBE_START = 9527
const PORT_PROBE_RANGE = 20

/** 获取 electronAPI（浏览器环境下为 null） */
function getElectronAPI(): any {
  return typeof window !== 'undefined' ? (window as any).electronAPI : null
}

/** 写入后端端口缓存并刷新 API baseUrl（清理 BASE_URL 缓存） */
function setBackendPort(port: number) {
  (window as any).__BACKEND_PORT__ = port
  api.refreshApiBaseUrl()
}

/**
 * 探测后端可用端口：
 * 1. 优先用 Electron IPC 提供的实际端口（`getBackendPort`）
 * 2. 若没有 Electron IPC，则按 9527~9546 顺序探测哪个端口能响应 /api/rules/builtin
 * 返回探测到的端口，失败返回 null。
 */
async function probeBackendPort(): Promise<number | null> {
  const electronAPI = getElectronAPI()
  if (electronAPI?.getBackendPort) {
    try {
      const port = await electronAPI.getBackendPort()
      if (port && typeof port === 'number' && port > 0 && port < 65536) {
        return port
      }
    } catch (e) {
      console.warn('[Quality Inspect] Failed to get backend port from electron:', e)
    }
  }

  // 兜底：浏览器环境或 IPC 不可用/异常时，按范围探测
  for (let i = 0; i < PORT_PROBE_RANGE; i++) {
    const port = PORT_PROBE_START + i
    try {
      const res = await fetch(`http://127.0.0.1:${port}/api/rules/builtin`, { signal: AbortSignal.timeout(1500) })
      if (res.ok) {
        console.log(`[Quality Inspect] Backend detected on port ${port}`)
        return port
      }
    } catch {
      /* 该端口无响应，继续探测下一个 */
    }
  }
  return null
}

/** 主题 / UI 切片接口 */
export interface ThemeSlice {
  /** 侧边栏是否展开 */
  sidebarOpen: boolean
  /** 切换侧边栏展开/收起 */
  toggleSidebar: () => void
  /** 当前主题模式（light/dark/system） */
  theme: 'light' | 'dark' | 'system'
  /** 计算后的暗色模式状态 */
  darkMode: boolean
  /** 设置主题并持久化，同时应用视觉变更 */
  setTheme: (t: 'light' | 'dark' | 'system') => void
  /** 快捷切换亮/暗模式 */
  toggleDarkMode: () => void
  /** 应用初始化时调用：读取存储 + 设置样式 + 监听系统主题变化 */
  initTheme: () => void
  /** 后端是否可达 */
  backendOnline: boolean
  /** 检测后端连通性；Electron 下还会同步端口并刷新 API baseUrl */
  checkBackend: () => Promise<void>
  /** 注册后端端口变化监听；端口变化时自动更新缓存并重新检测（仅在 Electron 下有效） */
  initBackendPortListener: () => () => void
}

/** 创建主题 / UI 切片 */
export function createThemeSlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
  _get: () => AppState
): ThemeSlice {
  return {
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
      const next = !_get().darkMode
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
      // 系统模式下监听 OS 主题切换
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
      // 探测后端实际端口（IPC 优先，浏览器按范围兜底）
      const port = await probeBackendPort()
      if (port) {
        setBackendPort(port)
      }

      // 通过请求内置规则接口检测后端可达性
      try {
        await api.getBuiltinRules()
        set({ backendOnline: true })
      } catch {
        set({ backendOnline: false })
      }
    },
    initBackendPortListener: () => {
      const electronAPI = getElectronAPI()
      if (!electronAPI?.onBackendPortChanged) return () => {}
      // 主进程在检测到后端端口变化（如 9527 被占用后 fallback）时推送新端口，
      // 前端实时同步，避免请求打到旧端口而失败
      const unsubscribe = electronAPI.onBackendPortChanged((port: number) => {
        if (port && typeof port === 'number' && port > 0 && port < 65536) {
          setBackendPort(port)
          // 端口变化后重新校验后端连通状态
          _get().checkBackend()
        }
      })
      return unsubscribe
    },
  }
}
