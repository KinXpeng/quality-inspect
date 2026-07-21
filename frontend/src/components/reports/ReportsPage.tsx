import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useStore } from '../../store'
import * as api from '../../services/api'
import {
  Globe, FileText, Code, Shield, FileCode, Download,
  Loader2, CheckCircle2, AlertCircle, Clock, FileBarChart,
  Search, History,
} from 'lucide-react'
import clsx from 'clsx'
import type { QualityGrade } from '../../types'

const GRADE_COLORS: Record<QualityGrade, string> = {
  S: 'text-green-600 bg-green-50 border-green-200 dark:bg-accent-900/30 dark:text-accent-400 dark:border-accent-800',
  A: 'text-blue-600 bg-blue-50 border-blue-200 dark:bg-brand-900/30 dark:text-brand-400 dark:border-brand-800',
  B: 'text-amber-600 bg-amber-50 border-amber-200 dark:bg-amber-900/30 dark:text-amber-400 dark:border-amber-800',
  C: 'text-orange-600 bg-orange-50 border-orange-200 dark:bg-orange-900/30 dark:text-orange-400 dark:border-orange-800',
  D: 'text-red-600 bg-red-50 border-red-200 dark:bg-red-900/30 dark:text-red-400 dark:border-red-800',
}

type ExportFormat = 'html' | 'pdf' | 'json' | 'sarif' | 'markdown'

interface FormatCard {
  format: ExportFormat
  label: string
  icon: typeof Globe
  desc: string
  color: string
  bg: string
}

const FORMAT_CARDS: FormatCard[] = [
  { format: 'html', label: 'HTML', icon: Globe, desc: '可视化报告，含图表', color: 'text-blue-600 dark:text-blue-400', bg: 'bg-blue-50 dark:bg-blue-900/30' },
  { format: 'pdf', label: 'PDF', icon: FileText, desc: '正式交付格式', color: 'text-red-600 dark:text-red-400', bg: 'bg-red-50 dark:bg-red-900/30' },
  { format: 'json', label: 'JSON', icon: Code, desc: '结构化数据', color: 'text-amber-600 dark:text-amber-400', bg: 'bg-amber-50 dark:bg-amber-900/30' },
  { format: 'sarif', label: 'SARIF', icon: Shield, desc: 'GitHub/GitLab 标准', color: 'text-purple-600 dark:text-purple-400', bg: 'bg-purple-50 dark:bg-purple-900/30' },
  { format: 'markdown', label: 'Markdown', icon: FileCode, desc: 'PR/MR 评论嵌入', color: 'text-green-600 dark:text-green-400', bg: 'bg-green-50 dark:bg-green-900/30' },
]

