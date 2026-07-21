import { NavLink, useLocation } from 'react-router-dom'
import type { ReactNode } from 'react'
import { useStore } from '../../store'
import {
  LayoutDashboard, FolderOpen, ShieldCheck,
  Search, BarChart3, FileText,
  ChevronLeft, Activity, Sun, Moon, Monitor, Settings,
  ShieldCheck as ShieldIcon,
} from 'lucide-react'
import clsx from 'clsx'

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
      { to: '/project',  icon: FolderOpen,   label: '项目管理' },
      { to: '/rules',     icon: ShieldCheck,  label: '规则管理' },
      { to: '/scanner',  icon: Search,       label: '扫描检测' },
    ],
  },
  {
    label: '分析',
    items: [
      { to: '/results',  icon: Activity,  label: '检测结果' },
      { to: '/quality',  icon: BarChart3, label: '质量分析' },
      { to: '/reports',  icon: FileText,  label: '报告导出' },
    ],
  },
]

const ALL_ITEMS = NAV_GROUPS.flatMap(g => g.items)

export default function Layout({ children }: { children: ReactNode }) {
  const sidebarOpen = useStore(s => s.sidebarOpen)
  const toggleSidebar = useStore(s => s.toggleSidebar)
  const location = useLocation()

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
      {/* 侧边栏 */}
      <aside className={clsx(
        'flex flex-col bg-white dark:bg-surface-900 border-r border-surface-200 dark:border-surface-800 transition-all duration-300 spring relative z-20',
        sidebarOpen ? 'w-56' : 'w-[68px]'
      )}>
        {/* Logo */}
        <div className={clsx(
          'flex items-center h-16 border-b border-surface-100 dark:border-surface-800 flex-shrink-0',
          sidebarOpen ? 'px-5' : 'justify-center'
        )}>
          <div className="flex items-center gap-3">
            <div className="w-8 h-8 rounded-lg bg-gradient-to-br from-brand-500 to-brand-700 dark:from-brand-400 dark:to-brand-600 flex items-center justify-center flex-shrink-0 shadow-glow-brand">
              <ShieldIcon size={18} className="text-white" />
            </div>
            {sidebarOpen && (
              <div className="flex flex-col leading-tight animate-fade-in">
                <span className="font-extrabold text-[15px] text-surface-900 dark:text-surface-100 tracking-tight">
                  Quality Inspect
                </span>
                <span className="text-[10px] text-surface-400 dark:text-surface-500 tracking-wider font-medium">
                  代码质量检测平台
                </span>
              </div>
            )}
          </div>
        </div>

        {/* 导航 */}
        <nav className="flex-1 py-4 px-3 overflow-y-auto space-y-4">
          {NAV_GROUPS.map(group => (
            <div key={group.label} className="space-y-0.5">
              {sidebarOpen && (
                <div className="px-3 pb-1.5 text-[10px] font-semibold uppercase tracking-wider text-surface-400 dark:text-surface-600">
                  {group.label}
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
                      'group relative flex items-center gap-3 rounded-lg text-sm font-medium transition-all duration-150',
                      sidebarOpen ? 'px-3 py-2.5' : 'px-3 py-2.5 justify-center',
                      active
                        ? 'bg-brand-50 dark:bg-brand-900/30 text-brand-700 dark:text-brand-400'
                        : 'text-surface-500 hover:bg-surface-50 dark:hover:bg-surface-800 hover:text-surface-800 dark:hover:text-surface-200'
                    )}
                  >
                    {active && (
                      <span className="absolute left-0 top-1/2 -translate-y-1/2 w-[3px] h-5 rounded-r-full bg-brand-500 dark:bg-brand-400" />
                    )}
                    <item.icon
                      size={20}
                      className={clsx(
                        'flex-shrink-0 transition-transform duration-150',
                        active ? 'text-brand-600 dark:text-brand-400' : '',
                        !active && 'group-hover:scale-110',
                      )}
                    />
                    {sidebarOpen && <span className="whitespace-nowrap">{item.label}</span>}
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
            'flex items-center gap-3 rounded-lg text-sm font-medium transition-all duration-150 mx-3 mb-1',
            sidebarOpen ? 'px-3 py-2.5' : 'px-3 py-2.5 justify-center',
            isActive
              ? 'bg-brand-50 dark:bg-brand-900/30 text-brand-700 dark:text-brand-400'
              : 'text-surface-400 hover:bg-surface-50 dark:hover:bg-surface-800 hover:text-surface-600 dark:hover:text-surface-300'
          )}
        >
          <Settings size={20} className="flex-shrink-0" />
          {sidebarOpen && <span className="whitespace-nowrap">设置</span>}
        </NavLink>

        {/* 底部 */}
        <div className={clsx(
          'border-t border-surface-100 dark:border-surface-800',
          sidebarOpen ? 'p-3 space-y-3' : 'p-2 flex flex-col items-center gap-2'
        )}>
          {/* 三态主题切换器 */}
          {sidebarOpen ? (
            <div className="segment w-full justify-between">
              <button
                onClick={() => setTheme('light')}
                className={clsx('segment-item flex-1 flex items-center justify-center gap-1', theme === 'light' && 'segment-item-active')}
                title="浅色模式"
              >
                <Sun size={13} />
              </button>
              <button
                onClick={() => setTheme('system')}
                className={clsx('segment-item flex-1 flex items-center justify-center gap-1', theme === 'system' && 'segment-item-active')}
                title="跟随系统"
              >
                <Monitor size={13} />
              </button>
              <button
                onClick={() => setTheme('dark')}
                className={clsx('segment-item flex-1 flex items-center justify-center gap-1', theme === 'dark' && 'segment-item-active')}
                title="深色模式"
              >
                <Moon size={13} />
              </button>
            </div>
          ) : (
            <button
              onClick={() => setTheme(darkMode ? 'light' : 'dark')}
              className="p-2 rounded-lg text-surface-400 hover:text-surface-600 dark:hover:text-surface-300 hover:bg-surface-50 dark:hover:bg-surface-800 transition-colors"
              title={darkMode ? '切换到浅色模式' : '切换到深色模式'}
            >
              {darkMode ? <Sun size={16} className="animate-theme-in" /> : <Moon size={16} className="animate-theme-in" />}
            </button>
          )}

          {/* 收起按钮 */}
          <button
            onClick={toggleSidebar}
            className={clsx(
              'flex items-center gap-2 rounded-lg text-surface-400 hover:text-surface-600 dark:hover:text-surface-300 hover:bg-surface-50 dark:hover:bg-surface-800 transition-colors',
              sidebarOpen ? 'w-full px-2 py-1.5' : 'p-2'
            )}
          >
            <ChevronLeft size={16} className={clsx('transition-transform duration-300', !sidebarOpen && 'rotate-180')} />
            {sidebarOpen && <span className="text-xs">收起菜单</span>}
          </button>
        </div>
      </aside>

      {/* 主内容 */}
      <main className="flex-1 flex flex-col overflow-hidden">
        {/* 顶栏 */}
        <header className="h-16 border-b border-surface-200 dark:border-surface-800 bg-white/80 dark:bg-surface-900/80 backdrop-blur-md flex items-center justify-between px-6 flex-shrink-0 z-10">
          <div className="flex items-center gap-3">
            <div className="h-5 w-px bg-surface-200 dark:bg-surface-700" />
            <span className="text-[13px] font-semibold text-surface-700 dark:text-surface-200">
              {currentLabel}
            </span>
          </div>
          <div className="flex items-center gap-3">
            {/* 后端状态指示器 */}
            <div className={clsx(
              'flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11px] font-medium',
              backendOnline
                ? 'bg-accent-50 dark:bg-accent-900/30 text-accent-700 dark:text-accent-400'
                : 'bg-danger-50 dark:bg-danger-900/30 text-danger-600 dark:text-danger-400'
            )}>
              <span className={clsx(
                'w-1.5 h-1.5 rounded-full',
                backendOnline ? 'bg-accent-500 animate-pulse-soft' : 'bg-danger-500'
              )} />
              {backendOnline ? '后端已连接' : '后端离线'}
            </div>
          </div>
        </header>

        {/* 内容区 */}
        <div className="flex-1 overflow-y-auto bg-surface-50 dark:bg-surface-950 bg-grid">
          <div className="page-enter">
            {children}
          </div>
        </div>
      </main>
    </div>
  )
}
