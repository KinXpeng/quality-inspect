// 项目切片 — 管理当前选中项目和切换时的清理逻辑
import type { AppState } from './types'
import type { ProjectInfo } from '../types'

/** 项目切片接口 */
export interface ProjectSlice {
  /** 当前项目信息 */
  project: ProjectInfo | null
  /** 设置当前项目；切换不同项目时自动清空扫描/质量/结果数据 */
  setProject: (p: ProjectInfo | null) => void
}

/** 创建项目切片 */
export function createProjectSlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
  get: () => AppState
): ProjectSlice {
  return {
    project: null,
    setProject: (project) => {
      const prev = get().project
      // 切换到不同项目：清空上次扫描和结果，也清空历史（历史是旧项目的）
      if (project && (!prev || prev.path !== project.path)) {
        set({ project, scanResult: null, qualityReport: null, improvements: [], selectedIssue: null, history: [] })
        return
      }
      // 清空项目：同时清空所有相关数据
      if (project === null) {
        set({ project: null, scanResult: null, qualityReport: null, improvements: [], selectedIssue: null, history: [] })
        return
      }
      // 同一项目不变
      set({ project })
    },
  }
}
