#!/usr/bin/env node
/**
 * 打包前自动从 logo.png 生成 logo.ico 和 logo.icns。
 *
 * 使用纯 JS 库 jimp（零原生依赖），在所有平台（macOS / Windows / Linux）均可运行。
 * 兼容 jimp v0.x（npm 上可能解析到的旧版）和 v1.x（新版）的 API 差异。
 *
 * - logo.ico: 含 16/32/48/64/96/128/256 共 7 种尺寸，Windows 上各场景清晰
 * - logo.icns: macOS 图标容器，含 32/64/128/256/512/1024 共 6 种 PNG 条目
 *
 * 用法：node scripts/generate-icons.js
 */

const jimpModule = require('jimp');
const toIco = require('to-ico');
const fs = require('fs');
const path = require('path');

const ROOT = path.resolve(__dirname, '..');
const IMAGES_DIR = path.join(ROOT, 'frontend', 'src', 'assets', 'images');
const SOURCE = path.join(IMAGES_DIR, 'logo.png');
const ICO_OUT = path.join(IMAGES_DIR, 'logo.ico');
const ICNS_OUT = path.join(IMAGES_DIR, 'logo.icns');
const DOCK_PNG_OUT = path.join(IMAGES_DIR, 'logo-dock.png');

// ── jimp v0.x vs v1.x API 兼容层 ──────────────────────────────
//
// jimp v1.x: require('jimp') → { Jimp, ResizeStrategy, ... }，方法返回 Promise
// jimp v0.x: require('jimp') → Jimp 构造函数本身，方法使用 callback
//
// 当锁文件解析到 v0.2.28（旧版）或 v1.6.1（新版）时均能正常工作。
// 检测：v1.x 的返回值为纯对象且带 .Jimp 属性，v0.x 的返回值是 function。

const isV1 = typeof jimpModule.Jimp === 'function';
const Jimp = isV1 ? jimpModule.Jimp : jimpModule;          // Jimp 构造函数
const ResizeStrategy = isV1 ? jimpModule.ResizeStrategy : {}; // v0 无此导出，用空对象兼容

// 将 v0.x callback API 转换为 Promise（v1.x 原生已是 Promise，保持不变）
function readJimp(src) {
  if (isV1) return Jimp.read(src);
  return new Promise((resolve, reject) => {
    // v0.x 使用构造函数 new Jimp(path, cb) 或 Jimp.read(path, cb) 读取图片
    new Jimp(src, (err, image) => (err ? reject(err) : resolve(image)));
  });
}

function cloneJimp(image) {
  if (isV1) return image.clone();
  return new Promise((resolve, reject) => {
    image.clone((err, cloned) => (err ? reject(err) : resolve(cloned)));
  });
}

function resizeJimp(image, opts) {
  if (isV1) return image.resize(opts);
  const w = opts.w;
  const h = opts.h;
  return new Promise((resolve, reject) => {
    image.resize(w, h, Jimp.RESIZE_BILINEAR, (err, resized) =>
      err ? reject(err) : resolve(resized)
    );
  });
}

function createBlank({ data, width, height }) {
  if (isV1) return Jimp.fromBitmap({ data, width, height });
  return new Promise((resolve, reject) => {
    new Jimp(width, height, (err, image) => {
      if (err) return reject(err);
      image.bitmap.data = Buffer.from(data);
      resolve(image);
    });
  });
}

function compositeOnto(canvas, source, x, y) {
  if (isV1) {
    canvas.composite(source, x, y);
    return canvas;
  }
  // v0.x 的 composite 直接修改画布，无返回值
  canvas.composite(source, x, y);
  return canvas;
}

function getBufferPNG(image) {
  if (isV1) return image.getBuffer('image/png');
  return new Promise((resolve, reject) => {
    image.getBuffer(Jimp.MIME_PNG, (err, buf) =>
      err ? reject(err) : resolve(buf)
    );
  });
}
// ─────────────────────────────────────────────────────────────

/**
 * 将图片 resize 到目标尺寸，保持宽高比并居中（类似 sharp 的 fit: 'contain'）。
 * 透明背景 + 居中放置，确保非正方形原图也能正确处理。
 *
 * @param {number} [contentScale=1.0] 内容占画布的比例（0-1），
 *   macOS Dock 图标建议 0.82（四周留 18% padding），Windows 建议 1.0。
 */
