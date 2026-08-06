#!/usr/bin/env node
/**
 * electron-builder afterPack 钩子：
 * 打包完成后，对整个 .app 做一次深度 ad-hoc 重签。
 *
 * 为什么需要：
 *   extraResources 打进去的后端二进制（backend/qcheck-server）默认不会参与签名，
 *   导致 app 的 Info.plist 未绑定、Sealed Resources 为空，签名不完整。
 *   macOS 会判定签名损坏，启动时直接删除应用（即使 xattr -cr 也没用）。
 *
 * 解决：
 *   用 codesign --force --deep --sign - 对整个 app 深度重签，
 *   把所有 Frameworks / Helpers / 后端二进制一并签上，并封存资源。
 *
 * 重要：electron-builder 通过 require() 加载本文件并调用导出的函数（传入 context），
 * 因此必须以 CommonJS 方式 module.exports 一个 async 函数，而不是作为独立脚本执行。
 */

const { execSync } = require('child_process');
const fs = require('fs');
const path = require('path');

/**
 * afterPack 钩子入口。
 * @param {object} context electron-builder context，含 appOutDir、electronPlatformName 等
 */
module.exports = async function afterSign(context) {
  // 只在 macOS 上执行
  if (context.electronPlatformName !== 'darwin' && process.platform !== 'darwin') {
    return;
  }

  const appOutDir = context && context.appOutDir;

  // 查找 .app bundle
  let appPath = null;
  if (appOutDir && fs.existsSync(appOutDir)) {
    const app = fs.readdirSync(appOutDir).find((n) => n.endsWith('.app'));
    if (app) appPath = path.join(appOutDir, app);
  }

  if (!appPath) {
    console.warn('[afterPack] 未找到 .app bundle，跳过重签。');
    return;
  }

  console.log(`[afterPack] 深度重签: ${appPath}`);
  execSync(`codesign --force --deep --sign - "${appPath}"`, { stdio: 'inherit' });
  console.log('[afterPack] 重签完成，验证签名：');
  execSync(`codesign --verify --deep --verbose=2 "${appPath}"`, { stdio: 'inherit' });
  console.log('[afterPack] 签名验证通过 ✓');
};

// 兼容：当通过 `node scripts/after-sign.js` 直接运行时的兜底（正常情况下由 electron-builder require）
if (require.main === module) {
  console.log('[afterPack] 请通过 electron-builder 调用（afterPack 配置项）。');
}
