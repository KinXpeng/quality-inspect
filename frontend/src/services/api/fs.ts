// 文件系统浏览 API（后端代理，替代浏览器原生选择器）
import { request } from './core'

/** 文件系统中的目录项 */
export interface FsEntry {
  name: string
  path: string
  isDir: boolean
  size?: number
  modTime?: string
}

/** 目录列表响应，包含当前路径、父目录和条目数组 */
export interface FsListResponse {
  path: string
  parent: string
  entries: FsEntry[]
}

/** 源码行信息，用于文件上下文预览 */
export interface CodeLine {
  num: number
  text: string
  focus: boolean
}

/** 列出指定目录下的文件和子目录 */
export async function listDirectory(path: string): Promise<FsListResponse> {
  return request(`/fs/list?path=${encodeURIComponent(path)}`)
}

/** 获取后端当前工作目录 */
export async function getCwd(): Promise<string> {
  const r = await request<{ cwd: string }>('/fs/cwd')
  return r.cwd
}

/** 获取文件系统根目录列表（如 C:\、D:\ 等） */
export async function getFsRoots(): Promise<FsEntry[]> {
  const r = await request<{ roots: FsEntry[] }>('/fs/roots')
  return r.roots
}

/** 获取常用路径列表（桌面、文档、下载等） */
export async function getCommonPaths(): Promise<FsEntry[]> {
  const r = await request<{ common: FsEntry[] }>('/fs/common')
  return r.common
}

/** 按名称查找目录位置（如查找 node_modules、src 等） */
export async function locateDirectory(name: string): Promise<string | null> {
  try {
    const r = await request<{ path: string }>(`/fs/locate?name=${encodeURIComponent(name)}`)
    return r.path
  } catch {
    return null
  }
}

/** 读取指定文件某行附近的上下文代码片段 */
export async function readFileContext(
  project: string,
  file: string,
  line: number,
  context = 5
): Promise<{ project: string; file: string; line: number; entries: CodeLine[] }> {
  const q = new URLSearchParams({ project, file, line: String(line), context: String(context) })
  return request(`/fs/read?${q.toString()}`)
}
