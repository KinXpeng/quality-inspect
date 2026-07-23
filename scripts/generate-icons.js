#!/usr/bin/env node
/**
 * 根据 frontend/src/assets/images/logo.png 生成各平台需要的图标格式：
 * - Windows: logo.ico
 *
 * macOS 的 .icns 建议在线转换（Windows 下缺少原生工具），
 * 例如使用 https://cloudconvert.com/png-to-icns 把 logo.png 转成 logo.icns。
 */
const fs = require('fs');
const path = require('path');
const pngToIco = require('png-to-ico');

const baseDir = path.resolve(__dirname, '..');
const src = path.join(baseDir, 'frontend', 'src', 'assets', 'images', 'logo.png');
const outDir = path.dirname(src);

async function main() {
  if (!fs.existsSync(src)) {
    console.error(`找不到源图标：${src}`);
    process.exit(1);
  }

  // Windows .ico
  const icoPath = path.join(outDir, 'logo.ico');
  const buf = await pngToIco(src);
  fs.writeFileSync(icoPath, buf);
  console.log(`已生成 Windows 图标：${icoPath}`);

  console.log('\n提示：macOS 图标 logo.icns 请通过在线工具转换，');
  console.log('例如 https://cloudconvert.com/png-to-icns，输出到：');
  console.log(`  ${path.join(outDir, 'logo.icns')}`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
