const { contextBridge, ipcRenderer } = require('electron')

contextBridge.exposeInMainWorld('electronAPI', {
  // File system operations
  selectDirectory: () => ipcRenderer.invoke('select-directory'),
  readFile: (filePath) => ipcRenderer.invoke('read-file', filePath),
  getFilesInDir: (dirPath) => ipcRenderer.invoke('get-files-in-dir', dirPath),

  // App info
  getAppVersion: () => ipcRenderer.invoke('get-app-version'),
  getPlatform: () => process.platform,

  // 后端端口（可能因 9527 被占用而被自动切换）
  getBackendPort: () => ipcRenderer.invoke('get-backend-port'),
  onBackendPortChanged: (callback) => {
    const listener = (_event, port) => callback(port)
    ipcRenderer.on('backend-port-changed', listener)
    return () => ipcRenderer.removeListener('backend-port-changed', listener)
  },
  onBackendError: (callback) => {
    const listener = (_event, message) => callback(message)
    ipcRenderer.on('backend-error', listener)
    return () => ipcRenderer.removeListener('backend-error', listener)
  },

  // Window controls（frame: false 模式）
  minimizeWindow: () => ipcRenderer.send('window-minimize'),
  maximizeWindow: () => ipcRenderer.send('window-maximize'),
  closeWindow: () => ipcRenderer.send('window-close'),
  isMaximized: () => ipcRenderer.invoke('window-is-maximized'),
  onMaximizedChanged: (callback) => {
    const listener = (_event, maximized) => callback(maximized)
    ipcRenderer.on('window-maximized-changed', listener)
    return () => ipcRenderer.removeListener('window-maximized-changed', listener)
  },
})
