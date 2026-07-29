// AI 配置 API
import type { AIConfig } from '../../types'
import { request } from './core'

export async function getAIConfig(): Promise<AIConfig> {
  return request('/config/ai')
}

export async function saveAIConfig(config: AIConfig): Promise<AIConfig> {
  return request('/config/ai', { method: 'POST', body: JSON.stringify(config) })
}

export async function getAllProviderConfigs(): Promise<Record<string, AIConfig>> {
  const r = await request<{ providers: Record<string, AIConfig> }>('/config/ai/providers')
  return r.providers || {}
}

export async function deleteProviderConfig(name: string): Promise<{ message: string; provider: string }> {
  return request<{ message: string; provider: string }>(
    `/config/ai/provider/${encodeURIComponent(name)}`,
    { method: 'DELETE' }
  )
}

export async function testAIConnection(config: AIConfig): Promise<void> {
  return request('/config/ai/test', { method: 'POST', body: JSON.stringify(config) })
}

export async function listAIModels(config: AIConfig): Promise<{ models: string[]; endpoint: string }> {
  return request('/config/ai/models', { method: 'POST', body: JSON.stringify(config) })
}
