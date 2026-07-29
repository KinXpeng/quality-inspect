// 检查方案 API
import type { CheckProfile } from '../../types'
import { request } from './core'

/** 获取所有检查方案列表 */
export async function getCheckProfiles(): Promise<CheckProfile[]> {
  return request('/profiles')
}

/** 保存或更新一个检查方案 */
export async function saveCheckProfile(profile: CheckProfile): Promise<void> {
  return request('/profiles', { method: 'POST', body: JSON.stringify(profile) })
}

/** 删除指定 ID 的检查方案 */
export async function deleteCheckProfile(id: string): Promise<void> {
  return request(`/profiles/${id}`, { method: 'DELETE' })
}
