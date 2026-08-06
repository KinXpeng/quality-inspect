import { NavLink, useLocation, useNavigate } from 'react-router-dom'
import type { ReactNode } from 'react'
import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useStore } from '../../store'
import {
  LayoutDashboard, FolderOpen, ShieldCheck,
  Search, BarChart3, FileText,
  ChevronLeft, Activity, Sun, Moon, Monitor, Settings,
  Cpu, Loader2, X,
} from 'lucide-react'
import clsx from 'clsx'
// 项目 logo —— Vite 会自动处理资源路径（dev: /src/assets/...，build: /assets/logo.[hash].png）
import logoUrl from '../../assets/images/logo.png'

const NAV_GROUPS = [
  {
    label: '概览',
    items: [
      { to: '/', icon: LayoutDashboard, label: '仪表盘' },
    ],
  },
  {
    label: '检测',
    items: [
      { to: '/project', icon: FolderOpen, label: '项目管理' },
      { to: '/rules', icon: ShieldCheck, label: '规则管理' },
      { to: '/scanner', icon: Search, label: '扫描检测' },
    ],
  },
  {
    label: '分析',
    items: [
      { to: '/results', icon: Activity, label: '检测结果' },
      { to: '/quality', icon: BarChart3, label: '质量分析' },
      { to: '/reports', icon: FileText, label: '报告导出' },
    ],
  },
]

// ============================================================
// 全局扫描进行中浮窗 —— 即使切换菜单离开扫描页也持续显示
// 让用户随时知道后台有扫描任务在跑，并可一键跳转或取消
// ============================================================

function ScanInProgressBanner() {
  const navigate = useNavigate()
  const isScanning = useStore(s => s.isScanning)
  const progress = useStore(s => s.scanProgress)
  const logs = useStore(s => s.scanLogs)
  const project = useStore(s => s.project)
  const cancelScan = useStore(s => s.cancelScan)
  const [cancelling, setCancelling] = useState(false)

  const pct = progress && progress.total > 0 ? Math.round((progress.current / progress.total) * 100) : 0
  const phaseText =
    progress?.phase === 'ai' ? 'AI 复核中' :
    progress?.phase === 'regex' ? '扫描中' :
    progress?.phase === 'triage' ? 'AI 分诊中' :
    progress?.phase === 'init' ? '准备中' :
    '处理中'

  const handleCancel = async (e: React.MouseEvent) => {
    e.stopPropagation()
    if (cancelling) return
    setCancelling(true)
    try {
      await cancelScan()
    } finally {
      setCancelling(false)
    }
  }

  if (!isScanning) return null

  return createPortal(
    <div
      role="status"
      aria-live="polite"
      className="fixed bottom-5 right-5 z-50 animate-fade-in-up"
      style={{ WebkitAppRegion: 'no-drag' } as React.CSSProperties}
    >
      <div
        onClick={() => navigate('/scanner')}
        className="group flex items-center gap-3 pl-3.5 pr-2 py-2.5 rounded-xl cursor-pointer
          bg-white/95 dark:bg-surface-800/95 backdrop-blur-md
          border border-brand-200/80 dark:border-brand-500/30
          shadow-xl shadow-brand-500/10 dark:shadow-black/40
          hover:shadow-2xl hover:border-brand-300 dark:hover:border-brand-500/50
          hover:-translate-y-0.5
          transition-all duration-200 min-w-[280px] max-w-[360px]"
      >
        {/* 旋转图标 */}
        <div className="relative w-9 h-9 flex-shrink-0 rounded-lg bg-brand-50 dark:bg-brand-500/15 flex items-center justify-center">
          <Loader2 size={16} className="text-brand-600 dark:text-brand-400 animate-spin" />
          <span className="absolute -top-0.5 -right-0.5 w-2 h-2 rounded-full bg-brand-500 animate-pulse" />
        </div>

        {/* 主体信息 */}
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-1.5">
            <span className="text-[13px] font-semibold text-surface-800 dark:text-surface-100 truncate">
              扫描进行中
            </span>
            <span className="text-[10px] font-mono text-brand-600 dark:text-brand-400 tabular-nums">
              {pct}%
            </span>
          </div>
          <div className="flex items-center gap-1 mt-0.5">
            <span className="text-[11px] text-surface-500 dark:text-surface-400 truncate">
              {project?.name ? `${project.name} · ` : ''}{phaseText}
            </span>
            <span className="text-[11px] text-surface-400 dark:text-surface-500 tabular-nums">
              · {logs.length} 条日志
            </span>
          </div>
          {/* 进度条 */}
          <div className="mt-1.5 h-1 rounded-full bg-surface-100 dark:bg-surface-700 overflow-hidden">
            <div
              className={clsx(
                'h-full transition-all duration-300',
                progress?.phase === 'ai'
                  ? 'bg-gradient-to-r from-purple-500 to-purple-600'
                  : 'bg-gradient-to-r from-brand-500 to-brand-600',
              )}
              style={{ width: `${pct}%` }}
            />
          </div>
        </div>

        {/* 取消按钮 */}
        <button
          type="button"
          onClick={handleCancel}
          disabled={cancelling}
          title="取消扫描"
          className="flex-shrink-0 w-7 h-7 rounded-md flex items-center justify-center
            text-surface-400 dark:text-surface-500
            hover:text-red-600 hover:bg-red-50
            dark:hover:text-red-400 dark:hover:bg-red-500/10
            transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {cancelling ? (
            <Loader2 size={14} className="animate-spin" />
          ) : (
            <X size={14} />
          )}
        </button>
      </div>
    </div>,
    document.body,
  )
}

