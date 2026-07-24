#!/usr/bin/env node
/**
 * dev-electron.js
 *
 * 等待 Vite 开发服务器就绪后启动 Electron。
 *
 * 用法：node scripts/dev-electron.js
 *
 * 环境变量：
 *   FRONTEND_PORT  Vite 开发服务器端口（默认 5173）
 *                  如果端口被占用，修改此变量即可：
 *                  $env:FRONTEND_PORT=5174   (Windows PowerShell)
 *                  export FRONTEND_PORT=5174 (macOS / Linux)
 *                  然后重新运行 npm run electron:dev
 *
 * 同时将 FRONTEND_PORT 传递给 Electron，确保 Electron 连接到正确的端口。
 */

const { spawn } = require('child_process')
const http = require('http')

const PORT = parseInt(process.env.FRONTEND_PORT || '5173', 10)
// Vite 默认绑定 localhost（Windows 上是 IPv6 ::1），直接连 127.0.0.1 会失败。
// 先试 localhost（系统默认解析），失败后回退到 127.0.0.1。
const MAX_ATTEMPTS = 60
const INTERVAL_MS = 500

let attempts = 0

function tryHost(host, onSuccess, onFail) {
  const req = http.get(`http://${host}:${PORT}`, (res) => {
    res.resume()
    if (res.statusCode >= 200 && res.statusCode < 500) {
      onSuccess(host)
    } else {
      onFail()
    }
  })
  req.on('error', () => onFail())
  req.setTimeout(1500, () => {
    req.destroy()
    onFail()
  })
}

function check() {
  attempts++

  tryHost('localhost',
    (host) => {
      console.log(`[dev-electron] Vite 开发服务器已就绪 (http://${host}:${PORT})`)
      startElectron()
    },
    () => {
      // localhost 失败（可能是 IPv6-only 主机 + Vite 绑了 IPv4），回退到 127.0.0.1
      tryHost('127.0.0.1',
        (host) => {
          console.log(`[dev-electron] Vite 开发服务器已就绪 (http://${host}:${PORT})`)
          startElectron()
        },
        () => retry()
      )
    }
  )
}

function retry() {
  if (attempts < MAX_ATTEMPTS) {
    setTimeout(check, INTERVAL_MS)
  } else {
    console.error(`[dev-electron] 超时：等待 http://localhost:${PORT} 超过 ${(MAX_ATTEMPTS * INTERVAL_MS) / 1000}s`)
    console.error('[dev-electron] 请确认 Vite 开发服务器已启动，或设置 FRONTEND_PORT 为正确端口')
    process.exit(1)
  }
}

function startElectron() {
  const electron = spawn('npx', ['electron', '.'], {
    stdio: 'inherit',
    env: {
      ...process.env,
      FRONTEND_PORT: String(PORT),
    },
    shell: true,
  })

  electron.on('close', (code) => {
    process.exit(code || 0)
  })
}

console.log(`[dev-electron] 等待 Vite 开发服务器 http://localhost:${PORT} ...`)
check()
