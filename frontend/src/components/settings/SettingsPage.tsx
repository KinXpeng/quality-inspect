import { useState, useEffect, useRef } from 'react'
import { useStore } from '../../store'
import * as api from '../../services/api'
import type { AIConfig } from '../../types'
import {
  Settings, Cpu, Key, Globe, Wifi, CheckCircle2, AlertCircle, Check,
  Loader2, Eye, EyeOff, ChevronDown, ChevronUp, X, RefreshCw, ListFilter, Plus, RotateCcw, AlertTriangle, FileText, Activity, Sliders, Brain, Trash2,
} from 'lucide-react'
import clsx from 'clsx'
import Modal from '../common/Modal'

const PROVIDERS: { id: string; label: string; icon: typeof Cpu; endpoint: string; model: string }[] = [
  { id: 'deepseek', label: 'DeepSeek', icon: Cpu, endpoint: 'https://api.deepseek.com', model: 'deepseek-v4-flash' },
  { id: 'glm', label: '智谱 GLM', icon: Cpu, endpoint: 'https://open.bigmodel.cn/api/paas/v4', model: 'glm-4-flash' },
  { id: 'openai', label: 'OpenAI', icon: Cpu, endpoint: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
  { id: 'custom', label: '自定义', icon: Globe, endpoint: '', model: '' },
]

// 从预设列表中根据 provider 名称查找默认配置
const findProviderPreset = (id: string) => PROVIDERS.find(p => p.id === id)

// 列出 provider 标签：已知 provider 用 label，否则直接显示 id（作为自定义名）
const providerLabel = (id: string): string => {
  const preset = findProviderPreset(id)
  if (preset) return preset.label
  return id
}

// 清洗后端返回的错误信息：移除可能泄漏的 API key / 内部 token
function sanitizeError(raw: string): string {
  if (!raw) return ''
  return raw
    .replace(/Your\s+api\s+key[^\n,"}]*[,}]?/gi, 'Your api key: *** ')
    .replace(/(sk-|gsk-|Bearer\s+)[A-Za-z0-9_\-]{8,}/g, '$1***')
    .slice(0, 400)
}

// 检测 endpoint 是否是 Anthropic 协议端点（本工具仅支持 OpenAI 兼容协议）
function detectAnthropicEndpoint(endpoint: string): { isAnthropic: boolean; reason: string } {
  const lower = endpoint.toLowerCase()
  if (lower.includes('/anthropic')) {
    return {
      isAnthropic: true,
      reason: '该端点是 Anthropic 协议（base_url 含 /anthropic），需要 x-api-key 鉴权和 /v1/messages 请求路径。本工具仅支持 OpenAI 协议，请改用 https://api.deepseek.com（去掉 /anthropic 后缀）。',
    }
  }
  if (lower.endsWith('/v1/messages') || lower.includes('/v1/messages')) {
    return {
      isAnthropic: true,
      reason: '该路径 /v1/messages 是 Anthropic 协议。本工具仅支持 OpenAI 协议（/v1/chat/completions），请改用供应商的 OpenAI 兼容端点。',
    }
  }
  return { isAnthropic: false, reason: '' }
}

export default function SettingsPage() {
  const [config, setConfig] = useState<AIConfig>({
    provider: 'deepseek',
    endpoint: '',
    apiKey: '',
    model: '',
    useFullPath: false,
    maxDeepFiles: 100,
    timeoutEnabled: false,
    timeoutSeconds: 60,
  })
  const [loading, setLoading] = useState(false)
  const [testResult, setTestResult] = useState<'idle' | 'testing' | 'success' | 'error'>('idle')
  const [testError, setTestError] = useState('')
  const [testErrorExpanded, setTestErrorExpanded] = useState(false)
  const [saveError, setSaveError] = useState('')
  const [saved, setSaved] = useState(false)
  const [showKey, setShowKey] = useState(false)
  const [resetting, setResetting] = useState(false)
  const [resetMsg, setResetMsg] = useState('')
  const [showResetConfirm, setShowResetConfirm] = useState(false)

  // 模型列表
  const [modelList, setModelList] = useState<string[]>([])
  const [loadingModels, setLoadingModels] = useState(false)
  const [modelListError, setModelListError] = useState('')
  const lastFetchedKey = useRef('')

  // 自定义供应商管理
  const [allProviderIds, setAllProviderIds] = useState<string[]>([])
  const [newProviderName, setNewProviderName] = useState('')

  // 加载所有已保存的供应商（用于显示已保存的自定义供应商列表）
  const refreshAllProviders = async () => {
    try {
      const allConfigs = await api.getAllProviderConfigs()
      setAllProviderIds(Object.keys(allConfigs))
    } catch {
      // ignore
    }
  }

  // 加载现有配置
  // ai_config 表（通过 api.getAIConfig 获取）是当前激活供应商的权威源。
  // 之前用 Object.keys(allConfigs)[0] 推断激活态在以下场景会出错：
  //   1. 用户保存了多个供应商且 ai_config 指向的不是第一个
  //   2. 用户曾保存过 provider 为空被服务端归一化为 'custom'
  //   3. 用户先添加了自定义名（含）再切菜单，会跳到一个不在预设里也不在 ai_config 里的"假激活"
  useEffect(() => {
    (async () => {
      // 并行拉取所有已保存的供应商配置 + 当前激活配置
      const [configsResult, activeResult] = await Promise.allSettled([
        api.getAllProviderConfigs(),
        api.getAIConfig(),
      ])
      const allConfigs: Record<string, AIConfig> =
        configsResult.status === 'fulfilled' ? configsResult.value : {}
      const active: AIConfig | null =
        activeResult.status === 'fulfilled' ? activeResult.value : null
      const providerIds = Object.keys(allConfigs)
      setAllProviderIds(providerIds)

      // 决定高亮哪个供应商：
      //   1. 优先 ai_config（权威源），它表示"当前正在使用"的供应商
      //   2. 没有 ai_config 但有已保存的供应商，回退到第一个已保存的
      //   3. 都没有，保留默认（provider: 'deepseek'）
      let activeProvider: string | null = null
      if (active && active.provider) {
        activeProvider = active.provider
      } else if (providerIds.length > 0) {
        activeProvider = providerIds[0]
      }

      if (!activeProvider) return

      // 加载该供应商的详细配置：已保存的 > 预设
      const savedCfg = allConfigs[activeProvider]
      const presets = PROVIDERS.find(p => p.id === activeProvider)
      setConfig(prev => ({
        ...prev,
        provider: activeProvider as AIConfig['provider'],
        endpoint: savedCfg?.endpoint || (presets ? presets.endpoint : ''),
        model: savedCfg?.model || (presets ? presets.model : ''),
        apiKey: savedCfg?.apiKey || '',
        useFullPath: savedCfg?.useFullPath || false,
        // 默认值从 40 改为 100；如果保存的值 < 100（旧默认值），自动升级为 100
        maxDeepFiles: (savedCfg?.maxDeepFiles && savedCfg.maxDeepFiles >= 100) ? savedCfg.maxDeepFiles : 100,
        timeoutEnabled: savedCfg?.timeoutEnabled || false,
        timeoutSeconds: savedCfg?.timeoutSeconds || 60,
      }))
    })()
  }, [])

  // 选择供应商时：
  //   1. 如果是当前已选中的供应商，不执行任何操作
  //   2. 先等待当前供应商的配置保存到数据库
  //   3. 检查目标供应商是否配置过：已配置过的恢复配置，未配置过的清空
  const selectProvider = async (id: string) => {
    // 同供应商不处理
    if (id === config.provider) return

    // 等待当前配置保存完成，保证后续查询能拿到最新数据
    try {
      await api.saveAIConfig(config)
    } catch {
      // 保存失败不阻塞切换，继续尝试恢复目标配置
    }

    try {
      // 查询所有已配置的供应商
      const allConfigs = await api.getAllProviderConfigs()
      const saved = allConfigs[id]
      if (saved) {
        // 该供应商之前已配置过 → 恢复配置
        setConfig({
          provider: id as AIConfig['provider'],
          endpoint: saved.endpoint,
          model: saved.model,
          apiKey: saved.apiKey, // 脱敏 key，但能区分是否配过
          useFullPath: saved.useFullPath || false,
          // 默认值从 40 改为 100；如果保存的值 < 100（旧默认值），自动升级为 100
          maxDeepFiles: (saved.maxDeepFiles && saved.maxDeepFiles >= 100) ? saved.maxDeepFiles : 100,
          timeoutEnabled: saved.timeoutEnabled || false,
          timeoutSeconds: saved.timeoutSeconds || 60,
        })
      } else {
        // 该供应商从未配置过 → 使用预设默认值，清空 key
        const presets = PROVIDERS.find(p => p.id === id)
        setConfig({
          provider: id as AIConfig['provider'],
          endpoint: id !== 'custom' && presets ? presets.endpoint : '',
          model: id !== 'custom' && presets ? presets.model : '',
          apiKey: '',
          useFullPath: false,
          maxDeepFiles: 100,
          timeoutEnabled: false,
          timeoutSeconds: 60,
        })
      }
    } catch {
      // 网络失败时兜底：使用预设默认值
      const presets = PROVIDERS.find(p => p.id === id)
      setConfig({
        provider: id as AIConfig['provider'],
        endpoint: id !== 'custom' && presets ? presets.endpoint : '',
        model: id !== 'custom' && presets ? presets.model : '',
        apiKey: '',
        useFullPath: false,
        maxDeepFiles: 100,
        timeoutEnabled: false,
        timeoutSeconds: 60,
      })
    }
    setSaved(false)
  }

  // 添加自定义供应商：填入名称后切到该供应商并聚焦到 endpoint 输入
  const addCustomProvider = () => {
    const name = newProviderName.trim()
    if (!name) return
    if (PROVIDERS.find(p => p.id === name) || allProviderIds.includes(name)) {
      // 已存在，直接选中
      setNewProviderName('')
      selectProvider(name)
      return
    }
    // 切到新供应商：清空 endpoint/model/apiKey，由用户填写
    setConfig({
      provider: name,
      endpoint: '',
      model: '',
      apiKey: '',
      useFullPath: false,
      maxDeepFiles: 100,
      timeoutEnabled: false,
      timeoutSeconds: 60,
    })
    setAllProviderIds([...allProviderIds, name])
    setNewProviderName('')
    setSaved(false)
  }

  // 删除已保存的自定义供应商（带样式化确认弹窗）
  const [pendingDelete, setPendingDelete] = useState<string | null>(null)
  const [deleting, setDeleting] = useState(false)

  const requestDeleteProvider = (name: string) => {
    setPendingDelete(name)
  }

  const cancelDeleteProvider = () => {
    if (deleting) return
    setPendingDelete(null)
  }

  const confirmDeleteProvider = async () => {
    if (!pendingDelete || deleting) return
    setDeleting(true)
    const deletingProvider = pendingDelete
    const isCurrentProvider = config.provider === deletingProvider
    try {
      if (isCurrentProvider) {
        // 关键：如果要删除的是当前激活的供应商，必须先在本地把 config 切到
        // deepseek 并持久化，否则后续的 selectProvider('deepseek') 会在内部
        // 调用 api.saveAIConfig(config) 时把被删除的 ClaudeCode 又重新写回数据库，
        // 导致「删除后切走再回来供应商又出现」的诡异 Bug。
        const presets = PROVIDERS.find(p => p.id === 'deepseek')
        const deepseekConfig: AIConfig = {
          provider: 'deepseek',
          endpoint: presets?.endpoint || '',
          model: presets?.model || '',
          apiKey: '',
          useFullPath: false,
          maxDeepFiles: 100,
          timeoutEnabled: false,
          timeoutSeconds: 60,
        }
        setConfig(deepseekConfig)
        // 持久化新的空配置（同时写到 ai_config 和 ai_provider_configs）
        await api.saveAIConfig(deepseekConfig)
      }
      // 从数据库删除目标供应商
      await api.deleteProviderConfig(deletingProvider)
      // 从本地列表中移除
      setAllProviderIds(allProviderIds.filter(id => id !== deletingProvider))
      setPendingDelete(null)
      setSaved(false)
    } catch (err: any) {
      alert('删除失败：' + (err?.message || '未知错误'))
    } finally {
      setDeleting(false)
    }
  }

  const handleSave = async () => {
    setLoading(true)
    setSaveError('')
    try {
      const result = await api.saveAIConfig(config)
      setConfig(result)
      setSaved(true)
      setTimeout(() => setSaved(false), 3000)
    } catch (err) {
      setSaveError(sanitizeError(err instanceof Error ? err.message : '保存失败'))
    } finally {
      setLoading(false)
    }
  }

  const handleTest = async () => {
    setTestResult('testing')
    setTestError('')
    setTestErrorExpanded(false)
    try {
      await api.testAIConnection(config)
      setTestResult('success')
    } catch (err) {
      setTestResult('error')
      setTestError(sanitizeError(err instanceof Error ? err.message : '连接失败'))
    }
  }

  // 拉取模型列表
  const handleFetchModels = async () => {
    setLoadingModels(true)
    setModelListError('')
    setModelList([])
    const signature = `${config.endpoint}|${config.apiKey}|${config.useFullPath}|${config.provider}`
    lastFetchedKey.current = signature
    try {
      const res = await api.listAIModels(config)
      // 避免过期请求覆盖新数据
      if (lastFetchedKey.current === signature) {
        setModelList(res.models || [])
      }
    } catch (err) {
      setModelListError(sanitizeError(err instanceof Error ? err.message : '拉取失败'))
    } finally {
      setLoadingModels(false)
    }
  }

  return (
    <div className="p-6 space-y-6 max-w-2xl mx-auto">
      <div>
        <h1 className="text-xl font-bold text-surface-900 dark:text-surface-100">设置</h1>
        <p className="text-sm text-surface-500 mt-1 dark:text-surface-400">配置 AI 模型 API 以启用智能代码检测</p>
      </div>

      {/* AI 配置卡片 */}
      <div className="card p-6 space-y-5">
        <div className="flex items-center gap-2">
          <Cpu size={18} className="text-brand-600 dark:text-brand-400" />
          <h2 className="text-sm font-semibold text-surface-700 dark:text-surface-300">AI 模型配置</h2>
        </div>

        {/* 供应商选择 */}
        <div>
          <div className="flex items-center justify-between mb-2">
            <label className="text-xs font-medium text-surface-500 dark:text-surface-400">API 供应商</label>
            {/* 当前生效状态条：明确告诉用户"到底是哪个供应商在生效" */}
            <div className="flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-green-50 dark:bg-green-900/20 border border-green-200 dark:border-green-800/60 text-[11px] font-medium">
              <span className="relative flex h-1.5 w-1.5">
                <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-green-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-1.5 w-1.5 bg-green-500" />
              </span>
              <span className="text-green-700 dark:text-green-400">
                正在使用 <span className="font-semibold">{providerLabel(config.provider)}</span>
              </span>
            </div>
          </div>
          <div className="grid grid-cols-4 gap-2">
            {PROVIDERS.map(prov => (
              <button
                key={prov.id}
                onClick={() => selectProvider(prov.id)}
                className={clsx(
                  'flex flex-col items-center gap-1 p-3 rounded-lg border text-xs font-medium transition-all relative',
                  config.provider === prov.id
                    ? 'border-brand-500 bg-brand-50 text-brand-700 dark:border-brand-400 dark:bg-brand-900/30 dark:text-brand-400'
                    : 'border-surface-200 text-surface-500 hover:border-surface-300 dark:border-surface-800 dark:text-surface-400 dark:hover:border-surface-700'
                )}
              >
                <prov.icon size={18} />
                {prov.label}
                {config.provider === prov.id && (
                  <span
                    className="absolute -top-1.5 -right-1.5 flex items-center justify-center w-4 h-4 rounded-full bg-green-500 text-white shadow-sm"
                    title="当前生效"
                  >
                    <Check size={9} strokeWidth={3} />
                  </span>
                )}
              </button>
            ))}
          </div>
          {/* 已保存的自定义供应商（不在 PROVIDERS 列表里的） */}
          {allProviderIds.filter(id => !PROVIDERS.find(p => p.id === id)).length > 0 && (
            <div className="mt-3">
              <div className="text-[11px] text-surface-500 mb-1.5 dark:text-surface-400">已保存的自定义供应商</div>
              <div className="flex flex-wrap gap-1.5">
                {allProviderIds
                  .filter(id => !PROVIDERS.find(p => p.id === id))
                  .map(id => (
                    <div
                      key={id}
                      className={clsx(
                        'flex items-center gap-1 pl-2.5 pr-1 py-1 rounded-md text-[11px] font-medium border',
                        config.provider === id
                          ? 'border-brand-500 bg-brand-50 text-brand-700 dark:border-brand-400 dark:bg-brand-900/30'
                          : 'border-surface-200 text-surface-600 dark:border-surface-700 dark:text-surface-400'
                      )}
                    >
                      <button
                        onClick={() => selectProvider(id)}
                        className="flex items-center gap-1 hover:opacity-80"
                      >
                        {config.provider === id && (
                          <Check size={10} className="text-green-600 dark:text-green-400" strokeWidth={3} />
                        )}
                        <Globe size={11} />
                        {providerLabel(id)}
                      </button>
                      <button
                        onClick={() => requestDeleteProvider(id)}
                        title="删除该供应商配置"
                        className="ml-0.5 p-0.5 rounded text-surface-400 hover:text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30 transition-colors"
                      >
                        <X size={11} />
                      </button>
                    </div>
                  ))}
              </div>
            </div>
          )}
          {/* 添加自定义供应商入口 */}
          <div className="mt-3 flex items-center gap-2">
            <input
              type="text"
              value={newProviderName}
              onChange={e => setNewProviderName(e.target.value)}
              placeholder="新供应商名称（支持任意 OpenAI 兼容 API）"
              className="input flex-1 text-xs"
            />
            <button
              type="button"
              onClick={addCustomProvider}
              disabled={!newProviderName.trim()}
              className="btn btn-sm btn-secondary"
            >
              <Plus size={12} />
              添加
            </button>
          </div>
          <p className="text-[11px] text-surface-400 mt-1 dark:text-surface-500">
            提示：自定义供应商的 endpoint 和 model 由你填写并保存到数据库，复用时自动加载
          </p>
        </div>

        {/* API 地址 */}
        <div>
          <div className="flex items-center justify-between mb-1.5">
            <label className="text-xs font-medium text-surface-500 dark:text-surface-400">
              <Globe size={12} className="inline mr-1" />
              API 地址
            </label>
            <label className="flex items-center gap-1.5 text-[11px] text-surface-500 dark:text-surface-400 cursor-pointer select-none hover:text-surface-700 dark:hover:text-surface-300">
              <input
                type="checkbox"
                checked={!!config.useFullPath}
                onChange={e => {
                  setConfig(p => ({ ...p, useFullPath: e.target.checked }))
                  setSaved(false)
                }}
                className="w-3 h-3 rounded border-surface-300 text-brand-600 focus:ring-brand-500 dark:border-surface-600 dark:bg-surface-800"
              />
              <span>使用完整路径（含 <code className="px-1 rounded bg-surface-100 dark:bg-surface-800 text-[10px]">/v1/chat/completions</code>）</span>
            </label>
          </div>
          <input
            type="text"
            value={config.endpoint}
            onChange={e => setConfig(p => ({ ...p, endpoint: e.target.value }))}
            placeholder={
              config.useFullPath
                ? 'https://api.deepseek.com/v1/chat/completions'
                : 'https://api.deepseek.com'
            }
            className="input font-mono text-xs"
          />
          <p className="text-[10px] text-surface-400 mt-1 dark:text-surface-500">
            {config.useFullPath
              ? '已勾选「完整路径」，系统将直接使用此地址发起请求，不做任何追加'
              : '未勾选时，系统会按供应商规范自动追加 /v1/chat/completions 路径'}
          </p>
          {/* Anthropic 协议检测警告 */}
          {(() => {
            const det = detectAnthropicEndpoint(config.endpoint)
            if (!det.isAnthropic) return null
            const baseMatch = config.endpoint.match(/^(https?:\/\/[^/]+)/i)
            const base = baseMatch ? baseMatch[1] : 'https://api.deepseek.com'
            return (
              <div className="mt-2 p-2.5 rounded-lg bg-amber-50 border border-amber-200 dark:bg-amber-900/20 dark:border-amber-800/50">
                <div className="flex items-start gap-2">
                  <AlertCircle size={13} className="flex-shrink-0 mt-0.5 text-amber-600 dark:text-amber-400" />
                  <div className="flex-1 min-w-0">
                    <div className="text-[11px] font-semibold text-amber-700 dark:text-amber-300 mb-0.5">
                      端点协议不兼容
                    </div>
                    <p className="text-[11px] leading-relaxed text-amber-700/90 dark:text-amber-300/90 break-words">
                      {det.reason}
                    </p>
                    <button
                      type="button"
                      onClick={() => {
                        setConfig(p => ({ ...p, endpoint: base, useFullPath: false }))
                        setSaved(false)
                      }}
                      className="mt-1.5 inline-flex items-center gap-1 px-2 py-0.5 rounded text-[10px] font-medium bg-amber-600 text-white hover:bg-amber-700 transition-colors"
                    >
                      切换为 OpenAI 兼容端点
                    </button>
                  </div>
                </div>
              </div>
            )
          })()}
        </div>

        {/* Model */}
        <div>
          <div className="flex items-center justify-between mb-1.5">
            <label className="text-xs font-medium text-surface-500 dark:text-surface-400">
              <Settings size={12} className="inline mr-1" />
              模型名称
            </label>
            <button
              type="button"
              onClick={handleFetchModels}
              disabled={loadingModels || !config.endpoint || !config.apiKey}
              className={clsx(
                'inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-medium transition-colors',
                'text-brand-600 dark:text-brand-400 hover:bg-brand-50 dark:hover:bg-brand-900/30',
                'disabled:opacity-40 disabled:cursor-not-allowed disabled:hover:bg-transparent'
              )}
              title="从供应商拉取可用模型列表"
            >
              {loadingModels ? (
                <Loader2 size={11} className="animate-spin" />
              ) : (
                <ListFilter size={11} />
              )}
              获取模型列表
            </button>
          </div>
          <ModelCombobox
            value={config.model}
            onChange={v => setConfig(p => ({ ...p, model: v }))}
            options={modelList}
            placeholder="deepseek-v4-flash"
          />
          <div className="mt-1 min-h-[14px] text-[10px]">
            {modelListError ? (
              <span className="text-amber-600 dark:text-amber-400 break-all">{modelListError}</span>
            ) : modelList.length > 0 ? (
              <span className="text-surface-400 dark:text-surface-500">
                已加载 {modelList.length} 个模型，可下拉选择或手动输入
              </span>
            ) : !config.apiKey || !config.endpoint ? (
              <span className="text-surface-400 dark:text-surface-500">
                填好 API 地址和 Key 后点「获取模型列表」可下拉选择
              </span>
            ) : null}
          </div>
        </div>

        {/* API Key */}
        <div>
          <label className="text-xs font-medium text-surface-500 mb-1.5 block dark:text-surface-400">
            <Key size={12} className="inline mr-1" />
            API Key
          </label>
          <div className="relative">
            <input
              type={showKey ? 'text' : 'password'}
              value={config.apiKey}
              onChange={e => setConfig(p => ({ ...p, apiKey: e.target.value }))}
              placeholder="sk-xxxxxxxxxxxxxxxx"
              className="input font-mono text-xs pr-10"
            />
            <button
              onClick={() => setShowKey(!showKey)}
              className="absolute right-3 top-1/2 -translate-y-1/2 text-surface-400 hover:text-surface-600 dark:hover:text-surface-300"
            >
              {showKey ? <EyeOff size={14} /> : <Eye size={14} />}
            </button>
          </div>
          <p className="text-[10px] text-surface-400 mt-1 dark:text-surface-500">
            API Key 存储在服务器本地，不会外传
          </p>
        </div>

        {/* 审查文件数量 */}
        <div className="flex items-center justify-between py-2 border-t border-surface-100 dark:border-surface-800">
          <div>
            <div className="text-sm font-medium text-surface-700 dark:text-surface-300">AI 审查文件数量上限</div>
            <div className="text-xs text-surface-400 dark:text-surface-500">每次扫描 AI 深度审查的最多文件数（1-500）</div>
          </div>
          <input
            type="number"
            min={1}
            max={500}
            value={config.maxDeepFiles ?? 100}
            onChange={e => {
              const v = parseInt(e.target.value, 10)
              if (!isNaN(v) && v >= 1) {
                setConfig(p => ({ ...p, maxDeepFiles: Math.min(v, 500) }))
              }
            }}
            className="input w-20 text-center text-sm font-mono"
          />
        </div>

        {/* 扫描超时配置 */}
        <div className="py-2 border-t border-surface-100 dark:border-surface-800 space-y-3">
          <div className="flex items-center justify-between">
            <div>
              <div className="text-sm font-medium text-surface-700 dark:text-surface-300">扫描超时</div>
              <div className="text-xs text-surface-400 dark:text-surface-500">
                控制 AI 分析单个文件的最大等待时间，默认不限制
              </div>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={!!config.timeoutEnabled}
              onClick={() => setConfig(p => ({ ...p, timeoutEnabled: !p.timeoutEnabled }))}
              className={clsx(
                'relative inline-flex h-6 w-11 items-center rounded-full transition-colors',
                config.timeoutEnabled
                  ? 'bg-brand-600 dark:bg-brand-500'
                  : 'bg-surface-300 dark:bg-surface-600'
              )}
            >
              <span
                className={clsx(
                  'inline-block h-4 w-4 rounded-full bg-white transition-transform shadow-sm',
                  config.timeoutEnabled ? 'translate-x-6' : 'translate-x-1'
                )}
              />
            </button>
          </div>
          {config.timeoutEnabled && (
            <div className="flex items-center gap-3">
              <label className="text-xs font-medium text-surface-500 dark:text-surface-400 flex-shrink-0">
                超时时间
              </label>
              <input
                type="number"
                min={10}
                max={600}
                step={5}
                value={config.timeoutSeconds ?? 60}
                onChange={e => {
                  const v = parseInt(e.target.value, 10)
                  if (!isNaN(v) && v >= 10) {
                    setConfig(p => ({ ...p, timeoutSeconds: Math.min(v, 600) }))
                  }
                }}
                className="input w-20 text-center text-sm font-mono"
              />
              <span className="text-xs text-surface-400 dark:text-surface-500">秒（10-600）</span>
            </div>
          )}
          {!config.timeoutEnabled && (
            <p className="text-[11px] text-surface-400 dark:text-surface-500">
              不限制单文件 AI 分析时间，适合文件较多的项目
            </p>
          )}
        </div>

        {/* 操作按钮 */}
        <div className="flex flex-wrap items-center gap-3 pt-2">
          <button onClick={handleSave} disabled={loading} className="btn btn-primary">
            {loading ? <Loader2 size={14} className="animate-spin" /> : <CheckCircle2 size={14} />}
            保存配置
          </button>
          <button onClick={handleTest} disabled={testResult === 'testing'} className="btn btn-outline-brand">
            {testResult === 'testing' ? (
              <Loader2 size={14} className="animate-spin" />
            ) : (
              <Wifi size={14} />
            )}
            测试连接
          </button>

          {/* 行内状态徽标（短信息） */}
          {testResult === 'testing' && (
            <span className="flex items-center gap-1 text-xs text-surface-500 dark:text-surface-400">
              <Loader2 size={12} className="animate-spin" /> 正在测试…
            </span>
          )}
          {testResult === 'success' && (
            <span className="inline-flex items-center gap-1 text-xs text-green-600 dark:text-green-400 font-medium">
              <CheckCircle2 size={12} /> 连接成功
            </span>
          )}
          {saved && (
            <span className="inline-flex items-center gap-1 text-xs text-green-600 dark:text-green-400 font-medium animate-fade-in">
              <CheckCircle2 size={12} /> 已保存
            </span>
          )}
        </div>

        {/* 保存错误 */}
        {saveError && (
          <div className="flex items-start gap-2 p-3 rounded-lg bg-red-50 border border-red-200 text-xs text-red-700 dark:bg-red-900/20 dark:border-red-800/50 dark:text-red-300">
            <AlertCircle size={14} className="flex-shrink-0 mt-0.5" />
            <span className="flex-1 break-all">{saveError}</span>
            <button onClick={() => setSaveError('')} className="flex-shrink-0 opacity-60 hover:opacity-100">
              <X size={12} />
            </button>
          </div>
        )}

        {/* 测试连接错误（独立卡片，长信息可展开） */}
        {testResult === 'error' && testError && (
          <ErrorAlert
            message={testError}
            expanded={testErrorExpanded}
            onToggle={() => setTestErrorExpanded(v => !v)}
            onDismiss={() => { setTestResult('idle'); setTestError('') }}
          />
        )}
      </div>

      {/* 说明 */}
      <div className="card p-5 space-y-3">
        <h3 className="text-xs font-semibold text-surface-500 dark:text-surface-400">关于 AI 检测模式</h3>
        <p className="text-xs text-surface-400 leading-relaxed dark:text-surface-500">
          配置 AI 模型后，扫描时由 AI 全程主导：先对全部文件做智能分诊，筛出值得深度审查的子集，
          再逐文件结合规则描述与代码上下文进行智能识别，输出具体证据和修复建议。
          全程不再依赖僵硬的正则模板匹配，避免误报与漏报。
        </p>
        <div className="text-xs text-surface-400 dark:text-surface-500 space-y-1">
          <div className="flex items-center gap-2">
            <span className="w-1 h-1 rounded-full bg-brand-400" />
            支持所有 OpenAI 兼容 API（DeepSeek、GLM、GPT-4 等）
          </div>
          <div className="flex items-center gap-2">
            <span className="w-1 h-1 rounded-full bg-brand-400" />
            API Key 存储在后端服务器本地，不会外泄
          </div>
          <div className="flex items-center gap-2">
            <span className="w-1 h-1 rounded-full bg-brand-400" />
            推荐使用 DeepSeek（便宜）或 GLM-4-Flash（免费额度）
          </div>
        </div>
      </div>

      {/* 数据库重置 */}
      <div className="card p-5 space-y-3 border-red-200 dark:border-red-800/40">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <div className="w-7 h-7 rounded-lg bg-red-50 dark:bg-red-500/10 flex items-center justify-center">
              <RotateCcw size={14} className="text-red-600 dark:text-red-400" />
            </div>
            <div>
              <h3 className="text-xs font-semibold text-surface-700 dark:text-surface-300">数据管理</h3>
              <p className="text-[11px] text-surface-400 dark:text-surface-500">清除所有用户数据，恢复到初始状态</p>
            </div>
          </div>
          <button
            onClick={() => setShowResetConfirm(true)}
            disabled={resetting}
            className="btn btn-danger btn-sm"
          >
            {resetting ? <Loader2 size={14} className="animate-spin" /> : <RotateCcw size={14} />}
            重置数据库
          </button>
        </div>
        {resetMsg && (
          <div className={clsx(
            'text-xs px-3 py-2 rounded-lg',
            resetMsg.includes('已重置') ? 'bg-accent-50 text-accent-700 dark:bg-accent-900/30 dark:text-accent-400 border border-accent-200 dark:border-accent-700/30'
            : 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-400 border border-red-200 dark:border-red-700/30'
          )}>
            {resetMsg}
          </div>
        )}
      </div>

      {/* 重置数据库确认弹窗 */}
      <Modal open={showResetConfirm} onClose={() => !resetting && setShowResetConfirm(false)}>
        <div className="bg-white dark:bg-surface-900 rounded-xl shadow-modal w-full max-w-md animate-scale-in overflow-hidden">
          {/* 顶部红色装饰条 */}
          <div className="h-1 bg-gradient-to-r from-red-400 via-red-500 to-orange-500" />
          <div className="px-6 pt-5 pb-2 flex items-center gap-3">
            <div className="w-10 h-10 rounded-full bg-red-50 dark:bg-red-500/10 flex items-center justify-center flex-shrink-0">
              <AlertTriangle size={20} className="text-red-600 dark:text-red-400" />
            </div>
            <div>
              <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">重置数据库</h3>
              <p className="text-xs text-surface-500 dark:text-surface-400">恢复为初始状态，此操作不可撤销</p>
            </div>
          </div>
          <div className="px-6 pb-5 space-y-3">
            <p className="text-sm text-surface-600 dark:text-surface-400 leading-relaxed">
              将清除以下全部用户数据：
            </p>
            <div className="rounded-lg bg-red-50/60 dark:bg-red-500/5 border border-red-200/60 dark:border-red-500/20 divide-y divide-red-200/40 dark:divide-red-500/15">
              {[
                { icon: FileText, label: '所有自定义规则', desc: '上传的 MD 规则及分组' },
                { icon: Activity, label: '所有扫描记录', desc: '历史扫描结果' },
                { icon: Sliders, label: '所有检查方案', desc: 'Profiles 配置' },
                { icon: Brain, label: '所有 AI 配置', desc: 'API Key 与模型设置' },
              ].map(item => (
                <div key={item.label} className="flex items-center gap-3 px-3.5 py-2.5">
                  <item.icon size={14} className="text-red-600 dark:text-red-400 flex-shrink-0" />
                  <div className="flex-1 min-w-0">
                    <div className="text-sm font-medium text-red-900 dark:text-red-300">{item.label}</div>
                    <div className="text-[11px] text-red-700/70 dark:text-red-400/70">{item.desc}</div>
                  </div>
                </div>
              ))}
            </div>
            <div className="text-[11px] text-surface-400 dark:text-surface-500 px-1">
              内置规则会被恢复为默认启用状态
            </div>
          </div>
          <div className="flex items-center justify-end gap-2 px-6 py-3 border-t border-surface-100 dark:border-surface-800 bg-surface-50/50 dark:bg-surface-800/30">
            <button
              onClick={() => setShowResetConfirm(false)}
              disabled={resetting}
              className="btn btn-secondary btn-sm"
            >
              取消
            </button>
            <button
              onClick={async () => {
                setResetting(true)
                setResetMsg('')
                try {
                  await api.resetDatabase()
                  setResetMsg('数据库已重置为初始状态')
                  setShowResetConfirm(false)
                  // 刷新设置页数据
                  setConfig({ provider: 'deepseek', endpoint: '', apiKey: '', model: '', useFullPath: false, maxDeepFiles: 100, timeoutEnabled: false, timeoutSeconds: 60 })
                  setAllProviderIds([])
                  setSaved(false)
                  setTestResult('idle')
                  // 刷新 store
                  useStore.getState().loadBuiltinRules()
                  useStore.getState().loadProfiles()
                  refreshAllProviders()
                } catch (err) {
                  setResetMsg(err instanceof Error ? err.message : '重置失败')
                } finally {
                  setResetting(false)
                  setTimeout(() => setResetMsg(''), 4000)
                }
              }}
              disabled={resetting}
              className="btn btn-danger btn-sm"
            >
              {resetting ? <Loader2 size={14} className="animate-spin" /> : <RotateCcw size={14} />}
              {resetting ? '重置中…' : '确认重置'}
            </button>
          </div>
        </div>
      </Modal>

      {/* 删除供应商确认弹窗 */}
      <Modal open={!!pendingDelete} onClose={cancelDeleteProvider}>
        <div className="bg-white dark:bg-surface-900 rounded-xl shadow-modal w-full max-w-md animate-scale-in overflow-hidden">
          {/* 顶部红色装饰条 */}
          <div className="h-1 bg-gradient-to-r from-red-400 via-red-500 to-orange-500" />
          <div className="px-6 pt-5 pb-2 flex items-center gap-3">
            <div className="w-10 h-10 rounded-full bg-red-50 dark:bg-red-500/10 flex items-center justify-center flex-shrink-0">
              <Trash2 size={20} className="text-red-600 dark:text-red-400" />
            </div>
            <div className="min-w-0">
              <h3 className="text-base font-semibold text-surface-900 dark:text-surface-100">删除供应商配置</h3>
              <p className="text-xs text-surface-500 dark:text-surface-400">操作不可撤销，请确认无误</p>
            </div>
          </div>
          <div className="px-6 pb-5 space-y-3">
            <p className="text-sm text-surface-600 dark:text-surface-400 leading-relaxed">
              即将从数据库中删除以下供应商的全部配置：
            </p>
            {pendingDelete && (
              <div className="rounded-lg bg-red-50/60 dark:bg-red-500/5 border border-red-200/60 dark:border-red-500/20 px-3.5 py-2.5 flex items-center gap-3">
                <Globe size={16} className="text-red-600 dark:text-red-400 flex-shrink-0" />
                <div className="flex-1 min-w-0">
                  <div className="text-sm font-medium text-red-900 dark:text-red-300 break-all">{pendingDelete}</div>
                  <div className="text-[11px] text-red-700/70 dark:text-red-400/70">API 地址、模型名称、API Key 等全部设置</div>
                </div>
              </div>
            )}
            {config.provider === pendingDelete && (
              <div className="text-[11px] text-amber-700 dark:text-amber-400 px-3 py-2 rounded-lg bg-amber-50 dark:bg-amber-900/20 border border-amber-200/60 dark:border-amber-700/40">
                该供应商当前正在使用，删除后将自动切换到 DeepSeek
              </div>
            )}
            <div className="text-[11px] text-surface-400 dark:text-surface-500 px-1">
              提示：删除后可重新添加同名供应商
            </div>
          </div>
          <div className="flex items-center justify-end gap-2 px-6 py-3 border-t border-surface-100 dark:border-surface-800 bg-surface-50/50 dark:bg-surface-800/30">
            <button
              onClick={cancelDeleteProvider}
              disabled={deleting}
              className="btn btn-secondary btn-sm"
            >
              取消
            </button>
            <button
              onClick={confirmDeleteProvider}
              disabled={deleting}
              className="btn btn-danger btn-sm"
            >
              {deleting ? <Loader2 size={14} className="animate-spin" /> : <Trash2 size={14} />}
              {deleting ? '删除中…' : '确认删除'}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  )
}

// === 模型名称下拉输入（支持手动输入 + 自定义主题下拉） ===
function ModelCombobox({
  value, onChange, options, placeholder,
}: {
  value: string
  onChange: (v: string) => void
  options: string[]
  placeholder?: string
}) {
  const [open, setOpen] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)
  const hasOptions = options.length > 0

  // 点击外部 / Esc 关闭
  useEffect(() => {
    if (!open) return
    const handleClick = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) setOpen(false)
    }
    const handleKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false) }
    document.addEventListener('mousedown', handleClick)
    document.addEventListener('keydown', handleKey)
    return () => {
      document.removeEventListener('mousedown', handleClick)
      document.removeEventListener('keydown', handleKey)
    }
  }, [open])

  return (
    <div ref={containerRef} className="relative">
      <input
        type="text"
        value={value}
        onChange={e => onChange(e.target.value)}
        onFocus={() => hasOptions && setOpen(true)}
        placeholder={placeholder}
        autoComplete="off"
        className="input font-mono text-xs pr-9"
      />
      <button
        type="button"
        onClick={() => hasOptions && setOpen(o => !o)}
        disabled={!hasOptions}
        tabIndex={-1}
        aria-label="切换模型列表"
        className={clsx(
          'absolute right-1.5 top-1/2 -translate-y-1/2 p-1 rounded-md transition-colors',
          hasOptions
            ? 'text-surface-400 hover:text-surface-600 hover:bg-surface-100 dark:hover:text-surface-300 dark:hover:bg-surface-800'
            : 'text-surface-300 dark:text-surface-700 cursor-not-allowed'
        )}
      >
        <ChevronDown size={13} className={clsx('transition-transform duration-150', open && 'rotate-180')} />
      </button>
      {open && hasOptions && (
        <div className="absolute z-50 left-0 right-0 top-full mt-1 py-1 max-h-60 overflow-y-auto rounded-lg bg-white border border-surface-200 shadow-modal animate-fade-in dark:bg-surface-900 dark:border-surface-700">
          {options.map(opt => {
            const selected = value === opt
            return (
              <button
                key={opt}
                type="button"
                // 阻止默认 mousedown → 避免 input blur 提前关闭
                onMouseDown={e => e.preventDefault()}
                onClick={() => { onChange(opt); setOpen(false) }}
                className={clsx(
                  'w-full flex items-center justify-between gap-2 px-3 py-1.5 text-left text-xs font-mono transition-colors',
                  selected
                    ? 'bg-brand-50 text-brand-700 dark:bg-brand-500/15 dark:text-brand-300'
                    : 'text-surface-700 hover:bg-surface-100 dark:text-surface-300 dark:hover:bg-surface-800/80'
                )}
              >
                <span className="truncate">{opt}</span>
                {selected && <Check size={12} className="flex-shrink-0 text-brand-600 dark:text-brand-400" />}
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}

// === 错误提示卡片（长信息可展开/收起） ===
function ErrorAlert({
  message,
  expanded,
  onToggle,
  onDismiss,
}: {
  message: string
  expanded: boolean
  onToggle: () => void
  onDismiss: () => void
}) {
  const isLong = message.length > 80
  const display = expanded || !isLong ? message : message.slice(0, 80) + '…'

  return (
    <div className="rounded-lg bg-red-50 border border-red-200 dark:bg-red-900/20 dark:border-red-800/50 overflow-hidden">
      <div className="flex items-start gap-2 p-3">
        <AlertCircle size={14} className="flex-shrink-0 mt-0.5 text-red-600 dark:text-red-400" />
        <div className="flex-1 min-w-0">
          <div className="text-xs font-semibold text-red-700 dark:text-red-300 mb-0.5">
            连接失败
          </div>
          <pre className="text-[11px] leading-relaxed text-red-600/90 dark:text-red-300/90 font-mono whitespace-pre-wrap break-all m-0">
            {display}
          </pre>
        </div>
        <button
          onClick={onDismiss}
          className="flex-shrink-0 text-red-500 hover:text-red-700 dark:text-red-400 dark:hover:text-red-200 opacity-60 hover:opacity-100"
          title="关闭"
        >
          <X size={12} />
        </button>
      </div>
      {isLong && (
        <button
          onClick={onToggle}
          className="w-full flex items-center justify-center gap-1 py-1.5 text-[11px] text-red-600 dark:text-red-400 hover:bg-red-100/60 dark:hover:bg-red-900/30 border-t border-red-200/60 dark:border-red-800/40 transition-colors"
        >
          {expanded ? (
            <><ChevronUp size={12} /> 收起详情</>
          ) : (
            <><ChevronDown size={12} /> 展开完整错误</>
          )}
        </button>
      )}
    </div>
  )
}
