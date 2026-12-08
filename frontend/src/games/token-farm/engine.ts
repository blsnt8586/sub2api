import { CROPS, CROP_UNLOCK_RULES, CROP_CATALOG_ADDITIONS, CROP_SEASONS, type CropId, type Crop } from './crops'
import { MAX_PLOTS, LEGACY_MAX_PLOTS, initialLandSlots, frontierPlots } from './land'
import { validHelperJob, type HelperJob } from './helperModel'
import { fieldBeds, fieldHeads, irrigates, noteSprinklerWatering, reaches, SPRINKLER_UNLOCK_INTERVAL } from './irrigation'
import { MAX_ITEMS, detachLegacySprinklers, validLayout, type VillageLayout } from './villageLayout'
import { grandfatherBuildKit, validBuildStock, validLegacyBuildStock, villageStock, type BuildStock, type LegacyBuildStock } from './villageStock'
import { firstRainBetween, watersCrops, weatherAt } from './weather'
import { expansionPrice, landUpgradePrice, MAX_FARM_LEVEL, reachedEstateMilestone } from './progression'
export { landUpgradePrice, MAX_FARM_LEVEL, nextEstateMilestone, reachedEstateMilestone, ESTATE_MILESTONES } from './progression'
export { MAX_PLOTS } from './land'

