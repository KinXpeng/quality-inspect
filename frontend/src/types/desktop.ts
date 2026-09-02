export type DesktopAPI = {
  selectDirectory: () => Promise<string | null>
  getAppVersion: () => Promise<string>
  getPlatform: () => string
  getBackendPort: () => Promise<number | null>
  minimizeWindow: () => Promise<void>
  maximizeWindow: () => Promise<void>
  closeWindow: () => Promise<void>
  isMaximized: () => Promise<boolean>
  onMaximizedChanged: (callback: (maximized: boolean) => void) => () => void
}

function tauriInvoke<T>(command: string, args?: Record<string, unknown>): Promise<T> {
  const invoke = (window as any).__TAURI__?.core?.invoke
  if (!invoke) return Promise.reject(new Error('桌面 API 不可用'))
  return invoke(command, args)
}

function isTauri(): boolean {
  return typeof window !== 'undefined' && !!(window as any).__TAURI__?.core?.invoke
}

export function getDesktopAPI(): DesktopAPI | null {
  if (typeof window === 'undefined') return null
  if ((window as any).__TAURI__?.core?.invoke) {
    return {
      selectDirectory: () => tauriInvoke<string | null>('select_directory'),
      getAppVersion: () => tauriInvoke<string>('get_app_version'),
      getPlatform: () => navigator.platform.toLowerCase().includes('win') ? 'win32' : navigator.platform.toLowerCase().includes('mac') ? 'darwin' : 'linux',
      getBackendPort: () => tauriInvoke<number | null>('get_backend_port'),
      minimizeWindow: () => tauriInvoke('minimize_window'),
      maximizeWindow: () => tauriInvoke('toggle_maximize'),
      closeWindow: () => tauriInvoke('close_window'),
      isMaximized: () => tauriInvoke<boolean>('is_maximized'),
      onMaximizedChanged: () => () => {},
    }
  }
  return null
}
