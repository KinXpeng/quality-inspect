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
