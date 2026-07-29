// Store 主入口 — 组合 8 个 Zustand 切片为全局 useStore Hook
import { create } from 'zustand'
import type { AppState } from './types'
import { createProjectSlice } from './project'
import { createRulesSlice } from './rules'
import { createScanSlice } from './scan'
import { createLogsSlice } from './logs'
import { createQualitySlice } from './quality'
import { createProfileSlice } from './profile'
import { createHistorySlice } from './history'
import { createThemeSlice } from './theme'

export { type AppState } from './types'

/** 全局 Zustand store，组合了项目、规则、扫描、日志、质量、方案、历史、主题 8 个切片 */
export const useStore = create<AppState>()((set, get) => ({
  ...createProjectSlice(set, get),
  ...createRulesSlice(set, get),
  ...createScanSlice(set, get),
  ...createLogsSlice(set, get),
  ...createQualitySlice(set, get),
  ...createProfileSlice(set, get),
  ...createHistorySlice(set, get),
  ...createThemeSlice(set, get),
}))
