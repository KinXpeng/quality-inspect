import { NavLink, useLocation } from 'react-router-dom'
import type { ReactNode } from 'react'
import { useEffect, useRef } from 'react'
import { useStore } from '../../store'
import {
  LayoutDashboard, FolderOpen, ShieldCheck,
  Search, BarChart3, FileText,
  ChevronLeft, Activity, Sun, Moon, Monitor, Settings,
  Cpu,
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

const ALL_ITEMS = NAV_GROUPS.flatMap(g => g.items)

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

  const currentLabel = ALL_ITEMS.find(i => {
    if (i.to === '/') return location.pathname === '/'
    return location.pathname.startsWith(i.to)
  })?.label || 'QI'

  const theme = useStore(s => s.theme)
  const setTheme = useStore(s => s.setTheme)
  const darkMode = useStore(s => s.darkMode)
  const backendOnline = useStore(s => s.backendOnline)

  return (
    <div className="flex h-full overflow-hidden bg-surface-50 dark:bg-surface-950">
      {/* 侧边栏 —— 渐变背景 + 右侧悬浮收起按钮 */}
      <aside className={clsx(
        'flex flex-col border-r border-surface-200/80 dark:border-surface-800/80 transition-all duration-300 spring relative z-20 overflow-hidden',
        'bg-gradient-to-b from-white via-white to-surface-50/60 dark:from-surface-900 dark:via-surface-900 dark:to-surface-950/80',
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
            'bg-white dark:bg-surface-800',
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
          'flex items-center h-16 border-b border-surface-200/60 dark:border-surface-800/60 flex-shrink-0 relative',
          sidebarOpen ? 'px-5' : 'justify-center'
        )}>
          <div className="flex items-center gap-3 group min-w-0">
            <img
              src={logoUrl}
              alt="QI Logo"
              className="w-8 h-8 rounded-lg object-contain flex-shrink-0"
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
                  <span className="flex-1 h-px bg-gradient-to-r from-surface-200/80 to-transparent dark:from-surface-800/80" />
                </div>
              ) : (
                /* 收起态：细分隔线 + 居中圆点（保留模块分组感） */
                <div className="mx-3 mb-2 flex items-center justify-center">
                  <span className="h-px w-6 bg-surface-200/80 dark:bg-surface-800" />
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
                    className={clsx(
                      'group relative flex items-center gap-3 rounded-lg text-sm font-medium transition-colors duration-150',
                      sidebarOpen ? 'px-3 py-2.5' : 'px-3 py-2.5 justify-center',
                      active
                        ? 'bg-brand-50/70 text-brand-700 dark:bg-brand-500/15 dark:text-brand-400'
                        : 'text-surface-500 hover:bg-surface-100/60 hover:text-surface-800 dark:hover:bg-surface-800/60 dark:hover:text-surface-200'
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
          className={({ isActive }) => clsx(
            'flex items-center gap-3 rounded-lg text-sm font-medium transition-colors duration-150 mx-3 mb-1',
            sidebarOpen ? 'px-3 py-2.5' : 'px-3 py-2.5 justify-center',
            isActive
              ? 'bg-brand-50/70 text-brand-700 dark:bg-brand-500/15 dark:text-brand-400'
              : 'text-surface-400 hover:bg-surface-100/60 hover:text-surface-700 dark:hover:bg-surface-800/60 dark:hover:text-surface-200'
          )}
        >
          <Settings size={18} className="flex-shrink-0" />
          {sidebarOpen && <span className="whitespace-nowrap">设置</span>}
        </NavLink>

        {/* 底部工具栏 —— 仅主题切换 */}
        <div className={clsx(
          'border-t border-surface-200/60 dark:border-surface-800/60',
          sidebarOpen ? 'p-3' : 'p-2 flex flex-col items-center'
        )}>
          {sidebarOpen ? (
            <div className="segment flex w-full justify-between">
              <button
                onClick={() => setTheme('light')}
                className={clsx('segment-item flex-1 flex items-center justify-center', theme === 'light' && 'segment-item-active')}
                title="浅色模式"
              >
                <Sun size={13} />
              </button>
              <button
                onClick={() => setTheme('system')}
                className={clsx('segment-item flex-1 flex items-center justify-center', theme === 'system' && 'segment-item-active')}
                title="跟随系统"
              >
                <Monitor size={13} />
              </button>
              <button
                onClick={() => setTheme('dark')}
                className={clsx('segment-item flex-1 flex items-center justify-center', theme === 'dark' && 'segment-item-active')}
                title="深色模式"
              >
                <Moon size={13} />
              </button>
            </div>
          ) : (
            <button
              onClick={() => setTheme(darkMode ? 'light' : 'dark')}
              className="h-9 w-9 flex items-center justify-center rounded-lg text-surface-400 hover:text-surface-700 dark:hover:text-surface-200 hover:bg-surface-100 dark:hover:bg-surface-800 transition-colors"
              title={darkMode ? '切换到浅色模式' : '切换到深色模式'}
            >
              {darkMode ? <Sun size={16} className="animate-theme-in" /> : <Moon size={16} className="animate-theme-in" />}
            </button>
          )}
        </div>
      </aside>

      {/* 主内容 */}
      <main className="flex-1 flex flex-col overflow-hidden bg-surface-50 dark:bg-surface-950 bg-grid">
        <header className="h-16 flex items-center justify-between px-6 flex-shrink-0 z-10 bg-transparent">
          <div className="flex items-center gap-2.5">
            <span className="text-[13px] font-semibold text-surface-700 dark:text-surface-200">
              {currentLabel}
            </span>
          </div>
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
    </div>
  )
}
