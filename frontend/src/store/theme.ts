// 主题 / UI 切片
import type { AppState } from './types'
import * as api from '../services/api'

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

export interface ThemeSlice {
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

export function createThemeSlice(
  set: (partial: Partial<AppState>) => void,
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
      const electronAPI = (typeof window !== 'undefined' ? (window as any).electronAPI : null)
      if (electronAPI?.getBackendPort) {
        try {
          const port = await electronAPI.getBackendPort()
          if (port && typeof port === 'number') {
            (window as any).__BACKEND_PORT__ = port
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
  }
}
