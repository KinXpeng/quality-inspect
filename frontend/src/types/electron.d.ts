export {}

declare global {
  interface Window {
    electronAPI?: {
      selectDirectory: () => Promise<string | null>
      readFile: (filePath: string) => Promise<string>
      getFilesInDir: (dirPath: string) => Promise<string[]>
      getAppVersion: () => Promise<string>
      getPlatform: string
      minimizeWindow: () => void
      maximizeWindow: () => void
      closeWindow: () => void
    }
  }
}
