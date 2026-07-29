// AI 配置 API
import type { AIConfig } from '../../types'
import { request } from './core'

/** 获取当前激活的 AI 提供商配置 */
export async function getAIConfig(): Promise<AIConfig> {
  return request('/config/ai')
}

/** 保存 AI 提供商配置 */
export async function saveAIConfig(config: AIConfig): Promise<AIConfig> {
  return request('/config/ai', { method: 'POST', body: JSON.stringify(config) })
}

/** 获取所有已配置的 AI 提供商列表 */
export async function getAllProviderConfigs(): Promise<Record<string, AIConfig>> {
  const r = await request<{ providers: Record<string, AIConfig> }>('/config/ai/providers')
  return r.providers || {}
}

/** 删除指定名称的 AI 提供商配置 */
export async function deleteProviderConfig(name: string): Promise<{ message: string; provider: string }> {
  return request<{ message: string; provider: string }>(
    `/config/ai/provider/${encodeURIComponent(name)}`,
    { method: 'DELETE' }
  )
}

/** 测试指定 AI 提供的连接是否正常 */
export async function testAIConnection(config: AIConfig): Promise<void> {
  return request('/config/ai/test', { method: 'POST', body: JSON.stringify(config) })
}

/** 获取指定 AI 提供商支持的模型列表 */
export async function listAIModels(config: AIConfig): Promise<{ models: string[]; endpoint: string }> {
  return request('/config/ai/models', { method: 'POST', body: JSON.stringify(config) })
}
