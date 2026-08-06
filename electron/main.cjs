const { app, BrowserWindow, shell, ipcMain, dialog, screen } = require('electron')
const path = require('path')
const fs = require('fs')
const { spawn } = require('child_process')
const http = require('http')

let mainWindow = null
let backendProcess = null
let actualBackendPort = 9527 // 由后端实际启动端口决定（可能因占用而变化）

const isDev = process.env.NODE_ENV !== 'production' && !app.isPackaged
const PREFERRED_BACKEND_PORT = 9527

// 用户数据目录统一为 QualityInspect（与 Go 后端 userDataDir() 保持一致）。
// 必须在 app 就绪前调用，否则 .backend-port / 数据库路径会指向默认的 "Quality Inspect"。
app.setPath('userData', path.join(app.getPath('appData'), 'QualityInspect'))

/**
 * 读取后端写入的 .backend-port 文件，获取实际启动的端口。
 * 优先用户数据目录（Program Files 无写权限时的兜底），再尝试 exe 同目录、工作目录。
 */
function readPortFile() {
	const candidates = []

	// 用户数据目录（与 Go 后端 userDataDir() 保持一致）——生产模式首选
	try {
		candidates.push(path.join(app.getPath('userData'), '.backend-port'))
	} catch (_) {
		/* ignore */
	}

	try {
		if (process.resourcesPath) {
			candidates.push(path.join(process.resourcesPath, 'backend', '.backend-port'))
			candidates.push(path.join(path.dirname(process.execPath), '.backend-port'))
		}
	} catch (_) {
		/* ignore */
	}
	candidates.push(path.join(__dirname, '..', 'dist-backend', '.backend-port'))
	candidates.push(path.join(__dirname, '..', '.backend-port'))
	candidates.push(path.join(process.cwd(), '.backend-port'))

	for (const p of candidates) {
		try {
			if (fs.existsSync(p)) {
				const content = fs.readFileSync(p, 'utf8').trim()
				const port = parseInt(content, 10)
				if (port > 0 && port < 65536) {
					return port
				}
			}
		} catch (_) {
			/* ignore */
		}
	}
	return null
}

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

	// 构建启动参数 —— 传入首选端口，后端会自动 fallback 到可用端口
	const args = ['-port', String(PREFERRED_BACKEND_PORT)]
	if (!isDev && frontendDir) {
		// Go flag 使用 - 前缀的 kebab-case
		args.push('-serve', '-frontend-dir', frontendDir.replace(/\\/g, '/'))
	}

	console.log(`[Quality Inspect] Starting backend: ${backendPath} ${args.join(' ')}`)

	if (!fs.existsSync(backendPath)) {
		const msg = `后端可执行文件不存在：\n${backendPath}\n\n请先运行：npm run build:backend`
		console.error('[Quality Inspect]', msg)
		dialog.showErrorBox('后端启动失败', msg)
		return
	}

	try {
		backendProcess = spawn(backendPath, args, {
			stdio: ['pipe', 'pipe', 'pipe'],
			env: { ...process.env },
			windowsHide: true
		})

		// 监听后端 stdout —— 用于尽早发现后端就绪信号、提取实际端口
		let stdoutBuffer = ''
		backendProcess.stdout.on('data', data => {
			const text = data.toString()
			stdoutBuffer += text
			console.log('[Backend]', text.trim())

			// 解析后端写入的端口文件（fallback 机制）
			const port = readPortFile()
			if (port && port !== actualBackendPort) {
				actualBackendPort = port
				console.log(`[Quality Inspect] Detected backend port: ${actualBackendPort}`)
				// 通知渲染进程端口已变更
				if (mainWindow && !mainWindow.isDestroyed()) {
					mainWindow.webContents.send('backend-port-changed', actualBackendPort)
				}
			}
		})

		backendProcess.stderr.on('data', data => {
			const text = data.toString().trim()
			console.error('[Backend]', text)
			// 启动阶段如果 stderr 出现关键错误，弹窗提示便于定位
			if (text && mainWindow && !mainWindow.isDestroyed()) {
				mainWindow.webContents.send('backend-error', text)
			}
		})

		backendProcess.on('error', err => {
			const msg = `无法启动后端：${err.message}\n路径：${backendPath}`
			console.error('[Quality Inspect]', msg)
			dialog.showErrorBox('后端启动失败', msg)
		})

		backendProcess.on('close', code => {
			console.log('[Quality Inspect] Backend exited with code:', code)
			if (code !== 0 && code !== null) {
				dialog.showErrorBox('后端异常退出', `后端进程退出码：${code}\n请查看终端日志（[Backend]）定位原因。`)
			}
		})
	} catch (e) {
		console.error('[Quality Inspect] Backend start error:', e.message)
		dialog.showErrorBox('后端启动失败', e.message)
	}
}

