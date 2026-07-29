// 项目检测 API
import type { ProjectInfo } from '../../types'
import { request } from './core'

export async function detectProject(path: string): Promise<ProjectInfo> {
  return request(`/project/detect?path=${encodeURIComponent(path)}`)
}
