#!/usr/bin/env node
/**
 * 在 macOS 上构建指定架构的后端二进制。
 *
 * 用法：
 *   node scripts/build-backend.js [arm64|amd64|universal]
 *
 *   - arm64:     仅编译 arm64（Apple Silicon）
 *   - amd64:     仅编译 amd64（Intel），注意 electron-builder x64 对应 amd64
 *   - universal: 编译 arm64 + amd64，再用 lipo 合并为 fat binary（默认值）
 *
 * 前置条件：
 *   - arm64/amd64：任意平台可交叉编译（backend 使用纯 Go 依赖，无 CGO）
 *   - universal：仅 macOS 可做（lipo 是 macOS 自带工具）
 *
 * 产物：dist-backend/qcheck-server（指定架构）+ 模板库
 */
const { execSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const root = path.resolve(__dirname, '..');
const backendDir = path.join(root, 'backend');
const distBackend = path.join(root, 'dist-backend');
const OUT = path.join(distBackend, 'qcheck-server');

// 命令行参数决定架构
const archArg = process.argv[2] || 'universal';
const ARCHES = archArg === 'universal' ? ['arm64', 'amd64'] : [archArg];

function run(cmd, env = {}) {
  console.log(`  $ ${cmd}`);
  execSync(cmd, {
    stdio: 'inherit',
    cwd: backendDir,
    env: { ...process.env, ...env },
  });
}

function buildSingleArch(arch, out) {
  console.log(`\n[build-backend] 编译 GOOS=darwin GOARCH=${arch} ...`);
  run(`go build -o ${out} .`, { GOOS: 'darwin', GOARCH: arch });
}

function main() {
  fs.mkdirSync(distBackend, { recursive: true });

  if (archArg === 'universal') {
    if (process.platform !== 'darwin') {
      console.error('[build-backend] universal 合并（lipo）必须在 macOS 上运行。');
      process.exit(1);
    }
    const tempByArch = {};
    for (const arch of ARCHES) {
      tempByArch[arch] = path.join(distBackend, `qcheck-server.${arch}`);
      buildSingleArch(arch, tempByArch[arch]);
    }
    console.log('\n[build-backend] 合并为 universal binary ...');
    run(`lipo -create ${tempByArch['arm64']} ${tempByArch['amd64']} -output ${OUT}`);
    try { execSync(`lipo -info ${OUT}`, { stdio: 'inherit' }); } catch (_) {}
    for (const arch of ARCHES) {
      try { fs.rmSync(tempByArch[arch], { force: true }); } catch (_) {}
    }
  } else {
    buildSingleArch(archArg, OUT);
  }

  // 复制 SQLite 模板库
  const templateSrc = path.join(backendDir, 'quality-inspect.db.template');
  const templateDst = path.join(distBackend, 'quality-inspect.db.template');
  if (fs.existsSync(templateSrc)) {
    fs.copyFileSync(templateSrc, templateDst);
    console.log('[build-backend] 已复制模板库到', templateDst);
  } else {
    console.warn('[build-backend] 模板库不存在，跳过：', templateSrc);
  }

  console.log('\n[build-backend] Done.');
}

main();
