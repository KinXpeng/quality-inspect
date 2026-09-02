#!/usr/bin/env node
const { spawn } = require('child_process')
const http = require('http')

const host = process.env.FRONTEND_HOST || '127.0.0.1'
const port = Number(process.env.FRONTEND_PORT || 5173)
let attempts = 0

function waitForVite() {
  const req = http.get(`http://${host}:${port}`, res => {
    res.resume()
    if (res.statusCode >= 200 && res.statusCode < 500) return startTauri()
    retry()
  })
  req.on('error', retry)
  req.setTimeout(1000, () => req.destroy())
}

function retry() {
  if (++attempts >= 60) {
    console.error(`Vite did not start at http://${host}:${port}`)
    process.exit(1)
  }
  setTimeout(waitForVite, 500)
}

function startTauri() {
  const child = spawn('cargo', ['tauri', 'dev'], { stdio: 'inherit', shell: true })
  child.on('close', code => process.exit(code || 0))
}

waitForVite()