export { CROPS, type CropId, type Crop } from './crops'
export const REGION_SIZE = SPRINKLER_UNLOCK_INTERVAL
export const SCENE_REGIONS = Math.ceil(MAX_PLOTS / REGION_SIZE)
export const SCENE_PLOTS = MAX_PLOTS
export const CROP_CATEGORIES = [{ id: 'all', name: '全部' }, { id: 'vegetable', name: '蔬菜' }, { id: 'fruit', name: '瓜果' }, { id: 'flower', name: '花卉' }] as const
export type CropCategory = typeof CROP_CATEGORIES[number]['id']
const ORIGINAL_REGIONS = [
  { id: 0, name: '晨光菜园', subtitle: '从第一袋种子开始', color: '#93b66a', x: -11.7, z: 0.4 },
  { id: 1, name: '风车麦田', subtitle: '金色收成与谷物加工', color: '#d1b56d', x: -3.9, z: 0.4 },
  { id: 2, name: '溪畔果园', subtitle: '把新鲜留给果酱工坊', color: '#9cbd9a', x: 3.9, z: 0.4 },
  { id: 3, name: '丰收南坡', subtitle: '让小农场长成大庄园', color: '#d6a67c', x: 11.7, z: 0.4 },
  { id: 4, name: '向日葵园', subtitle: '种下一片金色花海', color: '#d9bb65', x: -11.7, z: 8.4 },
  { id: 5, name: '蔷薇花圃', subtitle: '鲜花与手作花束', color: '#c8889c', x: -3.9, z: 8.4 },
  { id: 6, name: '紫雾田园', subtitle: '薰衣草随风摇曳', color: '#aa97c0', x: 3.9, z: 8.4 },
  { id: 7, name: '蜜果小筑', subtitle: '收获浆果的香甜', color: '#bc9ba7', x: 11.7, z: 8.4 },
  { id: 8, name: '露水菜畦', subtitle: '清晨的新鲜蔬菜', color: '#8eb09b', x: -11.7, z: 16.4 },
  { id: 9, name: '彩虹花田', subtitle: '让四季都有花色', color: '#c5a0ad', x: -3.9, z: 16.4 },
  { id: 10, name: '暖阳果园', subtitle: '果香里的午后', color: '#d2b17e', x: 3.9, z: 16.4 },
  { id: 11, name: '星光庄园', subtitle: '把喜欢的作物种满山坡', color: '#97a6bc', x: 11.7, z: 16.4 },
] as const
export const REGIONS = Array.from({ length: SCENE_REGIONS }, (_, id) => ORIGINAL_REGIONS[id] ?? ({ id, name: `喷灌区 ${id + 1}`, subtitle: '连续农田', color: ['#93b66a', '#d1b56d', '#9cbd9a'][id % 3]!, x: 0, z: 0 }))
export type PlantingPlan = 'steady' | 'quick' | 'afternoon' | 'overnight'
const PLANTING_PLANS: PlantingPlan[] = ['steady', 'quick', 'afternoon', 'overnight']
export function plantingDuration(crop: CropId, plan: PlantingPlan): number {
  const item = cropFor(crop)
  if (plan === 'steady') return item.grow * 1000
  return (plan === 'quick' ? item.legacyQuickGrow : plan === 'afternoon' ? 1800 + item.level * 300 : 19800 + item.level * 1800) * 1000
}
export type Activity = 'water' | 'harvest' | 'help' | 'care' | 'produce' | 'deliver'
export interface DailyState extends Record<Activity, number> { day: number; tier: number; claimed: boolean }
export interface WeeklyState { week: number; score: number; claimed: number; crop: CropId }
export interface WeeklyBoardState { week: number; score: number; days: Record<Activity, number>[] }
const BOARD_DAILY_LIMIT = 10
const BOARD_POINTS: Record<Activity, number> = { water: 1, harvest: 3, help: 2, care: 1, produce: 4, deliver: 6 }
function newWeeklyBoard(now: number): WeeklyBoardState {
  return { week: weekKey(now), score: 0, days: Array.from({ length: 7 }, () => ({ water: 0, harvest: 0, help: 0, care: 0, produce: 0, deliver: 0 })) }
}
export type FarmTool = 'plant' | 'water' | 'tend' | 'weed' | 'fertilize' | 'clear' | 'upgrade' | 'harvest'
export interface Plot {
  plan: PlantingPlan
  progress: number
  simulatedAt: number
  duration: number
  maturedAt: number
  weeded: boolean
  fertilized: boolean
  season: number
  landLevel: number
  residue: 'none' | 'spent' | 'dead'
  crop: CropId | null
  plantedAt: number
  readyAt: number
  watered: boolean
  rainWatered: boolean
  tended: boolean
  stolen: boolean
  checked: boolean
  yield: number
}
export interface Farm {
  version: 10 | 11 | 12
  layout?: VillageLayout
  legacyBuildStock?: LegacyBuildStock
  /** Total ownership floors for additional or grandfathered catalog supplies. */
  buildStock: BuildStock
  id: string
  createdAt: number
  lastSeen: number
  weatherSince: number
  coins: number
  xp: number
  seeds: Record<CropId, number>
  inventory: Record<CropId, number>
  plots: Plot[]
  unlocked: number
  /** Purchased plot ordinal -> fixed world position. Crop and irrigation indices stay stable. */
  landSlots: number[]
  dog: boolean
  orders: number
  harvested: number
  steals: number
  tended: number
  neighbors: Record<string, number>
  completed: boolean
  fertilizer: number
  products: Record<ProductId, number>
  jobs: { product: ProductId; readyAt: number }[]
  marketRound: number
  collection: Record<CropId, number>
  collectionClaims: Record<CropId, number>
  irrigation: boolean[]
  decorations: { flowerbeds: boolean; gazebo: boolean }
  helps: Record<string, number>
  daily: DailyState
  weekly: WeeklyState
  weeklyBoard: WeeklyBoardState
  weeklyBadges: number
  buildings: BuildingLevels
  helper: HelperJob | null
}
export const NEIGHBORS = [
  { id: 'xiaoman', name: '小满的菜园', initial: '满', color: '#c58c58', description: '爱种蔬菜的好邻居', dog: false },
  { id: 'ashu', name: '阿树的田', initial: '树', color: '#658e73', description: '田里总有新鲜收成', dog: true },
  { id: 'youzi', name: '柚子的农场', initial: '柚', color: '#a47b9f', description: '稻草人旁藏着惊喜', dog: false },
] as const
export type Neighbor = typeof NEIGHBORS[number]
export const ORDER_COUNT = 12
export const ORDERS: { name: string; crop: CropId; amount: number; bonus: number }[] = [
  { name: '早餐的新鲜蔬菜', crop: 'carrot', amount: 6, bonus: 32 },
  { name: '邻里分享篮', crop: 'cabbage', amount: 8, bonus: 40 },
  { name: '面包坊的第一单', crop: 'wheat', amount: 10, bonus: 56 },
  { name: '烤玉米小摊', crop: 'corn', amount: 10, bonus: 72 },
  { name: '意面馆的红番茄', crop: 'tomato', amount: 12, bonus: 96 },
  { name: '南瓜汤之夜', crop: 'pumpkin', amount: 12, bonus: 120 },
  { name: '草莓蛋糕预订', crop: 'strawberry', amount: 14, bonus: 160 },
  { name: '夏日西瓜派对', crop: 'watermelon', amount: 14, bonus: 200 },
  { name: '丰收节·金色麦田', crop: 'wheat', amount: 24, bonus: 160 },
  { name: '丰收节·南瓜灯会', crop: 'pumpkin', amount: 24, bonus: 200 },
  { name: '丰收节·草莓甜心', crop: 'strawberry', amount: 28, bonus: 260 },
  { name: '丰收节·最后的盛宴', crop: 'watermelon', amount: 30, bonus: 400 },
]
export function cropFor(id: CropId): Crop { return CROPS.find(c => c.id === id)! }
export function cropUnlock(farm: Pick<Farm, 'xp' | 'unlocked' | 'plots'>, id: CropId) {
  const rule = CROP_UNLOCK_RULES[id], crop = cropFor(id)
  if (!rule) return { unlocked: levelFor(farm.xp) >= crop.level, label: `农场 ${crop.level} 级`, shortLabel: `Lv.${crop.level}`, plots: 0, soil: 0 }
  const soil = farm.plots.slice(0, farm.unlocked).filter(plot => plot.landLevel >= rule.soilLevel).length
  return {
    unlocked: farm.unlocked >= rule.plots || soil >= rule.soilCount,
    label: `开垦 ${rule.plots} 块地，或 ${rule.soilCount} 块${rule.soilLevel === 2 ? '二' : '三'}级地`,
    shortLabel: `${rule.plots} 块地 / 土地升级`, plots: farm.unlocked, soil,
  }
}
export function unlockedCrops(farm: Farm): Crop[] { return CROPS.filter(crop => cropUnlock(farm, crop.id).unlocked) }
function stock(): Record<CropId, number> { return Object.fromEntries(CROPS.map(c => [c.id, 0])) as Record<CropId, number> }
export function emptyPlot(landLevel = 1): Plot {
  return { plan: 'steady', crop: null, plantedAt: 0, readyAt: 0, watered: false, rainWatered: false, tended: false, stolen: false, checked: false, yield: 5, progress: 0, simulatedAt: 0, duration: 0, maturedAt: 0, weeded: false, fertilized: false, season: 1, landLevel, residue: 'none' }
}
export function createFarm(now: number): Farm {
  const seeds = stock(); seeds.carrot = 8; seeds.cabbage = 4; seeds.sunflower = 2
  return { version: 10, buildStock: {}, id: crypto.randomUUID(), createdAt: now, lastSeen: now, weatherSince: now, coins: 180, xp: 0, seeds, inventory: stock(), plots: Array.from({ length: MAX_PLOTS }, () => emptyPlot()), unlocked: 6, landSlots: initialLandSlots(), dog: false, orders: 0, harvested: 0, steals: 0, tended: 0, neighbors: {}, completed: false, fertilizer: 5, products: productStock(), jobs: [], marketRound: 0, collection: stock(), collectionClaims: stock(), irrigation: REGIONS.map(() => false), decorations: { flowerbeds: false, gazebo: false }, helps: {}, daily: newDaily(now, 1), weekly: newWeekly(now, 1), weeklyBoard: newWeeklyBoard(now), weeklyBadges: 0, buildings: initialBuildings(), helper: null }
}
const DAY = 86400000
// Farm days use midnight in Asia/Shanghai, independent of the browser timezone.
export function dayKey(now: number) { return Math.floor((now + 8 * 3600000) / DAY) }
export function weekKey(now: number) { return Math.floor((dayKey(now) + 3) / 7) }
function newDaily(now: number, tier: number): DailyState {
  return { day: dayKey(now), tier: Math.min(5, tier), water: 0, harvest: 0, help: 0, care: 0, produce: 0, deliver: 0, claimed: false }
}
function newWeekly(now: number, tier: number): WeeklyState {
  const available = CROPS.slice(0, 12).filter(c => c.level <= tier)
  return { week: weekKey(now), score: 0, claimed: 0, crop: available[weekKey(now) % available.length]!.id }
}
function dailyFor(farm: Farm, now: number): DailyState {
  if (farm.daily.day < dayKey(now)) farm.daily = newDaily(now, levelFor(farm.xp))
  return farm.daily
}
function weeklyFor(farm: Farm, now: number): WeeklyState {
  if (farm.weekly.week < weekKey(now)) farm.weekly = newWeekly(now, levelFor(farm.xp))
  return farm.weekly
}
function recordActivity(farm: Farm, activity: Activity, amount: number, now: number) {
  const daily = dailyFor(farm, now)
  if (daily.day === dayKey(now)) daily[activity] += amount
  const weekly = weeklyFor(farm, now)
  const points = ({ water: 1, harvest: 3, help: 2, care: 1, produce: 4, deliver: 6 } as const)[activity]
  if (weekly.week === weekKey(now)) weekly.score += amount * points
  if (!farm.weeklyBoard || farm.weeklyBoard.week < weekKey(now)) farm.weeklyBoard = newWeeklyBoard(now)
  const board = farm.weeklyBoard
  if (board.week === weekKey(now)) {
    // Offline completions use their actual day, even after today's work started.
    const counts = board.days[dayKey(now) + 3 - board.week * 7]!
    const credited = Math.min(amount, Math.max(0, BOARD_DAILY_LIMIT - counts[activity]))
    counts[activity] += credited
    board.score += credited * BOARD_POINTS[activity]
  }
}
export interface DailyTask { key: Activity; name: string; target: number }
export function dailyTasks(farm: Farm): DailyTask[] {
  // Date and the day's initial level determine the list; leveling up cannot replace it mid-day.
  const day = farm.daily.day
  const pool: DailyTask[] = [
    { key: 'water', name: '播种或浇水', target: 3 + day % 3 },
    { key: 'harvest', name: '收获菜地', target: 3 + day % 2 },
    { key: 'help', name: '帮邻居照料', target: 2 },
    { key: 'care', name: '除草或除虫', target: 2 },
    { key: 'deliver', name: '完成订单', target: 1 },
  ]
  if (farm.daily.tier >= 2) pool.push({ key: 'produce', name: '加工商品', target: 1 })
  return [0, 1, 2].map(i => pool[(day + i * 2) % pool.length]!)
}
export function dailyComplete(farm: Farm): boolean { return dailyTasks(farm).every(t => farm.daily[t.key] >= t.target) }
export function marketSpecial(farm: Farm): Crop {
  const available = CROPS.slice(0, 12).filter(c => c.level <= farm.daily.tier)
  return available[farm.daily.day % available.length]!
}
export function cropSellPrice(farm: Farm, crop: CropId): number {
  const price = cropFor(crop).price
  return marketSpecial(farm).id === crop ? price * 1.25 : price
}
export const WEEKLY_TARGETS = [25, 65, 120] as const
export const WEEKLY_THEMES = [
  { name: '晨光丰收周', description: '收获、照料和交单，装点丰收花径', color: '#b4c880', decoration: '丰收花环' },
  { name: '田园野餐周', description: '带上新鲜收成，赴一场田园野餐', color: '#d6b085', decoration: '野餐彩旗' },
  { name: '小镇集市周', description: '让新鲜作物和手作商品装满小镇', color: '#a6bdb2', decoration: '集市花灯' },
] as const
export function weeklyTheme(farm: Farm) { return WEEKLY_THEMES[farm.weekly.week % WEEKLY_THEMES.length]! }
export function claimWeekly(farm: Farm, now: number): string | null {
  const weekly = weeklyFor(farm, now), target = WEEKLY_TARGETS[weekly.claimed]
  if (target === undefined) return '本周奖励已经全部领取。'
  if (weekly.score < target) return `本周还需要 ${target - weekly.score} 点耕耘。`
  const tier = weekly.claimed++
  farm.coins += [80, 180, 300][tier]!; farm.fertilizer += 2; farm.seeds[weekly.crop] += 2
  if (weekly.claimed === 3) farm.weeklyBadges |= 1 << (weekly.week % WEEKLY_THEMES.length)
  return null
}
export function seasonsFor(crop: CropId): number { return CROP_SEASONS[crop] ?? 1 }
export type Care = 'water' | 'weed' | 'tend'
function barrier(plot: Plot, index: number): { at: number; care: Care } | null {
  if (!plot.watered) return { at: .22 * plot.duration, care: 'water' }
  if (index % 2 === 0 && !plot.weeded) return { at: .42 * plot.duration, care: 'weed' }
  if (index % 3 === 2 && !plot.tended) return { at: .62 * plot.duration, care: 'tend' }
  return null
}
export function growthProgress(plot: Plot, now: number, index: number): number {
  if (!plot.crop || plot.residue !== 'none') return plot.progress
  const stop = plot.plan === 'quick' ? barrier(plot, index)?.at ?? plot.duration : plot.duration
  return Math.min(stop, plot.progress + Math.max(0, now - plot.simulatedAt))
}
export function careNeeded(plot: Plot, now: number, index: number): Care | null {
  if (!plot.crop || plot.residue !== 'none' || growthProgress(plot, now, index) >= plot.duration) return null
  const stop = barrier(plot, index)
  return stop && growthProgress(plot, now, index) >= stop.at ? stop.care : null
}
function advance(plot: Plot, index: number, now: number, farm: Farm) {
  if (!plot.crop || plot.residue !== 'none' || now < plot.simulatedAt) return
  if (plot.plan !== 'quick' && !plot.watered && !plot.maturedAt) {
    const until = Math.min(now, plot.simulatedAt + plot.duration - plot.progress)
    const from = Math.max(farm.weatherSince, plot.plantedAt, plot.simulatedAt)
    if (firstRainBetween(from, until, farm.id, farm.createdAt) !== null) { plot.watered = true; plot.rainWatered = true }
  }
  const before = plot.progress
  plot.progress = growthProgress(plot, now, index)
  if (plot.progress >= plot.duration && !plot.maturedAt) plot.maturedAt = Math.round(plot.simulatedAt + Math.max(0, plot.duration - before))
  plot.simulatedAt = now
  plot.readyAt = plot.maturedAt || Math.round(now + plot.duration - plot.progress)
  // Mature crops wait for the player; existing withered legacy crops can still be cleared.
}
export function levelFor(xp: number): number { return Math.min(MAX_FARM_LEVEL, 1 + Math.floor(Math.sqrt(xp / 50))) }
export function levelProgress(farm: Farm): number {
  const level = levelFor(farm.xp)
  return level >= MAX_FARM_LEVEL ? 1 : (farm.xp - (level - 1) ** 2 * 50) / ((level ** 2 - (level - 1) ** 2) * 50)
}
export type CropPhase = 'empty' | 'seed' | 'sprout' | 'young' | 'flower' | 'grown' | 'ready' | 'spent' | 'dead'
export function plotPhase(plot: Plot, now: number, index = 0): CropPhase {
  if (plot.residue !== 'none') return plot.residue
  if (!plot.crop) return 'empty'
  const progress = growthProgress(plot, now, index) / Math.max(1, plot.duration)
  if (progress >= 1) return 'ready'
  // Established multi-season plants keep their leaves while the next fruit set grows.
  if (plot.season > 1 && progress < .46) return 'flower'
  return progress < .07 ? 'seed' : progress < .23 ? 'sprout' : progress < .46 ? 'young' : progress < .68 ? 'flower' : 'grown'
}
export function hasPest(plot: Plot, now: number, index: number): boolean { return careNeeded(plot, now, index) === 'tend' }
export function plant(farm: Farm, index: number, crop: CropId, now: number, plan: PlantingPlan = 'steady'): string | null {
  if (!PLANTING_PLANS.includes(plan)) return '请选择有效的种子。'
  if (farm.layout && !farm.layout.some(i=>i.id===`plot:${farm.landSlots[index]}`)) return '请先在庄园里摆放这块菜地。'
  const plot = farm.plots[index]; const item = cropFor(crop)
  if (!plot || index >= farm.unlocked || plot.crop || plot.residue !== 'none') return '请选择一块清理过的空地。'
  if (!cropUnlock(farm, crop).unlocked) return `${item.name}：${cropUnlock(farm, crop).label}后解锁。`
  if (farm.seeds[crop] < 1) return '种子用完了，去种子商店补充吧。'
  const duration = Math.round(plantingDuration(crop, plan) * (1 - (plot.landLevel - 1) * .12))
  const yieldMultiplier = plan === 'afternoon' ? 3 : plan === 'overnight' ? 6 : 1
  const irrigated = irrigates(farm, index)
  const rainWatered = plan !== 'quick' && now >= farm.weatherSince && watersCrops(weatherAt(now, farm.id, farm.createdAt)) && !irrigated
  farm.seeds[crop]--; Object.assign(plot, emptyPlot(plot.landLevel), { crop, plan, plantedAt: now, simulatedAt: now, readyAt: now + duration, duration, rainWatered, watered: irrigated || rainWatered, yield: (5 + index % 2 + plot.landLevel - 1) * yieldMultiplier })
  noteSprinklerWatering(plot, irrigated)
  recordActivity(farm, 'water', 1, now)
  return null
}
export function water(farm: Farm, index: number, now: number): string | null {
  const plot = farm.plots[index]
  if (!plot?.crop || index >= farm.unlocked) return '先种下作物再浇水。'
  advance(plot, index, now, farm)
  if (plot.residue !== 'none' || plot.maturedAt) return '这株作物已经不需要浇水了。'
  if (plot.watered) return '土壤很湿润，暂时不用浇水。'
  plot.watered = true; farm.xp += 2; recordActivity(farm, 'water', 1, now)
  return null
}
export function weed(farm: Farm, index: number, now: number): string | null { return care(farm, index, now, 'weed') }
export function tend(farm: Farm, index: number, now: number): string | null { return care(farm, index, now, 'tend') }
function care(farm: Farm, index: number, now: number, action: 'weed' | 'tend'): string | null {
  const plot = farm.plots[index]
  if (!plot || index >= farm.unlocked) return '请选择自己的菜地。'
  advance(plot, index, now, farm)
  if (careNeeded(plot, now, index) !== action) return action === 'weed' ? '这里没有需要清除的杂草。' : '这里没有虫害。'
  if (action === 'weed') plot.weeded = true; else plot.tended = true
  farm.xp += 5; farm.tended++; recordActivity(farm, 'care', 1, now); return null
}
export function fertilize(farm: Farm, index: number, now: number): string | null {
  const plot = farm.plots[index]
  if (!plot?.crop || index >= farm.unlocked) return '先种下作物再施肥。'
  advance(plot, index, now, farm)
  if (plot.residue !== 'none' || plot.maturedAt) return '这株作物不需要施肥了。'
  if (careNeeded(plot, now, index)) return '先处理缺水、杂草或虫害，再施肥。'
  if (plot.fertilized) return '本季已经施过肥了。'
  if (!farm.fertilizer) return '肥料用完了，去商店补充吧。'
  farm.fertilizer--; plot.fertilized = true
  const stop = plot.plan === 'quick' ? barrier(plot, index)?.at ?? plot.duration : plot.duration
  plot.progress = Math.min(stop, plot.progress + plot.duration * .2)
  advance(plot, index, now, farm)
  return null
}
export function clearPlot(farm: Farm, index: number, now: number): string | null {
  const plot = farm.plots[index]
  if (!plot || index >= farm.unlocked) return '请选择自己的菜地。'
  advance(plot, index, now, farm)
  if (plot.residue === 'none') return '只有残株或枯萎作物需要铲除。'
  farm.plots[index] = emptyPlot(plot.landLevel); return null
}
export function upgradeLand(farm: Farm, index: number): string | null {
  const plot = farm.plots[index]
  if (!plot || index >= farm.unlocked) return '请先开垦这块土地。'
  if (plot.crop || plot.residue !== 'none') return '请先收获并清理这块地。'
  if (plot.landLevel >= 3) return '这块地已经升到最高级。'
  if (levelFor(farm.xp) < plot.landLevel * 2) return `农场 ${plot.landLevel * 2} 级可升级土地。`
  const cost = landUpgradePrice(index, plot.landLevel)
  if (farm.coins < cost) return `升级需要 ${cost} 金币。`
  farm.coins -= cost; plot.landLevel++; return null
}
export function buyFertilizer(farm: Farm): string | null {
  if (farm.coins < 30) return '3 袋肥料需要 30 金币。'
  farm.coins -= 30; farm.fertilizer += 3; return null
}
export function harvest(farm: Farm, index: number, now: number): { error: string } | { crop: CropId; amount: number } {
  const plot = farm.plots[index]
  if (!plot?.crop || index >= farm.unlocked) return { error: '先播种，才会有收成。' }
  advance(plot, index, now, farm)
  if (plotPhase(plot, now, index) !== 'ready') return { error: plot.residue === 'dead' ? '作物已经枯萎，清理后重新种植吧。' : '还未成熟，记得照料菜地。' }
  const crop = plot.crop, amount = plot.yield - (plot.stolen ? 1 : 0) + (plot.plan === 'quick' ? 0 : Number(plot.watered) + Number(plot.weeded) + Number(plot.tended))
  farm.inventory[crop] += amount; farm.collection[crop] += amount; farm.harvested++; farm.xp += 18 + cropFor(crop).level * 3; recordActivity(farm, 'harvest', 1, now)
  if (plot.season < seasonsFor(crop)) {
    const season = plot.season + 1, duration = Math.round(plantingDuration(crop, plot.plan) * .65 * (1 - (plot.landLevel - 1) * .12))
    const irrigated = irrigates(farm, index)
    const rainWatered = plot.plan !== 'quick' && now >= farm.weatherSince && watersCrops(weatherAt(now, farm.id, farm.createdAt)) && !irrigated
    Object.assign(plot, emptyPlot(plot.landLevel), { crop, plan: plot.plan, season, plantedAt: now, simulatedAt: now, readyAt: now + duration, duration, rainWatered, watered: irrigated || rainWatered, yield: plot.yield })
    noteSprinklerWatering(plot, irrigated)
  } else {
    plot.crop = null; plot.residue = 'spent'; plot.maturedAt = 0
  }
  return { crop, amount }
}
export function settle(farm: Farm, now: number): number {
  let stolen = 0
  for (let index = 0; index < farm.unlocked; index++) {
    const plot = farm.plots[index]!
    advance(plot, index, now, farm)
    if (plot.crop && plot.residue === 'none' && plot.maturedAt && now >= plot.maturedAt + 90000 && !plot.checked) {
      plot.checked = true
      if (!farm.dog && (Math.floor(plot.plantedAt / 1000) + index) % 3 === 0) { plot.stolen = true; stolen++ }
    }
  }
  dailyFor(farm, now); weeklyFor(farm, now)
  settleWorkshop(farm, now)
  if (farm.weeklyBoard.week < weekKey(now)) farm.weeklyBoard = newWeeklyBoard(now)
  farm.lastSeen = Math.max(farm.lastSeen, now)
  return stolen
}
export function helpNeighbor(farm: Farm, neighbor: Neighbor, index: number, now: number): string | null {
  const plot = neighborPlots(neighbor, now)[index]
  if (!plot) return '请选择一块菜地。'
  if (farm.helps[plot.key] === plot.cycle) return '这轮已经帮忙照料过了。'
  if (now >= plot.readyAt) return '作物已经成熟，暂时不用照料。'
  farm.helps[plot.key] = plot.cycle; farm.xp += 3; farm.coins += 3; recordActivity(farm, 'help', 1, now)
  return null
}
export function claimDaily(farm: Farm, now: number): string | null {
  const daily = dailyFor(farm, now)
  if (daily.claimed) return '今日心愿已经领取。'
  if (!dailyComplete(farm)) return '完成今日的三个小心愿，再来领取吧。'
  daily.claimed = true; farm.coins += 40; farm.fertilizer += 2; farm.xp += 20; return null
}
export function buySeeds(farm: Farm, crop: CropId, quantity: number): string | null {
  const item = cropFor(crop)
  if (!Number.isSafeInteger(quantity) || quantity < 1 || quantity > 20) return '请选择有效数量。'
  if (!cropUnlock(farm, crop).unlocked) return `${item.name}：${cropUnlock(farm, crop).label}后解锁。`
  const price = item.seed * quantity
  if (farm.coins < price) return '金币不足，可以出售收成或完成订单。'
  farm.coins -= price; farm.seeds[crop] += quantity
  return null
}
export function sell(farm: Farm, crop: CropId, now: number = farm.lastSeen): number {
  dailyFor(farm, now)
  const amount = farm.inventory[crop]; const coins = Math.round(amount * cropSellPrice(farm, crop))
  farm.coins += coins; farm.inventory[crop] = 0
  return coins
}
export function submitOrder(farm: Farm, now: number = farm.lastSeen): string | null {
  const order = ORDERS[farm.orders]
  if (!order) return '本季订单已全部完成。'
  if (farm.inventory[order.crop] < order.amount) return `还需要 ${order.amount - farm.inventory[order.crop]} 份${cropFor(order.crop).name}。`
  farm.inventory[order.crop] -= order.amount; farm.coins += order.amount * cropFor(order.crop).price + order.bonus; farm.xp += 60; farm.orders++
  farm.completed = farm.orders >= ORDER_COUNT
  recordActivity(farm, 'deliver', 1, now)
  return null
}
export function unlockLevel(farm: Farm): number { return 1 + Math.floor(farm.unlocked / REGION_SIZE) }
export function unlockCost(farm: Farm): number { return expansionPrice(farm.unlocked) }
export function unlockPlot(farm: Farm, slot: number = frontierPlots(farm.landSlots)[0]!): string | null {
  if (farm.unlocked >= MAX_PLOTS) return '所有土地都已开垦。'
  if (!Number.isInteger(slot) || !frontierPlots(farm.landSlots).includes(slot)) return '请选择紧邻农田的待开垦土地。'
  const level = unlockLevel(farm)
  if (levelFor(farm.xp) < level) return `农场 ${level} 级可继续开垦。`
  const price = unlockCost(farm)
  if (farm.coins < price) return `开垦需要 ${price} 金币。`
  farm.coins -= price; farm.landSlots.push(slot); farm.unlocked++
  const milestone = reachedEstateMilestone(farm.unlocked)
  if (milestone) { farm.coins += milestone.coins; farm.seeds.carrot += milestone.seeds; farm.seeds.sunflower += milestone.seeds; farm.xp += milestone.plots * 2 }
  return null
}
export function buyDog(farm: Farm): string | null {
  if (farm.dog) return '看门狗已经在守护农场。'
  if (farm.coins < 400) return '领养看门狗需要 400 金币。'
  farm.coins -= 400; farm.dog = true; return null
}
export function neighborPlots(neighbor: Neighbor, now: number): { crop: CropId; readyAt: number; cycle: number; key: string }[] {
  const neighborIndex = NEIGHBORS.findIndex(item => item.id === neighbor.id)
  if (neighborIndex < 0) return []
  return Array.from({ length: 6 }, (_, index) => {
    const offset = neighborIndex * 51000 + index * 37000
    const cycle = Math.floor((now + offset) / 240000)
    return { crop: CROPS.slice(0, 12)[(index + neighborIndex) % 12]!.id, readyAt: cycle * 240000 - offset + 65000, cycle, key: `${neighbor.id}-${index}` }
  })
}
export function steal(farm: Farm, neighbor: Neighbor, index: number, now: number): { error: string } | { crop: CropId; caught: boolean } {
  const plot = neighborPlots(neighbor, now)[index]
  if (!plot) return { error: '请选择一块菜地。' }
  if (now < plot.readyAt) return { error: '邻居的作物还没有成熟。' }
  if (farm.neighbors[plot.key] === plot.cycle) return { error: '这块地已经摘过，给邻居留一些吧。' }
  farm.neighbors[plot.key] = plot.cycle
  const caught = neighbor.dog && (plot.cycle + index) % 3 === 0
  if (!caught) { farm.inventory[plot.crop]++; farm.steals++; farm.xp += 4 }
  return { crop: plot.crop, caught }
}
export function restoreFarm(raw: string, now: number): Farm | null {
  try {
    const data: unknown = JSON.parse(raw)
    if (!data || typeof data !== 'object') return null
    const s = data as Farm
    const savedVersion = (data as { version: number }).version
    const legacy = savedVersion === 1
    const int = (v: unknown, max: number) => typeof v === 'number' && Number.isSafeInteger(v) && v >= 0 && v <= max
    if (s.weatherSince === undefined) s.weatherSince = now
    if (!int(s.weatherSince, now + 60000) || s.weatherSince < s.createdAt) return null
    if ((!int(savedVersion, 12) || savedVersion < 1) || typeof s.id !== 'string' || !int(s.createdAt, now + 60000) || !int(s.lastSeen, now + 60000) || !int(s.coins, 1e9) || !int(s.xp, 1e8) || !int(s.unlocked, savedVersion >= 8 ? MAX_PLOTS : savedVersion >= 5 ? LEGACY_MAX_PLOTS : savedVersion >= 3 ? 48 : 12) || s.unlocked < 6 || !int(s.orders, ORDER_COUNT) || !int(s.harvested, 1e7) || !int(s.steals, 1e7) || !int(s.tended, 1e7) || typeof s.dog !== 'boolean' || !s.seeds || !s.inventory || !s.neighbors || typeof s.neighbors !== 'object' || Array.isArray(s.neighbors)) return null
    if (savedVersion < 5) for (const c of CROPS.filter(c => c.category === 'flower')) {
      s.seeds[c.id] ??= 0; s.inventory[c.id] ??= 0
      if (s.collection) s.collection[c.id] ??= 0
      if (s.collectionClaims) s.collectionClaims[c.id] ??= 0
    }
    for (const addition of CROP_CATALOG_ADDITIONS) if (savedVersion < addition.version) for (const id of addition.ids) {
      s.seeds[id] ??= 0; s.inventory[id] ??= 0
      if (s.collection) s.collection[id] ??= 0
      if (s.collectionClaims) s.collectionClaims[id] ??= 0
    }
    for (const c of CROPS) if (!int(s.seeds[c.id], 1e7) || !int(s.inventory[c.id], 1e7)) return null
    if (!Array.isArray(s.plots) || s.plots.length !== (savedVersion >= 8 ? MAX_PLOTS : savedVersion >= 5 ? LEGACY_MAX_PLOTS : savedVersion >= 3 ? 48 : 12)) return null
    for (const p of s.plots) {
      if (p && p.rainWatered === undefined) p.rainWatered = false
      if (!p || typeof p.rainWatered !== 'boolean' || (p.rainWatered && !p.watered)) return null
      if (!p || (p.crop !== null && !CROPS.some(c => c.id === p.crop)) || !int(p.plantedAt, now + 60000) || !int(p.readyAt, now + 86400000) || !int(p.yield, savedVersion >= 4 ? 48 : 8) || p.yield < 2 || (p.crop && p.readyAt < p.plantedAt) || ['watered', 'tended', 'stolen', 'checked'].some(k => typeof p[k as keyof Plot] !== 'boolean')) return null
    }
    if (Object.keys(s.neighbors).some(key => !/^(xiaoman|ashu|youzi)-[0-5]$/.test(key) || !int(s.neighbors[key], 1e9))) return null
    if (legacy) {
      s.fertilizer = 5; s.helps = {}; s.daily = newDaily(now, levelFor(s.xp))
      s.plots = s.plots.map(p => {
        const duration = p.crop ? Math.max(1, p.readyAt - p.plantedAt) : 0
        // Preserve already accrued legacy growth and avoid introducing new care retroactively.
        return { ...emptyPlot(), ...p, duration, progress: Math.min(duration, Math.max(0, now - p.plantedAt)), simulatedAt: now, maturedAt: p.crop && now >= p.readyAt ? p.readyAt : 0, watered: true, weeded: true, tended: true }
      })
    }
    if (!int(s.fertilizer, 1e7) || !s.helps || typeof s.helps !== 'object' || Array.isArray(s.helps) || Object.keys(s.helps).some(key => !/^(xiaoman|ashu|youzi)-[0-5]$/.test(key) || !int(s.helps[key], 1e9))) return null
    if (!s.daily || !int(s.daily.day, dayKey(now) + 1) || !int(s.daily.water, 1e7) || !int(s.daily.harvest, 1e7) || !int(s.daily.help, 1e7) || typeof s.daily.claimed !== 'boolean') return null
    for (const p of s.plots) {
      if (!int(p.duration, 86400000) || typeof p.progress !== 'number' || !Number.isFinite(p.progress) || p.progress < 0 || p.progress > p.duration || !int(p.simulatedAt, now + 60000) || !int(p.maturedAt, now + 60000) || !int(p.landLevel, 3) || p.landLevel < 1 || !int(p.season, 3) || p.season < 1 || !['none', 'spent', 'dead'].includes(p.residue) || typeof p.weeded !== 'boolean' || typeof p.fertilized !== 'boolean' || (p.crop && p.duration <= 0)) return null
    }
    if (savedVersion < 3) {
      s.products = productStock(); s.jobs = []; s.marketRound = 0
      s.collection = stock(); s.collectionClaims = stock()
      s.irrigation = Array.from({ length: 4 }, () => false); s.decorations = { flowerbeds: false, gazebo: false }
    }
    if (savedVersion < 5) {
      s.plots.push(...Array.from({ length: LEGACY_MAX_PLOTS - s.plots.length }, () => emptyPlot()))
      if (s.products) s.products.bouquet ??= 0
    }
    if (savedVersion < 7) s.landSlots = initialLandSlots(s.unlocked)
    if (!Array.isArray(s.landSlots) || s.landSlots.length !== s.unlocked || s.landSlots.some(slot => !int(slot, (savedVersion >= 8 ? MAX_PLOTS : LEGACY_MAX_PLOTS) - 1)) || new Set(s.landSlots).size !== s.unlocked) return null
    if (s.landSlots.slice(0, 6).some((slot, index) => slot !== index)) return null
    for (let i = 6; i < s.landSlots.length; i++) if (!frontierPlots(s.landSlots.slice(0, i)).includes(s.landSlots[i]!)) return null
    if (savedVersion < 6) s.buildings = initialBuildings()
    if (!s.buildings || typeof s.buildings !== 'object' || Array.isArray(s.buildings)) return null
    // In older saves only the purchase flag existed. Stage 1 does not grant ownership.
    const legacyGazebo = s.buildings.gazebo === undefined
    if (legacyGazebo) s.buildings.gazebo = 1
    if (BUILDINGS.some(b => !int(s.buildings[b.id], 3) || s.buildings[b.id] < 1)) return null
    for (const c of CROPS) if (!s.collection || !s.collectionClaims || !int(s.collection[c.id], 1e8) || !int(s.collectionClaims[c.id], 3)) return null
    if (!s.products || RECIPES.some(r => !int(s.products[r.id], 1e7)) || !int(s.marketRound, 1e7) || !Array.isArray(s.jobs) || s.jobs.length > workshopCapacity(s) || s.jobs.some(j => !j || !RECIPES.some(r => r.id === j.product) || !int(j.readyAt, now + 86400000)) || s.jobs.some((j, i) => i > 0 && j.readyAt < s.jobs[i - 1]!.readyAt)) return null
    if (!Array.isArray(s.irrigation) || s.irrigation.length !== (savedVersion >= 8 ? REGIONS.length : savedVersion >= 5 ? 12 : 4) || s.irrigation.some(v => typeof v !== 'boolean') || !s.decorations || typeof s.decorations.flowerbeds !== 'boolean' || typeof s.decorations.gazebo !== 'boolean') return null
    if (savedVersion < 4) {
      s.plots.forEach(p => { p.plan = 'quick' })
      const oldDaily = s.daily
      s.daily = { ...newDaily(s.lastSeen, levelFor(s.xp)), water: oldDaily.water, harvest: oldDaily.harvest, help: oldDaily.help, claimed: oldDaily.claimed }
      s.weekly = newWeekly(now, levelFor(s.xp)); s.weeklyBadges = 0
    }
    for (const p of s.plots) {
      if (!p.crop || p.plan !== 'quick' || p.maturedAt || p.progress >= p.duration) continue
      const progress = p.progress / Math.max(1, p.duration), duration = Math.round(plantingDuration(p.crop, 'steady') * (1 - (p.landLevel - 1) * .12))
      p.plan = 'steady'; p.duration = duration; p.progress = Math.round(duration * progress)
      p.readyAt = Math.round(p.simulatedAt + duration - p.progress)
    }
    if (!int(s.daily.tier, 5) || s.daily.tier < 1 || !int(s.daily.care, 1e7) || !int(s.daily.produce, 1e7) || !int(s.daily.deliver, 1e7) || !s.weekly || !int(s.weekly.week, weekKey(now) + 1) || !int(s.weekly.score, 1e8) || !int(s.weekly.claimed, 3) || !CROPS.some(c => c.id === s.weekly.crop) || !int(s.weeklyBadges, 7)) return null
    if (s.weeklyBoard === undefined) s.weeklyBoard = newWeeklyBoard(now)
    const board = s.weeklyBoard
    const activities = Object.keys(BOARD_POINTS) as Activity[]
    if (!board || !int(board.week, weekKey(now) + 1) || !int(board.score, 1190) || !Array.isArray(board.days) || board.days.length !== 7 || board.days.some(counts => !counts || activities.some(key => !int(counts[key], BOARD_DAILY_LIMIT)))) return null
    if (board.score !== board.days.reduce((sum, counts) => sum + activities.reduce((points, key) => points + counts[key] * BOARD_POINTS[key], 0), 0)) return null
    if (board.week < weekKey(now)) s.weeklyBoard = newWeeklyBoard(now)
    if (s.plots.some(p => !PLANTING_PLANS.includes(p.plan))) return null
    if (savedVersion < 8) {
      s.plots.push(...Array.from({ length: MAX_PLOTS - s.plots.length }, () => emptyPlot()))
      s.irrigation.push(...Array.from({ length: REGIONS.length - s.irrigation.length }, () => false))
    }
    if (s.buildStock === undefined) s.buildStock = grandfatherBuildKit()
    else if (!validBuildStock(s.buildStock)) return null
    if (s.legacyBuildStock !== undefined && (savedVersion < 11 || !validLegacyBuildStock(s.legacyBuildStock))) return null
    let relocatedHeads = false
    if (savedVersion >= 11) {
      const raw: unknown = s.layout
      if (validLayout(raw, s.landSlots)) s.layout = raw
      else {
        // Only v11 accepted one sprinkler stacked on each bed. v12 rejects every overlap.
        if (savedVersion !== 11 || !validLayout(raw, s.landSlots, true)) return null
        const old = raw.filter(i => i.kind === 'sprinkler')
        if (old.length > s.irrigation.filter(Boolean).length) s.legacyBuildStock = { ...s.legacyBuildStock, sprinkler: Math.max(old.length, s.legacyBuildStock?.sprinkler ?? 0) }
        s.layout = detachLegacySprinklers(raw,s)
        relocatedHeads = true
      }
      // Grandfather actual pavilions from the old free-placement editor (including stored copies).
      if (legacyGazebo && (s.legacyBuildStock?.gazebo || s.layout.some(i => i.kind === 'gazebo'))) s.decorations.gazebo = true
      const placed = new Set(s.layout.map(i => i.id))
      if (s.landSlots.some((slot,n) => !placed.has(`plot:${slot}`) && (s.plots[n]!.crop || s.plots[n]!.residue !== 'none'))) return null
    } else if (s.layout !== undefined) return null
    if (!s.decorations.gazebo && s.buildings.gazebo > 1) return null
    s.version = savedVersion >= 11 ? 12 : 10
    if (s.helper === undefined) s.helper = null
    if (s.helper !== null && !validHelperJob(s.helper, s.landSlots, now, CROPS.map(c => c.id))) return null
    // Retired materials become game coins once; new saves no longer carry a daily ledger.
    const old = s as unknown as { construction?: { materials?: number } }
    if (savedVersion < 8 && old.construction && Number.isSafeInteger(old.construction.materials) && old.construction.materials! > 0 && old.construction.materials! <= 1e7) s.coins = Math.min(1e9, s.coins + old.construction.materials! * 60)
    delete old.construction
    if (relocatedHeads) applyIrrigation(s, now)
    s.completed = s.orders === ORDER_COUNT
    return s
  } catch { return null }
}


