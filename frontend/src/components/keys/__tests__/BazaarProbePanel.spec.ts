import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import BazaarProbePanel from '../BazaarProbePanel.vue'
import groupProbe from '@/i18n/locales/en/groupProbe'
import type { BazaarProbeRun } from '@/api/bazaarProbe'

const { startBazaarProbe, getBazaarProbe, stopBazaarProbe } = vi.hoisted(() => ({ startBazaarProbe: vi.fn(), getBazaarProbe: vi.fn(), stopBazaarProbe: vi.fn() }))
vi.mock('@/api/bazaarProbe', () => ({ startBazaarProbe, getBazaarProbe, stopBazaarProbe }))
const running: BazaarProbeRun = { id: 'run-1', group_id: 12, model: 'model-1', status: 'running', completed: 1, total: 84 }
const group = { id: 12, name: 'Group', platform: 'openai' }
const apiKey = { id: 91, key: 'sk-saved', status: 'active', group_id: 12 }
const wrappers: ReturnType<typeof mount>[] = []
function view() {
  const wrapper = mount(BazaarProbePanel, { props: { group, apiKey, model: 'model-1', ready: true }, global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { groupProbe } } })] } })
  wrappers.push(wrapper)
  return wrapper
}
beforeEach(() => { vi.resetAllMocks(); vi.useFakeTimers(); startBazaarProbe.mockResolvedValue(running); getBazaarProbe.mockResolvedValue({ ...running, status: 'completed', verdict: 'clean_match_family_only', family: 'openai', confidence: 'high', warnings: ['A behavior warning'] }); stopBazaarProbe.mockResolvedValue({ ...running, status: 'stopped' }) })
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()); vi.useRealTimers() })

describe('BazaarProbePanel', () => {
  it('requires explicit consent and polls without launching another test', async () => {
    const wrapper = view()
    expect(wrapper.get('[data-test="bazaar-run"]').attributes('disabled')).toBeDefined()
    expect(startBazaarProbe).not.toHaveBeenCalled()
    await wrapper.get('[data-test="bazaar-consent"]').setValue(true)
    await wrapper.get('[data-test="bazaar-run"]').trigger('click'); await flushPromises()
    expect(startBazaarProbe).toHaveBeenCalledWith(group, apiKey, 'model-1', expect.any(AbortSignal))
    expect(wrapper.text()).toContain('1 / 84')
    await vi.advanceTimersByTimeAsync(2000); await flushPromises()
    expect(getBazaarProbe).toHaveBeenCalledWith('run-1', expect.any(AbortSignal))
    expect(wrapper.text()).toContain(groupProbe.bazaarVerdict_clean_match_family_only)
    expect(wrapper.text()).toContain('A behavior warning')
    await vi.advanceTimersByTimeAsync(10000)
    expect(startBazaarProbe).toHaveBeenCalledTimes(1)
    expect(getBazaarProbe).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('tested')).toHaveLength(1)
  })
  it('revokes a running test on close, including creation finishing after close', async () => {
    let resolve!: (run: BazaarProbeRun) => void
    startBazaarProbe.mockImplementation(() => new Promise(value => { resolve = value }))
    const wrapper = view()
    await wrapper.get('[data-test="bazaar-consent"]').setValue(true)
    await wrapper.get('[data-test="bazaar-run"]').trigger('click')
    wrapper.unmount()
    resolve(running); await flushPromises()
    expect(stopBazaarProbe).toHaveBeenCalledWith('run-1')
    expect(getBazaarProbe).not.toHaveBeenCalled()
  })
  it('stops and clears polling when requested', async () => {
    const wrapper = view()
    await wrapper.get('[data-test="bazaar-consent"]').setValue(true)
    await wrapper.get('[data-test="bazaar-run"]').trigger('click'); await flushPromises()
    await wrapper.get('[data-test="bazaar-stop"]').trigger('click'); await flushPromises()
    expect(stopBazaarProbe).toHaveBeenCalledWith('run-1')
    expect(wrapper.text()).toContain(groupProbe.bazaarStatus_stopped)
    await vi.advanceTimersByTimeAsync(10000)
    expect(getBazaarProbe).not.toHaveBeenCalled()
  })
})
