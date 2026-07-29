// 文件系统浏览 API（后端代理，替代浏览器原生选择器）
import { request } from './core'

export interface FsEntry {
  name: string
  path: string
  isDir: boolean
  size?: number
  modTime?: string
}

export interface FsListResponse {
  path: string
  parent: string
  entries: FsEntry[]
}

export interface CodeLine {
  num: number
  text: string
  focus: boolean
}

export async function listDirectory(path: string): Promise<FsListResponse> {
  return request(`/fs/list?path=${encodeURIComponent(path)}`)
}

export async function getCwd(): Promise<string> {
  const r = await request<{ cwd: string }>('/fs/cwd')
  return r.cwd
}

export async function getFsRoots(): Promise<FsEntry[]> {
  const r = await request<{ roots: FsEntry[] }>('/fs/roots')
  return r.roots
}

export async function getCommonPaths(): Promise<FsEntry[]> {
  const r = await request<{ common: FsEntry[] }>('/fs/common')
  return r.common
}

export async function locateDirectory(name: string): Promise<string | null> {
  try {
    const r = await request<{ path: string }>(`/fs/locate?name=${encodeURIComponent(name)}`)
    return r.path
  } catch {
    return null
  }
}

export async function readFileContext(
  project: string,
  file: string,
  line: number,
  context = 5
): Promise<{ project: string; file: string; line: number; entries: CodeLine[] }> {
  const q = new URLSearchParams({ project, file, line: String(line), context: String(context) })
  return request(`/fs/read?${q.toString()}`)
}