function stopBackend() {
	if (backendProcess) {
		console.log('[Quality Inspect] Stopping backend...')
		const pid = backendProcess.pid
		// On Windows, child_process.kill() may not terminate the process tree.
		// Use taskkill /f /t /pid to ensure the backend and its children are stopped.
		if (process.platform === 'win32' && pid) {
			try {
				require('child_process').execSync(`taskkill /f /t /pid ${pid}`, { stdio: 'ignore' })
			} catch (_) {
				// taskkill may fail if the process already exited — fall through to kill()
				try { backendProcess.kill('SIGKILL') } catch (_) { /* ignore */ }
			}
		} else {
			try { backendProcess.kill('SIGTERM') } catch (_) { /* ignore */ }
		}
		backendProcess = null
	}
}

/** 等待后端就绪（轮询 /api/rules/builtin，使用实际端口） */
function waitForBackend(maxAttempts = 60) {
	return new Promise((resolve, reject) => {
		let attempts = 0
		let settled = false // prevent double-resolve after req.destroy() triggers error callback
		const check = () => {
			if (settled) return
			attempts++
			// 每次都从端口文件读取最新端口（后端可能因占用而切换）
			const port = readPortFile() || actualBackendPort
			actualBackendPort = port
			const req = http.get(`http://127.0.0.1:${port}/api/rules/builtin`, res => {
				if (res.statusCode === 200) {
					settled = true
					console.log(`[QCheck] Backend is ready on port ${port}`)
					resolve()
				} else if (attempts < maxAttempts) {
					setTimeout(check, 500)
				} else {
					settled = true
					reject(new Error(`Backend responded with ${res.statusCode}`))
				}
			})
			req.on('error', () => {
				if (settled) return
				if (attempts < maxAttempts) {
					setTimeout(check, 500)
				} else {
					settled = true
					reject(new Error('Backend did not become ready in time'))
				}
			})
			req.setTimeout(2000, () => {
				req.destroy()
				// Note: req.destroy() will trigger the 'error' handler above,
				// which will schedule the next check() or reject.
				// The 'settled' flag prevents double resolution.
			})
		}
		check()
	})
}

function resolveIconPath() {
	// 开发环境：从源码目录读取 logo
	if (isDev) {
		// macOS 开发模式优先使用带 padding 的 Dock 专用图标
		if (process.platform === 'darwin') {
			const dockPng = path.join(__dirname, '..', 'frontend', 'src', 'assets', 'images', 'logo-dock.png')
			try { if (fs.existsSync(dockPng)) return dockPng } catch (_) {}
		}
		return path.join(__dirname, '..', 'frontend', 'src', 'assets', 'images', 'logo.png')
	}
	// 生产环境：extraResources 已将 logo.png 和 logo.ico 打包到 resources/ 目录
	// Windows 上必须用 .ico 任务栏/窗口图标才能正常显示，PNG 会导致空白图标
	if (process.platform === 'win32') {
		const icoPath = path.join(process.resourcesPath, 'logo.ico')
		try {
			if (fs.existsSync(icoPath)) return icoPath
		} catch (_) {
			/* ignore */
		}
	}
	// macOS / Linux：使用 PNG 图标
	const candidates = [path.join(process.resourcesPath, 'logo.png'), path.join(process.resourcesPath, 'dist', 'logo.png')]
	for (const p of candidates) {
		try {
			if (fs.existsSync(p)) return p
		} catch (_) {
			/* ignore */
		}
	}
	return undefined
}

