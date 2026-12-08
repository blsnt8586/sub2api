import { describe, expect, it } from 'vitest'
import { createFarm, restoreFarm, upgradeBuilding } from '../engine'
import { editVillage } from '../villageActions'
import { CATALOG, GRID, MAX_ITEMS, footprint, initialVillage, rotatedInPlace, type VillageItem, type VillageKind } from '../villageLayout'
import { buildPrice, countVillageItems, villageStock } from '../villageStock'

const now = Date.now()
const cart = (n: number): VillageItem => ({ id: `cart:test-${n}`, kind: 'cart', x: n, z: 12, r: 0 })
const buy = (farm: ReturnType<typeof createFarm>, item: VillageItem, quotedPrice: number) =>
  editVillage(farm, item, false, false, { quotedPrice })

describe('village building stock', () => {
  it('counts the starter kit and unlocked facilities from game state', () => {
    const f = createFarm(now), counts = countVillageItems(initialVillage(f))
    expect(villageStock(f, 'cart', counts.get('cart')!)).toMatchObject({ placed: 1, available: 1, owned: 2 })
    expect(villageStock(f, 'plot', 6).available).toBe(0)
    expect(villageStock(f, 'hive', 0).available).toBe(0)
    f.decorations.flowerbeds = true; f.irrigation[0] = true; f.irrigation[1] = true; f.weeklyBadges = 1
    expect(villageStock(f, 'hive', 0).available).toBe(1)
    expect(villageStock(f, 'sprinkler', 1).available).toBe(1)
    expect(villageStock(f, 'wreath', 0).available).toBe(1)
    expect(villageStock(f, 'flags', 0).available).toBe(0)
  })
  it('includes the whole starting scene, plus free supplies to experiment with before the first harvest', () => {
    const f = restoreFarm(JSON.stringify(createFarm(now)), now)!, counts = countVillageItems(initialVillage(f))
    for (const [kind, placed] of counts) expect(villageStock(f, kind, placed).allowance).toBeGreaterThanOrEqual(placed)
    expect(villageStock(f, 'path', counts.get('path')!).available).toBe(6)
    expect(villageStock(f, 'fence', counts.get('fence')!).available).toBe(4)
    expect(villageStock(f, 'flowers', counts.get('flowers')!).available).toBe(5)
    expect(villageStock(f, 'creek', 0).owned).toBe(0)
    expect(f.coins).toBe(180); expect(f.seeds.carrot).toBeGreaterThanOrEqual(f.unlocked)
  })
  it.each([10, 11, 12])('preserves old unplaced stock and does not double count old extras on purchase (v%i)', version => {
    const old = { ...createFarm(now), version, buildStock: undefined,
      ...(version === 10 ? {} : { layout: [cart(1),cart(2),cart(3)], legacyBuildStock: { cart: 4 } }) }
    const f = restoreFarm(JSON.stringify(old), now)!
    expect(villageStock(f, 'path', 0).owned).toBe(200); expect(villageStock(f, 'fence', 0).owned).toBe(160)
    const count = version === 10 ? 2 : 4
    expect(editVillage(f, cart(count))).toBeNull()
    expect(buy(f, cart(count + 1), 60)).toBeNull()
    expect(editVillage(f, cart(count + 1), true)).toBeNull()
    const reloaded = restoreFarm(JSON.stringify(f), now)!
    expect(villageStock(reloaded, 'cart', count)).toMatchObject({ owned: count + 1, available: 1 })
    expect(reloaded.coins).toBe(120); expect(villageStock(reloaded, 'path', 0).owned).toBe(200)
  })
  it('charges the listed price only on a valid new copy, keeping it through edits and reload', () => {
    const f = createFarm(now), first = cart(1), extra = cart(2), price = buildPrice('cart')!
    const rejected = (item: VillageItem, quote: number) => {
      const before = JSON.stringify(f); expect(buy(f, item, quote)).toBeTruthy(); expect(JSON.stringify(f)).toBe(before)
    }
    rejected(first, price) // A free copy is still in stock.
    expect(editVillage(f, first)).toBeNull()
    rejected(extra, price - 1); rejected({ ...extra, x: first.x }, price); rejected({ ...extra, id: 'invalid' }, price)
    f.coins = price - 1; rejected(extra, price)
    f.coins = price; expect(buy(f, extra, price)).toBeNull(); expect(f.coins).toBe(0)
    rejected(extra, price); expect(f.buildStock).toEqual({ cart: 3 })
    const reloaded = restoreFarm(JSON.stringify(f), now)!
    const moved = { ...extra, x: 4, r: 1 }
    expect(editVillage(reloaded, moved)).toBeNull(); expect(editVillage(reloaded, moved, true)).toBeNull()
    expect(editVillage(reloaded, cart(5))).toBeNull(); expect(reloaded.buildStock).toEqual({ cart: 3 }); expect(reloaded.coins).toBe(0)
  })
  it('cannot buy past the map limit or bypass non-shop entitlements with a quote', () => {
    const f = createFarm(now)
    for (const kind of Object.keys(CATALOG) as VillageKind[]) {
      if (buildPrice(kind) !== undefined) continue
      const before = JSON.stringify(f)
      expect(buy(f, { ...cart(1), kind, id: kind === 'plot' ? 'plot:6' : `${kind}:new` }, 1)).toBeTruthy()
      expect(JSON.stringify(f)).toBe(before)
    }
    const width = GRID.right - GRID.left + 1
    f.version = 12; f.layout = Array.from({length: MAX_ITEMS}, (_, n) => ({...cart(n), x: GRID.left + n % width, z: GRID.top + Math.floor(n / width)}))
    const before = JSON.stringify(f)
    expect(buy(f, {...cart(MAX_ITEMS), x:GRID.right, z:GRID.bottom}, 60)).toContain('上限')
    expect(JSON.stringify(f)).toBe(before)
  })
  it('rejects malformed shop inventory rather than treating it as a starter or a grandfathered farm', () => {
    const f = createFarm(now)
    for (const buildStock of [null, [], false, { plot: 1 }, { sprinkler: 1 }, { gazebo: 1 }, { constructor: 1 }, { cart: 0 }, { lamp: 1.5 }, { path: 801 }, { creek: '1' }]) {
      expect(restoreFarm(JSON.stringify({ ...f, buildStock }), now)).toBeNull()
    }
  })
  it('allows moves and turns at capacity, blocks new copies, returns stock without charging', () => {
    const f = createFarm(now), coins = f.coins
    expect(editVillage(f, cart(1))).toBeNull()
    const snapshot = JSON.stringify(f)
    expect(editVillage(f, cart(2))).toMatch(/没有剩余库存/)
    expect(JSON.stringify(f)).toBe(snapshot)
    const moved = rotatedInPlace({ ...cart(1), z: 13 })
    expect(editVillage(f, moved)).toBeNull()
    expect(editVillage(f, moved, true)).toBeNull()
    expect(editVillage(f, cart(2))).toBeNull()
    expect(f.coins).toBe(coins)
    expect(f.legacyBuildStock).toBeUndefined()
  })
  it('keeps every legacy copy through removal, reload and rebuilding', () => {
    const f = createFarm(now); f.version = 11; f.layout = [cart(1), cart(2), cart(3)]
    const old = restoreFarm(JSON.stringify(f), now)!
    for (const i of [...old.layout!]) expect(editVillage(old, i, true)).toBeNull()
    const reloaded = restoreFarm(JSON.stringify(old), now)!
    expect(villageStock(reloaded, 'cart', 0).available).toBe(3)
    for (const i of f.layout) expect(editVillage(reloaded, i)).toBeNull()
    expect(editVillage(reloaded, cart(4))).toMatch(/没有剩余库存/)
  })
  it('preserves legacy pavilions, positions, rotations and 2×2 stock across style upgrades', () => {
    const f = createFarm(now); f.xp = 2450; f.coins = 13800; f.version = 11
    const a: VillageItem = { id: 'gazebo:a', kind: 'gazebo', x: 3, z: 10, r: 1 }
    const b = { ...a, id: 'gazebo:b', x: 9, r: 2 }
    f.layout = [...initialVillage(f), a, b]
    const legacy = JSON.parse(JSON.stringify(f)); delete legacy.buildings.gazebo
    const loaded = restoreFarm(JSON.stringify(legacy), now)!
    expect(loaded.decorations.gazebo).toBe(true)
    expect(upgradeBuilding(loaded, 'gazebo')).toBeNull()
    expect(loaded.layout).toEqual(f.layout); expect(loaded.buildings.garden).toBe(1)
    const moved = rotatedInPlace({ ...a, z: 15 })
    expect(footprint(moved)).toEqual({ w: 2, d: 2 })
    expect(editVillage(loaded, moved)).toBeNull()
    for (const i of [moved, b]) expect(editVillage(loaded, i, true)).toBeNull()
    const stored = restoreFarm(JSON.stringify(loaded), now)!
    expect(villageStock(stored, 'gazebo', 0).available).toBe(2)
    expect(upgradeBuilding(stored, 'gazebo')).toBeNull()
    for (const i of [moved, b]) expect(editVillage(stored, i)).toBeNull()
    const final = restoreFarm(JSON.stringify(stored), now)!
    expect(final.buildings.gazebo).toBe(3); expect(final.coins).toBe(0)
    expect(final.layout!.filter(i => i.kind === 'gazebo')).toEqual([moved, b])
  })
  it('rejects invalid stock extensions and protects locked rewards at commit', () => {
    const f = createFarm(now); f.version = 11; f.layout = initialVillage(f)
    for (const legacyBuildStock of [{ plot: 999 }, { cart: -2 }, { flags: 2.5 }, [], { rock: 801 }]) {
      expect(restoreFarm(JSON.stringify({ ...f, legacyBuildStock }), now)).toBeNull()
    }
    const hive: VillageItem = { ...cart(1), kind: 'hive', id: 'hive:test' }
    expect(editVillage(f, hive)).toMatch(/解锁/)
    f.decorations.flowerbeds = true
    expect(editVillage(f, hive)).toBeNull()
    expect(editVillage(f, { ...hive, id: 'hive:copy', x: 2 })).toMatch(/没有剩余库存/)
  })
})
