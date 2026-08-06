---
name: fix-file-lock-auto-cleanup
overview: 优化 clean-before-build.js，通过 PowerShell 精确查找占用目标文件的进程并强杀，解决每次打包都需要手动关闭应用的问题。
todos:
  - id: add-find-locking-processes
    content: 新增 findLockingProcesses() 函数：在 Windows 上用 PowerShell 查询 Modules 找出锁住目标目录文件的进程，非 Windows 用 lsof/fuser
    status: completed
  - id: extend-kill-names-and-substring-match
    content: 扩展 KILL_NAMES 列表并改造 kill() 函数：从精确匹配改为子串匹配，增加 forceKillAll() 兜底函数
    status: completed
  - id: improve-retry-logic
    content: 改造 removeTargets() 函数：删除前调用 findLockingProcesses 精准杀进程，等待时间增加到 2000ms，重试次数增加到 10 次
    status: completed
    dependencies:
      - add-find-locking-processes
      - extend-kill-names-and-substring-match
  - id: enhance-remove-dir
    content: 增强 removeDir() 函数：增加 PowerShell Remove-Item 和 robocopy 镜像空目录两种兜底删除方式
    status: completed
  - id: verify-clean-script
    content: 验证改造后的清理脚本：确认语法正确，各平台逻辑路径完整
    status: completed
    dependencies:
      - improve-retry-logic
      - enhance-remove-dir
---

## 问题描述
每次运行 `npm run build:win` 时，`dist-electron\release` 目录被占用（通常是被之前调试运行过的 Quality Inspect 应用或其后端进程锁住），`clean-before-build.js` 重试5次都无法删除，最终导致 electron-builder 在覆盖 `app.asar` 时报 `The process cannot access the file because it is being used by another process` 错误。

## 核心需求
改造 `clean-before-build.js` 的进程查杀逻辑，使其能够：
1. **精准定位**：找到所有锁住目标目录中文件的进程（而非靠进程名猜测）
2. **自动终止**：杀死这些进程后自动清理目录
3. **充分等待**：给 Windows 足够时间释放文件句柄
4. **兜底保障**：即使精准定位失败，也能通过更全面的进程名匹配 + 更长的等待时间来完成清理

## 改造范围
仅修改 `scripts/clean-before-build.js` 一个文件，不影响其他任何模块。


## 技术方案

### 核心思路：两层查杀策略

**第一层（精准定位）**：在 Windows 上使用 PowerShell 脚本，通过 `Get-Process` 遍历所有进程，对每个进程检查其加载的 Modules（DLL/文件），如果模块路径包含目标目录（`dist-electron`），则记录该进程并强制终止。这是最精准的方式——只杀真正锁住文件的那个进程。

**第二层（广度覆盖）**：如果精准定位没有找到任何进程（某些情况下 Windows 文件锁可能不体现在 Modules 中），回退到增强版进程名匹配。将 KILL_NAMES 扩展为覆盖所有可能的形式，并使用子串匹配（而非精确匹配）来避免漏杀。

### 具体改动

#### 1. 新增 `findLockingProcesses(targetDir)` 函数
在 Windows 上执行 PowerShell 脚本：
```powershell
Get-Process | ForEach-Object {
    $proc = $_
    try {
        $modules = $_.Modules | Where-Object { $_.FileName -like '*<targetDir>*' }
        if ($modules) {
            Write-Output "$($proc.Id):$($proc.ProcessName)"
        }
    } catch { }
}
```
返回所有锁住目标目录文件的进程 PID 和名称列表。

在非 Windows 平台使用 `lsof` 或 `fuser` 命令查找。

#### 2. 扩展 KILL_NAMES
从 4 个精确名扩展为包含子串匹配的列表：
- `electron` → 匹配 `electron.exe`、`Electron.exe` 等
- `quality` → 匹配 `Quality Inspect.exe`、`quality-inspect-server.exe` 等  
- `qcheck` → 匹配 `qcheck-server.exe` 等
- `app-builder` → 匹配 `app-builder.exe` 等

#### 3. 改造 `kill()` 函数
- 改用子串匹配（`baseName.includes(n)` 替代 `baseName === n`）
- 增加 `forceKillAll()` 函数：不依赖进程名匹配，直接用 `taskkill /f /im electron.exe` 等命令强制终止所有同名进程

#### 4. 改造 `removeTargets()` 函数
- 删除前先调用 `findLockingProcesses()` 精准定位
- 精准定位到的进程直接 `taskkill /f /pid`
- 杀进程后等待时间从 400ms 增加到 2000ms（Windows 释放文件句柄通常需要 1-2 秒）
- 重试次数从 5 次增加到 10 次
- 最大等待时间从 4000ms 增加到 20000ms

#### 5. 增强 `removeDir()` 函数
- 在 `fs.rmSync` 和 `rd /s /q` 都失败后，增加第三层尝试：用 PowerShell `Remove-Item -Recurse -Force` 命令
- 如果仍然失败，用 `robocopy` 镜像空目录技巧（Windows 上最后的兜底手段）

### 关键设计决策

| 决策 | 理由 |
|------|------|
| 优先用 PowerShell Modules 查询而非进程名 | 精准定位，不误杀其他 Electron 应用 |
| 保留进程名匹配作为 fallback | Modules 查询在部分 Windows 版本可能失败（权限/性能计数器问题） |
| 等待时间从 400ms 增加到 2000ms | Windows 进程终止后文件句柄释放有延迟，实测 1-2 秒才稳定 |
| 重试次数从 5 增加到 10 | 配合更长的等待时间，给足释放窗口 |
| 不中断打包流程 | 保持原有设计：清理失败只是警告，不阻塞打包 |

### 性能影响
- PowerShell Modules 查询可能耗时 2-5 秒（遍历所有进程），但只在删除失败时才触发，不影响正常打包速度
- 总体 prebuild 阶段在目录被占用时可能多花 10-15 秒，换来的是不再需要手动干预

