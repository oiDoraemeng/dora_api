import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { streamGroupProbe, type ProbeKey } from '../groupProbe'

const { refreshAuthTokens } = vi.hoisted(() => ({ refreshAuthTokens: vi.fn() }))
vi.mock('../tokenRefresh', () => ({ refreshAuthTokens }))
const group = { id: 12, name: 'OpenAI', platform: 'openai' }
const key: ProbeKey = { id: 91, name: 'Existing', key: 'sk-never-send-this-secret', status: 'active', group_id: 12, group_ids: [12], expires_at: null }
const reply = { result: { id: 1, text: '最终答案: 21' }, shared: true }
const frame = (event: string, data: unknown) => `event: ${event}\r\ndata: ${JSON.stringify(data)}\r\n\r\n`
const fetchMock = vi.fn()
const run = (signal = new AbortController().signal, onText = vi.fn()) => streamGroupProbe(group, key, 'm', 'candy', 'untrusted replacement', signal, 'candy-shapes-v1', onText)
function responseFrom(text: string) {
  const bytes = new TextEncoder().encode(text)
  return new Response(new ReadableStream({ start(controller) { for (const byte of bytes) controller.enqueue(new Uint8Array([byte])); controller.close() } }), { headers: { 'Content-Type': 'text/event-stream' } })
}

describe('model testing stream API', () => {
  beforeEach(() => { vi.resetAllMocks(); vi.stubGlobal('fetch', fetchMock); localStorage.setItem('auth_token', 'panel-token') })
  afterEach(() => { vi.unstubAllGlobals(); localStorage.clear(); vi.useRealTimers() })
  it('decodes chunk boundaries and Unicode, sends only key IDs and returns the saved result', async () => {
    fetchMock.mockResolvedValue(responseFrom(': heartbeat\r\n\r\n' + frame('delta', { text: '最终答案: ' }) + frame('delta', { text: '21' }) + frame('result', reply)))
    const onText = vi.fn()
    expect(await run(undefined, onText)).toEqual(reply)
    expect(onText.mock.calls.flat().join('')).toBe('最终答案: 21')
    const [url, request] = fetchMock.mock.calls[0]!
    expect(url).toBe('/api/v1/group-probes/run')
    expect(JSON.parse(request.body)).toEqual({ key_id: 91, group_id: 12, model: 'm', mode: 'candy', question_id: 'candy-shapes-v1', stream: true })
    expect(request.body).not.toContain(key.key)
    expect(request.body).not.toContain('untrusted replacement')
    expect(request.headers.Authorization).toBe('Bearer panel-token')
  })
  it('delivers text before the stream is complete', async () => {
    let controller!: ReadableStreamDefaultController<Uint8Array>
    fetchMock.mockResolvedValue(new Response(new ReadableStream({ start(value) { controller = value } }), { headers: { 'Content-Type': 'text/event-stream' } }))
    const onText = vi.fn()
    let finished = false
    const pending = run(undefined, onText).then(value => { finished = true; return value })
    controller.enqueue(new TextEncoder().encode(frame('delta', { text: 'First piece' })))
    await vi.waitFor(() => expect(onText).toHaveBeenCalledWith('First piece'))
    expect(finished).toBe(false)
    controller.enqueue(new TextEncoder().encode(frame('result', reply)))
    controller.close()
    expect(await pending).toEqual(reply)
  })
  it('refreshes authentication only before a run starts', async () => {
    fetchMock.mockResolvedValueOnce(new Response('{}', { status: 401 })).mockResolvedValueOnce(responseFrom(frame('result', reply)))
    refreshAuthTokens.mockImplementation(async () => localStorage.setItem('auth_token', 'renewed-token'))
    expect(await run()).toEqual(reply)
    expect(refreshAuthTokens).toHaveBeenCalledWith({ failedAccessToken: 'panel-token' })
    expect(fetchMock.mock.calls[1]![1].headers.Authorization).toBe('Bearer renewed-token')
  })
  it('rejects interrupted streams without retrying a billable run', async () => {
    fetchMock.mockResolvedValue(responseFrom(frame('delta', { text: 'Partial answer' })))
    await expect(run()).rejects.toMatchObject({ reason: 'streamInterrupted' })
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
  it('does not call the API for an already cancelled run', async () => {
    const controller = new AbortController(); controller.abort()
    await expect(run(controller.signal)).rejects.toBeInstanceOf(DOMException)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it.each([['PROBE_TASK_RUNNING','taskRunning'],['PROBE_REQUEST_RUNNING','requestRunning']])('preserves %s as a recoverable localized error',async (reason,expected)=>{
    fetchMock.mockResolvedValue(new Response(JSON.stringify({reason,message:'Reconnect to the active test'}),{status:429}))
    await expect(run()).rejects.toMatchObject({reason:expected})
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})
