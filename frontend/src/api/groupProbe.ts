import { apiClient } from './client'
import type { ApiKey } from '@/types'
import { buildApiUrl } from './url'
import { refreshAuthTokens } from './tokenRefresh'

export type ProbeKey = Pick<ApiKey, 'id' | 'key' | 'name' | 'status' | 'group_id' | 'group_ids' | 'expires_at'>
export interface ProbeGroup { id: number; name: string; platform: string }
export type ProbeMode = 'candy' | 'pelican' | 'reasoning' | 'custom' | 'bazaarlink'
export interface ProbeQuestion { id: string; mode: Exclude<ProbeMode, 'custom' | 'bazaarlink'>; title: string; prompt: string; standard_answer?: string }
export interface ProbeResult {
  id: number
  group_id: number
  task_id?: string
  model: string
  mode: ProbeMode
  question_id: string
  status: 'success' | 'error' | 'cancelled'
  text: string
  tokens?: number
  elapsed_ms: number
  created_at: string
}
export interface ProbeRunReply { result: ProbeResult; shared: boolean }

export class GroupProbeError extends Error {
  constructor(public readonly reason: 'createFirst' | 'inactiveKey' | 'saveGroupFirst' | 'serviceUnavailable' | 'streamInterrupted' | 'timeout' | 'taskRunning' | 'requestRunning', detail = '') { super(detail) }
}

/** Conflicts may come from a structured API error or an older backend. */
export function probeConflictReason(error: unknown): 'taskRunning' | 'requestRunning' | undefined {
 const item=error as {reason?:string;message?:string} | null
 if (item?.reason==='PROBE_TASK_RUNNING' || item?.reason==='taskRunning' || item?.message==='A probe is already running') return 'taskRunning'
 if (item?.reason==='PROBE_REQUEST_RUNNING' || item?.reason==='requestRunning') return 'requestRunning'
}
export function probeKeyIssue(key: ProbeKey | null | undefined, groupId: number): 'createFirst' | 'inactiveKey' | 'saveGroupFirst' | undefined {
  if (!key || !Number.isInteger(key.id) || key.id <= 0 || !key.key.trim()) return 'createFirst'
  if (key.status !== 'active' || (key.expires_at && Date.parse(key.expires_at) <= Date.now())) return 'inactiveKey'
  if (![...(key.group_ids || []), key.group_id].includes(groupId)) return 'saveGroupFirst'
}
function requireKey(group: ProbeGroup, key: ProbeKey | null, signal: AbortSignal): number {
  signal.throwIfAborted()
  const issue = probeKeyIssue(key, group.id)
  if (issue) throw new GroupProbeError(issue)
  return key!.id
}

export async function getProbeModels(group: ProbeGroup, key: ProbeKey | null, signal: AbortSignal): Promise<string[]> {
  const keyId = requireKey(group, key, signal)
  try {
    const { data } = await apiClient.get<string[]>('/group-probes/models', { params: { key_id: keyId, group_id: group.id }, signal, timeout: 40000 })
    if (!Array.isArray(data)) throw new GroupProbeError('serviceUnavailable')
    return [...new Set(data.filter((id): id is string => typeof id === 'string' && !!id.trim()))].sort()
  } catch (error) {
    const status = (error as { status?: number } | null)?.status
    if (status === 404 || status === 502 || status === 503) throw new GroupProbeError('serviceUnavailable')
    throw error
  }
}
export async function getProbeQuestions(signal: AbortSignal): Promise<ProbeQuestion[]> {
  const { data } = await apiClient.get<ProbeQuestion[]>('/group-probes/questions', { signal })
  if (!Array.isArray(data) || !data.every((item) => item && typeof item.id === 'string' && typeof item.prompt === 'string' && typeof item.title === 'string' && ['candy', 'pelican', 'reasoning'].includes(item.mode))) throw new GroupProbeError('serviceUnavailable')
  return data
}
export async function getProbeKeys(signal: AbortSignal): Promise<ProbeKey[]> {
  const keys = new Map<number, ProbeKey>()
  for (let page = 1; ; page++) {
    signal.throwIfAborted()
    const { data } = await apiClient.get<{ items: ProbeKey[]; pages: number }>('/keys', { params: { page, page_size: 100, status: 'active' }, signal })
    signal.throwIfAborted()
    if (!Array.isArray(data?.items) || !Number.isInteger(data.pages) || data.pages < 0) throw new GroupProbeError('serviceUnavailable')
    for (const key of data.items) keys.set(key.id, key)
    if (!data.items.length || page >= data.pages) break
  }
  return [...keys.values()]
}
export async function getProbeHistory(groupId: number, model: string, questionId: string, signal: AbortSignal): Promise<ProbeResult[]> {
  const { data } = await apiClient.get<ProbeResult[]>('/group-probes/history', { params: { group_id: groupId, model, question_id: questionId }, signal })
  return data
}
export async function runGroupProbe(group: ProbeGroup, key: ProbeKey | null, model: string, mode: ProbeMode, prompt: string, signal: AbortSignal, questionId?: string): Promise<ProbeRunReply> {
  const keyId = requireKey(group, key, signal)
  const { data } = await apiClient.post<ProbeRunReply>('/group-probes/run', {
    key_id: keyId, group_id: group.id, model, mode,
    ...(questionId && mode !== 'custom' ? { question_id: questionId } : {}),
    ...(mode === 'custom' ? { prompt } : {}),
  }, { signal, timeout: 190000 })
  return data
}

