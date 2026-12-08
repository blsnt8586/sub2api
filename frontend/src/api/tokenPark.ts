import { apiClient } from './client'

export interface TokenParkProof {
  level?: number
}

export interface TokenParkGameStatus {
  claimed: boolean
  amount_usd: number
}

export interface TokenParkStatus {
  eligible: boolean
  reward_enabled: boolean
  balance_usd: number
  credited_usd: number
  threshold_usd: number
  rewards: Record<string, TokenParkGameStatus>
}

export interface TokenParkProfile {
  game_name: string
}

export interface TokenParkProgress {
  game_id: string
  campaign_version: string
  state: string
  updated_at: string
}

export interface TokenParkLeaderboardEntry {
  rank: number
  user_id?: number
  display_name: string
  email?: string
  games_completed: number
  total_reward_usd: number
  last_completed_at: string
  is_current_user: boolean
}

export interface TokenParkLeaderboard {
  entries: TokenParkLeaderboardEntry[]
  my_rank: number
  total_players: number
}

export type FarmLeaderboardBoard = 'weekly' | 'estate' | 'harvest'
export interface FarmLeaderboardEntry {
  rank: number
  display_name: string
  score: number
  level: number
  plots: number
  harvested: number
  upgrades: number
  is_current_user: boolean
}
export interface FarmLeaderboard {
  entries: FarmLeaderboardEntry[]
  my_rank: number
  total_players: number
  week: number
}

export async function getFarmLeaderboard(board: FarmLeaderboardBoard): Promise<FarmLeaderboard> {
  const response = await apiClient.get<FarmLeaderboard>('/token-park/farm/leaderboard', { params: { board } })
  return response.data
}

export async function getTokenParkStatus(): Promise<TokenParkStatus> {
  const response = await apiClient.get<TokenParkStatus>('/token-park/status')
  return response.data
}

export async function getTokenParkProfile(): Promise<TokenParkProfile> {
  const response = await apiClient.get<TokenParkProfile>('/token-park/profile')
  return response.data
}

export async function saveTokenParkProfile(gameName: string): Promise<TokenParkProfile> {
  const response = await apiClient.put<TokenParkProfile>('/token-park/profile', { game_name: gameName })
  return response.data
}

export async function getTokenParkLeaderboard(): Promise<TokenParkLeaderboard> {
  const response = await apiClient.get<TokenParkLeaderboard>('/token-park/leaderboard')
  return response.data
}

export async function claimTokenParkReward(game: string, proof: TokenParkProof): Promise<{ amount_usd: number; balance: number; claimed: boolean }> {
  const response = await apiClient.post(`/token-park/games/${encodeURIComponent(game)}/claim`, { proof })
  return response.data
}

export async function getTokenParkProgress(game: string): Promise<TokenParkProgress | null> {
  const response = await apiClient.get<TokenParkProgress | null>(`/token-park/games/${encodeURIComponent(game)}/progress`)
  return response.data
}

export async function saveTokenParkProgress(game: string, state: string, expectedUpdatedAt?: string): Promise<TokenParkProgress> {
  const response = await apiClient.put<TokenParkProgress>(`/token-park/games/${encodeURIComponent(game)}/progress`, { state: JSON.parse(state), ...(expectedUpdatedAt !== undefined ? { expected_updated_at: expectedUpdatedAt } : {}) })
  return response.data
}

export async function deleteTokenParkProgress(game: string): Promise<void> {
  await apiClient.delete(`/token-park/games/${encodeURIComponent(game)}/progress`)
}
