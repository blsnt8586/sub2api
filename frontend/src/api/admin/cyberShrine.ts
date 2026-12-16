import { apiClient } from '@/api/client'
import type { Guardian } from '@/api/cyberShrine'

export interface ShrineRecord {
  user_id: number
  username: string
  email: string
  day: string
  guardian: Guardian
  fortune: number
  amount_usd: number
  created_at: string
}

interface ShrineRecordPage {
  items: ShrineRecord[]
  total: number
  total_amount_usd: number
}

interface ShrineRecordQuery {
  page: number
  page_size: number
  guardian?: Guardian
  user_id?: string
  from_day?: string
  to_day?: string
}

export async function listShrineRecords(params: ShrineRecordQuery, signal: AbortSignal): Promise<ShrineRecordPage> {
  return (await apiClient.get<ShrineRecordPage>('/admin/cyber-shrine/offerings', { params, signal })).data
}
