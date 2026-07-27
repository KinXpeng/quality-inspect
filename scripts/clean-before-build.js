#!/usr/bin/env node
/**
 * 打包前清理：结束残留的 Electron / 应用 / app-builder 进程，并删除 dist-electron。
 * 解决 Windows 上 app.asar 被占用导致 electron-builder 失败的问题。
 */
const { execSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const root = path.resolve(__dirname, '..');
const distElectron = path.join(root, 'dist-electron');

function kill(names) {
  const platform = process.platform;
  for (const name of names) {
    try {
      if (platform === 'win32') {
        execSync(`taskkill /f /im ${name}.exe 2>nul`, { stdio: 'ignore' });
      } else {
        execSync(`pkill -9 -f "${name}" 2>/dev/null`, { stdio: 'ignore' });
      }
    } catch {
      // 进程不存在或没有权限，忽略
    }
  }
}

function main() {
  kill(['electron', 'quality-inspect-server', 'Quality Inspect', 'app-builder']);

  if (fs.existsSync(distElectron)) {
    fs.rmSync(distElectron, { recursive: true, force: true });
    console.log(`已清理：${distElectron}`);
  }
}

main();