/** No retry after streaming starts: repeating a run could charge the key twice. */
export async function streamGroupProbe(group: ProbeGroup, key: ProbeKey | null, model: string, mode: ProbeMode, prompt: string, signal: AbortSignal, questionId: string, onText: (text: string) => void): Promise<ProbeRunReply> {
  const keyId = requireKey(group, key, signal)
  const controller = new AbortController()
  const cancel = () => controller.abort(signal.reason)
  signal.addEventListener('abort', cancel, { once: true })
  const timeout = setTimeout(() => controller.abort(new DOMException('Test timed out', 'TimeoutError')), 190000)
  const body = JSON.stringify({ key_id: keyId, group_id: group.id, model, mode, stream: true, ...(mode === 'custom' ? { prompt } : { question_id: questionId }) })
  let reader: ReadableStreamDefaultReader<Uint8Array> | undefined
  try {
    const send = () => fetch(buildApiUrl('/group-probes/run'), {
      method: 'POST', credentials: 'include', signal: controller.signal,
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream', Authorization: `Bearer ${localStorage.getItem('auth_token') || ''}` }, body,
    })
    const token = localStorage.getItem('auth_token')
    let response = await send()
    if (response.status === 401) {
      await refreshAuthTokens({ failedAccessToken: token })
      controller.signal.throwIfAborted()
      response = await send()
    }
    if (!response.ok) {
      const error = await response.json().catch(() => ({}))
      const conflict=probeConflictReason(error)
      if (conflict) throw new GroupProbeError(conflict)
      throw new Error(error.message || error.error?.message || `HTTP ${response.status}`)
    }
    if (!response.body || !response.headers.get('content-type')?.includes('text/event-stream')) throw new GroupProbeError('serviceUnavailable')
    reader = response.body.getReader()
    const decoder = new TextDecoder()
    let pending = '', event = '', data: string[] = []
    let reply: ProbeRunReply | undefined
    const dispatch = () => {
      if (!data.length) { event = ''; return }
      const payload = JSON.parse(data.join('\n'))
      if (event === 'delta' && typeof payload.text === 'string') onText(payload.text)
      if (event === 'result') reply = payload
      if (event === 'error') throw new Error(payload.message || 'Test failed')
      event = ''; data = []
    }
    const consume = (text: string) => {
      pending += text
      let index: number
      while ((index = pending.indexOf('\n')) >= 0) {
        const line = pending.slice(0, index).replace(/\r$/, '')
        pending = pending.slice(index + 1)
        if (!line) dispatch()
        else if (line.startsWith('event:')) event = line.slice(6).trim()
        else if (line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''))
      }
    }
    while (!reply) {
      const chunk = await reader.read()
      consume(decoder.decode(chunk.value, { stream: !chunk.done }))
      if (chunk.done) { consume('\n\n'); break }
    }
    controller.signal.throwIfAborted()
    if (!reply?.result || typeof reply.result.text !== 'string') throw new GroupProbeError('streamInterrupted')
    return reply
  } catch (error) {
    if (controller.signal.reason?.name === 'TimeoutError') throw new GroupProbeError('timeout')
    throw error
  } finally {
    clearTimeout(timeout); signal.removeEventListener('abort', cancel)
    await reader?.cancel().catch(() => {})
  }
}

/** Render SVG as an image (no inline HTML or executable document). */
export function probeSvgImage(text: string): string | undefined {
  const svg = text.match(/<svg\b[\s\S]*?<\/svg>/i)?.[0]
  if (!svg) return undefined
  const doc = new DOMParser().parseFromString(svg, 'image/svg+xml')
  if (doc.querySelector('parsererror') || doc.documentElement.localName !== 'svg') return undefined
  if (!doc.documentElement.hasAttribute('xmlns')) doc.documentElement.setAttribute('xmlns', 'http://www.w3.org/2000/svg')
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(doc.documentElement))}`
}

export interface ProbeTaskItem {
 question_id: string
 status: 'pending' | 'running' | 'success' | 'error' | 'cancelled'
 text?: string
 result?: ProbeResult
}
export interface ProbeTask {
 id: string
 key_id: number
 group_id: number
 model: string
 status: 'running' | 'completed' | 'stopped' | 'interrupted'
 all: boolean
 concurrency?: number
 items: ProbeTaskItem[]
 updated_at: string
}
export async function startProbeTask(group: ProbeGroup, key: ProbeKey | null, model: string, questionId: string, signal: AbortSignal): Promise<ProbeTask> {
 const keyId = requireKey(group,key,signal)
 const { data } = await apiClient.post<ProbeTask>('/group-probes/tasks', { key_id:keyId, group_id:group.id, model, question_id:questionId }, { signal })
 return data
}
export async function getProbeTask(keyId: number, signal: AbortSignal, preferActive = false): Promise<ProbeTask | null> {
 const { data } = await apiClient.get<ProbeTask | null>('/group-probes/tasks', { params: { key_id:keyId, ...(preferActive ? { active:1 } : {}) }, signal })
 return data
}
export async function stopProbeTask(id: string): Promise<void> {
 await apiClient.post(`/group-probes/tasks/${encodeURIComponent(id)}/stop`)
}

export interface ProbeHistoryPage { items: ProbeResult[]; has_more: boolean; next_cursor: string }
export async function getProbeHistoryPage(groupId: number, model: string, questionId: string, keyId: number | undefined, cursor: string, signal: AbortSignal): Promise<ProbeHistoryPage> {
 const { data } = await apiClient.get<ProbeHistoryPage>('/group-probes/history', { params: { group_id:groupId, model, question_id:questionId, page_size:12, ...(keyId ? { key_id:keyId } : {}), ...(cursor ? { cursor } : {}) }, signal })
 if (!Array.isArray(data?.items) || typeof data.has_more !== 'boolean' || typeof data.next_cursor !== 'string' || (data.has_more && !data.next_cursor)) throw new GroupProbeError('serviceUnavailable')
 return data
}
