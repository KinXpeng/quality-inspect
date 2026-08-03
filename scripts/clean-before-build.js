#!/usr/bin/env node
/**
 * 打包前清理：结束残留的 Electron / 应用 / app-builder 进程，并删除：
 *   - dist-electron/  （electron-builder 输出目录）
 *   - dist-backend/   （Go 后端构建产物）
 *   - frontend/dist/  （Vite 增量构建缓存可能导致旧 chunk 残留，必须清空）
 *   - frontend/tsconfig.tsbuildinfo*  （tsc -b 增量构建缓存，可能误判源文件未变更）
 *
 * 解决两类问题：
 *   1. Windows 上 app.asar 被占用导致 electron-builder 失败
 *   2. 增量缓存命中导致源码修改未生效（前端打出来还是旧内容）
 *
 * 占用处理策略（针对 Windows EBUSY）：
 *   - 多轮 kill：脚本启动时 + 删除失败时各杀一遍相关进程
 *   - tasklist 按 PID 精确匹配（正确处理带空格的进程名，如 "Quality Inspect.exe"）
 *   - 删除失败自动重试多次，每次重试前再次 kill 并延长等待
 */
const { execSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const root = path.resolve(__dirname, '..');
// dist-electron 根目录可能被运行中的应用锁定，无法删除。
// 因此 electron-builder 输出到独立子目录 dist-electron/release（见 build:win），
// 旧目录被锁也不会阻塞打包。这里只强制清理 release 子目录与其它可删目录。
const targets = [
  path.join(root, 'dist-electron', 'release'),
  path.join(root, 'dist-backend'),
  path.join(root, 'frontend', 'dist'),
];

// 可能锁定 dist-electron/app.asar 的进程名（不含 .exe 后缀）
const KILL_NAMES = ['electron', 'quality-inspect-server', 'Quality Inspect', 'app-builder'];

function kill(names) {
  const platform = process.platform;
  if (platform !== 'win32') {
    for (const name of names) {
      try {
        execSync(`pkill -9 -f "${name}" 2>/dev/null`, { stdio: 'ignore' });
      } catch {
        /* ignore */
      }
    }
    return;
  }

  try {
    const list = execSync('tasklist /fo csv /nh', { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
    const lines = list.split(/\r?\n/).filter((l) => l.trim());
    for (const line of lines) {
      // CSV 行: "映像名.exe","PID","会话名","会话#","内存使用"
      const match = line.match(/"([^"]+)","(\d+)"/);
      if (!match) continue;
      const [, imageName, pid] = match;
      const baseName = imageName.toLowerCase().replace(/\.exe$/i, '');
      if (names.some((n) => baseName === n.toLowerCase())) {
        try {
          execSync(`taskkill /f /pid ${pid} 2>nul`, { stdio: 'ignore' });
        } catch {
          /* 忽略 */
        }
      }
    }
  } catch {
    /* 忽略 */
  }
}

function removeTsbuildinfo() {
  const tsconfigDir = path.join(root, 'frontend');
  try {
    if (!fs.existsSync(tsconfigDir)) return;
    for (const entry of fs.readdirSync(tsconfigDir)) {
      if (entry.endsWith('.tsbuildinfo')) {
        fs.rmSync(path.join(tsconfigDir, entry), { force: true });
        console.log(`已清理：${path.join(tsconfigDir, entry)}`);
      }
    }
  } catch {
    /* 忽略 */
  }
}

// 同步阻塞等待指定毫秒数（避免 async 使清理流程提前退出）
function sleepSync(ms) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    /* 忙等 */
  }
}

// 用 fs 删除；失败时用系统 rd 命令兜底
function removeDir(target) {
  try {
    fs.rmSync(target, { recursive: true, force: true });
    return true;
  } catch (err) {
    // fs 失败时尝试 Windows 原生命令
    if (process.platform === 'win32') {
      try {
        execSync(`rd /s /q "${target}" 2>nul`, { stdio: 'ignore' });
        return !fs.existsSync(target);
      } catch {
        return false;
      }
    }
    return false;
  }
}

function removeTargets() {
  for (const target of targets) {
    if (!fs.existsSync(target)) continue;

    let ok = false;
    // 最多 5 次尝试：每次先再杀一遍进程，再等待，再删除
    for (let attempt = 1; attempt <= 5; attempt++) {
      // 删除前再杀一遍，防止进程在脚本运行期间重新占用
      kill(KILL_NAMES);
      sleepSync(400);

      if (removeDir(target)) {
        console.log(`已清理：${target}`);
        ok = true;
        break;
      }

      const wait = 800 * attempt;
      console.log(`  → 删除被占用，再杀进程后等待 ${wait}ms 重试 (${attempt}/5)`);
      sleepSync(wait);
    }

    if (!ok) {
      // 不中断打包：输出目录被锁时，electron-builder 会因目录已存在而覆盖（或失败），
      // 但至少不会卡在 prebuild 阶段。用户关闭应用后即可正常覆盖。
      console.error(`清理失败（可能仍被占用）：${target} —— 本次继续尝试打包。`);
    }
  }

  removeTsbuildinfo();
}

function main() {
  kill(KILL_NAMES);
  sleepSync(600);
  removeTargets();
}

main();