/** 通知渲染进程当前窗口最大化状态 */
function sendMaximizedState() {
	if (mainWindow && !mainWindow.isDestroyed()) {
		mainWindow.webContents.send('window-maximized-changed', mainWindow.isMaximized())
	}
}

function createWindow() {
	const iconPath = resolveIconPath()
	mainWindow = new BrowserWindow({
		width: 1200,
		height: 700,
		minWidth: 1024,
		minHeight: 680,
		title: 'Quality Inspect - 代码质量检测',
		// macOS: 显示原生红绿灯按钮（close/minimize/zoom）
		// Windows/Linux: 无效果，使用完全自定义的窗口控制按钮
		titleBarStyle: 'hidden',
		// 应用窗口图标 —— 使用项目自定义 logo
		...(iconPath ? { icon: iconPath } : {}),
		// frame: false 隐藏系统原生标题栏，由前端自定义标题栏替代
		// 这样标题栏背景色能与应用内容完全融合
		frame: false,
		webPreferences: {
			preload: path.join(__dirname, 'preload.cjs'),
			nodeIntegration: false,
			contextIsolation: true
		},
		autoHideMenuBar: true
	})

	// 设置 macOS Dock 栏图标（BrowserWindow.icon 不作用于 macOS Dock）
	if (process.platform === 'darwin' && iconPath && app.dock) {
		app.dock.setIcon(iconPath)
	}

	// 在工作区（排除菜单栏和 Dock）内居中
	const workArea = screen.getPrimaryDisplay().workArea
	const x = Math.round(workArea.x + (workArea.width - 1200) / 2)
	const y = Math.round(workArea.y + (workArea.height - 700) / 2)
	mainWindow.setPosition(x, y)

	// 窗口最大化/还原状态变化时通知渲染进程
	mainWindow.on('maximize', sendMaximizedState)
	mainWindow.on('unmaximize', sendMaximizedState)

	if (isDev) {
		const frontendPort = process.env.FRONTEND_PORT || '5173'
		mainWindow.loadURL(`http://localhost:${frontendPort}`)
		mainWindow.webContents.openDevTools({ mode: 'detach' })
	} else {
		// 使用后端实际启动的端口（可能是 9527 也可能是因占用而 fallback 的端口）
		mainWindow.loadURL(`http://127.0.0.1:${actualBackendPort}`)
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
			properties: ['openDirectory']
		})
		if (result.canceled || result.filePaths.length === 0) return null
		return result.filePaths[0]
	})

	ipcMain.handle('get-app-version', () => app.getVersion())

	// 前端查询实际后端端口（端口可能因占用而被自动切换）
	ipcMain.handle('get-backend-port', () => {
		// 优先从端口文件读（最新值），fallback 到内存值
		return readPortFile() || actualBackendPort
	})

	// 窗口控制（frame: false 模式下由前端自定义标题栏的按钮触发）
	ipcMain.on('window-minimize', () => {
		if (mainWindow) mainWindow.minimize()
	})
	ipcMain.on('window-maximize', () => {
		if (!mainWindow) return
		mainWindow.isMaximized() ? mainWindow.unmaximize() : mainWindow.maximize()
	})
	ipcMain.on('window-close', () => {
		if (mainWindow) mainWindow.close()
	})
	// 前端查询当前窗口最大化状态
	ipcMain.handle('window-is-maximized', () => {
		return mainWindow ? mainWindow.isMaximized() : false
	})

	if (!isDev) {
		startBackend()
		try {
			await waitForBackend()
		} catch (err) {
			console.error('[Quality Inspect] Backend wait error:', err.message)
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
