// Local practice rules only. Scores from this engine are never a billing authority.
export const WORLD = {
  width: 960,
  height: 600,
  originX: 480,
  originY: 132,
  restLength: 30,
}

import { LEVELS, earnsUpgrade } from './levels'
export { LEVELS, earnsUpgrade } from './levels'

export const UPGRADE_KINDS = ['winch', 'clock', 'assay'] as const
export type Upgrade = (typeof UPGRADE_KINDS)[number]
export type Equipment = Record<Upgrade, number>

export type MineCondition =
  | 'stable'
  | 'crystal'
  | 'dense'
  | 'loose'
  | 'rush'
  | 'volatile'

export type OreKind =
  | 'token'
  | 'large'
  | 'giant'
  | 'gem'
  | 'smallRock'
  | 'rock'
  | 'boulder'
  | 'bag'
  | 'barrel'
  | 'mole'
  | 'moleGem'

export type GameStatus =
  | 'ready'
  | 'playing'
  | 'paused'
  | 'won'
  | 'lost'
  | 'complete'

export type ShopItemId =
  | 'dynamite'
  | 'tonic'
  | 'freeze'
  | 'laser'
  | 'polish'
  | 'clover'
  | 'rockBook'

export interface ShopItem {
  id: ShopItemId
  kind: 'consumable' | 'buff'
  cost: number
  max?: number
}

export const SHOP_ITEM_IDS: ShopItemId[] = [
  'dynamite',
  'tonic',
  'freeze',
  'laser',
  'polish',
  'clover',
  'rockBook',
]

export const SHOP_ITEMS: Record<ShopItemId, ShopItem> = {
  dynamite: { id: 'dynamite', kind: 'consumable', cost: 80, max: 6 },
  tonic: { id: 'tonic', kind: 'consumable', cost: 110, max: 4 },
  freeze: { id: 'freeze', kind: 'consumable', cost: 120, max: 4 },
  laser: { id: 'laser', kind: 'buff', cost: 140 },
  polish: { id: 'polish', kind: 'buff', cost: 150 },
  clover: { id: 'clover', kind: 'buff', cost: 130 },
  rockBook: { id: 'rockBook', kind: 'buff', cost: 115 },
}

export interface MinerBuffs {
  laser: boolean
  polish: boolean
  clover: boolean
  rockBook: boolean
}

export interface MinerLoadout {
  coins: number
  bombs: number
  tonics: number
  freezes: number
  buffs: MinerBuffs
}

export interface MinerEffect {
  id: number
  kind: 'explosion' | 'pickup' | 'combo' | 'bag' | 'buff' | 'spark'
  x: number
  y: number
  text?: string
  value?: number
  color?: string
  age: number
  duration: number
}

export interface Ore {
  id: number
  kind: OreKind
  x: number
  y: number
  radius: number
  value: number
  weight: number
  collected: boolean
  lucky?: boolean
  vx?: number
  minX?: number
  maxX?: number
}

export interface GameState {
  status: GameStatus
  seed: number
  level: number
  equipment: Equipment
  condition: MineCondition
  gems: number
  score: number
  total: number
  remaining: number
  coins: number
  earnedCoins: number
  bombs: number
  tonics: number
  freezes: number
  buffs: MinerBuffs
  nextBuffs: MinerBuffs
  tonicRemaining: number
  freezeRemaining: number
  combo: number
  maxCombo: number
  goalReached: boolean
  allCleared: boolean
  shopOffers: ShopItemId[]
  shopPrices: Record<ShopItemId, number>
  purchasedInShop: ShopItemId[]
  entrySnapshot: MinerLoadout
  swingPhase: number
  angle: number
  direction: number
  length: number
  hook: 'swinging' | 'extending' | 'retracting'
  grabbed: Ore | null
  hitStop: number
  strain: number
  thrownBomb: { progress: number; x: number; y: number } | null
  moleLanes: number[]
  goalBannerAge: number
  ores: Ore[]
  feedback: { value: number; x: number; y: number; age: number } | null
  effects: MinerEffect[]
  nextEffectId: number
  shake: number
  lastEvent: { type: string; detail?: string; value?: number } | null
}

