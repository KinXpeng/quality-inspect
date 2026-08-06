// 规则切片 — 内置规则、自定义规则和 Markdown 规则文档管理
import type { AppState } from './types'
import type { CheckRule, RuleDocument } from '../types'
import * as api from '../services/api'

/** 规则切片接口 */
export interface RulesSlice {
  /** 内置规则列表 */
  builtinRules: CheckRule[]
  /** 自定义规则列表 */
  customRules: CheckRule[]
  /** 规则文档（从 Markdown 解析而来） */
  ruleDocuments: RuleDocument[]
  /** 加载内置规则 */
  loadBuiltinRules: () => Promise<void>
  /** 加载自定义规则并按 sourceDoc 归组为文档 */
  loadMdRules: () => Promise<void>
  /** 添加从 Markdown 解析出的规则和对应文档 */
  addMdRules: (rules: CheckRule[], doc: RuleDocument) => void
  /** 删除自定义规则，同时更新规则列表和文档 */
  deleteCustomRule: (id: string) => Promise<void>
  /** 切换指定规则启用/禁用 */
  toggleRule: (ruleId: string) => void
  /** 获取全部规则（内置 + 自定义） */
  allRules: () => CheckRule[]
  /** 获取所有已启用的规则 */
  enabledRules: () => CheckRule[]
}

/** 创建规则切片 */
export function createRulesSlice(
  set: (partial: Partial<AppState> | ((state: AppState) => Partial<AppState>)) => void,
  get: () => AppState
): RulesSlice {
  return {
    builtinRules: [],
    customRules: [],
    ruleDocuments: [],
    loadBuiltinRules: async () => {
      try {
        const rules = await api.getBuiltinRules()
        set({ builtinRules: rules })
      } catch (err) {
        console.error('[Quality Inspect] Failed to load builtin rules:', err)
      }
    },
    loadMdRules: async () => {
      try {
        const rules = await api.getCustomRules()
        // 按 sourceDoc 将规则归组为文档
        const docMap = new Map<string, RuleDocument>()
        for (const rule of rules) {
          const docName = rule.sourceDoc || '未命名文档'
          if (!docMap.has(docName)) {
            docMap.set(docName, {
              id: `doc-${docName}`,
              name: docName,
              content: '',
              rules: [],
              parsedAt: new Date().toISOString(),
              version: 1,
            })
          }
          docMap.get(docName)!.rules.push(rule)
        }
        set({
          customRules: rules,
          ruleDocuments: Array.from(docMap.values()),
        })
      } catch { /* ignore */ }
    },
    addMdRules: (rules, doc) => {
      const docs = [...get().ruleDocuments, doc]
      set({
        ruleDocuments: docs,
        customRules: [...get().customRules, ...rules],
      })
    },
    deleteCustomRule: async (id: string) => {
      try {
        await api.deleteCustomRule(id)
        const customRules = get().customRules.filter(r => r.id !== id)
        // 同步更新文档中的规则，移除空文档
        const ruleDocuments = get().ruleDocuments.map(d => ({
          ...d,
          rules: d.rules.filter(r => r.id !== id),
        })).filter(d => d.rules.length > 0)
        set({ customRules, ruleDocuments })
      } catch (err) {
        console.error('[Quality Inspect] Failed to delete custom rule:', err)
      }
    },
    toggleRule: (ruleId) => {
      const state = get()
      const allRules = [...state.builtinRules, ...state.customRules]
      const rule = allRules.find(r => r.id === ruleId)
      if (!rule) return

      const newEnabled = !rule.enabled

      // Snapshot the current enabled state before optimistic update,
      // so rollback uses the correct original value even if the user
      // rapidly toggles the same rule again before the API responds.
      const originalEnabled = rule.enabled

      // Optimistic local update
      const update = (rules: CheckRule[]) =>
        rules.map(r => r.id === ruleId ? { ...r, enabled: newEnabled } : r)
      set({
        builtinRules: update(state.builtinRules),
        customRules: update(state.customRules),
      })

      // Persist to backend (fire-and-forget, rollback on failure)
      api.updateRule({ id: ruleId, enabled: newEnabled }).catch(err => {
        console.error('[Quality Inspect] Failed to save rule toggle:', err)
        // Rollback to the snapshot value, not !newEnabled (which would be wrong
        // if the user toggled again in the meantime)
        const rollback = (rules: CheckRule[]) =>
          rules.map(r => r.id === ruleId ? { ...r, enabled: originalEnabled } : r)
        set({
          builtinRules: rollback(get().builtinRules),
          customRules: rollback(get().customRules),
        })
      })
    },
    allRules: () => [...get().builtinRules, ...get().customRules],
    enabledRules: () => {
      return [...get().builtinRules, ...get().customRules].filter(r => r.enabled)
    },
  }
}
