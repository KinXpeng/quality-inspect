// 检查方案切片
import type { AppState } from './types'
import type { CheckProfile } from '../types'
import * as api from '../services/api'

export interface ProfileSlice {
  profiles: CheckProfile[]
  loadProfiles: () => Promise<void>
  saveProfile: (profile: CheckProfile) => Promise<void>
  deleteProfile: (id: string) => Promise<void>
}

export function createProfileSlice(
  set: (partial: Partial<AppState>) => void,
  get: () => AppState
): ProfileSlice {
  return {
    profiles: [],
    loadProfiles: async () => {
      try {
        const profiles = await api.getCheckProfiles()
        set({ profiles })
      } catch {
        const stored = localStorage.getItem('quality-inspect-profiles')
        if (stored) set({ profiles: JSON.parse(stored) })
      }
    },
    saveProfile: async (profile) => {
      const profiles = [...get().profiles.filter(p => p.id !== profile.id), profile]
      set({ profiles })
      localStorage.setItem('quality-inspect-profiles', JSON.stringify(profiles))
      try { await api.saveCheckProfile(profile) } catch { /* ignore */ }
    },
    deleteProfile: async (id) => {
      const profiles = get().profiles.filter(p => p.id !== id)
      set({ profiles })
      localStorage.setItem('quality-inspect-profiles', JSON.stringify(profiles))
      try { await api.deleteCheckProfile(id) } catch { /* ignore */ }
    },
  }
}
