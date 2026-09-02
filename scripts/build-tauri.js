#!/usr/bin/env node
const { spawnSync } = require('child_process')

const bundle = { win32: 'nsis', darwin: 'dmg', linux: 'appimage' }[process.platform]
if (!bundle) throw new Error(`Unsupported platform: ${process.platform}`)

const major = Number(process.versions.node.split('.')[0])
if (major < 20) {
  console.error(`Node.js >= 20 is required (current: ${process.version})`)
  process.exit(1)
}

const result = spawnSync('cargo', ['tauri', 'build', '--bundles', bundle], { stdio: 'inherit' })
if (result.error) throw result.error
process.exit(result.status ?? 1)
