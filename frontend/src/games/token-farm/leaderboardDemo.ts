import type { FarmLeaderboard, FarmLeaderboardBoard } from '@/api/tokenPark'
import { dayKey, weekKey } from './engine'

// Display-only fixtures. Never merged with API results or written into farm progress.
const players = [
  { name: '向日葵小院', daily: 162, plots: 144, level: 18, harvested: 1860, upgrades: 6 },
  { name: '山风农场', daily: 148, plots: 225, level: 23, harvested: 1230, upgrades: 8 },
  { name: '莓莓果园', daily: 136, plots: 96, level: 22, harvested: 2400, upgrades: 7 },
  { name: '青禾庄园', daily: 119, plots: 400, level: 32, harvested: 3600, upgrades: 10 },
  { name: '我的示例农场', daily: 107, plots: 48, level: 12, harvested: 365, upgrades: 3, self: true },
  { name: '麦田来信', daily: 91, plots: 96, level: 17, harvested: 800, upgrades: 5 },
  { name: '橘子溪谷', daily: 73, plots: 24, level: 8, harvested: 150, upgrades: 2 },
  { name: '晚风花园', daily: 58, plots: 12, level: 5, harvested: 75, upgrades: 1 },
]

export function demoFarmLeaderboard(board: FarmLeaderboardBoard, now = Date.now()): FarmLeaderboard {
  const week = weekKey(now)
  const days = dayKey(now) + 3 - week * 7 + 1
  const entries = players.map((p, index) => ({
    rank: index + 1, display_name: p.name, score: p.daily * days, plots: p.plots,
    level: p.level, harvested: p.harvested, upgrades: p.upgrades, is_current_user: p.self === true,
  })).sort((a, b) => {
    if (board === 'estate') return b.plots - a.plots || b.upgrades - a.upgrades || b.level - a.level || a.rank - b.rank
    return (board === 'weekly' ? b.score - a.score : b.harvested - a.harvested) || a.rank - b.rank
  }).map((p, index) => ({ ...p, rank: index + 1 }))
  return { entries, my_rank: entries.find(p => p.is_current_user)!.rank, total_players: entries.length, week }
}
