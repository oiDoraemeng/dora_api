import { keysAPI } from './keys'
import { buildGatewayUrl } from './url'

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
  constructor(public readonly reason: 'emptyResponse' | 'timeout' | 'cleanupFailed', detail = '') {
    super(detail)
  }
}

async function removeProbeKey(id: number): Promise<void> {
  try {
    await keysAPI.delete(id)
  } catch {
    // Keep the key unusable if deletion fails, and report the remaining key to the user.
    try { await keysAPI.update(id, { status: 'inactive' }) } catch { /* reported below */ }
    throw new GroupProbeError('cleanupFailed', String(id))
  }
}

async function withProbeKey<T>(
  group: ProbeGroup,
  signal: AbortSignal,
  timeoutMs: number,
  action: (key: string, signal: AbortSignal) => Promise<T>,
): Promise<T> {
  signal.throwIfAborted()
  // A dedicated single-group key preserves normal access, subscription and billing checks.
  // Do not abort creation: its ID is needed for cleanup even if the dialog closes meanwhile.
  const key = await keysAPI.create(`[Probe] ${group.name}`.slice(0, 100), group.id,
    undefined, undefined, undefined, 1, 1)
  const controller = new AbortController()
  const abort = () => controller.abort()
  signal.addEventListener('abort', abort, { once: true })
  let timedOut = false
  const timeout = setTimeout(() => { timedOut = true; controller.abort() }, timeoutMs)
  try {
    signal.throwIfAborted()
    // Bound the fallback lifetime if the browser exits before finally can delete the key.
    await keysAPI.update(key.id, { expires_at: new Date(Date.now() + 15 * 60_000).toISOString() })
    signal.throwIfAborted()
    return await action(key.key, controller.signal)
  } catch (error) {
    if (timedOut) throw new GroupProbeError('timeout')
    throw error
  } finally {
    clearTimeout(timeout)
    signal.removeEventListener('abort', abort)
    await removeProbeKey(key.id)
  }
}

/** Fetch the group's effective gateway list, including its model allowlist. */
export async function getProbeModels(group: ProbeGroup, signal: AbortSignal): Promise<string[]> {
  return withProbeKey(group, signal, 30_000, async (key, requestSignal) => {
    const path = group.platform === 'antigravity' ? '/antigravity/v1/models' : '/v1/models'
    const response = await fetch(buildGatewayUrl(path), {
      headers: { Authorization: `Bearer ${key}` }, signal: requestSignal,
    })
    const data = await response.json()
    if (!response.ok || data?.error || !Array.isArray(data?.data)) {
      const detail = data?.error?.message || data?.message
      throw new Error(typeof detail === 'string' ? detail : `HTTP ${response.status}`)
    }
    const ids = (data.data as Array<{ id?: unknown }>).flatMap((entry) =>
      typeof entry?.id === 'string' && entry.id.trim() ? [entry.id.trim()] : [])
    return [...new Set(ids)].sort()
  })
}

export async function runGroupProbe(
  group: ProbeGroup,
  model: string,
  prompt: string,
  signal: AbortSignal,
): Promise<ProbeReply> {
  return withProbeKey(group, signal, 180_000, async (key, requestSignal) => {
    const headers: Record<string, string> = { 'Content-Type': 'application/json', Authorization: `Bearer ${key}` }
    let path = '/v1/chat/completions'
    let body: unknown = { model, messages: [{ role: 'user', content: prompt }], max_tokens: 8192, stream: false }
    if (group.platform === 'anthropic' || group.platform === 'antigravity') {
      path = group.platform === 'antigravity' ? '/antigravity/v1/messages' : '/v1/messages'
      headers['x-api-key'] = key
      headers['anthropic-version'] = '2023-06-01'
    } else if (group.platform === 'gemini') {
      path = `/v1beta/models/${encodeURIComponent(model)}:generateContent`
      headers['x-goog-api-key'] = key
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
