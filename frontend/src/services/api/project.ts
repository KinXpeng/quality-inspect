// 项目检测 API
import type { ProjectInfo } from '../../types'
import { request } from './core'

/** 检测指定路径的项目类型与技术栈 */
export async function detectProject(path: string): Promise<ProjectInfo> {
  return request(`/project/detect?path=${encodeURIComponent(path)}`)
}
