# QCheck — 前端代码质量检测工具

[![Build & Package](https://github.com/qcheck/qcheck/actions/workflows/build.yml/badge.svg)](https://github.com/qcheck/qcheck/actions/workflows/build.yml)

**QCheck** 是一款面向前端项目的桌面端代码质量检测工具，支持正则规则匹配与 AI 深度审查，帮助团队在编码阶段发现规范问题、潜在缺陷和安全隐患。

> 🖥️ 基于 Electron + React + Go 构建，全部检测能力本地执行，无需联网。

---

## 核心特性

- **一键全量扫描** — 打开项目即可启动检测，自动识别 React / Vue / TypeScript 等技术栈
- **AI 深度审查** — 接入大模型对代码逻辑、安全问题、架构设计做语义级分析
- **Markdown 规则文档** — 使用熟悉的 Markdown 格式编写自定义检查规则，降低门槛
- **内置规则库** — 覆盖 HTML / CSS / JS / TS / React / Vue / 工程化等前端全部领域
- **质量评分** — 六维度雷达图 + 百分制综合评分，量化项目健康度
- **报告导出** — 支持 HTML / JSON / Markdown / SARIF 多种格式
- **暗色模式** — 深色 / 浅色主题自由切换
- **离线运行** — 无需网络，数据完全本地存储

## 技术栈

| 层 | 技术 |
|---|------|
| 桌面框架 | Electron 31 |
| 前端 | React 18 + TypeScript + Tailwind CSS + Recharts |
| 后端 | Go 1.23 + SQLite (纯 Go, 无 CGO) |
| AI | 支持 OpenAI / DeepSeek / 自定义 provider |
| 打包 | electron-builder |

## 架构

```
┌──────────────────────────────────────────────────┐
│                  Electron Shell                   │
│  ┌─────────────────┐  ┌───────────────────────┐  │
│  │   React 前端      │  │   Go 后端服务 (9527)    │  │
│  │   (Vite + TS)    │◄─┤   • 扫描引擎            │  │
│  │                  │  │   • AI 审查服务          │  │
│  │   仪表盘 / 结果    │  │   • 规则解析与执行       │  │
│  │   规则管理 / 报告   │  │   • SQLite 存储         │  │
│  └─────────────────┘  └───────────────────────┘  │
└──────────────────────────────────────────────────┘
```

## 快速开始

### 环境要求

- **Node.js** >= 20
- **Go** >= 1.23
- **npm** >= 9

### 克隆项目

```bash
git clone https://github.com/qcheck/qcheck.git
cd qcheck
```

### 安装依赖

```bash
# 根目录依赖 (Electron + electron-builder)
npm install

# 前端依赖
cd frontend && npm install && cd ..

# Go 依赖（首次运行自动下载）
cd backend && go mod download && cd ..
```

### 启动开发模式

```bash
# 同时启动前端 Vite 开发服务器 + Go 后端
npm run dev
```

前端开发服务器运行在 `http://localhost:5173`，Go 后端运行在 `http://localhost:9527`。

### 启动桌面应用

```bash
# Electron + 开发模式前端
npm run electron:dev
```

## 构建与打包

### 本地构建

```bash
# 构建前端
npm run build:frontend

# 构建 Go 后端 (Windows)
npm run build:backend

# 打包桌面应用
npm run build:win    # Windows → .exe
npm run build:mac    # macOS → .dmg
```

### 跨平台产物

| 平台 | 格式 | 架构 |
|------|------|------|
| Windows | `.exe` (NSIS) | x64 |
| macOS Intel | `.dmg` | x64 |
| macOS Apple Silicon | `.dmg` | arm64 (M1/M2/M3) |

## 项目结构

```
qcheck/
├── electron/           # Electron 主进程
│   ├── main.cjs        # 窗口管理、后端进程生命周期
│   └── preload.cjs     # 安全的 IPC 桥接
├── frontend/           # React 前端
│   └── src/
│       ├── components/ # UI 组件
│       ├── services/   # API 调用层
│       ├── store/      # 状态管理
│       └── types/      # TypeScript 类型
├── backend/            # Go 后端
│   ├── main.go         # HTTP 服务入口
│   └── internal/
│       ├── api/        # REST API 路由
│       ├── ai/         # AI 审查服务
│       ├── checker/    # 检查引擎与评分
│       ├── models/     # 数据模型
│       ├── report/     # 报告生成
│       ├── rules/      # 内置规则与 Markdown 规则解析
│       ├── scanner/    # 文件扫描器
│       └── store/      # SQLite 存储层
├── .github/workflows/  # CI/CD (GitHub Actions)
└── docs/               # 文档
```

## 使用说明

1. 打开 QCheck，导入你的前端项目目录
2. 系统自动识别技术栈并推荐检查方案
3. 点击「开始扫描」执行全量检查
4. 查看问题列表、质量评分和图表分析
5. 配置 AI API Key 进行深度智能审查
6. 导出 HTML / JSON / SARIF 格式报告

## 注意事项

- **数据库本地存储**：AI API Key、检查方案、扫描历史均保存在本机 SQLite 数据库中，不会上传到任何地方
- **首次使用**：需要自行申请并配置 AI 服务商的 API Key（OpenAI / DeepSeek 等）
- **新克隆用户**：数据库从空的模板文件 `qcheck.db.template` 初始化，不包含任何他人数据

## License

MIT
