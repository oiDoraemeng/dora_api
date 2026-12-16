import { buildGatewayUrl } from './url'
import type { ApiKey } from '@/types'

export type ProbeKey = Pick<ApiKey, 'id' | 'key' | 'name' | 'status' | 'group_id' | 'group_ids' | 'expires_at'>

export interface ProbeGroup {
  id: number
  name: string
  platform: string
}

export interface ProbeReply {
  text: string
  tokens?: number
}

export class GroupProbeError extends Error {
  constructor(public readonly reason: 'emptyResponse' | 'timeout' | 'modelsFailed' | 'createFirst' | 'inactiveKey' | 'saveGroupFirst', detail = '') {
    super(detail)
  }
}

export function probeKeyIssue(key: ProbeKey | null | undefined, groupId: number): 'createFirst' | 'inactiveKey' | 'saveGroupFirst' | undefined {
  if (!key || !Number.isInteger(key.id) || key.id <= 0 || !key.key.trim()) return 'createFirst'
  if (key.status !== 'active' || (key.expires_at && Date.parse(key.expires_at) <= Date.now())) return 'inactiveKey'
  if (![...(key.group_ids || []), key.group_id].includes(groupId)) return 'saveGroupFirst'
}

async function withProbeRequest<T>(
  group: ProbeGroup,
  apiKey: ProbeKey | null,
  signal: AbortSignal,
  timeoutMs: number,
  action: (headers: Record<string, string>, signal: AbortSignal) => Promise<T>,
): Promise<T> {
  signal.throwIfAborted()
  const issue = probeKeyIssue(apiKey, group.id)
  if (issue) throw new GroupProbeError(issue)
  const controller = new AbortController()
  const abort = () => controller.abort()
  signal.addEventListener('abort', abort, { once: true })
  let timedOut = false
  const timeout = setTimeout(() => { timedOut = true; controller.abort() }, timeoutMs)
  try {
    signal.throwIfAborted()
    // Use the saved key and explicitly pin a bound group so usage and billing stay on that key.
    return await action({ Authorization: `Bearer ${apiKey!.key}`, 'X-Sub2API-Group-ID': String(group.id) }, controller.signal)
  } catch (error) {
    if (timedOut) throw new GroupProbeError('timeout')
    throw error
  } finally {
    clearTimeout(timeout)
    signal.removeEventListener('abort', abort)
  }
}

/** Fetch the group's effective gateway list, including its model allowlist. */
export async function getProbeModels(group: ProbeGroup, apiKey: ProbeKey | null, signal: AbortSignal): Promise<string[]> {
  return withProbeRequest(group, apiKey, signal, 30_000, async (headers, requestSignal) => {
    const path = group.platform === 'antigravity' ? '/antigravity/v1/models' : '/v1/models'
    const response = await fetch(buildGatewayUrl(path), {
      headers, signal: requestSignal,
    })
    const data = await response.json().catch(() => null)
    if (!response.ok || data?.error || !Array.isArray(data?.data)) {
      const detail = data?.error?.message || data?.message
      throw new GroupProbeError('modelsFailed', typeof detail === 'string' ? detail : `HTTP ${response.status}`)
    }
    const ids = (data.data as Array<{ id?: unknown }>).flatMap((entry) =>
      typeof entry?.id === 'string' && entry.id.trim() ? [entry.id.trim()] : [])
    return [...new Set(ids)].sort()
  })
}

export async function runGroupProbe(
  group: ProbeGroup,
  apiKey: ProbeKey | null,
  model: string,
  prompt: string,
  signal: AbortSignal,
): Promise<ProbeReply> {
  return withProbeRequest(group, apiKey, signal, 180_000, async (keyHeaders, requestSignal) => {
    const headers: Record<string, string> = { ...keyHeaders, 'Content-Type': 'application/json' }
    let path = '/v1/chat/completions'
    let body: unknown = { model, messages: [{ role: 'user', content: prompt }], max_tokens: 8192, stream: false }
    if (group.platform === 'anthropic' || group.platform === 'antigravity') {
      path = group.platform === 'antigravity' ? '/antigravity/v1/messages' : '/v1/messages'
      headers['anthropic-version'] = '2023-06-01'
    } else if (group.platform === 'gemini') {
      path = `/v1beta/models/${encodeURIComponent(model)}:generateContent`
      body = { contents: [{ role: 'user', parts: [{ text: prompt }] }], generationConfig: { maxOutputTokens: 8192 } }
    }
    const response = await fetch(buildGatewayUrl(path), {
      method: 'POST', headers, body: JSON.stringify(body), signal: requestSignal,
    })
    const data = await response.json().catch(() => null)
    if (!response.ok || data?.error) {
      const detail = data?.error?.message || data?.message
      throw new Error(typeof detail === 'string' ? detail : `HTTP ${response.status}`)
    }
    const content = data?.choices?.[0]?.message?.content ?? data?.content ?? data?.candidates?.[0]?.content?.parts
    const text = typeof content === 'string' ? content : Array.isArray(content)
      ? content.filter((part) => !part.thought && (!part.type || part.type === 'text')).map((part) => part.text || '').join('') : ''
    if (!text.trim()) throw new GroupProbeError('emptyResponse')
    const usage = data?.usage
    const tokens = usage?.total_tokens ?? (usage && typeof usage.input_tokens === 'number' && typeof usage.output_tokens === 'number'
      ? usage.input_tokens + usage.output_tokens : data?.usageMetadata?.totalTokenCount)
    return { text, tokens: typeof tokens === 'number' ? tokens : undefined }
  })
}

/** Render SVG as an image (no inline HTML or executable document). */
export function probeSvgImage(text: string): string | undefined {
  const svg = text.match(/<svg\b[\s\S]*?<\/svg>/i)?.[0]
  if (!svg) return undefined
  const doc = new DOMParser().parseFromString(svg, 'image/svg+xml')
  if (doc.querySelector('parsererror') || doc.documentElement.localName !== 'svg') return undefined
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
}