export const RECIPES = [
  { id: 'flour', name: '石磨面粉', station: '风车磨坊', level: 2, seconds: 45, price: 72, color: '#d9c18c', ingredients: { wheat: 3 } },
  { id: 'popcorn', name: '焦糖爆米花', station: '谷物厨房', level: 2, seconds: 60, price: 96, color: '#e8bb56', ingredients: { corn: 3 } },
  { id: 'jam', name: '田园果酱', station: '果酱工坊', level: 4, seconds: 90, price: 300, color: '#c96d78', ingredients: { strawberry: 4, tomato: 2 } },
  { id: 'bouquet', name: '晨光花束', station: '花艺小屋', level: 4, seconds: 180, price: 480, color: '#ce8ca0', ingredients: { rose: 2, tulip: 3 } },
  { id: 'soup', name: '暖心南瓜汤', station: '田园厨房', level: 3, seconds: 75, price: 200, color: '#d39555', ingredients: { pumpkin: 4, carrot: 2 } },
] as const
export type ProductId = typeof RECIPES[number]['id']
export function recipeFor(id: ProductId) { return RECIPES.find(r => r.id === id)! }
function productStock(): Record<ProductId, number> { return Object.fromEntries(RECIPES.map(r => [r.id, 0])) as Record<ProductId, number> }
export function startProduction(farm: Farm, product: ProductId, now: number): string | null {
  const recipe = recipeFor(product)
  if (!recipe) return '请选择有效配方。'
  settleWorkshop(farm, now)
  if (levelFor(farm.xp) < recipe.level) return `农场 ${recipe.level} 级解锁。`
  if (farm.jobs.length >= workshopCapacity(farm)) return '工坊排满了，等一份做好再来吧。'
  for (const [id, amount] of Object.entries(recipe.ingredients)) if (farm.inventory[id as CropId] < amount) return `${cropFor(id as CropId).name}还需要 ${amount - farm.inventory[id as CropId]} 份。`
  for (const [id, amount] of Object.entries(recipe.ingredients)) farm.inventory[id as CropId] -= amount
  farm.jobs.push({ product, readyAt: Math.max(now, farm.jobs.at(-1)?.readyAt ?? 0) + productionSeconds(farm, product) * 1000 })
  return null
}
export function settleWorkshop(farm: Farm, now: number): number {
  let finished = 0
  while (farm.jobs[0] && farm.jobs[0].readyAt <= now) {
    const job = farm.jobs.shift()!
    farm.products[job.product]++; farm.xp += 8; recordActivity(farm, 'produce', 1, job.readyAt); finished++
  }
  return finished
}
export function sellProduct(farm: Farm, product: ProductId): number {
  const coins = farm.products[product] * recipeFor(product).price
  farm.products[product] = 0; farm.coins += coins; return coins
}
export interface MarketOrder { name: string; crop?: CropId; product?: ProductId; amount: number; coins: number; xp: number }
function hash(value: string): number { let n = 2166136261; for (const c of value) n = Math.imul(n ^ c.charCodeAt(0), 16777619); return n >>> 0 }
export function marketOrder(farm: Farm): MarketOrder {
  // Round-derived contracts survive reloads. Requirements only use crops unlocked by progression.
  const level = Math.min(5, 1 + Math.floor(farm.marketRound / 4))
  const crops = CROPS.slice(0, 12).filter(c => c.level <= level), recipes = RECIPES.filter(r => r.level <= level)
  const roll = hash(`${farm.id}:${farm.marketRound}`)
  if (recipes.length && farm.marketRound % 3 === 2) {
    const recipe = recipes[roll % recipes.length]!, amount = 1 + Math.floor(farm.marketRound / 12) % 3
    return { name: ['小镇烘焙店', '周末野餐会', '溪边咖啡馆'][roll % 3]!, product: recipe.id, amount, coins: Math.round(recipe.price * amount * 1.35), xp: 30 }
  }
  const crop = crops[roll % crops.length]!, amount = 5 + (roll % 4) + Math.min(12, Math.floor(farm.marketRound / 4))
  return { name: ['晨光集市', '邻里的分享篮', '小镇餐馆'][roll % 3]!, crop: crop.id, amount, coins: Math.round(crop.price * amount * 1.4), xp: 25 }
}
export function deliverMarketOrder(farm: Farm, now: number = farm.lastSeen): string | null {
  const order = marketOrder(farm), stock = order.crop ? farm.inventory[order.crop] : farm.products[order.product!]
  if (stock < order.amount) return '仓库里的货物还不够，种一些或去工坊制作吧。'
  if (order.crop) farm.inventory[order.crop] -= order.amount; else farm.products[order.product!] -= order.amount
  farm.coins += order.coins; farm.xp += order.xp; farm.marketRound++; recordActivity(farm, 'deliver', 1, now); return null
}
export const MASTERY_TARGETS = [20, 60, 150] as const
export function claimMastery(farm: Farm, crop: CropId): string | null {
  const claimed = farm.collectionClaims[crop], target = MASTERY_TARGETS[claimed]
  if (!target) return '这项种植收藏已经全部完成。'
  if (farm.collection[crop] < target) return `再亲手收获 ${target - farm.collection[crop]} 份${cropFor(crop).name}。`
  farm.collectionClaims[crop]++; farm.coins += 50 * (claimed + 1); farm.fertilizer += 2; farm.seeds[crop] += 2; return null
}
/** Water newly reached growing crops without retroactive growth, repeat care XP or extra yield. */
export function applyIrrigation(farm: Farm, now: number) {
  const heads = fieldHeads(farm.layout)
  if (!heads.length) return
  const covered = new Set(fieldBeds(farm.landSlots, farm.layout).filter(b => heads.some(h => reaches(h,b))).map(b => Number(b.id.slice(5))))
  farm.landSlots.forEach((slot, i) => {
    const p = farm.plots[i]!
    if (covered.has(slot) && p.crop && !p.watered && !p.maturedAt && p.residue === 'none') {
      advance(p, i, now, farm)
      if (!p.maturedAt && !p.watered) { p.watered = true; noteSprinklerWatering(p) }
    }
  })
}
export function irrigationCost(region: number): number { return 300 + region * 180 }
export function buyIrrigation(farm: Farm, region: number, now: number): string | null {
  if (!Number.isInteger(region) || region < 0 || region >= REGIONS.length) return '请选择一片农田。'
  if (farm.irrigation[region]) return '这台喷灌设备已经购入了。'
  if (farm.unlocked <= region * REGION_SIZE) return '请先开垦这片农田。'
  if (levelFor(farm.xp) < 3) return '农场 3 级解锁喷灌。'
  const cost = irrigationCost(region)
  if (farm.coins < cost) return `购入喷灌器需要 ${cost} 金币。`
  // Old free-placement saves can own extra units, including ones in storage.
  const owned = villageStock(farm,'sprinkler',farm.layout?.filter(i => i.kind === 'sprinkler').length ?? 0).owned
  const paid = farm.irrigation.filter(Boolean).length
  if (owned >= MAX_ITEMS) return '喷灌设备已达库存上限。'
  settle(farm, now)
  farm.coins -= cost; farm.irrigation[region] = true
  if (owned > paid) farm.legacyBuildStock = { ...farm.legacyBuildStock, sprinkler: owned + 1 }
  return null
}
export const DECORATIONS = [
  { id: 'flowerbeds', name: '花径与蜂箱', description: '给田间小路添上花色', level: 2, cost: 250 },
  { id: 'gazebo', name: '溪畔休憩亭', description: '在溪边留一处歇脚的地方', level: 4, cost: 650 },
] as const
export function buyDecoration(farm: Farm, id: typeof DECORATIONS[number]['id']): string | null {
  const item = DECORATIONS.find(d => d.id === id)
  if (!item || farm.decorations[id]) return '这项装饰已经建好了。'
  if (levelFor(farm.xp) < item.level) return `农场 ${item.level} 级解锁。`
  if (farm.coins < item.cost) return `建造需要 ${item.cost} 金币。`
  farm.coins -= item.cost; farm.decorations[id] = true; return null
}


