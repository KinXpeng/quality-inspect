# Quality Inspect — AI 驱动的代码质量检测工具

[![Build & Package](https://github.com/quality-inspect/quality-inspect/actions/workflows/build.yml/badge.svg)](https://github.com/quality-inspect/quality-inspect/actions/workflows/build.yml)

**Quality Inspect** 是一款基于 AI 的桌面端代码质量检测工具。它将检查规则与AI大模型结合，通过两阶段智能扫描（文件筛选 + 逐文件深度分析）自动发现代码中的规范问题、潜在缺陷和安全隐患。

> 🖥️ Electron + React + Go 构建，本地 SQLite 存储，AI 驱动扫描。

---

## 核心特性

- **AI 智能扫描** — 两阶段扫描流程：AI 先筛选可疑文件，再逐文件深度分析，精准定位问题
- **36 条内置规则** — 覆盖 HTML / CSS / JS / TS / React / Vue / 安全 / 工程化等领域，开箱即用
- **Markdown 自定义规则** — 用 Markdown 编写团队规范文档，AI 自动解析为可执行检查项
- **多 AI 提供商** — 支持 DeepSeek / OpenAI / 智谱 GLM 及任意 OpenAI 兼容接口
- **六维度质量评分** — 从代码规范、潜在缺陷、性能、安全、可维护性、工程化六个维度量化评分
- **技术债估算** — 按问题等级自动估算修复工时，生成优先级改进建议
- **多格式报告导出** — 支持 HTML / JSON / Markdown / SARIF 四种格式，可接入 CI/CD 流程
- **检查方案管理** — 保存和切换不同的规则组合方案（安全审计、上线前检查、重构评估等）
- **暗色模式** — 浅色 / 深色 / 跟随系统 三种主题
- **跨平台** — Windows (NSIS) / macOS Intel (DMG) / macOS Apple Silicon (DMG)

---

## 技术栈

| 层 | 技术 |
|---|------|
| 桌面框架 | Electron 31 |
| 前端 | React 18 + TypeScript + Tailwind CSS + Recharts + Zustand |
| 后端 | Go 1.23 + SQLite（纯 Go，无 CGO） |
| AI | OpenAI 兼容协议（DeepSeek / GLM / OpenAI / 自定义） |
| 打包 | electron-builder |

---

## 架构

```
┌─────────────────────────────────────────────────────┐
│                   Electron Shell                     │
│  ┌──────────────────┐  ┌─────────────────────────┐  │
│  │   React 前端       │  │   Go 后端服务 (:9527)     │  │
│  │   (Vite + TS)     │◄─┤                         │  │
│  │                   │  │   • AI 扫描服务（核心）    │  │
│  │   仪表盘 / 结果     │  │   • 规则解析与管理        │  │
│  │   规则管理 / 报告    │  │   • 质量评分与改进建议    │  │
│  │   项目管理 / 设置    │  │   • SQLite 本地存储      │  │
│  └──────────────────┘  └─────────────────────────┘  │
└─────────────────────────────────────────────────────┘
```

**扫描流程：**

```
选择规则 → AI 筛选可疑文件（Triage）→ AI 逐文件深度分析 → 质量评分 → 报告导出
```

---

## 快速开始

### 环境要求

- **Node.js** >= 20
- **Go** >= 1.23
- **npm** >= 9

### 克隆项目

```bash
git clone https://github.com/quality-inspect/quality-inspect.git
cd quality-inspect
```

### 安装依赖

```bash
# 根目录依赖（Electron + electron-builder + 图标生成工具）
npm install

# 前端依赖
cd frontend && npm install && cd ..

# Go 后端依赖
cd backend && go mod download && cd ..
```

### 启动开发模式

```bash
# 同时启动前端 Vite 开发服务器 + Go 后端
npm run dev
```

- 前端：`http://localhost:5173`
- 后端 API：`http://localhost:9527`

### 启动桌面应用（开发模式）

```bash
npm run electron:dev
```

---

## 使用说明

### 1. 配置 AI 提供商

在「设置」页面配置 AI 服务（必须先配置才能执行扫描）：

- 选择提供商（DeepSeek / OpenAI / 智谱 GLM / 自定义）
- 填写 API Endpoint、API Key 和模型名称
- 点击「测试连接」验证配置

> **注意**：仅支持 OpenAI 兼容协议的 API，不支持 Anthropic 协议。

### 2. 打开项目

在「项目」页面选择前端项目目录，系统自动识别：

- 框架：React / Vue / Angular / Svelte
- 构建工具：Vite / Webpack / Rollup / esbuild 等
- 语言：TypeScript / JavaScript / CSS / Vue 等

### 3. 选择检查规则

在「扫描」页面勾选要执行的规则，或从已保存的检查方案中选择。可用的规则包括：

- **36 条内置规则**：默认全部禁用，按需启用
- **自定义 Markdown 规则**：上传团队规范文档，AI 自动提取规则
- **检查方案**：保存常用规则组合，一键切换

### 4. 执行扫描

点击「开始扫描」，系统将：

1. **AI 筛选阶段** — 将全部文件路径和规则发给 AI，由 AI 判断哪些文件值得深度分析
2. **逐文件分析阶段** — 对筛选出的文件逐一发送代码和规则，AI 返回发现的问题

扫描进度通过 SSE 实时推送，可随时取消。

### 5. 查看结果

- **结果页** — 按等级筛选、搜索问题、查看代码上下文
- **质量页** — 六维度雷达图、技术债估算、分阶段改进建议（Quick Wins / 本周 / 本迭代）
- **报告页** — 导出 HTML / JSON / Markdown / SARIF 格式报告

---

## 项目结构

```
quality-inspect/
├── electron/                  # Electron 主进程
│   ├── main.cjs               # 窗口管理、后端进程生命周期
│   └── preload.cjs            # 安全的 IPC 桥接
├── frontend/                  # React 前端
│   └── src/
│       ├── components/        # 页面组件
│       │   ├── layout/        #   应用布局与导航
│       │   ├── dashboard/     #   首页仪表盘
│       │   ├── project/       #   项目管理
│       │   ├── scanner/       #   扫描配置与执行
│       │   ├── rules/         #   规则管理
│       │   ├── results/       #   扫描结果
│       │   ├── quality/       #   质量分析
│       │   ├── reports/       #   报告导出
│       │   └── settings/      #   AI 配置
│       ├── store/             # Zustand 状态管理
│       ├── services/          # API 调用层
│       └── types/             # TypeScript 类型定义
├── backend/                   # Go 后端
│   ├── main.go                # HTTP 服务入口
│   └── internal/
│       ├── ai/                # AI 服务（扫描核心，含熔断/重试/限流）
│       ├── api/               # REST API 路由（29 个端点）
│       ├── checker/            # 检查引擎（预留）
│       ├── models/            # 数据模型
│       ├── quality/           # 质量评分与技术债
│       ├── report/            # 报告生成（HTML/JSON/MD/SARIF）
│       ├── rules/             # 内置规则与 Markdown 规则解析
│       ├── scanner/           # 文件扫描与项目检测
│       └── store/             # SQLite 存储层
├── scripts/                   # 构建辅助脚本
│   ├── generate-icons.js      #   图标生成（logo.ico / logo.icns）
│   └── clean-before-build.js  #   打包前清理
├── docs/                      # 文档
└── .github/workflows/         # CI/CD（GitHub Actions）
```

---

## 构建与打包

### 本地构建

```bash
# 构建前端
npm run build:frontend

# 构建 Go 后端
npm run build:backend          # Windows
npm run build:backend:mac      # macOS（交叉编译 Intel）

# 生成图标
npm run generate:icons

# 打包桌面应用
npm run build:win              # → dist-electron/*.exe (NSIS)
npm run build:mac              # → dist-electron/*.dmg
```

### CI 自动构建

推送代码到 `master`/`main` 分支自动触发构建，产物矩阵：

| 平台 | 格式 | 架构 | Runner |
|------|------|------|--------|
| Windows | `.exe` (NSIS) | x64 | `windows-latest` |
| macOS Intel | `.dmg` | x64 | `macos-13` |
| macOS Apple Silicon | `.dmg` | arm64 | `macos-latest` |

打 `v*` 标签时自动创建 GitHub Release 并附上安装包。

---

## 数据存储

- **规则与配置** — SQLite 本地数据库（`quality-inspect.db`）
- **扫描记录** — SQLite，含完整扫描结果 JSON
- **AI 密钥** — 加密存储于 SQLite，API 返回时自动脱敏
- **检查方案** — SQLite 持久化 + localStorage 缓存

新用户首次运行时会从 `quality-inspect.db.template` 初始化空数据库，不含任何他人数据。

---

## 常见问题

### 扫描需要联网吗？

**需要。** 核心扫描流程由 AI 大模型驱动，需要访问 AI 提供商的 API。只有规则管理、扫描记录查看、报告导出等不需要网络。

### 支持哪些 AI 提供商？

任何兼容 OpenAI Chat Completions 协议的 API，已测试：

- DeepSeek（`api.deepseek.com`）
- 智谱 GLM（`open.bigmodel.cn`）
- OpenAI（`api.openai.com`）
- 其他兼容接口（如 Ollama、vLLM、LocalAI 等本地部署方案）

### 不支持 Anthropic（Claude）吗？

当前版本不支持。后端会检测 `/anthropic` 和 `/v1/messages` 端点并给出提示。

### 内置规则为什么默认禁用？

每次后端启动时会将所有内置规则重置为禁用状态，用户需要在「扫描」页面按需启用。这样可以避免不相关的规则干扰 AI 分析，让每次扫描聚焦于真正关心的检查项。

---

## License

MIT
