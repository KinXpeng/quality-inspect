// 规则切片
import type { AppState } from './types'
import type { CheckRule, RuleDocument } from '../types'
import * as api from '../services/api'

export interface RulesSlice {
  builtinRules: CheckRule[]
  customRules: CheckRule[]
  ruleDocuments: RuleDocument[]
  loadBuiltinRules: () => Promise<void>
  loadMdRules: () => Promise<void>
  addMdRules: (rules: CheckRule[], doc: RuleDocument) => void
  deleteCustomRule: (id: string) => Promise<void>
  toggleRule: (ruleId: string) => void
  allRules: () => CheckRule[]
  enabledRules: () => CheckRule[]
}

export function createRulesSlice(
  set: (partial: Partial<AppState>) => void,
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
      const update = (rules: CheckRule[]) =>
        rules.map(r => r.id === ruleId ? { ...r, enabled: !r.enabled } : r)
      set({
        builtinRules: update(get().builtinRules),
        customRules: update(get().customRules),
      })
    },
    allRules: () => [...get().builtinRules, ...get().customRules],
    enabledRules: () => {
      return [...get().builtinRules, ...get().customRules].filter(r => r.enabled)
    },
  }
}
