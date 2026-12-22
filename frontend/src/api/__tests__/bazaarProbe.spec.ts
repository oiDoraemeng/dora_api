import { beforeEach, describe, expect, it, vi } from 'vitest'
import { startBazaarProbe } from '../bazaarProbe'
const { post } = vi.hoisted(() => ({ post: vi.fn() }))
vi.mock('../client', () => ({ apiClient: { post } }))
beforeEach(() => { vi.resetAllMocks(); post.mockResolvedValue({ data: { id: 'run-1' } }) })
describe('BazaarLink test API', () => {
  it('sends saved IDs and consent to the local backend without a secret', async () => {
    const signal = new AbortController().signal
    const key = { id: 91, key: 'sk-private-secret', status: 'active', group_id: 12 }
    await startBazaarProbe({ id: 12, name: 'Group', platform: 'openai' }, key, 'model', signal)
    expect(post).toHaveBeenCalledWith('/group-probes/bazaarlink', { key_id: 91, group_id: 12, model: 'model', consent: true }, { signal })
    expect(JSON.stringify(post.mock.calls)).not.toContain(key.key)
  })
})
