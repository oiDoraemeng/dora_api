import { beforeEach, describe, expect, it, vi } from 'vitest'
import { getProbeHistoryPage, startProbeTask, getProbeTask, stopProbeTask, getProbeKeys, getProbeQuestions, getProbeHistory, getProbeModels, probeKeyIssue, probeSvgImage, runGroupProbe, type ProbeKey } from '../groupProbe'
const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { get, post } }))
const group = { id: 12, name: 'OpenAI group', platform: 'openai' }
const apiKey: ProbeKey = { id: 91, key: 'sk-saved-key', name: 'Saved key', status: 'active', group_id: 12, group_ids: [12, 34], expires_at: null }
describe('group probe panel API', () => {
  beforeEach(() => { vi.resetAllMocks(); get.mockResolvedValue({ data: ['b', 'a', 'b'] }); post.mockResolvedValue({ data: { result: { text: 'answer' }, shared: true } }) })
  it('loads models using the saved key ID and group, without transmitting its secret', async () => {
    const signal = new AbortController().signal
    expect(await getProbeModels(group, apiKey, signal)).toEqual(['a', 'b'])
    expect(get).toHaveBeenCalledWith('/group-probes/models', { params: { key_id: 91, group_id: 12 }, timeout: 40000, signal })
    expect(JSON.stringify(get.mock.calls)).not.toContain('sk-saved-key')
  })
  it('reports a missing backend endpoint and rejects HTML responses', async () => {
    get.mockRejectedValueOnce({ status: 404 })
    await expect(getProbeModels(group, apiKey, new AbortController().signal)).rejects.toMatchObject({ reason: 'serviceUnavailable' })
    get.mockResolvedValueOnce({ data: '<html>Wrong server</html>' })
    await expect(getProbeModels(group, apiKey, new AbortController().signal)).rejects.toMatchObject({ reason: 'serviceUnavailable' })
  })
  it.each([
    [null, 'createFirst'], [{ ...apiKey, id: 0 }, 'createFirst'], [{ ...apiKey, key: '' }, 'createFirst'],
    [{ ...apiKey, status: 'inactive' }, 'inactiveKey'], [{ ...apiKey, status: 'quota_exhausted' }, 'inactiveKey'],
    [{ ...apiKey, expires_at: '2020-01-01T00:00:00Z' }, 'inactiveKey'], [{ ...apiKey, group_id: 55, group_ids: [55] }, 'saveGroupFirst'],
  ] as const)('rejects unusable saved keys before an API request', async (key, reason) => {
    expect(probeKeyIssue(key, 12)).toBe(reason)
    await expect(getProbeModels(group, key, new AbortController().signal)).rejects.toMatchObject({ reason })
    await expect(runGroupProbe(group, key, 'm', 'candy', '', new AbortController().signal)).rejects.toMatchObject({ reason })
    expect(get).not.toHaveBeenCalled(); expect(post).not.toHaveBeenCalled()
  })
  it.each(['candy', 'pelican'] as const)('lets the server choose the canonical %s prompt and return the shared result', async (mode) => {
    const signal = new AbortController().signal
    expect(await runGroupProbe(group, apiKey, 'm', mode, 'must not be shared', signal)).toEqual({ result: { text: 'answer' }, shared: true })
    expect(post).toHaveBeenCalledWith('/group-probes/run', { key_id: 91, group_id: 12, model: 'm', mode }, { signal, timeout: 190000 })
    expect(JSON.stringify(post.mock.calls)).not.toContain('must not be shared')
    expect(JSON.stringify(post.mock.calls)).not.toContain('sk-saved-key')
  })
  it('sends a custom prompt only for a private custom run', async () => {
    const signal = new AbortController().signal
    await runGroupProbe(group, apiKey, 'm', 'custom', 'private question', signal)
    expect(post.mock.calls[0][1]).toEqual({ key_id: 91, group_id: 12, model: 'm', mode: 'custom', prompt: 'private question' })
  })
  it('retrieves group/model shared history independently of the current user or key', async () => {
    get.mockResolvedValue({ data: [{ id: 1, text: 'public answer' }] })
    const signal = new AbortController().signal
    expect(await getProbeHistory(12, 'm', 'candy-shapes-v1', signal)).toEqual([{ id: 1, text: 'public answer' }])
    expect(get).toHaveBeenCalledWith('/group-probes/history', { params: { group_id: 12, model: 'm', question_id: 'candy-shapes-v1' }, signal })
  })
  it('renders SVG as an image URL and rejects malformed documents', () => {
    expect(probeSvgImage('<svg xmlns="http://www.w3.org/2000/svg"><circle r="2" /></svg>')).toMatch(/^data:image\/svg\+xml/)
    expect(probeSvgImage('<svg><broken></svg>')).toBeUndefined()
    expect(decodeURIComponent(probeSvgImage('<svg><circle r="2" /></svg>')!)).toContain('xmlns="http://www.w3.org/2000/svg"')
  })
  it('loads canonical prompts and rejects an unavailable question catalog', async () => {
    const signal = new AbortController().signal
    const questions = [{ id: 'reasoning-q1-v1', mode: 'reasoning', title: 'Q1', prompt: 'Original encoded prompt' }]
    get.mockResolvedValueOnce({ data: questions })
    expect(await getProbeQuestions(signal)).toEqual(questions)
    expect(get).toHaveBeenLastCalledWith('/group-probes/questions', { signal })
    get.mockResolvedValueOnce({ data: '<html>Wrong backend</html>' })
    await expect(getProbeQuestions(signal)).rejects.toMatchObject({ reason: 'serviceUnavailable' })
  })
  it('sends a reasoning question ID while leaving the prompt under server control', async () => {
    const signal = new AbortController().signal
    await runGroupProbe(group, apiKey, 'm', 'reasoning', 'untrusted replacement', signal, 'reasoning-q2-v1')
    expect(post.mock.calls[0][1]).toEqual({ key_id: 91, group_id: 12, model: 'm', mode: 'reasoning', question_id: 'reasoning-q2-v1' })
  })

  it('loads every key page and deduplicates keys', async () => {
    const other = { ...apiKey, id: 92 }
    get.mockResolvedValueOnce({ data: { items: [apiKey], pages: 2 } }).mockResolvedValueOnce({ data: { items: [apiKey, other], pages: 2 } })
    const signal = new AbortController().signal
    expect(await getProbeKeys(signal)).toEqual([apiKey, other])
    expect(get.mock.calls.map(call => call[1].params)).toEqual([{ page: 1, page_size: 100, status: 'active' }, { page: 2, page_size: 100, status: 'active' }])
    expect(get.mock.calls.every(call => call[1].signal === signal)).toBe(true)
  })
  it('stops key pagination on abort and rejects missing pagination', async () => {
    const controller = new AbortController()
    get.mockImplementationOnce(async () => { controller.abort(); return { data: { items: [apiKey], pages: 10 } } })
    await expect(getProbeKeys(controller.signal)).rejects.toMatchObject({ name: 'AbortError' })
    expect(get).toHaveBeenCalledTimes(1)
    get.mockResolvedValueOnce({ data: { items: [apiKey] } })
    await expect(getProbeKeys(new AbortController().signal)).rejects.toMatchObject({ reason: 'serviceUnavailable' })
  })

  it('creates a recoverable reasoning task without sending a key secret or reference answer', async () => {
    const signal = new AbortController().signal
    await startProbeTask(group,apiKey,'m','all',signal)
    expect(post).toHaveBeenCalledWith('/group-probes/tasks',{key_id:91,group_id:12,model:'m',question_id:'all'},{signal})
    expect(JSON.stringify(post.mock.calls)).not.toContain(apiKey.key)
    expect(JSON.stringify(post.mock.calls)).not.toContain('standard_answer')
    await getProbeTask(91,signal)
    expect(get).toHaveBeenCalledWith('/group-probes/tasks',{params:{key_id:91},signal})
    await getProbeTask(91,signal,true)
    expect(get).toHaveBeenLastCalledWith('/group-probes/tasks',{params:{key_id:91,active:1},signal})
    await stopProbeTask('task-1')
    expect(post).toHaveBeenLastCalledWith('/group-probes/tasks/task-1/stop')
  })

  it('requests twelve scoped history records using a stable cursor', async () => {
    get.mockResolvedValue({data:{items:[],has_more:false,next_cursor:''}})
    const signal=new AbortController().signal
    await getProbeHistoryPage(12,'m','reasoning-all',91,'cursor-value',signal)
    expect(get).toHaveBeenCalledWith('/group-probes/history',{params:{group_id:12,model:'m',question_id:'reasoning-all',page_size:12,key_id:91,cursor:'cursor-value'},signal})
    get.mockResolvedValue({data:{items:[],has_more:true,next_cursor:''}})
    await expect(getProbeHistoryPage(12,'','candy-shapes-v1',undefined,'',signal)).rejects.toMatchObject({reason:'serviceUnavailable'})
  })
})