async function resizeContain(src, targetSize, contentScale = 1.0) {
  const image = await readJimp(src);
  const w = image.bitmap.width;
  const h = image.bitmap.height;
  const contentSize = Math.round(targetSize * contentScale);
  const scale = Math.min(contentSize / w, contentSize / h);
  const newW = Math.max(1, Math.round(w * scale));
  const newH = Math.max(1, Math.round(h * scale));

  const cloned = await cloneJimp(image);
  const resized = await resizeJimp(cloned, { w: newW, h: newH, mode: ResizeStrategy.BILINEAR });

  // 全透明背景
  const blank = Buffer.alloc(targetSize * targetSize * 4, 0);
  const canvas = await createBlank({ data: blank, width: targetSize, height: targetSize });

  const x = Math.round((targetSize - newW) / 2);
  const y = Math.round((targetSize - newH) / 2);
  compositeOnto(canvas, resized, x, y);
  return getBufferPNG(canvas);
}

// ================================================================
// 生成 .ico（多尺寸 Windows 图标，无 padding 填满画布）
// ================================================================
async function generateIco() {
  const sizes = [16, 32, 48, 64, 96, 128, 256];

  console.log('[generate-icons] Creating .ico with sizes:', sizes.join(', '));

  const pngBuffers = await Promise.all(
    sizes.map((size) => resizeContain(SOURCE, size, 1.0))
  );

  const icoBuffer = await toIco(pngBuffers);
  fs.writeFileSync(ICO_OUT, icoBuffer);
  console.log(`[generate-icons]   -> ${ICO_OUT} (${(icoBuffer.length / 1024).toFixed(0)} KB)`);
}

// ================================================================
// 生成 .icns（macOS 图标容器，内容缩放到 82% 留出 Dock padding）
// ================================================================
// ICNS 文件结构：
//   4 bytes   魔数 "icns"
//   4 bytes   文件总大小 (big-endian uint32)
//   [entries]:
//     4 bytes   图标类型 (OSType, 如 "ic07")
//     4 bytes   条目大小 = 8 + data.length (big-endian uint32)
//     N bytes   PNG 数据

const ICNS_ENTRIES = [
  { type: 'ic11', size: 32 },
  { type: 'ic12', size: 64 },
  { type: 'ic07', size: 128 },
  { type: 'ic08', size: 256 },
  { type: 'ic09', size: 512 },
  { type: 'ic10', size: 1024 },
  { type: 'ic14', size: 512 }, // 较新格式，兼容 macOS 10.10+
];

function writeUint32BE(buf, offset, value) {
  buf.writeUInt32BE(value, offset);
}

async function generateIcns() {
  console.log('[generate-icons] Creating .icns (with 18% padding for Dock)...');

  // macOS Dock 图标视觉安全区域约为 82%，四周留白让图标与其他 App 对齐
  const contentScale = 0.82;

  // 生成所有尺寸的 PNG
  const entries = await Promise.all(
    ICNS_ENTRIES.map(async ({ type, size }) => {
      const data = await resizeContain(SOURCE, size, contentScale);
      return { type, data };
    })
  );

  // 计算总大小
  let totalSize = 8; // "icns" magic + size field
  for (const { data } of entries) {
    totalSize += 8 + data.length; // type(4) + entrySize(4) + data
  }

  // 写入 buffer
  const buf = Buffer.alloc(totalSize);
  buf.write('icns', 0, 'ascii');
  writeUint32BE(buf, 4, totalSize);

  let offset = 8;
  for (const { type, data } of entries) {
    const entrySize = 8 + data.length;
    buf.write(type, offset, 'ascii');
    writeUint32BE(buf, offset + 4, entrySize);
    data.copy(buf, offset + 8);
    offset += entrySize;
  }

  fs.writeFileSync(ICNS_OUT, buf);
  console.log(`[generate-icons]   -> ${ICNS_OUT} (${(buf.length / 1024).toFixed(0)} KB)`);
}

// ================================================================
// 生成 logo-dock.png（开发模式 macOS Dock 专用，带 padding）
// ================================================================
async function generateDockPng() {
  console.log('[generate-icons] Creating logo-dock.png (512x512, 18% padding for Dock)...');
  const data = await resizeContain(SOURCE, 512, 0.82);
  fs.writeFileSync(DOCK_PNG_OUT, data);
  console.log(`[generate-icons]   -> ${DOCK_PNG_OUT} (${(data.length / 1024).toFixed(0)} KB)`);
}

// ================================================================
// Main
// ================================================================
async function main() {
  if (!fs.existsSync(SOURCE)) {
    console.error(`[generate-icons] ERROR: Source file not found: ${SOURCE}`);
    process.exit(1);
  }

  console.log(`[generate-icons] Source: ${SOURCE} (${(fs.statSync(SOURCE).size / 1024).toFixed(0)} KB)`);

  await generateIco();
  await generateIcns();
  await generateDockPng();

  console.log('[generate-icons] Done.');
}

main().catch((err) => {
  console.error('[generate-icons] ERROR:', err.message);
  process.exit(1);
});
