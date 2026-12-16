import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import GroupProbeModal from '../GroupProbeModal.vue'
import groupProbe from '@/i18n/locales/en/groupProbe'
import { GroupProbeError, type ProbeKey } from '@/api/groupProbe'

const { getProbeModels, runGroupProbe } = vi.hoisted(() => ({ getProbeModels: vi.fn(), runGroupProbe: vi.fn() }))
vi.mock('@/api/groupProbe', async (original) => ({ ...await original<typeof import('@/api/groupProbe')>(), getProbeModels, runGroupProbe }))
const group = { id: 12, name: 'OpenAI', platform: 'openai' }
const apiKey: ProbeKey = { id: 91, key: 'sk-saved-key', name: 'Saved key', status: 'active', group_id: 12, group_ids: [12, 34], expires_at: null }
const open = async (key: ProbeKey | null = apiKey) => {
  const wrapper = mount(GroupProbeModal, {
    props: { show: true, group, apiKey: key },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { groupProbe, common: { loading: 'Loading' } } } })],
      stubs: {
        BaseDialog: { props: ['show', 'title'], emits: ['close'], template: '<div v-if="show"><h3>{{ title }}</h3><button data-test="close" @click="$emit(\'close\')">Close</button><slot /></div>' },
        Icon: true,
      },
    },
  })
  await flushPromises()
  return wrapper
}

describe('GroupProbeModal', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    getProbeModels.mockResolvedValue(['test-model'])
    runGroupProbe.mockResolvedValue({ text: 'The answer is 50 candies.', tokens: 120 })
  })

  it('provides only the three requested tests and runs candy only after clicking', async () => {
    const wrapper = await open()
    expect(wrapper.findAll('button[aria-pressed]')).toHaveLength(3)
    expect(runGroupProbe).not.toHaveBeenCalled()
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(runGroupProbe).toHaveBeenCalledWith(group, apiKey, 'test-model', groupProbe.candyPrompt, expect.any(AbortSignal))
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Tokens used: 120')
    wrapper.unmount()
  })

  it('requires a saved key before making any model request or test', async () => {
    const wrapper = await open(null)
    expect(wrapper.text()).toContain(groupProbe.createFirst)
    expect(getProbeModels).not.toHaveBeenCalled()
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    expect(runGroupProbe).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('switches only between saved bound groups and reloads their models', async () => {
    const wrapper = await open()
    await wrapper.setProps({ groups: [group, { id: 34, name: 'Second', platform: 'gemini' }, { id: 55, name: 'Unbound', platform: 'openai' }] })
    expect(wrapper.get('[data-test="probe-bound-group"]').text()).not.toContain('Unbound')
    await wrapper.get('[data-test="probe-bound-group"]').setValue(34)
    await flushPromises()
    expect(getProbeModels).toHaveBeenLastCalledWith({ id: 34, name: 'Second', platform: 'gemini' }, apiKey, expect.any(AbortSignal))
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(runGroupProbe.mock.calls[0][0].id).toBe(34)
    expect(wrapper.emitted('tested')).toHaveLength(1)
    wrapper.unmount()
  })

  it('renders the pelican SVG as an image with optional source', async () => {
    const wrapper = await open()
    const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 900 500"><circle r="4" /></svg>'
    runGroupProbe.mockResolvedValue({ text: svg })
    await wrapper.get('[data-test="probe-mode-pelican"]').trigger('click')
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(runGroupProbe.mock.calls[0][3]).toBe(groupProbe.pelicanPrompt)
    expect(wrapper.get('img').attributes('src')).toMatch(/^data:image\/svg\+xml/)
    expect(wrapper.find('svg').exists()).toBe(false)
    expect(wrapper.get('details').text()).toContain(svg)
    wrapper.unmount()
  })

  it('loads and selects models automatically, allowing a different model for a custom test', async () => {
    getProbeModels.mockResolvedValue(['first-model', 'second-model'])
    const wrapper = await open()
    expect(getProbeModels).toHaveBeenCalledWith(group, apiKey, expect.any(AbortSignal))
    expect(wrapper.find('input').exists()).toBe(false)
    expect(wrapper.get<HTMLSelectElement>('[data-test="probe-model"]').element.value).toBe('first-model')
    await wrapper.get('[data-test="probe-model"]').setValue('second-model')
    await wrapper.get('[data-test="probe-mode-custom"]').trigger('click')
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="probe-prompt"]').setValue('Custom question')
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(runGroupProbe).toHaveBeenCalledWith(group, apiKey, 'second-model', 'Custom question', expect.any(AbortSignal))
    wrapper.unmount()
  })

  it('disables testing while models load and ignores a stale response after switching groups', async () => {
    let finish!: (models: string[]) => void
    getProbeModels.mockReturnValueOnce(new Promise((resolve) => { finish = resolve }))
    const wrapper = await open()
    expect(wrapper.get('[data-test="probe-model"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
    await wrapper.setProps({ group: { ...group, id: 34 } })
    await flushPromises()
    expect(getProbeModels.mock.calls[0][2].aborted).toBe(true)
    finish(['old-group-model'])
    await flushPromises()
    expect(wrapper.get<HTMLSelectElement>('[data-test="probe-model"]').element.value).toBe('test-model')
    expect(wrapper.text()).not.toContain('old-group-model')
    wrapper.unmount()
  })

  it('offers retry after loading fails and selects the loaded model automatically', async () => {
    getProbeModels.mockRejectedValueOnce(new GroupProbeError('modelsFailed', 'No available accounts'))
    const wrapper = await open()
    expect(wrapper.text()).toContain(groupProbe.modelsFailed)
    expect(wrapper.text()).toContain('No available accounts')
    expect(wrapper.get('[data-test="probe-model"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="probe-retry-models"]').trigger('click')
    await flushPromises()
    expect(wrapper.get<HTMLSelectElement>('[data-test="probe-model"]').element.value).toBe('test-model')
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })

  it('shows an empty state without permitting arbitrary model IDs', async () => {
    getProbeModels.mockResolvedValue([])
    const wrapper = await open()
    expect(wrapper.text()).toContain(groupProbe.noModels)
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
    expect(wrapper.find('input').exists()).toBe(false)
    wrapper.unmount()
  })

  it('prevents concurrent requests, stops on close and reports failures', async () => {
    let finish!: (reply: { text: string }) => void
    runGroupProbe.mockReturnValue(new Promise((resolve) => { finish = resolve }))
    const wrapper = await open()
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    expect(wrapper.find('[data-test="probe-run"]').exists()).toBe(false)
    expect(wrapper.get('[data-test="probe-mode-custom"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="close"]').trigger('click')
    expect(runGroupProbe.mock.calls[0][4].aborted).toBe(true)
    finish({ text: 'Late response' })
    await flushPromises()
    runGroupProbe.mockRejectedValue(new Error('Model unavailable'))
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Model unavailable')
    wrapper.unmount()
  })
})
