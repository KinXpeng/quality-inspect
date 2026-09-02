# Quality Inspect — AI 驱动的前后端代码质量审查平台

[![Build & Package](https://github.com/quality-inspect/quality-inspect/actions/workflows/build.yml/badge.svg)](https://github.com/quality-inspect/quality-inspect/actions/workflows/build.yml)

**Quality Inspect** 是一款基于 AI 大模型的桌面端代码质量审查工具。通过两阶段智能扫描（AI 文件分诊 + 逐文件深度分析），自动发现前端（React / Vue / Angular / Svelte / 小程序）与后端（Go / Python / Java / Rust / PHP 等）项目中的规范问题、潜在缺陷、安全隐患和性能瓶颈。

> 🖥️ Tauri 2 + React + Go + SQLite | AI 多模型支持 | 67 条内置规则 | 全栈覆盖

---

## 核心特性

- **AI 智能扫描** — 两阶段流程：AI 先筛选最可疑的文件（分诊），再逐文件深度分析，精准定位问题
- **67 条内置规则** — 覆盖前端（33 条）和后端（34 条），横跨代码规范、潜在缺陷、性能、安全、可维护性、工程化六大维度
- **全栈项目支持** — 自动识别 React / Vue / Angular / Svelte / 小程序等前端框架，以及 Go / Python / Java / Rust / PHP / Ruby / .NET 等后端语言及框架
- **Markdown 自定义规则** — 用 Markdown 编写团队规范文档，AI 自动解析为可执行检查项，轻松将团队编码规范落地为自动化检查
- **多 AI 提供商** — 内置 DeepSeek / OpenAI / 智谱 GLM 预设，支持任意 OpenAI 兼容接口的自定义配置
- **智能熔断与重试** — AI 调用具备熔断器保护，自动跳过不可用 Provider，确保扫描稳定性
- **六维度质量评分** — 从代码规范、潜在缺陷、性能、安全、可维护性、工程化六个维度量化评分，输出 S/A/B/C/D 等级
- **技术债估算** — 按问题等级自动估算修复工时，生成优先级改进建议（立即修复 / 本周 / 本迭代）
- **多格式报告导出** — 支持 HTML / JSON / Markdown / SARIF 四种格式，可接入 CI/CD 流程
- **检查方案管理** — 保存和切换不同的规则组合方案（安全审计、上线前检查、重构评估等），一键复用
- **暗色模式** — 浅色 / 深色 / 跟随系统，三档切换
- **跨平台桌面应用** — Windows (NSIS) / macOS Intel (DMG) / macOS Apple Silicon (DMG)，Rust 原生体验

---

## 内置规则一览

| 维度（6 个） | 前端（33 条） | 后端（34 条） | 示例规则 |
|---|---|---|---|
| 代码规范 | 6 条 | 5 条 | 使用 const/let 替代 var、Go 命名规范 |
| 潜在缺陷 | 6 条 | 6 条 | 缺少异步错误处理、空指针解引用 |
| 性能 | 5 条 | 5 条 | 列表缺少 key、N+1 查询问题 |
| 安全 | 6 条 | 8 条 | innerHTML XSS 风险、SQL 注入检测 |
| 可维护性 | 5 条 | 5 条 | 避免 any 类型、函数行数过长 |
| 工程化 | 5 条 | 5 条 | console.log 残留、print 调试残留 |

严重级别：Error（阻断） / Warning（建议修复） / Info（提示） / Hint（优化建议）

---

## 技术栈

| 层 | 技术 |
|---|---|
| 桌面框架 | Tauri 2（Rust） |
| 前端 | React 18 + TypeScript + Tailwind CSS + Recharts + Zustand |
| 后端 | Go 1.23 + SQLite（纯 Go，无 CGO） |
| AI | OpenAI 兼容协议（DeepSeek / GLM / OpenAI / 自定义） |
| 打包 | Tauri bundler |

---

## 架构

```
┌─────────────────────────────────────────────────────────┐
│                      Tauri Shell                          │
│  ┌─────────────────────┐  ┌────────────────────────────┐ │
│  │   React 前端          │  │   Go 后端服务 (:9527)      │ │
│  │   (Vite + TS)        │◄─┤                            │ │
│  │                      │  │   • AI 扫描引擎（核心）    │ │
│  │   仪表盘 / 扫描配置    │  │   • 文件扫描与项目识别    │ │
│  │   结果与质量分析       │  │   • 规则管理与 MD 解析    │ │
│  │   报告导出 / 设置      │  │   • 质量评分与技术债      │ │
│  └─────────────────────┘  │   • SQLite 本地存储        │ │
│                            └────────────────────────────┘ │
└─────────────────────────────────────────────────────────┘
```

**扫描流程：**

```
选择规则 → AI 文件分诊 → AI 逐文件深度分析 → 质量评分 → 报告导出
```

---

## 快速开始

### 环境要求

- **Node.js** >= 20
- **Go** >= 1.23
- **npm** >= 9

### 克隆并安装

```bash
git clone https://github.com/quality-inspect/quality-inspect.git
cd quality-inspect

# 根目录依赖（Tauri CLI 需另行安装）
npm install
cargo install tauri-cli --version '^2' --locked

# 前端依赖
cd frontend && npm install && cd ..

# Go 后端依赖
cd backend && go mod download && cd ..
```

### 启动 Web 开发模式

```bash
npm run dev
```

- 前端：`http://localhost:5173`
- 后端 API：`http://localhost:9527`

### 启动桌面应用（开发模式）

```bash
npm run tauri:dev
```

这会同时启动 Go 后端、Vite 前端开发服务器和 Tauri 窗口。

---

## 使用说明

### 1. 配置 AI 提供商

在「设置」页面配置 AI 服务（**必须先配置才能执行扫描**）：

- 选择预设提供商（DeepSeek / OpenAI / 智谱 GLM）或添加自定义兼容接口
- 填写 API Endpoint、API Key 和模型名称
- 点击「测试连接」验证配置
- 支持同时配置多个 Provider，扫描时自动选择可用的

> **注意**：仅支持 OpenAI 兼容协议的 API（`/v1/chat/completions`），不支持 Anthropic 协议。

### 2. 打开项目

在「项目」页面选择任意目录，系统自动识别：

- **前端项目**：框架（React / Vue / Angular / Svelte / 小程序）、构建工具（Vite / Webpack 等）、语言（TS / JS / CSS 等）
- **后端项目**：语言和框架（Go / Gin / Python / Django / Java / Spring Boot / Rust 等）

### 3. 选择规则与扫描

在「扫描」页面：

- 按项目类型（前端/后端/全栈）自动筛选适用规则
- 按六大维度自由勾选检查项，或使用已保存的检查方案一键切换
- 支持上传 Markdown 格式的团队规范文档，AI 自动提取为自定义规则
- 点击「确认并扫描」，查看实时进度

### 4. 查看结果与分析

- **结果页** — 按规则分组 / 列表两种视图，按严重级/类别/关键字筛选，点击行号查看代码上下文
- **质量页** — 六维度雷达图、技术债工时估算、分阶段改进建议（Quick Wins / 本周 / 本迭代）
- **报告页** — 导出 HTML / JSON / Markdown / SARIF 格式报告，可接入 GitHub Code Scanning

---

## 项目结构

```
quality-inspect/
├── src-tauri/                    # Tauri Rust 桌面壳
│   ├── src/main.rs               #   窗口管理、Go 后端生命周期
│   ├── tauri.conf.json           #   桌面窗口与资源配置
│   └── Cargo.toml                #   Rust 依赖
├── frontend/                     # React 前端
│   └── src/
│       ├── components/
│       │   ├── dashboard/        #   首页仪表盘
│       │   ├── project/          #   项目管理（目录浏览/框架识别）
│       │   ├── scanner/          #   扫描配置与执行（规则选择/方案/SSE 进度）
│       │   ├── rules/            #   规则管理（内置+自定义 MD）
│       │   ├── results/          #   扫描结果（分组/列表/代码预览）
│       │   ├── quality/          #   质量分析（雷达图/技术债/改进建议）
│       │   ├── reports/          #   报告导出（HTML/JSON/MD/SARIF）
│       │   ├── settings/         #   AI 配置（多 Provider/测试连接）
│       │   ├── layout/           #   应用布局与导航
│       │   └── common/           #   通用组件（Modal/Pagination/EmptyState）
│       ├── store/                #   Zustand 状态管理（8 个切片）
│       ├── services/             #   API 调用层
│       └── types/                #   TypeScript 类型定义
├── backend/                      # Go 后端
│   ├── main.go                   #   HTTP 服务入口（:9527）
│   └── internal/
│       ├── ai/                   #   AI 服务（扫描核心/熔断/重试/限流）
│       ├── api/                  #   REST API 路由
│       ├── models/               #   数据模型
│       ├── quality/              #   质量评分与技术债估算
│       ├── report/               #   报告生成（HTML/JSON/MD/SARIF）
│       ├── rules/                #   内置规则（67条）+ Markdown 规则解析
│       ├── scanner/              #   文件扫描与项目检测
│       └── store/                #   SQLite 存储层
├── scripts/                      # 构建辅助脚本
├── docs/                         # 文档（含 Markdown 规则示例）
└── .github/workflows/            # CI/CD（GitHub Actions）
```

---

## 构建与打包

```bash
# 构建前端
npm run build:frontend

# 构建 Go 后端
npm run build:backend

# 生成应用图标（打包前会自动执行）
npm run generate:icons

# 完整打包桌面应用（会自动构建前端和 Go 后端）
npm run build

# 等价命令
npm run tauri:build
```

Windows 安装包输出到 `src-tauri/target/release/bundle/nsis/`，请分发其中的 `*-setup.exe`；
`src-tauri/target/release/quality-inspect.exe` 依赖同目录的 `_up_` 资源目录，不是单文件安装包。

### CI 自动构建矩阵

| 平台 | 格式 | 架构 |
|------|------|------|
| Windows | `.exe` (NSIS) | x64 |
| macOS Intel | `.dmg` | x64 |
| macOS Apple Silicon | `.dmg` | arm64 |

打 `v*` 标签时自动创建 GitHub Release。

---

## 数据存储

- **规则与配置** — SQLite 本地数据库（`quality-inspect.db`）
- **扫描记录** — SQLite，含完整结果 JSON
- **AI 密钥** — 加密存储于 SQLite，API 返回时自动脱敏
- **检查方案** — SQLite 持久化 + localStorage 缓存

新用户首次运行时会从 `quality-inspect.db.template` 自动初始化空数据库，不含任何他人数据。

---

## 常见问题

### macOS 打开 DMG 后提示「无法打开」或「已损坏」？

由于未使用 Apple Developer ID 证书签名，从 GitHub Release 下载的 DMG 首次打开会被 macOS Gatekeeper 拦截。请按以下任一方式打开（Windows 无此限制）：

**方式一：右键打开（推荐）**

1. 双击 DMG 挂载，将 `Quality Inspect.app` 拖入 `Applications`
2. 在 `Applications` 中**右键点击**应用 → 选择「打开」→ 在弹出的对话框中点击「打开」确认
3. 之后即可正常使用（仅首次需要）

**方式二：终端解除隔离**

```bash
xattr -dr com.apple.quarantine "/Applications/Quality Inspect.app"
```

执行后双击即可直接打开。

> 说明：应用已做 ad-hoc 签名，不会显示为「已损坏」。彻底免除该提示需要申请 Apple Developer 证书并在 CI 中配置 Developer ID 签名 + notarization。

### 扫描需要联网吗？

**需要。** 核心扫描流程由 AI 大模型驱动，需要访问 AI 提供商的 API。规则管理、扫描记录查看、报告导出等功能不需要网络。

### 支持哪些 AI 提供商？

任何兼容 OpenAI Chat Completions 协议（`/v1/chat/completions`）的 API，已测试：

- **DeepSeek**（`api.deepseek.com`）
- **智谱 GLM**（`open.bigmodel.cn`）
- **OpenAI**（`api.openai.com`）
- 其他兼容接口（如 Ollama、vLLM、LocalAI 等本地部署方案）

### 不支持 Anthropic（Claude）吗？

当前版本不支持。后端会检测 `/anthropic` 和 `/v1/messages` 端点并给出提示。

### 内置规则为什么默认禁用？

每次后端启动时会将所有内置规则重置为禁用状态。用户需在「扫描」页面按需启用，这样可以聚焦当前关心的检查项，避免不相关规则干扰 AI 分析。

---

## License

MIT