function randomSource(seed: number) {
  let n = seed >>> 0
  return () => {
    n += 0x6d2b79f5
    let t = Math.imul(n ^ (n >>> 15), 1 | n)
    t ^= t + Math.imul(t ^ (t >>> 7), 61 | t)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

function emptyBuffs(): MinerBuffs {
  return { laser: false, polish: false, clover: false, rockBook: false }
}

function defaultShopPrices(): Record<ShopItemId, number> {
  return {
    dynamite: SHOP_ITEMS.dynamite.cost,
    tonic: SHOP_ITEMS.tonic.cost,
    freeze: SHOP_ITEMS.freeze.cost,
    laser: SHOP_ITEMS.laser.cost,
    polish: SHOP_ITEMS.polish.cost,
    clover: SHOP_ITEMS.clover.cost,
    rockBook: SHOP_ITEMS.rockBook.cost,
  }
}

function normalizeLoadout(loadout?: Partial<MinerLoadout>): MinerLoadout {
  return {
    coins: Math.max(0, Math.trunc(loadout?.coins ?? 0) || 0),
    bombs: Math.max(0, Math.min(6, Math.trunc(loadout?.bombs ?? 2))),
    tonics: Math.max(0, Math.min(4, Math.trunc(loadout?.tonics ?? 0) || 0)),
    freezes: Math.max(0, Math.min(4, Math.trunc(loadout?.freezes ?? 0) || 0)),
    buffs: {
      laser: Boolean(loadout?.buffs?.laser),
      polish: Boolean(loadout?.buffs?.polish),
      clover: Boolean(loadout?.buffs?.clover),
      rockBook: Boolean(loadout?.buffs?.rockBook),
    },
  }
}

const BASE_STATS: Record<
  OreKind,
  { radius: number; value: number; weight: number }
> = {
  token: { radius: 15, value: 80, weight: 0.85 },
  large: { radius: 25, value: 220, weight: 2.1 },
  giant: { radius: 37, value: 520, weight: 4.4 },
  gem: { radius: 14, value: 600, weight: 0.65 },
  smallRock: { radius: 17, value: 15, weight: 2.2 },
  rock: { radius: 28, value: 25, weight: 3.9 },
  boulder: { radius: 35, value: 45, weight: 5.2 },
  bag: { radius: 21, value: 160, weight: 1.15 },
  barrel: { radius: 22, value: 0, weight: 1 },
  mole: { radius: 21, value: 180, weight: 1.0 },
  moleGem: { radius: 22, value: 640, weight: 1.1 },
}

const MAX_SWING_ANGLE = 1.18
const INITIAL_SWING_PHASE = Math.asin(-0.6 / MAX_SWING_ANGLE)

function isRockKind(kind: OreKind): boolean {
  return kind === 'smallRock' || kind === 'rock' || kind === 'boulder'
}

function computeOreStats(
  kind: OreKind,
  safeLevel: number,
  condition: MineCondition,
  gear: Equipment,
  buffs: MinerBuffs,
  random: () => number,
): { radius: number; value: number; weight: number; lucky: boolean } {
  const stats = BASE_STATS[kind]
  const luckyChance = buffs.clover ? 0.28 : 0.12
  const lucky =
    safeLevel > 0 &&
    !isRockKind(kind) &&
    kind !== 'barrel' &&
    random() < luckyChance

  let value = stats.value
  if (kind !== 'barrel') {
    const jitter = safeLevel > 0 ? 0.9 + random() * 0.2 : 1
    const isGem = kind === 'gem' || kind === 'moleGem'
    const gemBoost = isGem
      ? (1 + gear.assay * 0.2) *
        (buffs.polish ? 1.45 : 1) *
        (condition === 'crystal' ? 1.35 : 1)
      : 1
    const denseBoost =
      condition === 'dense' && (kind === 'large' || kind === 'giant') ? 1.3 : 1
    const rockBoost = isRockKind(kind) && buffs.rockBook ? 3 : 1
    const luckyBoost = lucky ? 1.7 : 1
    value = Math.round(
      stats.value * jitter * luckyBoost * gemBoost * denseBoost * rockBoost,
    )
  }

  const weight =
    stats.weight *
    (condition === 'dense' && (kind === 'large' || kind === 'giant')
      ? 1.25
      : condition === 'loose' && isRockKind(kind)
        ? 0.5
        : 1)

  return {
    radius: stats.radius,
    value,
    weight,
    lucky,
  }
}

export function createGame(
  seed: number,
  level = 0,
  carriedTotal = 0,
  equipment: Equipment = { winch: 0, clock: 0, assay: 0 },
  loadout?: Partial<MinerLoadout>,
): GameState {
  const random = randomSource(seed)
  const safeLevel = Math.max(
    0,
    Math.min(LEVELS.length - 1, Math.trunc(level) || 0),
  )
  const gear: Equipment = { winch: 0, clock: 0, assay: 0 }
  for (const kind of UPGRADE_KINDS) {
    gear[kind] = Math.max(0, Math.min(3, Math.trunc(equipment[kind]) || 0))
  }
  const initialLoadout = normalizeLoadout(loadout)
  const shaft = LEVELS[safeLevel]!

  const conditionPool: MineCondition[] =
    safeLevel < 3
      ? ['stable', 'crystal', 'dense', 'loose']
      : ['stable', 'crystal', 'dense', 'loose', 'rush', 'volatile']
  const condition: MineCondition =
    safeLevel === 0
      ? 'stable'
      : conditionPool[Math.floor(random() * conditionPool.length)]!

  const ores: Ore[] = []
  const reservedLanes: number[] = []
  const hasTopMole = safeLevel >= 2
  const hasMidMoleLane =
    safeLevel >= 5 && (shaft.layout === 'gauntlet' || safeLevel % 3 === 1)
  if (hasTopMole) reservedLanes.push(200)
  if (hasMidMoleLane) reservedLanes.push(380)

  function tryPlace(
    kind: OreKind,
    xMin: number,
    xMax: number,
    yMin: number,
    yMax: number,
    pad = 10,
    attempts = 45,
  ): Ore | null {
    const { radius, value, weight, lucky } = computeOreStats(
      kind,
      safeLevel,
      condition,
      gear,
      initialLoadout.buffs,
      random,
    )
    const minXBound = Math.max(xMin, 64 + radius)
    const maxXBound = Math.min(xMax, WORLD.width - 64 - radius)
    const minYBound = Math.max(yMin, 224 + radius)
    const maxYBound = Math.min(yMax, WORLD.height - 32 - radius)
    if (minXBound > maxXBound || minYBound > maxYBound) return null

    for (let t = 0; t < attempts; t++) {
      const x = minXBound + random() * (maxXBound - minXBound)
      const y = minYBound + random() * (maxYBound - minYBound)
      if (Math.abs(Math.atan2(x - WORLD.originX, y - WORLD.originY)) >= 1.15) {
        continue
      }
      if (reservedLanes.some((ly) => Math.abs(y - ly) < radius + 28)) {
        continue
      }
      const overlaps = ores.some(
        (o) => Math.hypot(x - o.x, y - o.y) <= radius + o.radius + pad,
      )
      if (overlaps) continue

      const placed: Ore = {
        id: ores.length,
        kind,
        x,
        y,
        radius,
        value,
        weight,
        lucky,
        collected: false,
      }
      ores.push(placed)
      return placed
    }
    return null
  }

  // Place patrolling moles first in clean horizontal corridors
  const baseSpeed = 60 + Math.min(72, shaft.chapter * 7 + (safeLevel % 10) * 1.5)
  if (hasTopMole) {
    const isGemMole =
      safeLevel >= 3 && (shaft.layout === 'crystals' || random() < 0.45)
    const kind: OreKind = isGemMole ? 'moleGem' : 'mole'
    const stats = computeOreStats(
      kind,
      safeLevel,
      condition,
      gear,
      initialLoadout.buffs,
      random,
    )
    const minX = 370
    const maxX = 590
    ores.push({
      id: ores.length,
      kind,
      radius: stats.radius,
      weight: stats.weight,
      value: Math.round(stats.value * (1 + shaft.chapter * 0.04)),
      lucky: stats.lucky,
      x: minX + random() * (maxX - minX),
      y: 200,
      vx: (random() < 0.5 ? 1 : -1) * baseSpeed,
      minX,
      maxX,
      collected: false,
    })
  }

  if (hasMidMoleLane) {
    const count = shaft.layout === 'gauntlet' ? 2 : 1
    for (let m = 0; m < count; m++) {
      const minX = count === 2 ? (m === 0 ? 180 : 515) : 200
      const maxX = count === 2 ? (m === 0 ? 445 : 780) : 760
      const kind: OreKind =
        safeLevel >= 6 && (m === 1 || random() < 0.55) ? 'moleGem' : 'mole'
      const stats = computeOreStats(
        kind,
        safeLevel,
        condition,
        gear,
        initialLoadout.buffs,
        random,
      )
      ores.push({
        id: ores.length,
        kind,
        radius: stats.radius,
        weight: stats.weight,
        value: Math.round(stats.value * (1 + shaft.chapter * 0.04)),
        lucky: stats.lucky,
        x: minX + random() * (maxX - minX),
        y: 380,
        vx: (m % 2 === 0 ? 1 : -1) * baseSpeed * (count === 2 ? 1.08 : 0.95),
        minX,
        maxX,
        collected: false,
      })
    }
  }

  // Organic non-grid layout generator based on shaft layout
  const layout = safeLevel === 0 ? 'scattered' : shaft.layout
  const rockMain: OreKind =
    safeLevel >= 8 && (layout === 'vault' || layout === 'walls' || condition === 'dense')
      ? 'boulder'
      : 'rock'

  // 1. Place strategic deep treasures (giants & gems)
  const giantCount =
    safeLevel === 0 ? 2 : layout === 'deep' || layout === 'vault' ? 3 : 2
  for (let i = 0; i < giantCount; i++) {
    tryPlace('giant', 140, 820, 420, 550, 14)
  }

  const targetGems = Math.max(
    safeLevel === 0 ? 2 : shaft.gems > 0 ? shaft.gems + 3 : 3,
    layout === 'crystals' ? 5 : 3,
  )
  let placedGems = ores.filter((o) => o.kind === 'gem' || o.kind === 'moleGem').length
  for (let i = 0; i < 14 && placedGems < targetGems; i++) {
    const yMin = layout === 'crystals' || i % 2 === 1 ? 275 : 390
    if (tryPlace('gem', 120, 840, yMin, 555, 12)) placedGems++
  }

  // 2. Place mystery bags (always 1 even on level 1!)
  const bagCount = condition === 'volatile' || safeLevel >= 14 ? 2 : 1
  for (let i = 0; i < bagCount; i++) {
    tryPlace('bag', 180, 780, 290, 480, 12)
  }

  // 3. Place layout-specific rock barriers and barrels
  if (layout === 'deep') {
    // Upper-mid arc of rocks shielding the deep treasure layer
    for (let c = 0; c < 5; c++) {
      const cx = 190 + c * 145
      tryPlace(c % 2 === 0 ? rockMain : 'smallRock', cx - 45, cx + 45, 295, 365, 10)
    }
  } else if (layout === 'walls') {
    // Twin angled stone pillars creating narrow shooting corridors
    for (let r = 0; r < 3; r++) {
      tryPlace(r === 1 ? rockMain : 'smallRock', 250, 345, 260 + r * 92, 315 + r * 92, 10)
      tryPlace(r === 1 ? rockMain : 'smallRock', 615, 710, 260 + r * 92, 315 + r * 92, 10)
    }
  } else if (layout === 'veins') {
    // Diagonal veins of gold tokens and medium gold
    for (let i = 0; i < 6; i++) {
      const vx = 180 + i * 115
      const vy = 260 + (i % 3) * 85
      tryPlace(i % 2 === 0 ? 'large' : 'token', vx - 40, vx + 40, vy - 25, vy + 35, 10)
    }
  } else if (layout === 'vault') {
    // High-value vault shielded by rocks + tactical barrels
    tryPlace(rockMain, 340, 445, 295, 365, 10)
    tryPlace(rockMain, 515, 620, 295, 365, 10)
    tryPlace('barrel', 415, 545, 285, 355, 10)
  }

  if (safeLevel >= 2) {
    const extraBarrels =
      condition === 'volatile' || layout === 'vault' ? 2 : 1
    for (let i = 0; i < extraBarrels; i++) {
      tryPlace('barrel', 170, 790, 280, 460, 14)
    }
  }

  // 4. Fill remaining mid & shallow field organically with gold sizes & rocks
  const mediumCount = 4 + (safeLevel % 2)
  for (let i = 0; i < mediumCount; i++) {
    tryPlace('large', 110, 850, 280, 500, 10)
  }

  const smallGoldCount = condition === 'rush' ? 8 : 6
  for (let i = 0; i < smallGoldCount; i++) {
    tryPlace('token', 130, 830, 235, 450, 9)
  }

  const smallRockCount = safeLevel === 0 ? 4 : 4 + Math.min(3, Math.floor(safeLevel / 15))
  for (let i = 0; i < smallRockCount; i++) {
    tryPlace('smallRock', 130, 830, 240, 440, 9)
  }

  const bigRockCount = safeLevel === 0 ? 2 : 2 + Math.min(3, Math.floor(safeLevel / 20))
  for (let i = 0; i < bigRockCount; i++) {
    tryPlace(i === 0 && safeLevel >= 10 ? rockMain : 'rock', 120, 840, 285, 480, 10)
  }

  // Guarantee crystal quota headroom
  if (shaft.gems > 0) {
    let gemCount = ores.filter(
      (o) => o.kind === 'gem' || o.kind === 'moleGem',
    ).length
    for (const o of ores) {
      if (gemCount >= shaft.gems + 2) break
      if (o.kind === 'token' || o.kind === 'smallRock') {
        const stats = computeOreStats(
          'gem',
          safeLevel,
          condition,
          gear,
          initialLoadout.buffs,
          random,
        )
        o.kind = 'gem'
        o.radius = stats.radius
        o.weight = stats.weight
        o.value = stats.value
        o.lucky = stats.lucky
        gemCount++
      }
    }
  }

  // Ensure total non-barrel field value exceeds target * valueRatio
  const available = ores.reduce(
    (sum, o) => sum + (o.kind === 'barrel' ? 0 : o.value),
    0,
  )
  const required = shaft.target * shaft.valueRatio
  if (available < required && available > 0) {
    const factor = required / available
    for (const ore of ores) {
      if (ore.kind !== 'barrel') {
        ore.value = Math.ceil(ore.value * factor)
      }
    }
  }

  const snapshot: MinerLoadout = {
    coins: initialLoadout.coins,
    bombs: initialLoadout.bombs,
    tonics: initialLoadout.tonics,
    freezes: initialLoadout.freezes,
    buffs: { ...initialLoadout.buffs },
  }

  return {
    status: 'ready',
    seed,
    level: safeLevel,
    equipment: gear,
    condition,
    score: 0,
    gems: 0,
    total: carriedTotal,
    remaining: shaft.seconds + gear.clock * 10,
    coins: snapshot.coins,
    earnedCoins: 0,
    bombs: snapshot.bombs,
    tonics: snapshot.tonics,
    freezes: snapshot.freezes,
    buffs: { ...snapshot.buffs },
    nextBuffs: emptyBuffs(),
    tonicRemaining: 0,
    freezeRemaining: 0,
    combo: 0,
    maxCombo: 0,
    goalReached: false,
    allCleared: false,
    shopOffers: [],
    shopPrices: defaultShopPrices(),
    purchasedInShop: [],
    entrySnapshot: snapshot,
    swingPhase: INITIAL_SWING_PHASE,
    angle: -0.6,
    direction: 1,
    length: WORLD.restLength,
    hook: 'swinging',
    grabbed: null,
    hitStop: 0,
    strain: 0,
    thrownBomb: null,
    moleLanes: [...reservedLanes],
    goalBannerAge: -1,
    ores,
    feedback: null,
    effects: [],
    nextEffectId: 1,
    shake: 0,
    lastEvent: null,
  }
}

export function launch(state: GameState) {
  if (state.status !== 'playing' || state.hook !== 'swinging') return false
  state.hook = 'extending'
  state.lastEvent = { type: 'launch' }
  return true
}

export function discard(state: GameState) {
  if (
    state.status !== 'playing' ||
    !state.grabbed ||
    state.bombs <= 0 ||
    state.thrownBomb
  ) {
    return false
  }
  state.bombs--
  state.combo = 0
  state.strain = 0
  state.thrownBomb = {
    progress: 0,
    x: WORLD.originX,
    y: WORLD.originY,
  }
  state.lastEvent = { type: 'discardStart' }
  return true
}

export function finishEarly(state: GameState): boolean {
  if (state.status !== 'playing' || !state.goalReached) return false
  finish(state)
  return true
}

export function activateTonic(state: GameState) {
  if (state.status !== 'playing' || state.tonics <= 0) return false
  state.tonics--
  state.tonicRemaining = Math.min(25, state.tonicRemaining + 15)
  pushEffect(state, {
    kind: 'buff',
    x: WORLD.originX,
    y: WORLD.originY + 28,
    text: 'TURBO x1.85',
    color: '#ffd55a',
    duration: 1.2,
  })
  state.lastEvent = { type: 'tonic' }
  return true
}

export function activateFreeze(state: GameState) {
  if (state.status !== 'playing' || state.freezes <= 0) return false
  state.freezes--
  state.freezeRemaining = Math.min(16, state.freezeRemaining + 8)
  pushEffect(state, {
    kind: 'buff',
    x: WORLD.originX,
    y: WORLD.originY + 28,
    text: 'TIME FREEZE 8s',
    color: '#7ef2ff',
    duration: 1.2,
  })
  state.lastEvent = { type: 'freeze' }
  return true
}

export function hookPosition(state: GameState) {
  return {
    x: WORLD.originX + Math.sin(state.angle) * state.length,
    y: WORLD.originY + Math.cos(state.angle) * state.length,
  }
}

export function predictHookTarget(state: GameState) {
  const sinA = Math.sin(state.angle)
  const cosA = Math.cos(state.angle)
  let bestDist = 720
  let hitOre: Ore | null = null

  if (sinA < -1e-5) {
    bestDist = Math.min(bestDist, (24 - WORLD.originX) / sinA)
  } else if (sinA > 1e-5) {
    bestDist = Math.min(bestDist, (WORLD.width - 24 - WORLD.originX) / sinA)
  }
  if (cosA > 1e-5) {
    bestDist = Math.min(bestDist, (WORLD.height - 24 - WORLD.originY) / cosA)
  }

  for (const ore of state.ores) {
    if (ore.collected || ore === state.grabbed) continue
    const dx = ore.x - WORLD.originX
    const dy = ore.y - WORLD.originY
    const along = dx * sinA + dy * cosA
    if (along <= WORLD.restLength) continue
    const perp = Math.abs(dx * cosA - dy * sinA)
    const hitR = ore.radius + 8
    if (perp < hitR) {
      const contact = along - Math.sqrt(Math.max(0, hitR * hitR - perp * perp))
      if (contact < bestDist) {
        bestDist = contact
        hitOre = ore
      }
    }
  }

  return {
    x: WORLD.originX + sinA * bestDist,
    y: WORLD.originY + cosA * bestDist,
    ore: hitOre,
  }
}

function pushEffect(
  state: GameState,
  partial: Omit<MinerEffect, 'id' | 'age'>,
) {
  state.effects.push({
    ...partial,
    id: state.nextEffectId++,
    age: 0,
  })
  if (state.effects.length > 20) {
    state.effects.shift()
  }
}

function buildShopOffers(
  seed: number,
  level: number,
): { offers: ShopItemId[]; prices: Record<ShopItemId, number> } {
  const rng = randomSource(seed ^ ((level + 1) * 2654435761))
  const buffs: ShopItemId[] = ['laser', 'polish', 'clover', 'rockBook']
  const consumables: ShopItemId[] = ['tonic', 'freeze']
  for (let i = buffs.length - 1; i > 0; i--) {
    const j = Math.floor(rng() * (i + 1))
    ;[buffs[i], buffs[j]] = [buffs[j]!, buffs[i]!]
  }
  const offers: ShopItemId[] = [
    'dynamite',
    consumables[Math.floor(rng() * consumables.length)]!,
    buffs[0]!,
    buffs[1]!,
    buffs[2]!,
  ]

  const prices = defaultShopPrices()
  for (const id of SHOP_ITEM_IDS) {
    const factor = 0.75 + rng() * 0.4
    prices[id] = Math.max(40, Math.round((SHOP_ITEMS[id].cost * factor) / 5) * 5)
  }
  return { offers, prices }
}

function finish(state: GameState) {
  state.remaining = Math.max(0, state.remaining)
  state.thrownBomb = null
  state.strain = 0
  const shaft = LEVELS[state.level]!
  const cleared = state.score >= shaft.target && state.gems >= shaft.gems
  if (!cleared) {
    state.status = 'lost'
    return
  }
  state.goalReached = true
  if (state.level === LEVELS.length - 1) {
    state.status = 'complete'
    return
  }
  state.status = 'won'
  if (state.earnedCoins === 0 && state.shopOffers.length === 0) {
    const surplus = Math.max(0, state.score - shaft.target)
    const earned =
      100 +
      Math.floor(surplus * 0.35) +
      shaft.chapter * 14 +
      Math.min(90, state.maxCombo * 12) +
      (state.allCleared ? 120 : 0)
    state.earnedCoins = earned
    state.coins += earned
    const built = buildShopOffers(state.seed, state.level)
    state.shopOffers = built.offers
    state.shopPrices = built.prices
  }
}

export function buyShopItem(state: GameState, itemId: ShopItemId): boolean {
  if (state.status !== 'won') return false
  const item = SHOP_ITEMS[itemId]
  if (!item) return false
  const cost = state.shopPrices?.[itemId] ?? item.cost
  if (state.coins < cost) return false
  if (item.kind === 'buff') {
    if (state.nextBuffs[itemId as keyof MinerBuffs]) return false
    state.coins -= cost
    state.nextBuffs[itemId as keyof MinerBuffs] = true
    state.purchasedInShop.push(itemId)
    state.lastEvent = { type: 'shop', detail: itemId }
    return true
  }
  if (itemId === 'dynamite') {
    if (state.bombs >= (item.max ?? 6)) return false
    state.coins -= cost
    state.bombs++
  } else if (itemId === 'tonic') {
    if (state.tonics >= (item.max ?? 4)) return false
    state.coins -= cost
    state.tonics++
  } else if (itemId === 'freeze') {
    if (state.freezes >= (item.max ?? 4)) return false
    state.coins -= cost
    state.freezes++
  }
  state.purchasedInShop.push(itemId)
  state.lastEvent = { type: 'shop', detail: itemId }
  return true
}

function detonateBarrel(state: GameState, origin: Ore, depth = 0) {
  if (origin.collected || depth > 4) return
  origin.collected = true
  state.combo = 0
  state.shake = 1
  pushEffect(state, {
    kind: 'explosion',
    x: origin.x,
    y: origin.y,
    text: 'BOOM!',
    color: '#ff6d3b',
    duration: 0.78,
  })
  const blastRadius = 128
  for (const other of state.ores) {
    if (other.collected || other === origin) continue
    if (Math.hypot(other.x - origin.x, other.y - origin.y) <= blastRadius) {
      if (other.kind === 'barrel') {
        detonateBarrel(state, other, depth + 1)
      } else {
        other.collected = true
      }
    }
  }
  state.lastEvent = { type: 'explosion' }
}

function resolveMysteryBag(state: GameState, bag: Ore): number {
  const rng = randomSource(state.seed ^ (bag.id * 97 + (state.level + 1) * 31))
  const roll = rng()
  const chapter = LEVELS[state.level]!.chapter
  let bonusPoints = 0
  let label = ''

  if (state.buffs.clover) {
    if (roll < 0.4) {
      bonusPoints = 420 + chapter * 55
      label = `+${bonusPoints} T`
    } else if (roll < 0.65) {
      state.bombs = Math.min(6, state.bombs + 1)
      bonusPoints = 150 + chapter * 20
      label = '+1 炸药'
    } else if (roll < 0.85) {
      state.tonicRemaining = Math.min(25, state.tonicRemaining + 10)
      bonusPoints = 150 + chapter * 20
      label = '涡轮 10s'
    } else {
      state.remaining += 8
      bonusPoints = 160 + chapter * 20
      label = '+8s'
    }
  } else {
    if (roll < 0.35) {
      bonusPoints = 260 + chapter * 35
      label = `+${bonusPoints} T`
    } else if (roll < 0.55) {
      state.bombs = Math.min(6, state.bombs + 1)
      bonusPoints = 100
      label = '+1 炸药'
    } else if (roll < 0.7) {
      state.tonicRemaining = Math.min(25, state.tonicRemaining + 8)
      bonusPoints = 100
      label = '涡轮 8s'
    } else if (roll < 0.85) {
      state.remaining += 6
      bonusPoints = 100
      label = '+6s'
    } else {
      bonusPoints = 100
      label = '+100 T'
    }
  }

  pushEffect(state, {
    kind: 'bag',
    x: WORLD.originX,
    y: WORLD.originY + 34,
    text: label,
    value: bonusPoints,
    color: '#ffe082',
    duration: 1.4,
  })
  state.lastEvent = { type: 'bag', detail: label, value: bonusPoints }
  return bonusPoints
}

function physics(state: GameState, dt: number) {
  if (state.feedback) {
    state.feedback.age += dt
    if (state.feedback.age > 1.3) state.feedback = null
  }
  if (state.goalBannerAge >= 0) {
    state.goalBannerAge += dt
    if (state.goalBannerAge > 2.2) state.goalBannerAge = -1
  }
  if (state.shake > 0) {
    state.shake = Math.max(0, state.shake - dt * 2.4)
  }
  for (let i = state.effects.length - 1; i >= 0; i--) {
    const fx = state.effects[i]!
    fx.age += dt
    if (fx.age >= fx.duration) state.effects.splice(i, 1)
  }
  if (state.tonicRemaining > 0) {
    state.tonicRemaining = Math.max(0, state.tonicRemaining - dt)
  }

  // Brief hit-stop freeze on hook contact for tactile impact
  if (state.hitStop > 0) {
    state.hitStop = Math.max(0, state.hitStop - dt)
    return
  }

  // Move patrolling moles unless frozen
  if (state.freezeRemaining <= 0) {
    for (const o of state.ores) {
      if (o.collected || o === state.grabbed || !o.vx) continue
      o.x += o.vx * dt
      if (o.minX !== undefined && o.x <= o.minX) {
        o.x = o.minX
        o.vx = Math.abs(o.vx)
      } else if (o.maxX !== undefined && o.x >= o.maxX) {
        o.x = o.maxX
        o.vx = -Math.abs(o.vx)
      }
    }
  }

  // Advance dynamite sliding down the cable to the grabbed ore
  if (state.thrownBomb) {
    state.thrownBomb.progress += dt / 0.16
    const tip = hookPosition(state)
    const p = Math.min(1, state.thrownBomb.progress)
    state.thrownBomb.x = WORLD.originX + (tip.x - WORLD.originX) * p
    state.thrownBomb.y = WORLD.originY + (tip.y - WORLD.originY) * p
    if (state.thrownBomb.progress >= 1) {
      if (state.grabbed) {
        state.grabbed.collected = true
        state.grabbed = null
      }
      state.thrownBomb = null
      state.strain = 0
      state.shake = Math.max(state.shake, 0.72)
      pushEffect(state, {
        kind: 'explosion',
        x: tip.x,
        y: tip.y,
        text: 'BOOM!',
        color: '#ff9b52',
        duration: 0.65,
      })
      state.lastEvent = { type: 'explosion' }
    }
    return
  }

  const shaft = LEVELS[state.level]!
  if (state.hook === 'swinging') {
    const rushSpeed = state.condition === 'rush' ? 1.08 : 1
    state.swingPhase += shaft.swingSpeed * rushSpeed * 1.15 * dt
    state.angle = Math.sin(state.swingPhase) * MAX_SWING_ANGLE
    state.direction = Math.cos(state.swingPhase) >= 0 ? 1 : -1
    state.strain = 0
    return
  }

  if (state.hook === 'extending') {
    state.strain = 0
    state.length += 470 * dt
    const tip = hookPosition(state)
    const ore = state.ores.find(
      (o) =>
        !o.collected && Math.hypot(o.x - tip.x, o.y - tip.y) < o.radius + 8,
    )
    if (ore) {
      if (ore.kind === 'barrel') {
        detonateBarrel(state, ore)
        state.hook = 'retracting'
      } else {
        state.grabbed = ore
        state.hook = 'retracting'
        state.hitStop = 0.05
        const isGemHit = ore.kind === 'gem' || ore.kind === 'moleGem'
        pushEffect(state, {
          kind: 'spark',
          x: tip.x,
          y: tip.y,
          text: isGemHit ? '✦' : undefined,
          color: isGemHit ? '#67f3d4' : '#ffe89c',
          duration: isGemHit ? 0.45 : 0.25,
        })
        state.lastEvent = { type: 'grab', detail: ore.kind }
      }
    } else if (
      tip.x < 24 ||
      tip.x > WORLD.width - 24 ||
      tip.y > WORLD.height - 24
    ) {
      state.combo = 0
      state.hook = 'retracting'
      state.lastEvent = { type: 'miss' }
    }
    return
  }

  const tonicBoost = state.tonicRemaining > 0 ? 1.85 : 1
  if (state.grabbed) {
    state.strain =
      state.tonicRemaining > 0
        ? 0.2
        : Math.max(0, Math.min(1, (state.grabbed.weight - 1.5) / 3.5))
  } else {
    state.strain = 0
  }

  const retractSpeed = state.grabbed
    ? (340 * (1 + state.equipment.winch * 0.22) * tonicBoost) /
      state.grabbed.weight
    : 650 * tonicBoost
  state.length -= retractSpeed * dt
  if (state.length > WORLD.restLength) return

  state.length = WORLD.restLength
  state.hook = 'swinging'
  state.strain = 0
  if (state.grabbed) {
    const item = state.grabbed
    let baseValue = item.value
    if (item.kind === 'bag') {
      baseValue = resolveMysteryBag(state, item)
    }

    const lowStone = isRockKind(item.kind)
    if (lowStone && !state.buffs.rockBook) {
      state.combo = 0
    } else {
      state.combo++
      state.maxCombo = Math.max(state.maxCombo, state.combo)
    }

    const stepBonus = state.condition === 'rush' ? 0.15 : 0.1
    const multiplier =
      (!lowStone || state.buffs.rockBook) && state.combo >= 2
        ? 1 + Math.min(4, state.combo - 1) * stepBonus
        : 1
    const value = Math.round(baseValue * multiplier)

    if (item.kind === 'gem' || item.kind === 'moleGem') state.gems++
    item.collected = true
    state.score += value
    state.total += value
    state.feedback = { value, x: WORLD.originX, y: WORLD.originY + 5, age: 0 }
    if (state.combo >= 2 && (!lowStone || state.buffs.rockBook)) {
      pushEffect(state, {
        kind: 'combo',
        x: WORLD.originX - 95,
        y: WORLD.originY + 26,
        text: `COMBO ×${state.combo}`,
        color: '#6df5c7',
        duration: 1.1,
      })
    }
    if (item.kind !== 'bag') {
      state.lastEvent = {
        type: 'collect',
        detail: item.kind,
        value,
      }
    }
    state.grabbed = null

    if (
      !state.goalReached &&
      state.score >= shaft.target &&
      state.gems >= shaft.gems
    ) {
      state.goalReached = true
      state.goalBannerAge = 0
      state.lastEvent = { type: 'goalReached' }
    }
  }

  // Auto-finish only when all non-barrel items have been cleared
  if (
    state.status === 'playing' &&
    state.ores.every((o) => o.collected || o.kind === 'barrel')
  ) {
    state.allCleared = state.goalReached
    finish(state)
  }
}

/** Small substeps prevent collision tunneling; freezes pause the clock without hanging loops. */
export function advance(state: GameState, seconds: number) {
  if (state.status !== 'playing' || !Number.isFinite(seconds) || seconds <= 0)
    return
  let budget = Math.min(seconds, 120)
  while (budget > 0.000001 && state.status === 'playing') {
    const dt = Math.min(budget, 1 / 120)
    budget -= dt
    if (state.freezeRemaining > 0) {
      state.freezeRemaining = Math.max(0, state.freezeRemaining - dt)
    } else {
      state.remaining = Math.max(0, state.remaining - dt)
      if (state.remaining <= 0.000001) {
        state.remaining = 0
        finish(state)
        break
      }
    }
    physics(state, dt)
  }
}

/** A single upgrade is earned every 10 cleared shafts; shop items & coins carry forward. */
export function nextShaft(
  state: GameState,
  seed: number,
  upgrade: Upgrade | null = null,
): GameState | null {
  if (state.status !== 'won') return null
  const equipment = { ...state.equipment }
  if (earnsUpgrade(state.level)) {
    if (
      !upgrade ||
      !UPGRADE_KINDS.includes(upgrade) ||
      equipment[upgrade] >= 3
    ) {
      return null
    }
    equipment[upgrade]++
  } else if (upgrade !== null) {
    return null
  }
  return createGame(seed, state.level + 1, state.total, equipment, {
    coins: state.coins,
    bombs: Math.max(2, state.bombs),
    tonics: state.tonics,
    freezes: state.freezes,
    buffs: state.nextBuffs ?? emptyBuffs(),
  })
}

/** Restarts the failed shaft with the exact loadout snapshot from when the player entered it. */
export function retryShaft(state: GameState, seed: number): GameState {
  const carried = Math.max(0, state.total - state.score)
  return createGame(seed, state.level, carried, state.equipment, state.entrySnapshot)
}
