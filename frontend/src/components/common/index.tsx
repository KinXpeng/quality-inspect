import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import type { LucideIcon } from 'lucide-react'
import { ChevronLeft, ChevronRight, MoreHorizontal, Sparkles } from 'lucide-react'
import clsx from 'clsx'

/* ============================================================
   TechEmptyState — 科技感空状态
   ============================================================ */
export function TechEmptyState({
  icon: Icon,
  badge,
  title,
  description,
  primaryAction,
  secondaryAction,
  steps,
  tip,
  variant = 'default',
}: {
  icon: LucideIcon
  badge?: string
  title: string
  description?: string
  primaryAction?: { to: string; label: string; icon: LucideIcon }
  secondaryAction?: { to?: string; onClick?: () => void; label: string; icon?: LucideIcon }
  /** 步骤列表，引导用户完成的前置步骤 */
  steps?: Array<{ num: string; label: string; state?: 'done' | 'active' | 'pending' }>
  tip?: string
  variant?: 'default' | 'compact'
}) {
  if (variant === 'compact') {
    return (
      <div className="relative overflow-hidden rounded-2xl border border-surface-200/80 dark:border-surface-800/80 bg-white dark:bg-surface-900 p-8 text-center">
        <div className="absolute inset-0 opacity-[0.03] dark:opacity-[0.05] pointer-events-none"
             style={{
               backgroundImage: 'radial-gradient(circle, currentColor 1px, transparent 1px)',
               backgroundSize: '14px 14px',
             }}
        />
        <div className="relative">
          <div className="relative inline-flex items-center justify-center mb-5">
            <div className="absolute inset-0 rounded-2xl bg-gradient-to-br from-brand-400/20 to-cyber-400/20 blur-lg" />
            <div className="relative w-14 h-14 rounded-2xl bg-gradient-to-br from-brand-50 to-surface-50 dark:from-brand-500/15 dark:to-surface-900 border border-brand-200/60 dark:border-brand-500/30 flex items-center justify-center">
              <Icon size={26} className="text-brand-600 dark:text-brand-400" />
            </div>
          </div>
          <h3 className="text-base font-semibold text-surface-800 dark:text-surface-200 mb-1.5">{title}</h3>
          {description && (
            <p className="text-sm text-surface-500 dark:text-surface-400 mb-5 max-w-sm mx-auto leading-relaxed">{description}</p>
          )}
          <div className="flex items-center justify-center gap-2">
            {primaryAction && (
              <Link to={primaryAction.to} className="btn btn-primary">
                <primaryAction.icon size={14} />
                {primaryAction.label}
              </Link>
            )}
            {secondaryAction && secondaryAction.to && (
              <Link to={secondaryAction.to} className="btn btn-secondary">
                {secondaryAction.icon && <secondaryAction.icon size={14} />}
                {secondaryAction.label}
              </Link>
            )}
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className="relative">
      {/* 背景装饰 */}
      <div className="absolute inset-0 pointer-events-none overflow-hidden">
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[600px] h-[600px] rounded-full bg-gradient-radial from-brand-400/[0.05] via-transparent to-transparent blur-2xl" />
        <div className="absolute top-1/4 left-1/4 w-72 h-72 rounded-full bg-brand-400/5 dark:bg-brand-500/8 blur-3xl" />
        <div className="absolute bottom-1/4 right-1/4 w-72 h-72 rounded-full bg-cyber-400/5 dark:bg-cyber-500/8 blur-3xl" />
      </div>

      <div className="relative max-w-lg mx-auto mt-8 page-enter">
        {/* 主卡片 */}
        <div className="relative overflow-hidden rounded-2xl border border-surface-200/80 dark:border-surface-800/80 bg-white dark:bg-surface-900 shadow-xl shadow-surface-900/5 dark:shadow-black/20">
          {/* 顶部彩色装饰线 */}
          <div className="absolute top-0 left-12 right-12 h-px bg-gradient-to-r from-transparent via-brand-400/60 to-transparent" />
          {/* 角落装饰 */}
          <span className="absolute top-0 left-0 w-3 h-3 border-t-2 border-l-2 border-brand-400/60 dark:border-brand-500/50 rounded-tl-2xl" />
          <span className="absolute top-0 right-0 w-3 h-3 border-t-2 border-r-2 border-brand-400/60 dark:border-brand-500/50 rounded-tr-2xl" />
          <span className="absolute bottom-0 left-0 w-3 h-3 border-b-2 border-l-2 border-cyber-400/60 dark:border-cyber-500/50 rounded-bl-2xl" />
          <span className="absolute bottom-0 right-0 w-3 h-3 border-b-2 border-r-2 border-cyber-400/60 dark:border-cyber-500/50 rounded-br-2xl" />

          <div className="relative px-8 pt-10 pb-8 text-center">
            {/* 状态徽章 */}
            {badge && (
              <div className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full mb-5
                bg-brand-50/80 border border-brand-200/60 text-brand-700 text-[10px] font-semibold
                dark:bg-brand-500/10 dark:border-brand-500/30 dark:text-brand-400
                backdrop-blur-sm tracking-wider">
                <span className="relative flex h-1.5 w-1.5">
                  <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-brand-400 opacity-75" />
                  <span className="relative inline-flex rounded-full h-1.5 w-1.5 bg-brand-500" />
                </span>
                <span className="font-mono">{badge}</span>
              </div>
            )}

            {/* 主图标 */}
            <div className="relative inline-flex items-center justify-center mb-6">
              <div className="absolute inset-0 rounded-3xl bg-gradient-to-br from-brand-400/30 to-cyber-400/20 blur-2xl animate-glow-pulse" />
              <div className="relative w-24 h-24 rounded-3xl bg-gradient-to-br from-brand-50 to-cyber-50/80 dark:from-brand-500/15 dark:to-cyber-500/15 border border-brand-200/60 dark:border-brand-500/30 flex items-center justify-center">
                <Icon size={40} className="text-brand-600 dark:text-brand-400" strokeWidth={1.5} />
              </div>
              {/* 装饰光环 */}
              <span className="absolute -top-1 -right-1 w-3 h-3 rounded-full bg-cyber-400 shadow-lg shadow-cyber-400/50 animate-pulse-soft" />
            </div>

            {/* 标题与描述 */}
            <h2 className="text-xl font-bold text-surface-900 dark:text-surface-100 mb-2 tracking-tight">
              {title}
            </h2>
            {description && (
              <p className="text-sm text-surface-500 dark:text-surface-400 mb-7 max-w-md mx-auto leading-relaxed">
                {description}
              </p>
            )}

            {/* 步骤流程 */}
            {steps && steps.length > 0 && (
              <div className="mb-7 max-w-sm mx-auto">
                <div className="relative flex items-start justify-between gap-2">
                  {/* 链接线 */}
                  <div className="absolute top-3.5 left-4 right-4 h-px bg-gradient-to-r from-surface-200 via-surface-200 to-surface-200 dark:from-surface-800 dark:via-surface-800 dark:to-surface-800" />
                  {steps.map((step, idx) => (
                    <div key={idx} className="relative flex flex-col items-center min-w-0 flex-1">
                      <div className={clsx(
                        'relative z-10 w-7 h-7 rounded-full flex items-center justify-center font-mono text-[10px] font-bold border-2 transition-all',
                        step.state === 'active'
                          ? 'bg-brand-500 border-brand-500 text-white shadow-lg shadow-brand-500/30'
                          : step.state === 'done'
                          ? 'bg-accent-500 border-accent-500 text-white'
                          : 'bg-white dark:bg-surface-900 border-surface-200 dark:border-surface-700 text-surface-400 dark:text-surface-500'
                      )}>
                        {step.num}
                      </div>
                      <span className={clsx(
                        'mt-2 text-[11px] font-medium text-center leading-tight',
                        step.state === 'active'
                          ? 'text-brand-700 dark:text-brand-400'
                          : 'text-surface-500 dark:text-surface-400'
                      )}>
                        {step.label}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* 主操作 */}
            <div className="flex items-center justify-center gap-2.5">
              {primaryAction && (
                <Link
                  to={primaryAction.to}
                  className="btn btn-primary btn-lg relative group overflow-hidden"
                >
                  <span className="absolute inset-0 bg-gradient-to-r from-transparent via-white/20 to-transparent -translate-x-full group-hover:translate-x-full transition-transform duration-700" />
                  <primaryAction.icon size={16} className="relative" />
                  <span className="relative">{primaryAction.label}</span>
                </Link>
              )}
              {secondaryAction && secondaryAction.to && (
                <Link to={secondaryAction.to} className="btn btn-secondary btn-lg">
                  {secondaryAction.icon && <secondaryAction.icon size={16} />}
                  {secondaryAction.label}
                </Link>
              )}
            </div>

            {/* 提示 */}
            {tip && (
              <div className="mt-6 inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-[11px] text-surface-500 dark:text-surface-400 bg-surface-50/80 dark:bg-surface-800/60 border border-surface-200/60 dark:border-surface-700/40">
                <Sparkles size={11} className="text-brand-500" />
                <span className="font-mono">{tip}</span>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  )
}

/* ============================================================
   EmptyState — 统一空状态（保留兼容，推荐用 TechEmptyState）
   ============================================================ */
export function EmptyState({
  icon: Icon,
  title,
  description,
  actionTo,
  actionLabel,
  actionIcon: ActionIcon,
}: {
  icon: LucideIcon
  title: string
  description?: string
  actionTo?: string
  actionLabel?: string
  actionIcon?: LucideIcon
}) {
  return (
    <div className="empty-state">
      <div className="empty-state-icon">
        <Icon size={28} />
      </div>
      <h3 className="empty-state-title">{title}</h3>
      {description && <p className="empty-state-desc">{description}</p>}
      {actionTo && actionLabel && (
        <Link to={actionTo} className="btn btn-primary btn-sm mt-4">
          {ActionIcon && <ActionIcon size={14} />}
          {actionLabel}
        </Link>
      )}
    </div>
  )
}

/* ============================================================
   PageHeader — 统一页面标题
   ============================================================ */
export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string
  description?: string
  actions?: ReactNode
}) {
  return (
    <div className="page-header">
      <div>
        <h1 className="page-header-title">{title}</h1>
        {description && <p className="page-header-desc">{description}</p>}
      </div>
      {actions && <div className="flex items-center gap-2">{actions}</div>}
    </div>
  )
}

/* ============================================================
   StatCard — 统计卡片
   ============================================================ */
export function StatCard({
  label,
  value,
  icon: Icon,
  color,
  bg,
  sub,
}: {
  label: string
  value: string | number
  icon: LucideIcon
  color: string
  bg: string
  sub?: string
}) {
  return (
    <div className="stat-card card-interactive">
      <div className="flex items-center justify-between">
        <span className="stat-card-label">{label}</span>
        <div className={clsx('w-9 h-9 rounded-lg flex items-center justify-center', bg)}>
          <Icon size={16} className={color} />
        </div>
      </div>
      <div className="stat-card-value">{value}</div>
      {sub && <div className="stat-card-sub">{sub}</div>}
    </div>
  )
}

/* ============================================================
   SectionCard — 带 标题的卡片区块
   ============================================================ */
export function SectionCard({
  title,
  icon: Icon,
  action,
  children,
  className,
}: {
  title?: string
  icon?: LucideIcon
  action?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <div className={clsx('card p-6', className)}>
      {(title || action) && (
        <div className="flex items-center justify-between mb-4">
          <div className="flex items-center gap-2">
            {Icon && <Icon size={18} className="text-surface-400 dark:text-surface-500" />}
            {title && <h2 className="section-title !mb-0">{title}</h2>}
          </div>
          {action}
        </div>
      )}
      {children}
    </div>
  )
}

/* ============================================================
   Spinner — 加载指示器
   ============================================================ */
export function Spinner({ size = 24, className }: { size?: number; className?: string }) {
  return (
    <div className={clsx('flex items-center justify-center py-12', className)}>
      <div className="relative" style={{ width: size, height: size }}>
        <div className="absolute inset-0 rounded-full border-[3px] border-brand-100 dark:border-brand-900/40" />
        <div className="absolute inset-0 rounded-full border-[3px] border-brand-600 border-t-transparent animate-spin" />
      </div>
    </div>
  )
}

/* ============================================================
   Skeleton — 骨架屏
   ============================================================ */
export function SkeletonLine({ width = '100%', height = '1rem' }: { width?: string; height?: string }) {
  return <div className="skeleton" style={{ width, height }} />
}

export function SkeletonCard() {
  return (
    <div className="card p-5 space-y-3">
      <div className="flex items-center justify-between">
        <SkeletonLine width="60px" height="12px" />
        <div className="skeleton w-9 h-9 rounded-lg" />
      </div>
      <SkeletonLine width="80px" height="28px" />
      <SkeletonLine width="50px" height="12px" />
    </div>
  )
}

/* ============================================================
   GradeBadge — 质量等级徽章
   ============================================================ */
const GRADE_STYLES: Record<string, string> = {
  S: 'bg-accent-50 text-accent-700 border-accent-200 dark:bg-accent-900/30 dark:text-accent-400 dark:border-accent-800',
  A: 'bg-brand-50 text-brand-700 border-brand-200 dark:bg-brand-900/30 dark:text-brand-400 dark:border-brand-800',
  B: 'bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-900/30 dark:text-amber-400 dark:border-amber-800',
  C: 'bg-orange-50 text-orange-700 border-orange-200 dark:bg-orange-900/30 dark:text-orange-400 dark:border-orange-800',
  D: 'bg-red-50 text-red-700 border-red-200 dark:bg-red-900/30 dark:text-red-400 dark:border-red-800',
}

export function GradeBadge({ grade, size = 'md' }: { grade: string; size?: 'sm' | 'md' | 'lg' }) {
  return (
    <span className={clsx(
      'inline-flex items-center justify-center rounded-full border font-bold',
      GRADE_STYLES[grade] || GRADE_STYLES['B'],
      size === 'sm' && 'w-8 h-8 text-xs',
      size === 'md' && 'w-10 h-10 text-sm',
      size === 'lg' && 'px-4 py-1.5 text-lg',
    )}>
      {grade}
    </span>
  )
}

/* ============================================================
   Pagination — 分页器
   ============================================================ */

function getPageRange(current: number, total: number): (number | 'ellipsis')[] {
  if (total <= 7) {
    return Array.from({ length: total }, (_, i) => i + 1)
  }
  const pages: (number | 'ellipsis')[] = [1]
  const left = Math.max(2, current - 1)
  const right = Math.min(total - 1, current + 1)
  if (left > 2) pages.push('ellipsis')
  for (let i = left; i <= right; i++) pages.push(i)
  if (right < total - 1) pages.push('ellipsis')
  pages.push(total)
  return pages
}

export function Pagination({
  currentPage,
  totalPages,
  totalItems,
  onPageChange,
}: {
  currentPage: number
  totalPages: number
  totalItems: number
  onPageChange: (page: number) => void
}) {
  if (totalPages <= 1) return null
  const pages = getPageRange(currentPage + 1, totalPages)

  return (
    <div className="flex items-center justify-between gap-4 px-4 py-3 border-t border-surface-100 dark:border-surface-800">
      <span className="text-xs text-surface-400 dark:text-surface-500">
        第 <span className="font-semibold text-surface-600 dark:text-surface-300">{currentPage + 1}</span> / {totalPages} 页 · 共 {totalItems} 条
      </span>
      <div className="flex items-center gap-1">
        <button
          onClick={() => onPageChange(Math.max(0, currentPage - 1))}
          disabled={currentPage === 0}
          className="btn btn-sm btn-secondary !px-2.5 disabled:opacity-30"
          title="上一页"
        >
          <ChevronLeft size={14} />
        </button>
        {pages.map((page, idx) => {
          if (page === 'ellipsis') {
            return (
              <span key={`ellipsis-${idx}`} className="px-1 text-surface-400 dark:text-surface-600">
                <MoreHorizontal size={14} />
              </span>
            )
          }
          const isActive = page === currentPage + 1
          return (
            <button
              key={page}
              onClick={() => onPageChange(page - 1)}
              className={clsx(
                'min-w-[32px] h-8 rounded-lg text-xs font-medium transition-all duration-150',
                isActive
                  ? 'bg-brand-600 text-white shadow-sm'
                  : 'text-surface-500 hover:bg-surface-100 hover:text-surface-800 dark:text-surface-400 dark:hover:bg-surface-800 dark:hover:text-surface-200',
              )}
            >
              {page}
            </button>
          )
        })}
        <button
          onClick={() => onPageChange(Math.min(totalPages - 1, currentPage + 1))}
          disabled={currentPage >= totalPages - 1}
          className="btn btn-sm btn-secondary !px-2.5 disabled:opacity-30"
          title="下一页"
        >
          <ChevronRight size={14} />
        </button>
      </div>
    </div>
  )
}
