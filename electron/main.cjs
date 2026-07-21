const { app, BrowserWindow, shell, ipcMain, dialog } = require('electron')
const path = require('path')
const { spawn } = require('child_process')

let mainWindow = null
let backendProcess = null

const isDev = process.env.NODE_ENV !== 'production' && !app.isPackaged

function startBackend() {
  const isWin = process.platform === 'win32'
  const backendPath = isDev
    ? path.join(__dirname, '..', 'dist-backend', isWin ? 'qcheck-server.exe' : 'qcheck-server')
    : path.join(process.resourcesPath, 'backend', isWin ? 'qcheck-server.exe' : 'qcheck-server')

  try {
    backendProcess = spawn(backendPath, [], {
      stdio: ['pipe', 'pipe', 'pipe'],
      env: { ...process.env },
    })

    backendProcess.stdout.on('data', (data) => {
      console.log('[QCheck Backend]', data.toString().trim())
    })

    backendProcess.stderr.on('data', (data) => {
      console.error('[QCheck Backend]', data.toString().trim())
    })

    backendProcess.on('error', (err) => {
      console.error('Failed to start backend:', err.message)
    })

    backendProcess.on('close', (code) => {
      console.log('Backend exited with code:', code)
    })

    console.log('Backend started:', backendPath)
  } catch (e) {
    console.error('Backend start error:', e.message)
  }
}

function stopBackend() {
  if (backendProcess) {
    backendProcess.kill()
    backendProcess = null
  }
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1400,
    height: 900,
    minWidth: 1024,
    minHeight: 680,
    title: 'QCheck - 代码质量检测',
    webPreferences: {
      preload: path.join(__dirname, 'preload.cjs'),
      nodeIntegration: false,
      contextIsolation: true,
    },
  })

  if (isDev) {
    mainWindow.loadURL('http://localhost:5173')
    mainWindow.webContents.openDevTools({ mode: 'detach' })
  } else {
    mainWindow.loadFile(path.join(__dirname, '..', 'frontend', 'dist', 'index.html'))
  }

  mainWindow.on('closed', () => {
    mainWindow = null
  })

  // Open external links in browser
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    shell.openExternal(url)
    return { action: 'deny' }
  })
}

app.whenReady().then(() => {
  // Register IPC handlers
  ipcMain.handle('select-directory', async () => {
    if (!mainWindow) return null
    const result = await dialog.showOpenDialog(mainWindow, {
      title: '选择项目目录',
      properties: ['openDirectory'],
    })
    if (result.canceled || result.filePaths.length === 0) return null
    return result.filePaths[0]
  })

  ipcMain.handle('get-app-version', () => app.getVersion())

  if (!isDev) {
    startBackend()
  }
  createWindow()

  app.on('activate', () => {
    if (BrowserWindow.getAllWindows().length === 0) {
      createWindow()
    }
  })
})

app.on('window-all-closed', () => {
  stopBackend()
  if (process.platform !== 'darwin') {
    app.quit()
  }
})

app.on('before-quit', () => {
  stopBackend()
})
