import type { Farm } from './engine'
import { MAX_ITEMS, type VillageKind, type VillageLayout } from './villageLayout'

// Counts are total ownership, including pieces already on the map. Only these repeatable
// props are for sale here; productive facilities, land and rewards have separate rules.
const supplies = {
  path:    { starter: 20, price: 4,   oldKit: 200 },
  fence:   { starter: 22, price: 6,   oldKit: 160 },
  flowers: { starter: 6,  price: 8,   oldKit: 64 },
  fern:    { starter: 3,  price: 8,   oldKit: 32 },
  bush:    { starter: 3,  price: 12,  oldKit: 32 },
  rock:    { starter: 3,  price: 10,  oldKit: 24 },
  oak:     { starter: 3,  price: 25,  oldKit: 16 },
  birch:   { starter: 2,  price: 25,  oldKit: 16 },
  apple:   { starter: 2,  price: 36,  oldKit: 12 },
  lamp:    { starter: 2,  price: 45,  oldKit: 24 },
  cart:    { starter: 2,  price: 60,  oldKit: 2 },
  tools:   { starter: 1,  price: 50,  oldKit: 1 },
  wagon:   { starter: 1,  price: 90,  oldKit: 1 },
  hen:     { starter: 3,  price: 30,  oldKit: 6 },
  creek:   { starter: 0,  price: 120, oldKit: 12 },
} as const satisfies Partial<Record<VillageKind, { starter: number; price: number; oldKit: number }>>

type BuildSupply = keyof typeof supplies
export type BuildStock = Partial<Record<BuildSupply, number>>
export type LegacyBuildStock = Partial<Record<BuildSupply | 'sprinkler' | 'gazebo' | 'hive' | 'flags' | 'lanterns' | 'wreath', number>>
type StockFarm = Pick<Farm, 'landSlots' | 'decorations' | 'dog' | 'irrigation' | 'weeklyBadges' | 'legacyBuildStock' | 'buildStock'>

export function isBuildSupply(kind: string): kind is BuildSupply {
  return Object.prototype.hasOwnProperty.call(supplies, kind)
}
export function buildPrice(kind: VillageKind): number | undefined {
  return isBuildSupply(kind) ? supplies[kind].price : undefined
}
// Saves predating the shop keep the whole former kit, even without a custom layout.
export function grandfatherBuildKit(): BuildStock {
  return Object.fromEntries(Object.entries(supplies).map(([kind, s]) => [kind, s.oldKit]))
}

export function supportsLegacyStock(kind: string): kind is keyof LegacyBuildStock {
  return isBuildSupply(kind) || ['sprinkler', 'gazebo', 'hive', 'flags', 'lanterns', 'wreath'].includes(kind)
}

function validStock(value: unknown, allows: (kind: string) => boolean) {
  return !!value && typeof value === 'object' && !Array.isArray(value) && Object.entries(value).every(([key, n]) =>
    allows(key) && Number.isSafeInteger(n) && n > 0 && n <= MAX_ITEMS)
}

export function validLegacyBuildStock(value: unknown): value is LegacyBuildStock {
  return validStock(value, supportsLegacyStock)
}
export function validBuildStock(value: unknown): value is BuildStock {
  return validStock(value, isBuildSupply)
}

function entitlement(f: StockFarm, kind: VillageKind): number {
  switch (kind) {
    case 'plot': return f.landSlots.length
    case 'sprinkler': return f.irrigation.filter(Boolean).length
    case 'dog': return Number(f.dog)
    case 'hive': return Number(f.decorations.flowerbeds)
    case 'gazebo': return Number(f.decorations.gazebo)
    case 'wreath': return Number(!!(f.weeklyBadges & 1))
    case 'flags': return Number(!!(f.weeklyBadges & 2))
    case 'lanterns': return Number(!!(f.weeklyBadges & 4))
    case 'house': case 'workshop': case 'windmill': case 'pond': case 'garden':
    case 'market': case 'rewards': case 'gardener': return 1
    default: return Math.max(supplies[kind].starter, f.buildStock[kind] ?? 0)
  }
}

export function villageStock(f: StockFarm, kind: VillageKind, placed: number) {
  const base = entitlement(f, kind)
  const allowance = Math.max(base, supportsLegacyStock(kind) ? f.legacyBuildStock?.[kind] ?? 0 : 0)
  const owned = Math.max(placed, allowance)
  return { placed, owned, available: owned - placed, allowance }
}

export function countVillageItems(items: VillageLayout) {
  const counts = new Map<VillageKind, number>()
  for (const item of items) counts.set(item.kind, (counts.get(item.kind) ?? 0) + 1)
  return counts
}

export function noStockReason(kind: VillageKind, stock: ReturnType<typeof villageStock>) {
  if (stock.owned === 0) {
    if (isBuildSupply(kind)) return '没有剩余库存，请先确认购买'
    if (kind === 'dog') return '请先到设施领养看门狗'
    if (kind === 'sprinkler') return '请先到设施购入喷灌器'
    if (kind === 'gazebo' || kind === 'hive') return '请先到设施解锁这项装饰'
    return '本周目标奖励尚未解锁'
  }
  return `已有 ${stock.placed} 件在场上，没有剩余库存`
}
