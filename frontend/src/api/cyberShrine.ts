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
  monthly_cap_usd: number
  unlock_recharge_usd: number
}
export interface ShrineStatus extends CyberShrineRewardPolicy {
  day: string
  next_reset: string
  unlocked: boolean
  recharge_remaining_usd: number
  monthly_earned_usd: number
  monthly_remaining_usd: number
  monthly_reset: string
  monthly_cap_reached: boolean
  read_only_fortune?: number
  offering: { guardian: Guardian; fortune: number; amount_usd: number } | null
}

export async function getShrineStatus(): Promise<ShrineStatus> {
  return (await apiClient.get<ShrineStatus>('/cyber-shrine')).data
}

export async function lightIncense(guardian: Guardian, day: string): Promise<ShrineStatus> {
  return (await apiClient.post<ShrineStatus>('/cyber-shrine/offerings', { guardian, day })).data
}
