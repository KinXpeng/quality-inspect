#!/usr/bin/env node
/**
 * 打包前清理：结束残留的 Electron / 应用 / app-builder 进程，并删除：
 *   - dist-electron/release  （electron-builder 输出目录）
 *   - dist-backend/          （Go 后端构建产物）
 *   - frontend/dist/         （Vite 增量构建缓存可能导致旧 chunk 残留，必须清空）
 *   - frontend/tsconfig.tsbuildinfo*  （tsc -b 增量构建缓存，可能误判源文件未变更）
 *
 * 解决两类问题：
 *   1. Windows 上 app.asar 被占用导致 electron-builder 失败
 *   2. 增量缓存命中导致源码修改未生效（前端打出来还是旧内容）
 *
 * 占用处理策略（针对 Windows EBUSY）：
 *   - 多轮 kill：脚本启动时 + 删除失败时各杀一遍相关进程
 *   - PowerShell Get-Process 精确反查：遍历进程可执行路径，若位于目标目录下则强制终止
 *   - tasklist 按 PID 子串匹配（覆盖带空格及大小写变体，如 "Quality Inspect.exe"）
 *   - 杀进程后等待 2 秒确认句柄释放，最多重试 10 次
 *   - 删除方式兜底：fs.rmSync → rd /s /q → PowerShell Remove-Item → robocopy 镜像空目录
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

// 可能锁定构建产物文件的进程名（不含 .exe 后缀，子串匹配）
const KILL_NAMES = ['electron', 'quality-inspect-server', 'quality inspect', 'app-builder', 'qcheck-server'];

const MAX_ATTEMPTS = 10;
// 首次删除前等待（杀进程后句柄释放时间）
const BASE_WAIT = 2000;

function run(cmd) {
  try {
    return execSync(cmd, {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
      windowsHide: true,
      timeout: 20000,
    });
  } catch {
    return '';
  }
}

/**
 * 用 PowerShell 反查：找出可执行路径位于目标目录下的进程 PID 并强制终止。
 * 这样不依赖猜测进程名，能精准杀掉真正锁定构建产物的进程。
 */
function killProcessesByTarget(target) {
  if (process.platform !== 'win32') return;
  const targetNorm = target.replace(/'/g, "''").replace(/\\/g, '/');
  const script = [
    `Get-Process -ErrorAction SilentlyContinue | Where-Object { $_.Path -and ($_.Path -replace '\\\\','/').ToLower().StartsWith('${targetNorm.toLowerCase()}') } | ForEach-Object { Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue }`,
  ].join('; ');
  run(`powershell -NoProfile -ExecutionPolicy Bypass -Command "${script.replace(/"/g, '\\"')}"`);
}

/**
 * 按进程名 kill。用子串匹配，覆盖带空格及大小写变体。
 */
function kill(names) {
  const platform = process.platform;
  if (platform !== 'win32') {
    for (const name of names) {
      run(`pkill -9 -f "${name}" 2>/dev/null`);
    }
    return;
  }

  const lowerNames = names.map((n) => n.toLowerCase());
  const list = run('tasklist /fo csv /nh');
  const lines = list.split(/\r?\n/).filter((l) => l.trim());
  for (const line of lines) {
    // CSV 行: "映像名.exe","PID","会话名","会话#","内存使用"
    const match = line.match(/"([^"]+)","(\d+)"/);
    if (!match) continue;
    const [, imageName, pid] = match;
    const baseName = imageName.toLowerCase().replace(/\.exe$/i, '');
    if (lowerNames.some((n) => baseName.includes(n))) {
      run(`taskkill /f /pid ${pid} 2>nul`);
    }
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

// 多种删除方式兜底
function removeDir(target) {
  // 1. fs.rmSync
  try {
    fs.rmSync(target, { recursive: true, force: true });
    if (!fs.existsSync(target)) return true;
  } catch {
    /* 继续尝试其它方式 */
  }

  if (process.platform !== 'win32') {
    return !fs.existsSync(target);
  }

  // 2. Windows 原生 rd 命令
  run(`rd /s /q "${target}" 2>nul`);
  if (!fs.existsSync(target)) return true;

  // 3. PowerShell Remove-Item
  run(`powershell -NoProfile -ExecutionPolicy Bypass -Command "Remove-Item -LiteralPath '${target.replace(/'/g, "''")}' -Recurse -Force -ErrorAction SilentlyContinue"`);
  if (!fs.existsSync(target)) return true;

  // 4. robocopy 镜像一个空目录来清空内容
  const emptyDir = path.join(process.env.TEMP || root, `__qclean_${Date.now()}`);
  try {
    fs.mkdirSync(emptyDir, { recursive: true });
    run(`robocopy "${emptyDir}" "${target}" /MIR /NFL /NDL /NJH /NJS /NC /NS /NP >nul 2>nul`);
  } catch {
    /* ignore */
  }
  try {
    fs.rmSync(emptyDir, { recursive: true, force: true });
  } catch {
    /* ignore */
  }

  return !fs.existsSync(target);
}

function removeTargets() {
  for (const target of targets) {
    if (!fs.existsSync(target)) continue;

    let ok = false;
    for (let attempt = 1; attempt <= MAX_ATTEMPTS; attempt++) {
      // 删除前先杀一遍相关进程 + 反查锁定该目录的进程，再等待句柄释放
      kill(KILL_NAMES);
      killProcessesByTarget(target);
      sleepSync(BASE_WAIT);

      if (removeDir(target)) {
        console.log(`已清理：${target}`);
        ok = true;
        break;
      }

      const wait = 800 * attempt + BASE_WAIT;
      console.log(`  → 删除被占用，再杀进程后等待 ${wait}ms 重试 (${attempt}/${MAX_ATTEMPTS})`);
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
  sleepSync(1000);
  removeTargets();
}

main();
