# 前端代码质量检查规则

## 规则组：JavaScript/TypeScript 规范

## [ERROR] MD-001: 禁止使用 console.log

- **匹配文件**: *.tsx, *.jsx, *.ts, *.js, *.vue
- **匹配模式**: console\.(log|debug|info)\s*\(
- **说明**: 生产代码中不应使用 console.log，应使用统一的日志工具
- **分类**: quality
- **等级**: error
- **修复建议**: 移除 console.log 或替换为项目统一的 logger

错误示例：
```javascript
console.log("debug info");
console.debug("test");
```

正确示例：
```javascript
logger.debug("debug info");
```

## [WARNING] MD-002: 禁止使用 var 声明变量

- **匹配文件**: *.tsx, *.jsx, *.ts, *.js, *.vue
- **匹配模式**: \bvar\s+
- **说明**: 使用 let 或 const 替代 var，避免变量提升导致的潜在问题
- **分类**: quality
- **等级**: warning
- **修复建议**: 将 var 替换为 let（可变变量）或 const（不可变变量）

错误示例：
```javascript
var count = 0;
var name = "test";
```

正确示例：
```javascript
let count = 0;
const name = "test";
```

## [WARNING] MD-003: 检测 TODO 注释

- **匹配文件**: *.tsx, *.jsx, *.ts, *.js, *.vue, *.css, *.scss, *.less, *.html
- **匹配模式**: (TODO|FIXME|HACK|XXX)\b
- **说明**: 代码中不应遗留未完成的 TODO/FIXME 注释，上线前应全部处理
- **分类**: quality
- **等级**: warning
- **修复建议**: 完成 TODO 对应的功能或创建 Issue 跟踪

## [ERROR] MD-004: 检测硬编码密码

- **匹配文件**: *.tsx, *.jsx, *.ts, *.js, *.vue
- **匹配模式**: (password|passwd|pwd|secret|token)\s*[:=]\s*['"][^'"]+['"]
- **说明**: 禁止在源码中硬编码密码、令牌等敏感信息，应从环境变量读取
- **分类**: security
- **等级**: error
- **修复建议**: 将敏感信息移至环境变量或配置中心

错误示例：
```javascript
const password = "admin123";
const token = "sk-abc123456";
```

正确示例：
```javascript
const password = process.env.APP_PASSWORD;
const token = process.env.API_TOKEN;
```

## [INFO] MD-005: 检测过长的函数

- **匹配文件**: *.tsx, *.jsx, *.ts, *.js
- **匹配模式**: function\s+\w+\s*\([^)]*\)\s*\{[^}]{500,}\}
- **说明**: 函数体超过 500 字符可能意味着职责过多，建议拆分
- **分类**: quality
- **等级**: info
- **修复建议**: 将大函数拆分为多个职责单一的小函数
