#!/usr/bin/env node
/**
 * 把 SQLite 模板库复制到 dist-backend/，使其随 extraResources 打进 resources/backend/。
 * 生产模式后端首次启动时，会从 exe 同目录找到模板，复制到用户数据目录作为初始库。
 */
const fs = require('fs')
const path = require('path')

const root = path.resolve(__dirname, '..')
const src = path.join(root, 'backend', 'quality-inspect.db.template')
const distBackend = path.join(root, 'dist-backend')
const dst = path.join(distBackend, 'quality-inspect.db.template')

if (!fs.existsSync(src)) {
  console.warn('[copy-template] 模板库不存在，跳过：', src)
  process.exit(0)
}

if (!fs.existsSync(distBackend)) {
  fs.mkdirSync(distBackend, { recursive: true })
}

fs.copyFileSync(src, dst)
console.log('[copy-template] 已复制模板库到', dst)
