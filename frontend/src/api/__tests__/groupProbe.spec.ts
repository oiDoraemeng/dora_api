import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { getProbeModels, probeSvgImage, runGroupProbe } from '../groupProbe'

const { create, update, remove } = vi.hoisted(() => ({
  create: vi.fn(), update: vi.fn(), remove: vi.fn(),
}))
vi.mock('../keys', () => ({ keysAPI: { create, update, delete: remove } }))
const fetchMock = vi.fn()
const group = { id: 12, name: 'OpenAI group', platform: 'openai' }

describe('group probe gateway calls', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.stubGlobal('fetch', fetchMock)
    create.mockResolvedValue({ id: 91, key: 'sk-probe-only' })
    update.mockResolvedValue({})
    remove.mockResolvedValue({})
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ choices: [{ message: { content: 'answer' } }], usage: { total_tokens: 80 } }) })
  })
  afterEach(() => { vi.unstubAllGlobals(); vi.useRealTimers() })

  it('isolates the selected group and never sends the login token to the gateway', async () => {
    localStorage.setItem('auth_token', 'login-secret')
    const reply = await runGroupProbe(group, 'test-model', 'Question', new AbortController().signal)
    expect(reply).toEqual({ text: 'answer', tokens: 80 })
    expect(create).toHaveBeenCalledWith('[Probe] OpenAI group', 12, undefined, undefined, undefined, 1, 1)
    expect(Date.parse(update.mock.calls[0][1].expires_at) - Date.now()).toBeGreaterThan(14 * 60_000)
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/v1/chat/completions'), expect.objectContaining({
      headers: expect.objectContaining({ Authorization: 'Bearer sk-probe-only' }),
      body: expect.stringContaining('test-model'),
    }))
    expect(JSON.stringify(fetchMock.mock.calls)).not.toContain('login-secret')
    expect(remove).toHaveBeenCalledWith(91)
  })

  it.each([
    ['anthropic', '/v1/messages', { content: [{ type: 'thinking', thinking: 'hidden' }, { type: 'text', text: 'Claude answer' }], usage: { input_tokens: 8, output_tokens: 12 } }, 'Claude answer', 20],
    ['antigravity', '/antigravity/v1/messages', { content: [{ type: 'text', text: 'AG answer' }] }, 'AG answer', undefined],
    ['gemini', '/v1beta/models/test-model:generateContent', { candidates: [{ content: { parts: [{ thought: true, text: 'hidden' }, { text: 'Gemini answer' }] } }], usageMetadata: { totalTokenCount: 30 } }, 'Gemini answer', 30],
  ])('uses the native %s endpoint and extracts visible text', async (platform, path, data, text, tokens) => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => data })
    const reply = await runGroupProbe({ ...group, platform: String(platform) }, 'test-model', 'Question', new AbortController().signal)
    expect(fetchMock.mock.calls[0][0]).toContain(path)
    expect(reply).toEqual({ text, tokens })
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('deletes the temporary key after an upstream failure', async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 429, json: async () => ({ error: { message: 'Insufficient balance' } }) })
    await expect(runGroupProbe(group, 'm', 'p', new AbortController().signal)).rejects.toThrow('Insufficient balance')
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('cleans up a key created after the dialog was closed', async () => {
    const controller = new AbortController()
    let finish!: (key: unknown) => void
    create.mockReturnValue(new Promise((resolve) => { finish = resolve }))
    const pending = runGroupProbe(group, 'm', 'p', controller.signal)
    controller.abort()
    finish({ id: 91, key: 'sk-late' })
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' })
    expect(fetchMock).not.toHaveBeenCalled()
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('deletes the key when setting its short expiry fails', async () => {
    update.mockRejectedValue(new Error('expiry failed'))
    await expect(runGroupProbe(group, 'm', 'p', new AbortController().signal)).rejects.toThrow('expiry failed')
    expect(fetchMock).not.toHaveBeenCalled()
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('deactivates and reports the key when deletion fails', async () => {
    remove.mockRejectedValue(new Error('delete failed'))
    await expect(runGroupProbe(group, 'm', 'p', new AbortController().signal)).rejects.toMatchObject({ reason: 'cleanupFailed', message: '91' })
    expect(update).toHaveBeenLastCalledWith(91, { status: 'inactive' })
  })

  it('aborts timed out requests and cleans up their key', async () => {
    vi.useFakeTimers()
    fetchMock.mockImplementation((_url, { signal }) => new Promise((_resolve, reject) => {
      signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')))
    }))
    const checked = expect(runGroupProbe(group, 'm', 'p', new AbortController().signal)).rejects.toMatchObject({ reason: 'timeout' })
    await vi.advanceTimersByTimeAsync(180_000)
    await checked
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('does not classify an empty model response as successful', async () => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ choices: [] }) })
    await expect(runGroupProbe(group, 'm', 'p', new AbortController().signal)).rejects.toMatchObject({ reason: 'emptyResponse' })
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('automatically loads the effective group models from the gateway without the channel page', async () => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ data: [{ id: 'b' }, { id: 'a' }, { id: 'b' }, { id: '' }, { id: null }] }) })
    expect(await getProbeModels(group, new AbortController().signal)).toEqual(['a', 'b'])
    expect(create).toHaveBeenCalledWith('[Probe] OpenAI group', 12, undefined, undefined, undefined, 1, 1)
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/v1/models'), expect.objectContaining({ headers: { Authorization: 'Bearer sk-probe-only' } }))
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('loads Antigravity models through its dedicated endpoint', async () => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ data: [{ id: 'claude-test' }] }) })
    expect(await getProbeModels({ ...group, platform: 'antigravity' }, new AbortController().signal)).toEqual(['claude-test'])
    expect(fetchMock.mock.calls[0][0]).toContain('/antigravity/v1/models')
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('cleans up model-list keys on failure and accepts an empty list', async () => {
    fetchMock.mockResolvedValueOnce({ ok: false, status: 503, json: async () => ({ error: { message: 'Unavailable' } }) })
    await expect(getProbeModels(group, new AbortController().signal)).rejects.toThrow('Unavailable')
    expect(remove).toHaveBeenCalledWith(91)
    fetchMock.mockResolvedValueOnce({ ok: true, json: async () => ({ data: [] }) })
    expect(await getProbeModels(group, new AbortController().signal)).toEqual([])
  })

  it('aborts slow model discovery after 30 seconds and deletes the temporary key', async () => {
    vi.useFakeTimers()
    fetchMock.mockImplementation((_url, { signal }) => new Promise((_resolve, reject) => {
      signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')))
    }))
    const checked = expect(getProbeModels(group, new AbortController().signal)).rejects.toMatchObject({ reason: 'timeout' })
    await vi.advanceTimersByTimeAsync(30_000)
    await checked
    expect(remove).toHaveBeenCalledWith(91)
  })

  it('uses an image URL for valid SVG and rejects malformed or non-SVG output', () => {
    expect(probeSvgImage('```svg\n<svg xmlns="http://www.w3.org/2000/svg"><circle r="2" /></svg>\n```')).toMatch(/^data:image\/svg\+xml/)
    expect(probeSvgImage('<svg><broken></svg>')).toBeUndefined()
    expect(probeSvgImage('<img src=x onerror=alert(1)>')).toBeUndefined()
  })
})