export type BuildingId = 'house' | 'workshop' | 'windmill' | 'pond' | 'garden' | 'gazebo'
export type BuildingLevels = Record<BuildingId, number>
export const BUILDINGS = [
  { id: 'house', name: '田园小屋', icon: 'home', color: '#b98a66', stages: ['晨光小屋', '花廊小院', '温室庄园'], costs: [600, 180000], levels: [3, 7], features: ['增建门廊、窗台花箱与庭院围栏', '增建玻璃花房、长椅与攀花架'] },
  { id: 'workshop', name: '加工工坊', icon: 'cube', color: '#9ba575', stages: ['小镇作坊', '扩建工坊', '丰收工场'], costs: [900, 280000], levels: [4, 8], features: ['增建仓棚与货架，加工队列增至 4 格', '增建侧屋与工作台，加工队列增至 5 格'] },
  { id: 'windmill', name: '风车磨坊', icon: 'cog', color: '#bf9d64', stages: ['乡间风车', '木台磨坊', '丰收磨坊'], costs: [1200, 360000], levels: [5, 9], features: ['加建环形木台，面粉与爆米花加工快 10%', '加建粮仓与布帆，面粉与爆米花加工快 20%'] },
  { id: 'pond', name: '荷塘水景', icon: 'droplet', color: '#83aaa1', stages: ['林间小池', '石岸荷塘', '小桥流水'], costs: [450, 120000], levels: [3, 6], features: ['修整石岸、栽种荷花与芦苇', '添置木桥、桥栏与池边灯笼'] },
  { id: 'garden', name: '果树花园', icon: 'leaf', color: '#96ae77', stages: ['乡间绿地', '繁花庭园', '四季果园'], costs: [350, 100000], levels: [2, 6], features: ['种下花篱与开花树，添置园艺长椅', '增种果树、花架与沿路灯饰'] },
  { id: 'gazebo', name: '溪畔休憩亭', icon: 'home', color: '#709889', stages: ['溪畔木亭', '花廊凉亭', '流萤灯亭'], costs: [1800, 12000], levels: [6, 8], features: ['入口添上攀花木架，两侧铺开花槽', '青瓦屋顶加上小重檐，檐下挂起四盏暖灯'] },
] as const
export function initialBuildings(): BuildingLevels { return { house: 1, workshop: 1, windmill: 1, pond: 1, garden: 1, gazebo: 1 } }
export function nextBuildingUpgrade(farm: Farm, id: BuildingId) {
  const item = BUILDINGS.find(b => b.id === id)
  if (!item || (id === 'gazebo' && !farm.decorations.gazebo)) return null
  const stage = farm.buildings[id]
  if (stage >= 3) return null
  return { name: item.stages[stage]!, cost: item.costs[stage - 1]!, level: item.levels[stage - 1]!, feature: item.features[stage - 1]! }
}
export function upgradeBuilding(farm: Farm, id: BuildingId): string | null {
  if (id === 'gazebo' && !farm.decorations.gazebo) return '请先在设施中建造凉亭。'
  const next = nextBuildingUpgrade(farm, id)
  if (!next) return '这项建设已经完成。'
  if (levelFor(farm.xp) < next.level) return `农场 ${next.level} 级可进行这项建设。`
  if (farm.coins < next.cost) return `建设需要 ${next.cost} 金币。`
  farm.coins -= next.cost; farm.buildings[id]++
  return null
}
export function workshopCapacity(farm: Farm): number { return 2 + farm.buildings.workshop }
export function productionSeconds(farm: Farm, product: ProductId): number {
  const factor = product === 'flour' || product === 'popcorn' ? 1 - (farm.buildings.windmill - 1) * .1 : 1
  return Math.round(recipeFor(product).seconds * factor * 10) / 10
}
