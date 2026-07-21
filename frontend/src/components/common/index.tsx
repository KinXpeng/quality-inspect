import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import type { LucideIcon } from 'lucide-react'
import clsx from 'clsx'

/* ============================================================
   EmptyState — 统一空状态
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
