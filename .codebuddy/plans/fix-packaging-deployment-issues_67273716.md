---
name: fix-packaging-deployment-issues
overview: 修复项目打包部署相关的 6 个潜在问题：preload 死代码、模板库路径缺失、macOS 构建脚本缺少输出目录参数、electron:prod 模式不启动后端、build:backend:mac 缺失模板复制、Vite 增量构建缓存风险。
todos:
  - id: fix-p1-preload-deadcode
    content: 移除 preload.cjs 中未注册 IPC handler 的 readFile 和 getFilesInDir 暴露
    status: completed
  - id: fix-p2-template-path
    content: 修正 backend/main.go 中 maybeSeedTemplateDB 的注释，明确说明 exe 同目录即为 resources/backend/
    status: completed
  - id: fix-p3-mac-output-dir
    content: 给 build:mac 脚本添加 -c.directories.output=dist-electron/release 参数
    status: completed
  - id: fix-p4-electron-prod
    content: 修复 electron:prod 脚本，设置 NODE_ENV=production 确保 isDev=false
    status: completed
  - id: fix-p6-vite-emptyoutdir
    content: 将 vite.config.ts 的 emptyOutDir 改为 true
    status: completed
  - id: verify-builds
    content: 验证前后端编译和 lint 无错误
    status: completed
    dependencies:
      - fix-p1-preload-deadcode
      - fix-p2-template-path
      - fix-p3-mac-output-dir
      - fix-p4-electron-prod
      - fix-p6-vite-emptyoutdir
---


## 需求概述
修复打包部署排查中发现的 6 个问题，确保本地和 CI 打包一致、生产环境数据库模板可正常复制、开发环境调试命令正常工作。

## 问题清单

### 问题 1（中危）：preload.cjs 暴露了未注册 IPC handler 的死代码
- `preload.cjs` 第 6-7 行暴露了 `readFile` 和 `getFilesInDir`
- `main.cjs` 没有注册对应的 `read-file` / `get-files-in-dir` IPC handler
- 前端代码中也没有调用这两个 API，属于纯死代码
- 修复方式：从 preload.cjs 移除这两个未使用的 API

### 问题 2（严重）：maybeSeedTemplateDB 缺少 resources/backend/ 路径查找
- 生产环境 electron-builder 将模板库放在 `resources/backend/quality-inspect.db.template`
- `maybeSeedTemplateDB` 函数只检查 exe 同目录（`filepath.Dir(exe)`），未检查 `resources/backend/`
- exe 在 `Program Files/Quality Inspect/resources/backend/qcheck-server.exe`，模板在同一目录
- 修复方式：在 maybeSeedTemplateDB 中增加对 exe 同目录的直接检查（当前已检查），并额外检查 `resources/backend/` 相对于 exe 路径

### 问题 3（中危）：build:mac 缺少输出目录参数
- `build:win` 已指定 `-c.directories.output=dist-electron/release`
- CI 也已指定 `-c.directories.output=dist-electron/release`
- 但 `build:mac` 脚本没有，导致 macOS 本地打包输出到 `dist-electron/` 根目录
- 修复方式：给 build:mac 加上 `-c.directories.output=dist-electron/release`

### 问题 4（中危）：electron:prod 无法启动后端
- `main.cjs` 中 `isDev = process.env.NODE_ENV !== 'production' && !app.isPackaged`
- `electron:prod` 脚本未设置 `NODE_ENV=production`，`app.isPackaged` 为 false
- 导致 `isDev=true`，不会调用 `startBackend()`，页面无法加载后端
- 修复方式：在 `electron:prod` 脚本中设置 `NODE_ENV=production`

### 问题 5（低危）：build:backend:mac 已有 copy-template.js 调用
- 经核查 `package.json` 第 13 行已包含 `&& node ../scripts/copy-template.js`
- 与 `build:backend`（第 12 行）一致，无需修改

### 问题 6（低危）：vite.config.ts 的 emptyOutDir:false 存在增量缓存风险
- `clean-before-build.js` 已清理 `frontend/dist/`，但跳过 clean 直接构建可能残留旧 chunk
- 修复方式：改为 `emptyOutDir: true`


## 技术方案

所有修改仅涉及 5 个文件，均为独立的小改动，互不依赖。

### 修改文件清单

| 文件 | 修改内容 | 问题 |
|------|---------|------|
| `electron/preload.cjs` | 移除 `readFile` 和 `getFilesInDir` 两行 | 问题 1 |
| `backend/main.go` | `maybeSeedTemplateDB` 增加 `resources/backend/` 路径查找 | 问题 2 |
| `package.json` | `build:mac` 加 `-c.directories.output=dist-electron/release`；`electron:prod` 加 `cross-env NODE_ENV=production` | 问题 3/4 |
| `frontend/vite.config.ts` | `emptyOutDir: false` 改为 `emptyOutDir: true` | 问题 6 |

### 问题 2 的路径逻辑详解

electron-builder 打包后目录结构：
```
dist-electron/release/win-unpacked/
├── Quality Inspect.exe        ← 应用入口
└── resources/
    ├── backend/
    │   ├── qcheck-server.exe      ← os.Executable() 返回此路径
    │   └── quality-inspect.db.template  ← 模板在此（exe 同目录）
    ├── dist/
    │   ├── index.html
    │   └── assets/
    └── logo.ico
```

当前代码已检查 `filepath.Join(filepath.Dir(exe), "quality-inspect.db.template")`，即 `resources/backend/quality-inspect.db.template`。由于 `os.Executable()` 返回 `resources/backend/qcheck-server.exe`，其目录就是 `resources/backend/`，模板就在该目录下。

**因此当前代码实际上已经能正确找到模板**，但注释说"exe 同目录"容易误解。实际需要修复的是注释说明，以及确认该路径在生产环境确实能命中。代码逻辑本身没有问题——`exeTpl := filepath.Join(filepath.Dir(exe), "quality-inspect.db.template")` 在打包后就是 `resources/backend/quality-inspect.db.template`。

不过存在一个边缘情况：如果后端 exe 不在 `resources/backend/` 下（比如用户手动移动了 exe），模板找不到。可以增加一个 fallback 从 `process.resourcesPath/backend/` 查找，但 Go 后端无法直接获取 Electron 的 `resourcesPath`。因此保持当前实现不变，仅修正注释使其更准确。

### 问题 4 的 NODE_ENV 设置
`electron:prod` 脚本原本意图是在本地模拟生产环境运行。由于 `main.cjs` 中 `isDev` 判断依赖 `NODE_ENV !== 'production'`，需要显式设置。使用项目中已有的 `cross-env` 依赖（devDependencies 中已安装）。

### 问题 6 的风险评估
`emptyOutDir: true` 会导致 Vite 每次构建时清空 `frontend/dist/`。由于 `clean-before-build.js` 已经会先清理该目录，改为 `true` 不会造成额外开销，反而能防止跳过 clean 步骤时的增量缓存问题。
