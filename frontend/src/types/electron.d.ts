export {}

declare global {
  interface Window {
    electronAPI?: {
      selectDirectory: () => Promise<string | null>
      readFile: (filePath: string) => Promise<string>
      getFilesInDir: (dirPath: string) => Promise<string[]>
      getAppVersion: () => Promise<string>
      getPlatform: string
      // 后端端口查询（端口可能因 9527 被占用而被自动切换）
      getBackendPort: () => Promise<number>
      onBackendPortChanged: (callback: (port: number) => void) => () => void
      minimizeWindow: () => void
      maximizeWindow: () => void
      closeWindow: () => void
    }
    // 后端实际端口缓存（由 store.checkBackend 在启动时设置）
    __BACKEND_PORT__?: number
  }
}

// 静态资源模块声明 —— 让 TypeScript 识别 import logo from './logo.png'
declare module '*.png' {
  const src: string
  export default src
}

declare module '*.jpg' {
  const src: string
  export default src
}

declare module '*.jpeg' {
  const src: string
  export default src
}

declare module '*.svg' {
  const src: string
  export default src
}