export default function Layout({ children }: { children: ReactNode }) {
  const sidebarOpen = useStore(s => s.sidebarOpen)
  const toggleSidebar = useStore(s => s.toggleSidebar)
  const location = useLocation()

  // 主内容滚动容器引用 —— 用于切换路由时复位到顶部
  const contentScrollRef = useRef<HTMLDivElement>(null)

  // 路由变化时，主内容区滚动到顶部（避免上一个页面滚动位置被保留）
  useEffect(() => {
    if (contentScrollRef.current) {
      contentScrollRef.current.scrollTo({ top: 0, behavior: 'auto' })
    }
  }, [location.pathname])

  const theme = useStore(s => s.theme)
  const setTheme = useStore(s => s.setTheme)
  const darkMode = useStore(s => s.darkMode)
  const backendOnline = useStore(s => s.backendOnline)

  // 收起态 hover tooltip —— 用 portal 渲染到 body，绕过 aside 的 overflow-hidden 裁剪
  const [tooltip, setTooltip] = useState<{ label: string; x: number; y: number; visible: boolean } | null>(null)
  const handleEnter = (e: React.MouseEvent<HTMLElement>, label: string) => {
    if (sidebarOpen) return
    const rect = e.currentTarget.getBoundingClientRect()
    setTooltip({ label, x: rect.right + 12, y: rect.top + rect.height / 2, visible: true })
  }
  const handleLeave = () => setTooltip(null)

  return (
    <div className="flex h-full overflow-hidden bg-surface-50 dark:bg-surface-950">
      {/* 侧边栏 —— 渐变背景 + 右侧悬浮收起按钮 */}
      <aside className={clsx(
        'flex flex-col border-r border-surface-200/80 dark:border-surface-800/50 transition-all duration-300 spring relative z-20 overflow-hidden',
        'bg-gradient-to-b from-white via-white to-surface-50/60 dark:from-surface-950 dark:via-surface-950 dark:to-surface-950',
        sidebarOpen ? 'w-56' : 'w-[68px]'
      )}>
        {/* 顶部彩色装饰线 */}
        <div className="absolute top-0 left-0 right-0 h-[2px] bg-gradient-to-r from-brand-400 via-brand-500 to-cyber-400 opacity-80 dark:opacity-60 pointer-events-none z-10" />
        {/* 侧边栏右侧装饰光晕 */}
        <div className="absolute top-20 -right-8 w-32 h-32 bg-brand-400/10 dark:bg-brand-500/8 rounded-full blur-3xl pointer-events-none" />
        <div className="absolute bottom-20 -right-12 w-32 h-32 bg-cyber-400/10 dark:bg-cyber-500/8 rounded-full blur-3xl pointer-events-none" />

        {/* 收起/展开按钮 —— 悬浮在右侧边线上 */}
        <button
          onClick={toggleSidebar}
          className={clsx(
            'absolute top-1/2 -translate-y-1/2 z-30',
            'flex items-center justify-center',
            'h-6 w-3 rounded-l-md border border-r-0',
            'bg-white dark:bg-surface-900',
            'border-surface-200 dark:border-surface-700',
            'text-surface-400 dark:text-surface-500',
            'hover:text-brand-600 hover:border-brand-300 hover:bg-brand-50/60',
            'dark:hover:text-brand-400 dark:hover:border-brand-500/50 dark:hover:bg-brand-500/10',
            'transition-all duration-200',
            'shadow-sm',
            'right-0'
          )}
          title={sidebarOpen ? '收起菜单' : '展开菜单'}
          aria-label={sidebarOpen ? '收起菜单' : '展开菜单'}
        >
          <ChevronLeft
            size={12}
            className={clsx('transition-transform duration-300', !sidebarOpen && 'rotate-180')}
          />
        </button>

        {/* Logo 区域 */}
        <div className={clsx(
          'flex items-center h-16 border-b border-surface-200/60 dark:border-surface-800/40 flex-shrink-0 relative',
          sidebarOpen ? 'px-5' : 'justify-center'
        )}>
          <div className="flex items-center gap-3 group min-w-0">
            <img
              src={logoUrl}
              alt="QI Logo"
              className="w-8 h-8 object-contain flex-shrink-0"
              draggable={false}
            />
            {sidebarOpen && (
              <div className="flex flex-col leading-tight animate-fade-in min-w-0">
                <span className="font-extrabold text-[15px] text-surface-900 dark:text-surface-100 tracking-tight">
                  Quality Inspect
                </span>
                <div className="flex items-center gap-1.5 text-[10px] text-surface-400 dark:text-surface-500 tracking-[0.08em] font-medium">
                  <Cpu size={9} className="text-brand-500" />
                  <span className="font-mono">v1.0 · CODE.AI</span>
                </div>
              </div>
            )}
          </div>
        </div>

        {/* 导航 */}
        <nav className="flex-1 py-5 px-3 overflow-y-auto relative">
          {NAV_GROUPS.map((group, gIdx) => (
            <div key={group.label} className={sidebarOpen ? 'mb-5 last:mb-0' : 'mb-3 last:mb-0'}>
              {sidebarOpen ? (
                /* 展开态：编号 + 标签 + 渐变分隔线 */
                <div className="px-3 pb-1.5 flex items-center gap-2">
                  <span className="font-mono text-[9px] font-semibold text-brand-500/70 dark:text-brand-400/60 tabular-nums">
                    0{gIdx + 1}
                  </span>
                  <span className="text-[10px] font-bold uppercase tracking-[0.12em] text-surface-400 dark:text-surface-500">
                    {group.label}
                  </span>
                  <span className="flex-1 h-px bg-gradient-to-r from-surface-200/80 to-transparent dark:from-surface-700/50" />
                </div>
              ) : (
                /* 收起态：细分隔线 + 居中圆点（保留模块分组感） */
                <div className="mx-3 mb-2 flex items-center justify-center">
                  <span className="h-px w-6 bg-surface-200/80 dark:bg-surface-700/50" />
                </div>
              )}
              {group.items.map(item => {
                const active = item.to === '/'
                  ? location.pathname === '/'
                  : location.pathname.startsWith(item.to)
                return (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    end={item.to === '/'}
                    onMouseEnter={(e) => handleEnter(e, item.label)}
                    onMouseLeave={handleLeave}
                    className={clsx(
                      'group relative flex items-center gap-3 rounded-lg text-sm font-medium transition-colors duration-150 mb-0.5 last:mb-0',
                      sidebarOpen ? 'px-3 py-2.5' : 'px-3 py-2.5 justify-center',
                      active
                        ? 'bg-brand-50/70 text-brand-700 dark:bg-brand-500/15 dark:text-brand-400'
                        : 'text-surface-500 hover:bg-surface-100/60 hover:text-surface-800 dark:hover:bg-surface-800/40 dark:hover:text-surface-200'
                    )}
                  >
                    {/* 激活指示条 */}
                    {active && (
                      <span className="absolute left-0 top-1/2 -translate-y-1/2 w-[2px] h-4 rounded-r-full bg-brand-500 dark:bg-brand-400" />
                    )}
                    <item.icon
                      size={18}
                      className={clsx(
                        'flex-shrink-0 transition-colors',
                        active ? 'text-brand-600 dark:text-brand-400' : '',
                      )}
                    />
                    {sidebarOpen && <span className="whitespace-nowrap flex-1">{item.label}</span>}
                  </NavLink>
                )
              })}
            </div>
          ))}
        </nav>

        {/* 设置入口 */}
        <NavLink
          to="/settings"
          onMouseEnter={(e) => handleEnter(e, '设置')}
          onMouseLeave={handleLeave}
          className={({ isActive }) => clsx(
            'group relative flex items-center gap-3 rounded-lg text-sm font-medium transition-colors duration-150 mx-3 mb-1',
            sidebarOpen ? 'px-3 py-2.5' : 'px-3 py-2.5 justify-center',
            isActive
              ? 'bg-brand-50/70 text-brand-700 dark:bg-brand-500/15 dark:text-brand-400'
              : 'text-surface-400 hover:bg-surface-100/60 hover:text-surface-700 dark:hover:bg-surface-800/40 dark:hover:text-surface-200'
          )}
        >
          <Settings size={18} className="flex-shrink-0" />
          {sidebarOpen && <span className="whitespace-nowrap">设置</span>}
        </NavLink>

        {/* 底部工具栏 —— 主题切换 */}
        <div className={clsx(
          'border-t border-surface-200/60 dark:border-surface-800/40',
          sidebarOpen ? 'p-3' : 'p-2 flex flex-col items-center'
        )}>
          {sidebarOpen ? (
            <div className="relative grid grid-cols-3 rounded-xl p-0.5 bg-surface-100/60 dark:bg-surface-900/70 border border-surface-200/40 dark:border-surface-800/40 w-full">
              {/* 滑动激活指示器 */}
              <span
                className={clsx(
                  'absolute top-0.5 bottom-0.5 rounded-lg bg-white dark:bg-surface-800 shadow-sm ring-1 ring-surface-200/80 dark:ring-surface-700/60',
                  'transition-transform duration-300 ease-out',
                )}
                style={{
                  width: 'calc((100% - 4px) / 3)',
                  transform:
                    theme === 'light'  ? 'translateX(2px)' :
                    theme === 'system' ? 'translateX(calc(100% + 2px))' :
                    /* dark */           'translateX(calc(200% + 2px))',
                }}
              />
              {([
                { id: 'light',  label: '浅色',      Icon: Sun },
                { id: 'system', label: '跟随系统',   Icon: Monitor },
                { id: 'dark',   label: '深色',      Icon: Moon },
              ] as const).map(opt => {
                const active = theme === opt.id
                return (
                  <button
                    key={opt.id}
                    onClick={() => setTheme(opt.id)}
                    title={opt.label}
                    className={clsx(
                      'relative z-10 flex items-center justify-center h-8 rounded-lg transition-colors duration-200',
                      active
                        ? 'text-brand-600 dark:text-brand-400'
                        : 'text-surface-400 dark:text-surface-500 hover:text-surface-700 dark:hover:text-surface-200',
                    )}
                  >
                    <opt.Icon size={15} className={active ? 'animate-theme-in' : ''} />
                  </button>
                )
              })}
            </div>
          ) : (
            <button
              onClick={() => setTheme(darkMode ? 'light' : 'dark')}
              className="relative h-9 w-9 flex items-center justify-center rounded-xl text-surface-400 hover:text-surface-700 dark:hover:text-surface-200 bg-surface-100/60 dark:bg-surface-900/70 hover:bg-gradient-to-br hover:from-brand-50 hover:to-brand-100 dark:hover:from-brand-500/20 dark:hover:to-brand-600/20 border border-surface-200/40 dark:border-surface-800/40 transition-all duration-200 group"
              title={darkMode ? '切换到浅色模式' : '切换到深色模式'}
            >
              {darkMode ? <Sun size={16} className="animate-theme-in text-amber-500" /> : <Moon size={16} className="animate-theme-in text-brand-500" />}
            </button>
          )}
        </div>
      </aside>

      {/* 主内容 */}
      <main className="flex-1 flex flex-col overflow-hidden bg-surface-50 dark:bg-surface-950 bg-grid">
        <header className="h-11 flex items-center justify-end px-6 flex-shrink-0 z-10 bg-transparent">
          <div className="flex items-center gap-3">
            <div className={clsx(
              'flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11px] font-medium border',
              backendOnline
                ? 'bg-accent-50 dark:bg-accent-900/30 text-accent-700 dark:text-accent-400 border-accent-200/60 dark:border-accent-700/40'
                : 'bg-danger-50 dark:bg-danger-900/30 text-danger-600 dark:text-danger-400 border-danger-200/60 dark:border-danger-700/40'
            )}>
              <span className={clsx(
                'w-1.5 h-1.5 rounded-full',
                backendOnline ? 'bg-accent-500 animate-pulse-soft' : 'bg-danger-500'
              )} />
              {backendOnline ? '服务已连接' : '服务离线'}
            </div>
          </div>
        </header>

        <div ref={contentScrollRef} className="flex-1 overflow-y-auto">
          <div className="page-enter">
            {children}
          </div>
        </div>
      </main>

      {/* 收起态 hover tooltip —— 通过 portal 渲染到 body，避免被 aside 的 overflow-hidden 裁剪 */}
      {createPortal(
        <span
          role="tooltip"
          style={{
            position: 'fixed',
            left: tooltip?.x ?? 0,
            top: tooltip?.y ?? 0,
            transform: `translateY(-50%) translateX(${tooltip?.visible ? '0' : '-4px'})`,
            pointerEvents: 'none',
            opacity: tooltip?.visible ? 1 : 0,
            transition: 'opacity 150ms ease-out, transform 150ms ease-out',
          }}
          className="z-[9999] px-2.5 py-1.5 rounded-md bg-surface-900 dark:bg-surface-100 text-white dark:text-surface-900 text-xs font-medium whitespace-nowrap shadow-lg ring-1 ring-black/5 dark:ring-white/10"
        >
          {tooltip?.label}
          <span className="absolute right-full top-1/2 -translate-y-1/2 border-y-[5px] border-r-[5px] border-y-transparent border-r-surface-900 dark:border-r-surface-100" />
        </span>,
        document.body
      )}

      {/* 全局扫描进行中浮窗 —— 即使切换菜单也持续显示 */}
      <ScanInProgressBanner />
    </div>
  )
}
