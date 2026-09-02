#!/usr/bin/env node
const { execFileSync } = require('child_process')
const fs = require('fs')
const path = require('path')

const root = path.resolve(__dirname, '..')
const outDir = path.join(root, 'dist-backend')
const binary = process.platform === 'win32' ? 'qcheck-server.exe' : 'qcheck-server'
fs.mkdirSync(outDir, { recursive: true })

execFileSync('go', ['build', '-o', path.join(outDir, binary), '.'], {
  cwd: path.join(root, 'backend'),
  stdio: 'inherit',
  env: { ...process.env, CGO_ENABLED: '0' },
})

fs.copyFileSync(
  path.join(root, 'backend', 'quality-inspect.db.template'),
  path.join(outDir, 'quality-inspect.db.template'),
)
