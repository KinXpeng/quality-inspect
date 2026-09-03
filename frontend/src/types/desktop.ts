export type DesktopAPI = {
  selectDirectory: () => Promise<string | null>
  getPlatform: () => string
  minimizeWindow: () => Promise<void>
  maximizeWindow: () => Promise<void>
  closeWindow: () => Promise<void>
  isMaximized: () => Promise<boolean>
  onMaximizedChanged: (callback: (maximized: boolean) => void) => () => void
}

function getTauriWindow() {
  return (window as any).__TAURI__?.window?.getCurrentWindow?.() ?? null
}

function getTauriDialog() {
  return (window as any).__TAURI__?.dialog ?? null
}

export function getDesktopAPI(): DesktopAPI | null {
  if (typeof window === 'undefined') return null
  const tauriWindow = getTauriWindow()
  if (tauriWindow) {
    return {
      selectDirectory: async () => {
        const dialog = getTauriDialog()
        if (!dialog?.open) return null
        const selected = await dialog.open({ directory: true, multiple: false })
        return Array.isArray(selected) ? selected[0] ?? null : selected
      },
      getPlatform: () => navigator.platform.toLowerCase().includes('win') ? 'win32' : navigator.platform.toLowerCase().includes('mac') ? 'darwin' : 'linux',
      minimizeWindow: () => tauriWindow.minimize(),
      maximizeWindow: () => tauriWindow.toggleMaximize(),
      closeWindow: () => tauriWindow.close(),
      isMaximized: () => tauriWindow.isMaximized(),
      onMaximizedChanged: () => () => {},
    }
  }
  return null
}
