import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import GroupProbeModal from '../GroupProbeModal.vue'
import groupProbe from '@/i18n/locales/en/groupProbe'

const { getProbeModels, runGroupProbe } = vi.hoisted(() => ({ getProbeModels: vi.fn(), runGroupProbe: vi.fn() }))
vi.mock('@/api/groupProbe', async (original) => ({ ...await original<typeof import('@/api/groupProbe')>(), getProbeModels, runGroupProbe }))
const group = { id: 12, name: 'OpenAI', platform: 'openai' }
const open = async () => {
  const wrapper = mount(GroupProbeModal, {
    props: { show: true, group },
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
    expect(runGroupProbe).toHaveBeenCalledWith(group, 'test-model', groupProbe.candyPrompt, expect.any(AbortSignal))
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Tokens used: 120')
    wrapper.unmount()
  })

  it('renders the pelican SVG as an image with optional source', async () => {
    const wrapper = await open()
    const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 900 500"><circle r="4" /></svg>'
    runGroupProbe.mockResolvedValue({ text: svg })
    await wrapper.get('[data-test="probe-mode-pelican"]').trigger('click')
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(runGroupProbe.mock.calls[0][2]).toBe(groupProbe.pelicanPrompt)
    expect(wrapper.get('img').attributes('src')).toMatch(/^data:image\/svg\+xml/)
    expect(wrapper.find('svg').exists()).toBe(false)
    expect(wrapper.get('details').text()).toContain(svg)
    wrapper.unmount()
  })

  it('allows manual model entry and custom prompts if model suggestions fail', async () => {
    getProbeModels.mockRejectedValue(new Error('page disabled'))
    const wrapper = await open()
    expect(wrapper.text()).toContain(groupProbe.modelsFailed)
    await wrapper.get('[data-test="probe-model"]').setValue('manual-model')
    await wrapper.get('[data-test="probe-mode-custom"]').trigger('click')
    expect(wrapper.get('[data-test="probe-run"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="probe-prompt"]').setValue('Custom question')
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(runGroupProbe).toHaveBeenCalledWith(group, 'manual-model', 'Custom question', expect.any(AbortSignal))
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
    expect(runGroupProbe.mock.calls[0][3].aborted).toBe(true)
    finish({ text: 'Late response' })
    await flushPromises()
    runGroupProbe.mockRejectedValue(new Error('Model unavailable'))
    await wrapper.get('[data-test="probe-run"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-test="probe-result"]').text()).toContain('Model unavailable')
    wrapper.unmount()
  })
})
