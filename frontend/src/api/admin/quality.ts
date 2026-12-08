import { apiClient } from '../client'

export interface QualityScore {
  account_name?: string
  provider_id?: number
  score: number | null
  stability: number | null
  speed: number | null
  requests: number
  failures: number
  auth_failures: number
  transport_failures: number
  first_samples: number
  first_p95_ms: number | null
  cache_samples: number
  cache_rate: number | null
}

export interface QualitySnapshot {
  as_of: string
  min_samples: number
  accounts: Record<number, QualityScore>
  providers: Record<number, QualityScore>
}

export async function getQualityScores(scope: 'account_ids' | 'provider_ids', ids: number[], signal: AbortSignal) {
  const { data } = await apiClient.get<QualitySnapshot>('/admin/sub2api-providers/quality-overview', {
    params: { [scope]: ids.join(',') }, signal,
  })
  return data
}
