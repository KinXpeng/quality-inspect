export {}

declare global {
  interface Window {
    electronAPI?: {
      selectDirectory: () => Promise<string | null>
      readFile: (filePath: string) => Promise<string>
      getFilesInDir: (dirPath: string) => Promise<string[]>
      getAppVersion: () => Promise<string>
      getPlatform: () => string
      // 后端端口查询（端口可能因 9527 被占用而被自动切换）
      getBackendPort: () => Promise<number>
      onBackendPortChanged: (callback: (port: number) => void) => () => void
      onBackendError: (callback: (message: string) => void) => () => void
      // 窗口控制（frame: false 自定义标题栏模式）
      minimizeWindow: () => void
      maximizeWindow: () => void
      closeWindow: () => void
      isMaximized: () => Promise<boolean>
      onMaximizedChanged: (callback: (maximized: boolean) => void) => () => void
    }
    // 后端实际端口缓存（由 store.checkBackend 在启动时设置）
    __BACKEND_PORT__?: number
  }
}
