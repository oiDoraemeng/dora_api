import { apiClient } from './client'
import { GroupProbeError, probeKeyIssue, type ProbeGroup, type ProbeKey } from './groupProbe'

export interface BazaarProbeRun {
  id: string
  group_id: number
  model: string
  status: 'running' | 'completed' | 'failed' | 'stopped'
  completed: number
  total: number
  verdict?: string
  family?: string
  true_model?: string
  confidence?: string
  warnings?: string[]
  error?: string
}

export async function startBazaarProbe(group: ProbeGroup, key: ProbeKey | null, model: string, signal: AbortSignal): Promise<BazaarProbeRun> {
  signal.throwIfAborted()
  const issue = probeKeyIssue(key, group.id)
  if (issue) throw new GroupProbeError(issue)
  const { data } = await apiClient.post<BazaarProbeRun>('/group-probes/bazaarlink', { key_id: key!.id, group_id: group.id, model, consent: true }, { signal })
  return data
}

export async function getBazaarProbe(id: string, signal: AbortSignal): Promise<BazaarProbeRun> {
  const { data } = await apiClient.get<BazaarProbeRun>(`/group-probes/bazaarlink/${encodeURIComponent(id)}`, { signal })
  return data
}

export async function stopBazaarProbe(id: string): Promise<BazaarProbeRun> {
  const { data } = await apiClient.post<BazaarProbeRun>(`/group-probes/bazaarlink/${encodeURIComponent(id)}/stop`)
  return data
}
