/** Coin investment grows smoothly; no calendar or daily allowance gates construction. */
export const MAX_FARM_LEVEL = 40
const roundCoins = (coins: number) => Math.round(coins / 10) * 10

export function expansionPrice(owned: number): number {
  const base = 100 + Math.max(0, owned - 6) * 35
  return owned < 24 ? base : roundCoins(base * (1 + (Math.max(0, owned - 24) / 70) ** 2))
}

export function landUpgradePrice(index: number, level: number): number {
  return roundCoins(level * 120 * (1 + (Math.max(0, index - 11) / 36) ** 2.4))
}

export const ESTATE_MILESTONES = [
  { plots: 12, name: '田园小院', coins: 200, seeds: 4 },
  { plots: 24, name: '晨光菜园', coins: 600, seeds: 6 },
  { plots: 48, name: '丰收农场', coins: 1500, seeds: 8 },
  { plots: 96, name: '繁花庄园', coins: 4000, seeds: 10 },
  { plots: 144, name: '风车田园', coins: 8000, seeds: 12 },
  { plots: 225, name: '四季农庄', coins: 18000, seeds: 16 },
  { plots: 324, name: '星光庄园', coins: 32000, seeds: 20 },
  { plots: 400, name: '晨光大庄园', coins: 50000, seeds: 24 },
] as const

export function nextEstateMilestone(owned: number) { return ESTATE_MILESTONES.find(item => item.plots > owned) ?? null }
export function reachedEstateMilestone(owned: number) { return ESTATE_MILESTONES.find(item => item.plots === owned) ?? null }
