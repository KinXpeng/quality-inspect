// 检查方案 API
import type { CheckProfile } from '../../types'
import { request } from './core'

export async function getCheckProfiles(): Promise<CheckProfile[]> {
  return request('/profiles')
}

export async function saveCheckProfile(profile: CheckProfile): Promise<void> {
  return request('/profiles', { method: 'POST', body: JSON.stringify(profile) })
}

export async function deleteCheckProfile(id: string): Promise<void> {
  return request(`/profiles/${id}`, { method: 'DELETE' })
}