export default function ReportsPage() {
  const scanResult = useStore(s => s.scanResult)
  const qualityReport = useStore(s => s.qualityReport)
  const project = useStore(s => s.project)

  const [exporting, setExporting] = useState<string | null>(null)
  const [exportSuccess, setExportSuccess] = useState<string | null>(null)
  const [exportError, setExportError] = useState('')

  const handleExport = async (format: ExportFormat) => {
    if (!scanResult) return
    setExporting(format)
    setExportError('')
    setExportSuccess(null)
    try {
      const { blob, filename } = await api.exportReport(scanResult.id, format)
      // 触发浏览器下载
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = filename
      document.body.appendChild(a)
      a.click()
      document.body.removeChild(a)
      URL.revokeObjectURL(url)
      setExportSuccess(format.toUpperCase())
      setTimeout(() => setExportSuccess(null), 4000)
    } catch (err) {
      setExportError(err instanceof Error ? err.message : '导出失败')
    } finally {
      setExporting(null)
    }
  }

  if (!scanResult) {
    return (
      <div className="p-6">
        <div className="max-w-md mx-auto mt-16">
          <div className="card p-10 text-center">
            <div className="w-16 h-16 rounded-2xl bg-surface-50 flex items-center justify-center mx-auto mb-4 dark:bg-surface-800">
              <FileText size={32} className="text-surface-300 dark:text-surface-600" />
            </div>
            <h3 className="text-base font-medium text-surface-700 mb-2 dark:text-surface-300">暂无报告数据</h3>
            <p className="text-sm text-surface-400 mb-6 dark:text-surface-500">请先执行一次扫描以生成报告</p>
            <Link to="/scanner" className="btn btn-primary">
              <Search size={16} />
              前往扫描
            </Link>
          </div>
        </div>
      </div>
    )
  }

  const summary = scanResult.summary

  return (
    <div className="p-6 space-y-6">
      {/* Header */}
      <div>
        <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">报告导出</h1>
        <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">导出多种格式的质量检测报告</p>
      </div>

      {/* Report preview */}
      <div className="card p-6">
        <div className="flex items-center gap-2 mb-4">
          <FileBarChart size={18} className="text-brand-600 dark:text-brand-400" />
          <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">报告概览</h2>
        </div>
        <div className="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-6 gap-4">
          <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800">
            <div className="text-xs text-surface-400 mb-1 dark:text-surface-500">项目名称</div>
            <div className="text-sm font-medium text-surface-900 truncate dark:text-surface-100">
              {project?.name || scanResult.projectPath}
            </div>
          </div>
          <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800">
            <div className="text-xs text-surface-400 mb-1 dark:text-surface-500">扫描时间</div>
            <div className="text-sm font-medium text-surface-900 dark:text-surface-100">
              {new Date(scanResult.timestamp).toLocaleDateString('zh-CN')}
            </div>
          </div>
          <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800">
            <div className="text-xs text-surface-400 mb-1 dark:text-surface-500">总问题数</div>
            <div className="text-sm font-bold text-surface-900 dark:text-surface-100">{summary.total}</div>
          </div>
          <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800">
            <div className="text-xs text-surface-400 mb-1 dark:text-surface-500">扫描文件</div>
            <div className="text-sm font-medium text-surface-900 dark:text-surface-100">
              {scanResult.scannedFiles}/{scanResult.totalFiles}
            </div>
          </div>
          <div className="p-3 rounded-lg bg-surface-50 dark:bg-surface-800">
            <div className="text-xs text-surface-400 mb-1 dark:text-surface-500">质量评分</div>
            <div className="text-sm font-bold text-surface-900 dark:text-surface-100">
              {qualityReport?.overallScore ?? '—'}
            </div>
          </div>
          <div className={clsx(
            'p-3 rounded-lg border flex flex-col justify-center',
            qualityReport ? GRADE_COLORS[qualityReport.grade] : 'bg-surface-50 border-surface-200 dark:bg-surface-800 dark:border-surface-800'
          )}>
            <div className="text-xs text-surface-400 mb-1 dark:text-surface-500">质量等级</div>
            <div className="text-sm font-bold dark:text-surface-100">
              {qualityReport?.grade ?? '—'}
            </div>
          </div>
        </div>
      </div>

      {/* Export error */}
      {exportError && (
        <div className="card p-4 flex items-center gap-3 border-red-200 bg-red-50/50 dark:border-red-800 dark:bg-red-900/20">
          <AlertCircle size={18} className="text-red-600 flex-shrink-0 dark:text-red-400" />
          <span className="text-sm text-red-600 flex-1 dark:text-red-400">{exportError}</span>
        </div>
      )}

      {/* Export success */}
      {exportSuccess && (
        <div className="card p-4 flex items-center gap-3 border-green-200 bg-green-50/50 dark:border-green-800 dark:bg-green-900/20">
          <CheckCircle2 size={18} className="text-green-600 flex-shrink-0 dark:text-green-400" />
          <span className="text-sm text-green-700 flex-1 dark:text-green-400">
            {exportSuccess} 报告已生成，浏览器已开始下载
          </span>
          <span className="text-xs text-green-500 dark:text-green-400">
            <CheckCircle2 size={14} className="inline mr-1" />
            下载完成
          </span>
        </div>
      )}

      {/* Export format cards */}
      <div>
        <h2 className="text-sm font-semibold text-surface-700 mb-4 dark:text-surface-300">选择导出格式</h2>
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {FORMAT_CARDS.map(card => {
            const isExporting = exporting === card.format
            return (
              <div key={card.format} className="card p-5 hover:shadow-md transition-shadow">
                <div className="flex items-start justify-between mb-4">
                  <div className={clsx('w-12 h-12 rounded-xl flex items-center justify-center', card.bg)}>
                    <card.icon size={24} className={card.color} />
                  </div>
                  <span className="text-xs text-surface-400 uppercase tracking-wide dark:text-surface-500">
                    {card.format}
                  </span>
                </div>
                <h3 className="text-sm font-semibold text-surface-900 mb-1 dark:text-surface-100">{card.label}</h3>
                <p className="text-xs text-surface-400 mb-4 dark:text-surface-500">{card.desc}</p>
                <button
                  onClick={() => handleExport(card.format)}
                  disabled={isExporting}
                  className="btn btn-primary w-full"
                >
                  {isExporting ? (
                    <>
                      <Loader2 size={14} className="animate-spin" />
                      导出中...
                    </>
                  ) : (
                    <>
                      <Download size={14} />
                      导出
                    </>
                  )}
                </button>
              </div>
            )
          })}
        </div>
      </div>

      {/* History reports */}
      <div className="card p-6">
        <div className="flex items-center gap-2 mb-4">
          <History size={18} className="text-surface-400 dark:text-surface-500" />
          <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">历史报告</h2>
        </div>
        <div className="py-8 text-center">
          <Clock size={32} className="text-surface-300 mx-auto mb-2 dark:text-surface-600" />
          <p className="text-sm text-surface-400 dark:text-surface-500">暂无历史导出记录</p>
          <p className="text-xs text-surface-300 mt-1 dark:text-surface-600">导出的报告将在此处显示下载链接</p>
        </div>
      </div>
    </div>
  )
}
