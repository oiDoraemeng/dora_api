import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import GroupProbeModal from '../GroupProbeModal.vue'
import groupProbe from '@/i18n/locales/en/groupProbe'
import reasoningQuestions from '../../../../../backend/internal/service/group_probe_reasoning.json'
import { GroupProbeError, type ProbeKey, type ProbeResult, type ProbeTask } from '@/api/groupProbe'
const { getProbeModels, streamGroupProbe, getProbeHistory, getProbeQuestions, getProbeKeys, getProbeHistoryPage, getProbeTask, startProbeTask, stopProbeTask } = vi.hoisted(() => ({ getProbeModels: vi.fn(), streamGroupProbe: vi.fn(), getProbeHistory: vi.fn(), getProbeQuestions: vi.fn(), getProbeKeys: vi.fn(), getProbeHistoryPage: vi.fn(), getProbeTask: vi.fn(), startProbeTask: vi.fn(), stopProbeTask: vi.fn() }))
vi.mock('@/api/groupProbe', async (original) => ({ ...await original<typeof import('@/api/groupProbe')>(), getProbeModels, streamGroupProbe, getProbeHistory, getProbeQuestions, getProbeKeys, getProbeHistoryPage, getProbeTask, startProbeTask, stopProbeTask }))
const candyPrompt = 'Canonical shape and flavor candy question'
const questions = [{ id: 'candy-shapes-v1', mode: 'candy', title: 'Candy test', prompt: candyPrompt, standard_answer: '21' }, { id: 'pelican-v1', mode: 'pelican', title: 'Pelican test', prompt: 'Draw a pelican SVG' }, ...reasoningQuestions]
const group = { id: 12, name: 'OpenAI', platform: 'openai' }
const secondGroup = { id: 34, name: 'Second', platform: 'gemini' }
const apiKey: ProbeKey = { id: 91, key: 'sk-saved-key', name: 'Saved key', status: 'active', group_id: 12, group_ids: [12, 34], expires_at: null }
const result = (patch: Partial<ProbeResult> = {}): ProbeResult => ({ id: 1, group_id: 12, model: 'test-model', mode: 'candy', question_id: 'candy-shapes-v1', status: 'success', text: 'The answer is 21 candies.', tokens: 120, elapsed_ms: 123, created_at: '2026-12-16T12:00:00Z', ...patch })
const completedTask = (ids = ['reasoning-q1-v1'], text?: string): ProbeTask => ({ id: 'task-1', key_id: 91, group_id: 12, model: 'test-model', status: 'completed', all: ids.length > 1, updated_at: '2026-12-17T12:00:00Z', items: ids.map(id => ({ question_id: id, status: 'success', result: result({ id: 0, mode: 'reasoning', question_id: id, text: text || `Final answer: ${reasoningQuestions.find(q => q.id === id)?.standard_answer}` }) })) })
const open = async (key: ProbeKey | null = apiKey, groups = [group]) => {
  const wrapper = mount(GroupProbeModal, {
    props: { show: true, group, apiKey: key, groups },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { groupProbe, common: { loading: 'Loading', selectOption: 'Select an option' } } } })],
      stubs: { BaseDialog: { props: ['show', 'title'], emits: ['close'], template: '<div v-if="show"><h3><slot name="title">{{ title }}</slot></h3><slot name="header-actions" /><button data-test="close" @click="$emit(\'close\')">Close</button><slot /></div>' }, Icon: true, Teleport: true },
    },
  })
  await flushPromises()
  return wrapper
}
let wrappers: Awaited<ReturnType<typeof open>>[] = []
async function view(key: ProbeKey | null = apiKey, groups = [group]) { const wrapper = await open(key, groups); wrappers.push(wrapper); return wrapper }
afterEach(() => { wrappers.forEach((wrapper) => wrapper.unmount()); wrappers = []; vi.useRealTimers() })
describe('GroupProbeModal', () => {
  beforeEach(() => { vi.resetAllMocks(); getProbeModels.mockResolvedValue(['test-model']); getProbeHistory.mockResolvedValue([]); getProbeHistoryPage.mockImplementation(async (groupId,model,question, _key, _cursor,signal) => ({items:question.startsWith('reasoning') ? [] : (await getProbeHistory(groupId,model,question,signal)).slice(0,12),has_more:false,next_cursor:''})); getProbeQuestions.mockResolvedValue(questions); getProbeKeys.mockResolvedValue([apiKey]); getProbeTask.mockResolvedValue(null); startProbeTask.mockResolvedValue(completedTask()); stopProbeTask.mockResolvedValue(undefined); streamGroupProbe.mockResolvedValue({ result: result(), shared: true }) })
  it('offers BazaarLink testing separately from the prompt and shared history', async () => {
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-bazaarlink"]').trigger('click'); await flushPromises()
    expect(wrapper.find('[data-test="bazaar-probe-panel"]').exists()).toBe(true)
    expect(wrapper.find('[data-test="probe-preset"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="shared-history-section"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="bazaar-run"]').attributes('disabled')).toBeDefined()
    expect(streamGroupProbe).not.toHaveBeenCalled()
  })
  it('shows a result and retains it through the parent usage refresh', async () => {
    const wrapper = await view()
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(streamGroupProbe).toHaveBeenCalledWith(group, apiKey, 'test-model', 'candy', candyPrompt, expect.any(AbortSignal), 'candy-shapes-v1', expect.any(Function))
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('The answer is 21 candies.')
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Tokens used: 120')
    const count = getProbeModels.mock.calls.length
    await wrapper.setProps({ groups: [{ ...group }], apiKey: { ...apiKey } }); await flushPromises()
    expect(getProbeModels).toHaveBeenCalledTimes(count)
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('The answer is 21 candies.')
  })
  it('requires an existing key to run a test', async () => {
    const wrapper = await view(null)
    expect(wrapper.text()).toContain(groupProbe.createFirst)
    expect(getProbeModels).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
  })
  it('switches groups inside the popup and keeps the popup open to pick a model', async () => {
    getProbeModels.mockImplementation(async (entry) => entry.id === 12 ? ['gpt-model'] : ['gemini-model'])
    const wrapper = await view(apiKey, [group, secondGroup, { id: 55, name: 'Unbound', platform: 'openai' }])
    expect(getProbeModels).toHaveBeenCalledTimes(1)
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.find('[data-picker-group="34"]').exists()).toBe(false)
    await wrapper.get('[data-test="probe-model"]').trigger('click')
    expect(wrapper.find('[data-picker-group="55"]').exists()).toBe(false)
    await wrapper.get('[data-picker-group="34"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="probe-model-panel"]').exists()).toBe(true)
    expect(getProbeModels).toHaveBeenLastCalledWith(secondGroup, apiKey, expect.any(AbortSignal))
    expect(wrapper.find('[data-picker-model="gpt-model"]').exists()).toBe(false)
    await wrapper.get('[data-picker-model="gemini-model"]').trigger('click')
    expect(wrapper.find('[data-test="probe-model-panel"]').exists()).toBe(false)
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(streamGroupProbe.mock.calls[0][0]).toEqual(secondGroup)
    expect(streamGroupProbe.mock.calls[0][2]).toBe('gemini-model')
  })
  it('shows shared group history even if the model list fails', async () => {
    getProbeModels.mockRejectedValue(new Error('Catalog unavailable'))
    getProbeHistory.mockResolvedValue([result({ text: 'Shared result from another user', model: 'a-model-not-loaded' })])
    const wrapper = await view()
    expect(getProbeHistory).toHaveBeenCalledWith(12, '', 'candy-shapes-v1', expect.any(AbortSignal))
    expect(wrapper.get('[data-test="shared-history-section"]').text()).toContain(groupProbe.sharedHistoryTitle)
    expect(wrapper.text()).toContain('Shared result from another user')
    expect(wrapper.text()).toContain('Catalog unavailable')
    expect(wrapper.get('[data-test="probe-model"]').attributes('disabled')).toBeUndefined()
  })
  it('fetches the persisted shared history on open and explicit refresh, without polling', async () => {
    vi.useFakeTimers()
    getProbeHistory.mockResolvedValueOnce([result({ text: 'Saved result' })]).mockResolvedValue([result({ id: 2, text: 'Updated saved result' })])
    const wrapper = await view()
    expect(wrapper.text()).toContain('Saved result')
    const count = getProbeHistory.mock.calls.length
    await vi.advanceTimersByTimeAsync(60000); await flushPromises()
    expect(getProbeHistory).toHaveBeenCalledTimes(count)
    await wrapper.get('[data-test="probe-refresh-history"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('Updated saved result')
  })
  it('shows records for all models by default and can filter the current model', async () => {
    getProbeHistory.mockResolvedValue([result(), result({ id: 2, model: 'other-model', text: 'Other model result' })])
    const wrapper = await view()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(2)
    await wrapper.get('[data-test="history-current-model"]').trigger('click'); await flushPromises()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
    await wrapper.get('[data-test="history-all-models"]').trigger('click'); await flushPromises()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(2)
  })
  it('shows only custom history when the custom question is selected', async () => {
    getProbeHistory.mockResolvedValue([result({ text: 'Public preset result' })])
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-custom"]').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="probe-prompt"]').setValue('Private question')
    streamGroupProbe.mockResolvedValue({ result: result({ mode: 'custom', question_id: 'custom', text: 'Private answer' }), shared: false })
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Private answer')
    expect(wrapper.text()).not.toContain('Public preset result')
    await wrapper.get('[data-test="probe-mode-candy"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('Public preset result')
    expect(wrapper.text()).not.toContain('Private answer')
    expect(wrapper.text()).not.toContain(groupProbe.shareFailed)
  })
  it('renders SVG and falls back to source if image rendering fails', async () => {
    const wrapper = await view()
    const svg = '<svg xmlns="http://www.w3.org/2000/svg"><circle r="4" /></svg>'
    streamGroupProbe.mockResolvedValue({ result: result({ mode: 'pelican', question_id: 'pelican-v1', text: svg }), shared: true })
    await wrapper.get('[data-test="probe-mode-pelican"]').trigger('click')
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.get('img').attributes('src')).toMatch(/^data:image\/svg\+xml/)
    await wrapper.get('img').trigger('error')
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain(svg)
  })
  it('keeps the shared history area visible during empty and error states', async () => {
    const wrapper = await view()
    expect(wrapper.find('[data-test="shared-history-empty"]').exists()).toBe(true)
    expect(wrapper.text()).toContain(groupProbe.emptySharedHint)
    getProbeHistory.mockRejectedValue(new Error('History offline'))
    await wrapper.get('[data-test="probe-refresh-history"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('History offline')
  })
  it('allows switching groups after model loading fails and ignores late catalog responses', async () => {
    let finish!: (models: string[]) => void
    getProbeModels.mockReturnValueOnce(new Promise((resolve) => { finish = resolve })).mockResolvedValue(['second-model'])
    const wrapper = await view(apiKey, [group, secondGroup])
    await wrapper.get('[data-test="probe-model"]').trigger('click')
    await wrapper.get('[data-picker-group="34"]').trigger('click'); await flushPromises()
    expect(getProbeModels.mock.calls[0][2].aborted).toBe(true)
    finish(['stale-model']); await flushPromises()
    expect(wrapper.text()).not.toContain('stale-model')
    expect(wrapper.text()).toContain('second-model')
  })
  it('retains local results when sharing fails', async () => {
    const wrapper = await view()
    streamGroupProbe.mockResolvedValue({ result: result(), shared: false })
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('The answer is 21 candies.')
    expect(wrapper.text()).toContain(groupProbe.shareFailed)
  })
  it('filters by the selected question and collapses records again when switching back', async () => {
    getProbeHistory.mockResolvedValue([
      result({ text: 'Current candy answer' }),
      result({ id: 2, question_id: 'candy-legacy-v0', text: 'Wrong old candy question' }),
      result({ id: 3, mode: 'pelican', question_id: 'pelican-v1', text: 'Pelican answer' }),
    ])
    const wrapper = await view()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
    const card = wrapper.get<HTMLDetailsElement>('[data-test="probe-result"]')
    expect(card.element.open).toBe(false)
    card.element.open = true
    expect(wrapper.text()).not.toContain('Wrong old candy question')
    await wrapper.get('[data-test="probe-mode-pelican"]').trigger('click'); await flushPromises()
    expect(getProbeHistory).toHaveBeenLastCalledWith(12, '', 'pelican-v1', expect.any(AbortSignal))
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Pelican answer')
    expect(wrapper.text()).not.toContain('Current candy answer')
    expect(wrapper.get<HTMLDetailsElement>('[data-test="probe-result"]').element.open).toBe(false)
    await wrapper.get('[data-test="probe-mode-candy"]').trigger('click'); await flushPromises()
    expect(wrapper.get<HTMLDetailsElement>('[data-test="probe-result"]').element.open).toBe(false)
  })
  it('offers all nine original reasoning questions and isolates their results', async () => {
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click'); await flushPromises()
    const selector = wrapper.getComponent('[data-test="probe-reasoning-question"]')
    expect(selector.props('options')).toHaveLength(10)
    expect(wrapper.get('[data-test="probe-preset"]').text()).toContain(reasoningQuestions[0]!.prompt)
    const count = getProbeHistory.mock.calls.length
    startProbeTask.mockResolvedValue(completedTask(['reasoning-q1-v1'], 'First reasoning result'))
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(startProbeTask).toHaveBeenLastCalledWith(group, apiKey, 'test-model', 'reasoning-q1-v1', expect.any(AbortSignal))
    selector.vm.$emit('update:modelValue', 'reasoning-q2-v1'); await flushPromises()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(0)
    expect(wrapper.get('[data-test="probe-preset"]').text()).toContain(reasoningQuestions[1]!.prompt)
    startProbeTask.mockResolvedValue(completedTask(['reasoning-q2-v1'], 'Second reasoning result'))
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Second reasoning result')
    selector.vm.$emit('update:modelValue', 'reasoning-q1-v1'); await flushPromises()
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('First reasoning result')
    expect(wrapper.text()).not.toContain('Second reasoning result')
    expect(wrapper.get<HTMLDetailsElement>('[data-test="probe-result"]').element.open).toBe(false)
    expect(getProbeHistory).toHaveBeenCalledTimes(count)
    expect(wrapper.text()).not.toContain(groupProbe.shareFailed)
  })
  it('ignores a late history response for the previous question', async () => {
    let finish!: (rows: ProbeResult[]) => void
    getProbeHistory.mockReturnValueOnce(new Promise(resolve => { finish = resolve })).mockResolvedValue([result({ mode: 'pelican', question_id: 'pelican-v1', text: 'Current pelican' })])
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-pelican"]').trigger('click'); await flushPromises()
    finish([result({ text: 'Stale candy' })]); await flushPromises()
    expect(wrapper.text()).toContain('Current pelican')
    expect(wrapper.text()).not.toContain('Stale candy')
  })
  it('requires the question catalog and can retry a failed load', async () => {
    getProbeQuestions.mockRejectedValueOnce(new Error('Catalog offline')).mockResolvedValue(questions)
    const wrapper = await view()
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
    expect(wrapper.text()).toContain('Catalog offline')
    await wrapper.get('[data-test="probe-retry-questions"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeUndefined()
  })
  it('uses a product subtitle and expands the question by default', async () => {
    const wrapper = await view()
    expect(wrapper.get('h3').text()).toContain(groupProbe.subtitle)
    expect(wrapper.get('h3').text()).not.toContain('Saved key')
    expect(wrapper.get<HTMLDetailsElement>('[data-test="probe-preset"]').element.open).toBe(true)
  })
  it('shows final and reference answers in the collapsed candy and reasoning cards', async () => {
    getProbeHistory.mockResolvedValue([result({ text: 'Considered 29.\n最终答案: 21' })])
    const wrapper = await view()
    expect(wrapper.get<HTMLDetailsElement>('[data-test="probe-result"]').element.open).toBe(false)
    const summary = wrapper.get('[data-test="probe-answer-summary"]')
    expect(summary.text()).toContain(groupProbe.finalAnswer)
    expect(summary.text()).toContain(groupProbe.standardAnswer)
    expect(summary.text()).toContain(groupProbe.answerCorrect)
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    startProbeTask.mockResolvedValue(completedTask(['reasoning-q1-v1'], '最终答案: 2'))
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="probe-answer-summary"]').text()).toContain(groupProbe.answerIncorrect)
  })
  it('displays partial SVG source immediately and renders only after completion', async () => {
    let finish!: (reply: unknown) => void
    streamGroupProbe.mockImplementation((...args) => {
      args[7]('<svg xmlns="http://www.w3.org/2000/svg"><circle r="4"/>')
      return new Promise(resolve => { finish = resolve })
    })
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-pelican"]').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="probe-stream-text"]').text()).toContain('<svg')
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.get('[data-test="probe-stop"]').exists()).toBe(true)
    finish({ result: result({ mode: 'pelican', question_id: 'pelican-v1', text: '<svg xmlns="http://www.w3.org/2000/svg"><circle r="4"/></svg>' }), shared: true })
    await flushPromises()
    expect(wrapper.get('[data-test="probe-live"] img').attributes('src')).toMatch(/^data:image\/svg\+xml/)
    expect(wrapper.find('[data-test="probe-pelican-verdict"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="pelican-normal"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="pelican-degraded"]').exists()).toBe(false)
  })
  it('hides stopped output and shows only a short notice without adding a history card', async () => {
    streamGroupProbe.mockImplementation((...args) => {
      args[7]('Partial answer before stopping')
      return new Promise((_, reject) => args[5].addEventListener('abort', () => reject(new DOMException('Stopped', 'AbortError'))))
    })
    const wrapper = await view()
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="probe-stop"]').trigger('click'); await flushPromises()
    expect(wrapper.find('[data-test="probe-stream-text"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="probe-live"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(0)
    expect(wrapper.get('[data-test="probe-run-error"]').text()).toContain(groupProbe.cancelled)
  })
  it('omits failed history records and failed run cards while keeping incorrect answers visible', async () => {
    getProbeHistory.mockResolvedValue([
      result({ id: 1, status: 'error', text: 'Old transport error' }),
      result({ id: 2, status: 'cancelled', text: 'Old cancellation' }),
      result({ id: 3, text: '最终答案: 29' }),
    ])
    const wrapper = await view()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
    expect(wrapper.text()).not.toContain('Old transport error')
    expect(wrapper.text()).not.toContain('Old cancellation')
    expect(wrapper.get('[data-test="probe-answer-summary"]').text()).toContain(groupProbe.answerIncorrect)
    streamGroupProbe.mockResolvedValue({ result: result({ status: 'error', text: 'Provider unavailable' }), shared: false })
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
    expect(wrapper.find('[data-test="probe-live"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="probe-run-error"]').text()).toBe('Provider unavailable')
    expect(wrapper.text()).not.toContain(groupProbe.shareFailed)
  })

  it('switches keys and bound groups, ignores stale models, and survives usage refresh', async () => {
    const other = { ...apiKey, id: 92, name: 'Other', key: 'sk-other-secret-1234', group_id: 34, group_ids: [34] }
    getProbeKeys.mockResolvedValue([apiKey, other])
    let finish!: (models: string[]) => void
    getProbeModels.mockReturnValueOnce(new Promise(resolve => { finish = resolve })).mockResolvedValue(['second-model'])
    const wrapper = await view(apiKey, [group, secondGroup])
    const picker = wrapper.getComponent('[data-test="probe-key-picker"]')
    picker.vm.$emit('update:modelValue', 92); await flushPromises()
    expect(getProbeModels).toHaveBeenLastCalledWith(secondGroup, other, expect.any(AbortSignal))
    expect(getProbeModels.mock.calls[0][2].aborted).toBe(true)
    finish(['stale-model']); await flushPromises()
    expect(wrapper.get('[data-test="probe-model"]').text()).toContain('second-model')
    await wrapper.setProps({ apiKey: { ...apiKey }, groups: [{ ...group }, { ...secondGroup }] }); await flushPromises()
    expect(picker.props('modelValue')).toBe(92)
    expect(getProbeModels).toHaveBeenCalledTimes(2)
    expect(wrapper.html()).not.toContain(other.key)
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(streamGroupProbe.mock.calls[0][1]).toEqual(other)
  })
  it('disables unusable keys and retries the key catalog', async () => {
    getProbeKeys.mockRejectedValueOnce(new Error('Offline')).mockResolvedValue([apiKey, { ...apiKey, id: 92, status: 'expired' }, { ...apiKey, id: 93, group_id: 55, group_ids: [55] }])
    const wrapper = await view()
    const picker = wrapper.getComponent('[data-test="probe-key-picker"]')
    expect(picker.props('modelValue')).toBe(91)
    await wrapper.findAll('button').find(button => button.text() === groupProbe.retryKeys)!.trigger('click'); await flushPromises()
    expect((picker.props('options') as Array<{ value: number; disabled: boolean }>).filter(item => item.disabled).map(item => item.value)).toEqual([92, 93])
    picker.vm.$emit('update:modelValue', 92); await flushPromises()
    expect(picker.props('modelValue')).toBe(91)
  })
  it('searches the reasoning question dropdown', async () => {
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    await wrapper.get('[data-test="probe-reasoning-question"] button').trigger('click')
    expect(wrapper.findAll('[role="option"]')).toHaveLength(10)
    await wrapper.get('input[placeholder="Search questions"]').setValue('Q9')
    expect(wrapper.findAll('[role="option"]')).toHaveLength(1)
    await wrapper.get('[role="option"]').trigger('click'); await flushPromises()
    expect(wrapper.get('[data-test="probe-preset"]').text()).toContain(reasoningQuestions[8]!.prompt)
  })

  it('starts one server task for all nine questions and grades their own reference answers', async () => {
    startProbeTask.mockResolvedValue(completedTask(reasoningQuestions.map(q => q.id)))
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    const selector = wrapper.getComponent('[data-test="probe-reasoning-question"]')
    selector.vm.$emit('update:modelValue', 'all'); await flushPromises()
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(startProbeTask).toHaveBeenCalledTimes(1)
    expect(startProbeTask).toHaveBeenCalledWith(group, apiKey, 'test-model', 'all', expect.any(AbortSignal))
    expect(streamGroupProbe).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="probe-batch-progress"]').text()).toContain('9/9')
    const cards = wrapper.findAll('[data-test="probe-result"]')
    expect(cards).toHaveLength(9)
    for (const question of reasoningQuestions) {
      const card = cards.find(item => item.text().includes(question.title))!
      expect(card.get('[data-test="probe-answer-summary"]').text()).toContain(groupProbe.answerCorrect)
      expect((card.element as HTMLDetailsElement).open).toBe(false)
    }
    selector.vm.$emit('update:modelValue', 'reasoning-q2-v1'); await flushPromises()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
  })
  it('hides failed results but retains progress and all nine item states', async () => {
    const task = completedTask(reasoningQuestions.map(q => q.id))
    task.items[1] = { question_id: 'reasoning-q2-v1', status: 'error' }
    startProbeTask.mockResolvedValue(task)
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    wrapper.getComponent('[data-test="probe-reasoning-question"]').vm.$emit('update:modelValue', 'all'); await flushPromises()
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(8)
    expect(wrapper.get('[data-test="probe-batch-progress"]').text()).toContain('Succeeded 8 · Failed 1')
    expect(wrapper.findAll('[data-task-question]')).toHaveLength(9)
  })
  it('restores a running task after closing and remounting without repeating any model call', async () => {
    vi.useFakeTimers()
    const state = completedTask(reasoningQuestions.map(q => q.id))
    state.status = 'running'
    state.items = state.items.map((item, i) => i === 0 ? item : { question_id: item.question_id, status: i === 1 ? 'running' : 'pending', ...(i === 1 ? { text: 'Streaming next answer' } : {}) })
    startProbeTask.mockResolvedValue(state)
    const wrapper = await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    wrapper.getComponent('[data-test="probe-reasoning-question"]').vm.$emit('update:modelValue', 'all'); await flushPromises()
    await wrapper.get('[data-test="probe-run"]').trigger('click'); await flushPromises()
    expect(wrapper.getComponent('[data-test="probe-key-picker"]').props('disabled')).toBe(true)
    await wrapper.get('[data-test="close"]').trigger('click')
    wrapper.unmount(); wrappers = wrappers.filter(item => item !== wrapper)
    expect(stopProbeTask).not.toHaveBeenCalled()
    getProbeTask.mockResolvedValue(state)
    const reopened = await view()
    expect(reopened.get('[data-test="probe-batch-progress"]').text()).toContain('1/9')
    expect(reopened.get('[data-test="probe-stream-text"]').text()).toContain('Streaming next answer')
    expect(reopened.get('[data-task-question="reasoning-q2-v1"]').text()).toContain('Testing')
    expect(reopened.get('[data-task-question="reasoning-q9-v1"]').text()).toContain('Pending')
    expect(reopened.get('[data-test="probe-model"]').text()).toContain('test-model')
    getProbeTask.mockResolvedValue(completedTask(reasoningQuestions.map(q => q.id)))
    await vi.advanceTimersByTimeAsync(800); await flushPromises()
    expect(reopened.get('[data-test="probe-batch-progress"]').text()).toContain('9/9')
    expect(reopened.findAll('[data-test="probe-result"]')).toHaveLength(9)
    expect(startProbeTask).toHaveBeenCalledTimes(1)
  })
  it('cancels the task only when Stop is explicitly clicked', async () => {
    vi.useFakeTimers()
    const state = completedTask(reasoningQuestions.map(q => q.id))
    state.status = 'running'
    state.items = state.items.map((item, i) => i === 0 ? item : { question_id: item.question_id, status: i === 1 ? 'running' : 'pending' })
    getProbeTask.mockResolvedValue(state)
    const wrapper = await view()
    await wrapper.get('[data-test="probe-stop"]').trigger('click'); await flushPromises()
    expect(stopProbeTask).toHaveBeenCalledTimes(1)
    expect(stopProbeTask).toHaveBeenCalledWith('task-1')
    const stopped = { ...state, status: 'stopped', items: state.items.map(item => item.status === 'running' ? { ...item, status: 'cancelled' } : item) }
    getProbeTask.mockResolvedValue(stopped)
    await vi.advanceTimersByTimeAsync(800); await flushPromises()
    expect(wrapper.get('[data-test="probe-batch-progress"]').text()).toContain('Stopped · 1/9')
    expect(wrapper.getComponent('[data-test="probe-key-picker"]').props('disabled')).toBe(false)
  })
  it('restores an interrupted task without restarting it and preserves completed results', async () => {
    const state = completedTask(reasoningQuestions.map(q => q.id))
    state.status = 'interrupted'
    state.items = state.items.map((item, i) => i === 0 ? item : { question_id: item.question_id, status: i === 1 ? 'cancelled' : 'pending' })
    getProbeTask.mockResolvedValue(state)
    const wrapper = await view()
    expect(wrapper.text()).toContain(groupProbe.taskInterrupted)
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
    expect(startProbeTask).not.toHaveBeenCalled()
  })

  it('allows selecting a different group after restoring a completed task', async () => {
    getProbeTask.mockResolvedValue(completedTask())
    const wrapper = await view(apiKey, [group, secondGroup])
    const count = getProbeTask.mock.calls.length
    await wrapper.get('[data-test="probe-model"]').trigger('click')
    await wrapper.get('[data-picker-group="34"]').trigger('click'); await flushPromises()
    expect(getProbeModels).toHaveBeenLastCalledWith(secondGroup,apiKey,expect.any(AbortSignal))
    expect(getProbeTask).toHaveBeenCalledTimes(count)
  })

  it('loads the newest 12 records, then another page when the results pane scrolls near the bottom', async () => {
    const rows = Array.from({length:24},(_,i)=>result({id:100-i,text:`Final answer: ${i}`,created_at:new Date(Date.UTC(2026,11,17,12,0,24-i)).toISOString()}))
    getProbeHistoryPage.mockResolvedValueOnce({items:rows.slice(0,12),has_more:true,next_cursor:'page-two'}).mockResolvedValueOnce({items:rows.slice(12),has_more:false,next_cursor:''})
    const wrapper=await view()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(12)
    const pane=wrapper.get('[data-test="shared-history-section"]')
    Object.defineProperties(pane.element,{scrollHeight:{value:2000,configurable:true},clientHeight:{value:600,configurable:true},scrollTop:{value:1300,writable:true,configurable:true}})
    await pane.trigger('scroll');await flushPromises()
    expect(getProbeHistoryPage).toHaveBeenLastCalledWith(12,'','candy-shapes-v1',undefined,'page-two',expect.any(AbortSignal))
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(24)
    expect(wrapper.find('[data-test="probe-load-more"]').exists()).toBe(false)
  })
  it('rejects stale pages after changing questions and resets to 12 records', async () => {
    let finish!: (page: unknown)=>void
    const rows=Array.from({length:12},(_,i)=>result({id:100-i}))
    getProbeHistoryPage.mockResolvedValueOnce({items:rows,has_more:true,next_cursor:'old-page'}).mockReturnValueOnce(new Promise(resolve=>{finish=resolve})).mockResolvedValue({items:[result({id:999,mode:'pelican',question_id:'pelican-v1',text:'New pelican'})],has_more:false,next_cursor:''})
    const wrapper=await view()
    await wrapper.get('[data-test="probe-load-more"]').trigger('click')
    await wrapper.get('[data-test="probe-mode-pelican"]').trigger('click');await flushPromises()
    finish({items:[result({text:'Stale candy result'})],has_more:false,next_cursor:''});await flushPromises()
    expect(wrapper.text()).toContain('New pelican')
    expect(wrapper.text()).not.toContain('Stale candy result')
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
  })
  it('restores private paginated history, deduplicates the current task and lets users inspect each running question', async () => {
    const state=completedTask(reasoningQuestions.map(q=>q.id));state.status='running';state.concurrency=3
    state.items=state.items.map((item,i)=>i===0?item:{question_id:item.question_id,status:i<4?'running':'pending',text:i<4?`Stream ${i+1}`:''})
    getProbeTask.mockResolvedValue(state)
    getProbeHistoryPage.mockImplementation(async (_group,_model,q)=>({items:q==='reasoning-all'?[{...state.items[0]!.result!,task_id:'task-1',id:500}]:[],has_more:false,next_cursor:''}))
    const wrapper=await view()
    expect(wrapper.findAll('[data-test="probe-result"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-task-question]').filter(item=>item.text().includes('Testing'))).toHaveLength(3)
    await wrapper.get('[data-task-question="reasoning-q3-v1"]').trigger('click');await flushPromises()
    expect(wrapper.get('[data-test="probe-stream-text"]').text()).toContain('Stream 3')
    expect(wrapper.get('[data-test="probe-preset"]').text()).toContain(reasoningQuestions[2]!.prompt)
  })

  it('reconnects to a running task on a different key and restores its group and model', async () => {
    vi.useFakeTimers()
    const other={...apiKey,id:92,name:'Other key',group_id:34,group_ids:[34]}
    getProbeKeys.mockResolvedValue([apiKey,other])
    const state={...completedTask(reasoningQuestions.map(q=>q.id)),key_id:92,group_id:34,model:'other-model',status:'running' as const}
    state.items=state.items.map(item=>({question_id:item.question_id,status:'pending' as const}))
    state.items[0]={question_id:'reasoning-q1-v1',status:'running',text:'Restored explanation'}
    getProbeTask.mockResolvedValue(state)
    getProbeModels.mockImplementation(async group=>group.id===34?['other-model']:['test-model'])
    const wrapper=await view(apiKey,[group,secondGroup])
    expect(getProbeTask).toHaveBeenCalledWith(91,expect.any(AbortSignal),true)
    expect(wrapper.getComponent('[data-test="probe-key-picker"]').props('modelValue')).toBe(92)
    expect(wrapper.get('[data-test="probe-model"]').text()).toContain('other-model')
    expect(wrapper.get('[data-test="probe-stream-text"]').text()).toContain('Restored explanation')
    expect(wrapper.get('[data-test="probe-stop"]').exists()).toBe(true)
    expect(startProbeTask).not.toHaveBeenCalled()
  })
  it('adopts the existing task returned by a duplicate start instead of displaying a conflict', async () => {
    vi.useFakeTimers()
    const state=completedTask(reasoningQuestions.map(q=>q.id));state.status='running'
    startProbeTask.mockResolvedValue(state)
    const wrapper=await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    await wrapper.get('[data-test="probe-run"]').trigger('click');await flushPromises()
    expect(wrapper.getComponent('[data-test="probe-reasoning-question"]').props('modelValue')).toBe('all')
    expect(wrapper.get('[data-test="probe-stop"]').exists()).toBe(true)
    expect(startProbeTask).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).not.toContain('A probe is already running')
  })
  it('recovers a legacy running-task error without posting another test', async () => {
    vi.useFakeTimers()
    const state=completedTask(reasoningQuestions.map(q=>q.id));state.status='running'
    getProbeTask.mockResolvedValueOnce(null).mockResolvedValue(state)
    startProbeTask.mockRejectedValue({status:429,message:'A probe is already running'})
    const wrapper=await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    await wrapper.get('[data-test="probe-run"]').trigger('click');await flushPromises()
    expect(wrapper.get('[data-test="probe-stop"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('A probe is already running')
    expect(startProbeTask).toHaveBeenCalledTimes(1)
  })
  it('restores an active reasoning task when a foreground test encounters a conflict', async () => {
    vi.useFakeTimers()
    const state=completedTask(reasoningQuestions.map(q=>q.id));state.status='running'
    getProbeTask.mockResolvedValueOnce(null).mockResolvedValue(state)
    streamGroupProbe.mockRejectedValue(new GroupProbeError('taskRunning'))
    const wrapper=await view()
    await wrapper.get('[data-test="probe-run"]').trigger('click');await flushPromises()
    expect(wrapper.get('[data-test="probe-stop"]').exists()).toBe(true)
    expect(wrapper.getComponent('[data-test="probe-key-picker"]').props('disabled')).toBe(true)
    expect(startProbeTask).not.toHaveBeenCalled()
    expect(wrapper.find('[data-test="probe-run-error"]').exists()).toBe(false)
  })
  it('locks key selection while task creation is pending and keeps the explained answer', async () => {
    let finish!: (state:ProbeTask)=>void
    startProbeTask.mockReturnValue(new Promise(resolve=>{finish=resolve}))
    const wrapper=await view()
    await wrapper.get('[data-test="probe-mode-reasoning"]').trigger('click')
    await wrapper.get('[data-test="probe-run"]').trigger('click');await flushPromises()
    const picker=wrapper.getComponent('[data-test="probe-key-picker"]')
    expect(picker.props('disabled')).toBe(true)
    finish(completedTask(['reasoning-q1-v1'],'Explain why the answer is 1.\n1'));await flushPromises()
    expect(wrapper.get('[data-test="probe-stream-text"]').text()).toContain('Explain why')
    expect(wrapper.get('[data-test="probe-answer-summary"]').text()).toContain(groupProbe.answerCorrect)
    expect(picker.props('disabled')).toBe(false)
  })

})
