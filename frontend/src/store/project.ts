// 项目切片
import type { AppState } from './types'
import type { ProjectInfo } from '../types'

export interface ProjectSlice {
  project: ProjectInfo | null
  setProject: (p: ProjectInfo | null) => void
}

export function createProjectSlice(
  set: (partial: Partial<AppState>) => void,
  get: () => AppState
): ProjectSlice {
  return {
    project: null,
    setProject: (project) => {
      const prev = get().project
      if (project && (!prev || prev.path !== project.path)) {
        set({ project, scanResult: null, qualityReport: null, improvements: [], selectedIssue: null })
        return
      }
      if (project === null) {
        set({ project: null, scanResult: null, qualityReport: null, improvements: [], selectedIssue: null, history: [] })
        return
      }
      set({ project })
    },
  }
}
