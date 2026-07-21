const { app, BrowserWindow, shell, ipcMain, dialog } = require('electron')
const path = require('path')
const { spawn } = require('child_process')
const http = require('http')

let mainWindow = null
let backendProcess = null

const isDev = process.env.NODE_ENV !== 'production' && !app.isPackaged
const BACKEND_PORT = 9527

function startBackend() {
  const isWin = process.platform === 'win32'
  let backendPath, frontendDir

  if (isDev) {
    backendPath = path.join(__dirname, '..', 'dist-backend', isWin ? 'qcheck-server.exe' : 'qcheck-server')
  } else {
    backendPath = path.join(process.resourcesPath, 'backend', isWin ? 'qcheck-server.exe' : 'qcheck-server')
    // 生产模式下前端 dist 在同级目录
    frontendDir = path.join(process.resourcesPath, 'dist')
  }

  // 构建启动参数
  const args = ['-port', String(BACKEND_PORT)]
  if (!isDev && frontendDir) {
    // Go flag 使用 - 前缀的 kebab-case
    args.push('-serve', '-frontend-dir', frontendDir.replace(/\\/g, '/'))
  }

  console.log(`[QCheck] Starting backend: ${backendPath} ${args.join(' ')}`)

  try {
    backendProcess = spawn(backendPath, args, {
      stdio: ['pipe', 'pipe', 'pipe'],
      env: { ...process.env },
      windowsHide: true,
    })

    backendProcess.stdout.on('data', (data) => {
      console.log('[Backend]', data.toString().trim())
    })

    backendProcess.stderr.on('data', (data) => {
      console.error('[Backend]', data.toString().trim())
    })

    backendProcess.on('error', (err) => {
      console.error('[QCheck] Failed to start backend:', err.message)
    })

    backendProcess.on('close', (code) => {
      console.log('[QCheck] Backend exited with code:', code)
    })
  } catch (e) {
    console.error('[QCheck] Backend start error:', e.message)
  }
}

function stopBackend() {
  if (backendProcess) {
    console.log('[QCheck] Stopping backend...')
    backendProcess.kill()
    backendProcess = null
  }
}

/** 等待后端就绪（轮询 /api/rules/builtin） */
function waitForBackend(maxAttempts = 30) {
  return new Promise((resolve, reject) => {
    let attempts = 0
    const check = () => {
      attempts++
      const req = http.get(`http://127.0.0.1:${BACKEND_PORT}/api/rules/builtin`, (res) => {
        if (res.statusCode === 200) {
          console.log('[QCheck] Backend is ready')
          resolve()
        } else if (attempts < maxAttempts) {
          setTimeout(check, 500)
        } else {
          reject(new Error(`Backend responded with ${res.statusCode}`))
        }
      })
      req.on('error', () => {
        if (attempts < maxAttempts) {
          setTimeout(check, 500)
        } else {
          reject(new Error('Backend did not become ready in time'))
        }
      })
      req.setTimeout(2000, () => {
        req.destroy()
        if (attempts < maxAttempts) {
          setTimeout(check, 500)
        }
      })
    }
    check()
  })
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
    autoHideMenuBar: true,
  })

  if (isDev) {
    mainWindow.loadURL('http://localhost:5173')
    mainWindow.webContents.openDevTools({ mode: 'detach' })
  } else {
    mainWindow.loadURL(`http://127.0.0.1:${BACKEND_PORT}`)
  }

  mainWindow.on('closed', () => {
    mainWindow = null
  })

  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    shell.openExternal(url)
    return { action: 'deny' }
  })
}

app.whenReady().then(async () => {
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
    try {
      await waitForBackend()
    } catch (err) {
      console.error('[QCheck] Backend wait error:', err.message)
    }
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
