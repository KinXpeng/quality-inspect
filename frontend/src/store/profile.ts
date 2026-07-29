// 检查方案切片 — 预设检查方案 CRUD，支持 localStorage 离线兜底
import type { AppState } from './types'
import type { CheckProfile } from '../types'
import * as api from '../services/api'

/** 检查方案切片接口 */
export interface ProfileSlice {
  /** 检查方案列表 */
  profiles: CheckProfile[]
  /** 加载方案列表（后端失败时回退 localStorage） */
  loadProfiles: () => Promise<void>
  /** 保存方案（乐观更新 + 后端同步） */
  saveProfile: (profile: CheckProfile) => Promise<void>
  /** 删除方案（乐观更新 + 后端同步） */
  deleteProfile: (id: string) => Promise<void>
}

/** 创建检查方案切片 */
export function createProfileSlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
  get: () => AppState
): ProfileSlice {
  return {
    profiles: [],
    loadProfiles: async () => {
      try {
        const profiles = await api.getCheckProfiles()
        set({ profiles })
      } catch {
        // 后端不可用时从 localStorage 恢复
        const stored = localStorage.getItem('quality-inspect-profiles')
        if (stored) set({ profiles: JSON.parse(stored) })
      }
    },
    saveProfile: async (profile) => {
      // 乐观更新：先更新本地状态
      const profiles = [...get().profiles.filter(p => p.id !== profile.id), profile]
      set({ profiles })
      localStorage.setItem('quality-inspect-profiles', JSON.stringify(profiles))
      try { await api.saveCheckProfile(profile) } catch { /* ignore */ }
    },
    deleteProfile: async (id) => {
      // 乐观更新
      const profiles = get().profiles.filter(p => p.id !== id)
      set({ profiles })
      localStorage.setItem('quality-inspect-profiles', JSON.stringify(profiles))
      try { await api.deleteCheckProfile(id) } catch { /* ignore */ }
    },
  }
}
