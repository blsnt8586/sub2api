import { describe, expect, it } from 'vitest'
import { createFarm as createFarmWithRandomId, restoreFarm, unlockPlot, plant, water, harvest, buyIrrigation, MAX_PLOTS } from '../engine'
import { frontierPlots, initialLandSlots } from '../land'

// A stable farm keeps these care/irrigation fixtures dry at creation.
function createFarm(now: number) { const farm = createFarmWithRandomId(now); farm.id = 'test-farm'; return farm }

const NOW = 1794630000000
function fundedFarm() { const farm = createFarm(NOW); farm.coins = 1000000000; farm.xp = 1000000; return farm }

describe('player-selected farm expansion', () => {
  it('buys any frontier cell at the same price without buying or moving other cells', () => {
    for (const slot of frontierPlots(6)) {
      const farm = fundedFarm(), before = structuredClone(farm.plots)
      expect(unlockPlot(farm, slot)).toBeNull()
      expect(farm.landSlots).toEqual([...initialLandSlots(), slot])
      expect(farm.unlocked).toBe(7)
      expect(farm.coins).toBe(999999900)
      expect(farm.plots).toEqual(before)
    }
  })

  it('preserves all v6 crops, coins, buildings and irrigation when adding position data', () => {
    const farm = fundedFarm(); farm.unlocked = 16
    plant(farm, 15, 'tomato', NOW); farm.plots[0]!.landLevel = 3; farm.irrigation[0] = true; farm.buildings.house = 2
    const old = { ...farm, version: 6, plots: farm.plots.slice(0, 144), irrigation: farm.irrigation.slice(0, 12) } as Record<string, unknown>
    delete old.landSlots
    const restored = restoreFarm(JSON.stringify(old), NOW)!
    expect(restored.version).toBe(10)
    expect(restored.landSlots).toEqual(initialLandSlots(16))
    expect(restored.plots).toEqual(farm.plots)
    expect(restored.coins).toBe(farm.coins)
    expect(restored.buildings).toEqual(farm.buildings)
    expect(restored.irrigation).toEqual(farm.irrigation)
    expect(restoreFarm(JSON.stringify(restored), NOW)).toEqual(restored)
  })

  it('keeps the crop at the selected cell across care, reload and harvest', () => {
    const farm = fundedFarm(), slot = frontierPlots(farm.landSlots).at(-1)!
    expect(slot).toBeGreaterThan(6)
    expect(unlockPlot(farm, slot)).toBeNull()
    expect(plant(farm, 6, 'carrot', NOW)).toBeNull()
    expect(water(farm, 6, NOW)).toBeNull()
    const restored = restoreFarm(JSON.stringify(farm), NOW + 720000)!
    expect(restored.landSlots[6]).toBe(slot)
    expect(restored.landSlots.includes(6)).toBe(false)
    expect(harvest(restored, 6, NOW + 720000)).toMatchObject({ crop: 'carrot' })
    expect(restored.inventory.carrot).toBeGreaterThan(0)
    expect(restored.plots[6]!.residue).toBe('spent')
  })

  it('does not irrigate a freshly unlocked field until the purchased device is placed', () => {
    const farm = fundedFarm()
    for (let i = 6; i < 13; i++) expect(unlockPlot(farm, frontierPlots(farm.landSlots).at(-1)!)).toBeNull()
    expect(buyIrrigation(farm, 1, NOW)).toBeNull()
    expect(plant(farm, 12, 'carrot', NOW)).toBeNull()
    expect(farm.plots[12]!.watered).toBe(false)
    expect(farm.landSlots[12]).not.toBe(12)
    expect(plant(farm, 6, 'carrot', NOW)).toBeNull()
    expect(farm.plots[6]!.watered).toBe(false)
  })

  it('rejects a duplicate, distant or invalid cell and failed payment without changing the farm', () => {
    const farm = fundedFarm()
    for (const slot of [0, 399, -1, 400, 1.5, NaN]) {
      const before = JSON.stringify(farm)
      expect(unlockPlot(farm, slot)).not.toBeNull()
      expect(JSON.stringify(farm)).toBe(before)
    }
    const slot = frontierPlots(farm.landSlots).at(-1)!
    expect(unlockPlot(farm, slot)).toBeNull()
    const paid = JSON.stringify(farm)
    expect(unlockPlot(farm, slot)).not.toBeNull()
    expect(JSON.stringify(farm)).toBe(paid)
    farm.coins = 0
    const broke = JSON.stringify(farm)
    expect(unlockPlot(farm, frontierPlots(farm.landSlots)[0])).not.toBeNull()
    expect(JSON.stringify(farm)).toBe(broke)
  })

  it('rejects missing, duplicate, out of bounds, reordered initial or disconnected v7 positions', () => {
    const farm = fundedFarm()
    for (const landSlots of [undefined, [0, 1, 2, 3, 4, 4], [0, 1, 2, 3, 4, MAX_PLOTS], [1, 0, 2, 3, 4, 5], [...initialLandSlots(), 143]]) {
      const invalid = { ...farm, landSlots, unlocked: landSlots?.length ?? 6 }
      expect(restoreFarm(JSON.stringify(invalid), NOW)).toBeNull()
    }
  })

  it('fills all 400 cells in a chosen order and roundtrips without changing that order', () => {
    const farm = fundedFarm()
    while (farm.unlocked < MAX_PLOTS) expect(unlockPlot(farm, frontierPlots(farm.landSlots).at(-1)!)).toBeNull()
    expect(new Set(farm.landSlots).size).toBe(MAX_PLOTS)
    expect(farm.landSlots).not.toEqual(initialLandSlots(MAX_PLOTS))
    expect(restoreFarm(JSON.stringify(farm), NOW)?.landSlots).toEqual(farm.landSlots)
    const coins = farm.coins
    expect(unlockPlot(farm, 0)).not.toBeNull()
    expect(farm.coins).toBe(coins)
  })
})
