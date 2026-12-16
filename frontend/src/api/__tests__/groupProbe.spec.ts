import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { getProbeModels, probeKeyIssue, probeSvgImage, runGroupProbe, type ProbeKey } from '../groupProbe'

const fetchMock = vi.fn()
const group = { id: 12, name: 'OpenAI group', platform: 'openai' }
const apiKey: ProbeKey = { id: 91, key: 'sk-saved-key', name: 'Saved key', status: 'active', group_id: 12, group_ids: [12, 34], expires_at: null }
const { create, update, remove } = vi.hoisted(() => ({ create: vi.fn(), update: vi.fn(), remove: vi.fn() }))
vi.mock('../keys', () => ({ keysAPI: { create, update, delete: remove } }))

describe('saved-key group probes', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.stubGlobal('fetch', fetchMock)
    fetchMock.mockResolvedValue({ ok: true, status: 200, json: async () => ({ choices: [{ message: { content: 'answer' } }], usage: { total_tokens: 80 } }) })
  })
  afterEach(() => {
    expect(create).not.toHaveBeenCalled()
    expect(update).not.toHaveBeenCalled()
    expect(remove).not.toHaveBeenCalled()
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('uses the saved key for normal billing and pins its selected bound group', async () => {
    localStorage.setItem('auth_token', 'login-secret')
    const reply = await runGroupProbe(group, apiKey, 'test-model', 'Question', new AbortController().signal)
    expect(reply).toEqual({ text: 'answer', tokens: 80 })
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/v1/chat/completions'), expect.objectContaining({
      headers: expect.objectContaining({ Authorization: 'Bearer sk-saved-key', 'X-Sub2API-Group-ID': '12' }),
      body: expect.stringContaining('test-model'),
    }))
    expect(JSON.stringify(fetchMock.mock.calls)).not.toContain('login-secret')
  })

  it.each([
    [null, 'createFirst'],
    [{ ...apiKey, id: 0 }, 'createFirst'],
    [{ ...apiKey, key: '' }, 'createFirst'],
    [{ ...apiKey, status: 'inactive' }, 'inactiveKey'],
    [{ ...apiKey, status: 'quota_exhausted' }, 'inactiveKey'],
    [{ ...apiKey, expires_at: '2020-01-01T00:00:00Z' }, 'inactiveKey'],
    [{ ...apiKey, group_id: 55, group_ids: [55] }, 'saveGroupFirst'],
  ] as const)('blocks model discovery and tests without a usable saved key (%s)', async (key, reason) => {
    expect(probeKeyIssue(key, 12)).toBe(reason)
    await expect(getProbeModels(group, key, new AbortController().signal)).rejects.toMatchObject({ reason })
    await expect(runGroupProbe(group, key, 'm', 'p', new AbortController().signal)).rejects.toMatchObject({ reason })
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it.each([
    ['anthropic', '/v1/messages', { content: [{ type: 'thinking', thinking: 'hidden' }, { type: 'text', text: 'Claude answer' }], usage: { input_tokens: 8, output_tokens: 12 } }, 'Claude answer', 20],
    ['antigravity', '/antigravity/v1/messages', { content: [{ type: 'text', text: 'AG answer' }] }, 'AG answer', undefined],
    ['gemini', '/v1beta/models/test-model:generateContent', { candidates: [{ content: { parts: [{ thought: true, text: 'hidden' }, { text: 'Gemini answer' }] } }], usageMetadata: { totalTokenCount: 30 } }, 'Gemini answer', 30],
  ])('uses the native %s endpoint with the saved key', async (platform, path, data, text, tokens) => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => data })
    const reply = await runGroupProbe({ ...group, platform: String(platform) }, apiKey, 'test-model', 'Question', new AbortController().signal)
    expect(fetchMock.mock.calls[0][0]).toContain(path)
    expect(fetchMock.mock.calls[0][1].headers).toMatchObject({ Authorization: 'Bearer sk-saved-key', 'X-Sub2API-Group-ID': '12' })
    expect(reply).toEqual({ text, tokens })
  })

  it('reports balance errors from the billable gateway', async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 403, json: async () => ({ error: { message: 'Insufficient balance' } }) })
    await expect(runGroupProbe(group, apiKey, 'm', 'p', new AbortController().signal)).rejects.toThrow('Insufficient balance')
  })

  it('cancels a pending model request when the dialog closes', async () => {
    const controller = new AbortController()
    fetchMock.mockImplementation((_url, { signal }) => new Promise((_resolve, reject) => {
      signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')))
    }))
    const pending = getProbeModels(group, apiKey, controller.signal)
    controller.abort()
    await expect(pending).rejects.toMatchObject({ name: 'AbortError' })
  })

  it.each([['models', 30_000], ['test', 180_000]] as const)('times out a slow %s request without changing the saved key', async (operation, timeout) => {
    vi.useFakeTimers()
    fetchMock.mockImplementation((_url, { signal }) => new Promise((_resolve, reject) => {
      signal.addEventListener('abort', () => reject(new DOMException('Aborted', 'AbortError')))
    }))
    const request = operation === 'models' ? getProbeModels(group, apiKey, new AbortController().signal) : runGroupProbe(group, apiKey, 'm', 'p', new AbortController().signal)
    const checked = expect(request).rejects.toMatchObject({ reason: 'timeout' })
    await vi.advanceTimersByTimeAsync(timeout)
    await checked
  })

  it('does not classify an empty response as successful', async () => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ choices: [] }) })
    await expect(runGroupProbe(group, apiKey, 'm', 'p', new AbortController().signal)).rejects.toMatchObject({ reason: 'emptyResponse' })
  })

  it('loads the model list with the saved key and scopes aggregate keys to the selected group', async () => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ data: [{ id: 'b' }, { id: 'a' }, { id: 'b' }, { id: '' }, { id: null }] }) })
    expect(await getProbeModels({ ...group, id: 34 }, apiKey, new AbortController().signal)).toEqual(['a', 'b'])
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/v1/models'), expect.objectContaining({
      headers: { Authorization: 'Bearer sk-saved-key', 'X-Sub2API-Group-ID': '34' },
    }))
    expect(fetchMock.mock.calls[0][1].body).toBeUndefined()
  })

  it('loads Antigravity models through its dedicated endpoint', async () => {
    fetchMock.mockResolvedValue({ ok: true, json: async () => ({ data: [{ id: 'claude-test' }] }) })
    expect(await getProbeModels({ ...group, platform: 'antigravity' }, apiKey, new AbortController().signal)).toEqual(['claude-test'])
    expect(fetchMock.mock.calls[0][0]).toContain('/antigravity/v1/models')
  })

  it('keeps model-list gateway errors and handles HTML or empty model lists', async () => {
    fetchMock.mockResolvedValueOnce({ ok: false, status: 503, json: async () => ({ error: { message: 'No available accounts' } }) })
    await expect(getProbeModels(group, apiKey, new AbortController().signal)).rejects.toMatchObject({ reason: 'modelsFailed', message: 'No available accounts' })
    fetchMock.mockResolvedValueOnce({ ok: false, status: 502, json: async () => { throw new SyntaxError('HTML response') } })
    await expect(getProbeModels(group, apiKey, new AbortController().signal)).rejects.toMatchObject({ reason: 'modelsFailed', message: 'HTTP 502' })
    fetchMock.mockResolvedValueOnce({ ok: true, json: async () => ({ data: [] }) })
    expect(await getProbeModels(group, apiKey, new AbortController().signal)).toEqual([])
  })

  it('uses an image URL for valid SVG and rejects malformed or non-SVG output', () => {
    expect(probeSvgImage('<svg xmlns="http://www.w3.org/2000/svg"><circle r="2" /></svg>')).toMatch(/^data:image\/svg\+xml/)
    expect(probeSvgImage('<svg><broken></svg>')).toBeUndefined()
    expect(probeSvgImage('<img src=x onerror=alert(1)>')).toBeUndefined()
  })
})
