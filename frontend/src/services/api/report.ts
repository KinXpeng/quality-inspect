// 报告导出 API
import { BASE_URL } from './core'

/**
 * 导出指定扫描的报告文件（JSON / HTML 等格式）。
 * 与普通 request 不同，此接口直接返回 Blob 用于文件下载。
 * @returns 包含 blob 数据和服务器建议的文件名
 */
export async function exportReport(scanId: string, format: string): Promise<{ blob: Blob; filename: string }> {
  const url = `${BASE_URL()}/report/export?scanId=${encodeURIComponent(scanId)}&format=${encodeURIComponent(format)}`
  const res = await fetch(url, { method: 'POST' })
  if (!res.ok) {
    let msg = `导出失败 (${res.status})`
    try {
      const json = await res.clone().json()
      if (json?.error) msg = json.error
    } catch {
      const text = await res.text().catch(() => '')
      if (text) msg = text
    }
    throw new Error(msg)
  }
  const blob = await res.blob()
  const disposition = res.headers.get('Content-Disposition') || ''
  const match = disposition.match(/filename="?(.+?)"?$/)
  const filename = match ? match[1] : `qcheck-report.${format}`
  return { blob, filename }
}
