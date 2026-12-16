import { apiClient } from './client'

export const guardians = {
  gpt: 'ChatGPT',
  claude: 'Claude',
  gemini: 'Gemini',
  deepseek: 'DeepSeek',
} as const
export type Guardian = keyof typeof guardians
export interface CyberShrineRewardPolicy {
  min_usd: number
  max_usd: number
  weekly_cap_usd: number
}
export interface ShrineStatus {
  day: string
  next_reset: string
  min_usd: number
  max_usd: number
  weekly_cap_usd: number
  weekly_earned_usd: number
  weekly_remaining_usd: number
  weekly_reset: string
  weekly_cap_reached: boolean
  read_only_fortune?: number
  offering: { guardian: Guardian; fortune: number; amount_usd: number } | null
}

export async function getShrineStatus(): Promise<ShrineStatus> {
  return (await apiClient.get<ShrineStatus>('/cyber-shrine')).data
}

export async function lightIncense(guardian: Guardian, day: string): Promise<ShrineStatus> {
  return (await apiClient.post<ShrineStatus>('/cyber-shrine/offerings', { guardian, day })).data
}
