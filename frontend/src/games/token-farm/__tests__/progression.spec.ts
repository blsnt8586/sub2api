import { describe, expect, it } from 'vitest'
import { createFarm, restoreFarm, plant, upgradeBuilding, upgradeLand, unlockPlot, unlockCost, levelFor } from '../engine'
import { expansionPrice, landUpgradePrice, ESTATE_MILESTONES, MAX_FARM_LEVEL } from '../progression'
import { initialLandSlots, MAX_PLOTS, plotCell, frontierPlots } from '../land'
import { hireHelper } from '../farmHelper'

const NOW = 1794820000000

describe('coin funded estate growth', () => {
  it('keeps the initial expansion and land improvement accessible with the starting coins', () => {
    const farm = createFarm(NOW)
    expect(unlockCost(farm)).toBe(100)
    expect(unlockPlot(farm)).toBeNull()
    expect(farm.coins).toBe(80)
    expect(unlockCost(farm)).toBe(135)
    const other = createFarm(NOW); other.xp = 50
    expect(upgradeLand(other, 0)).toBeNull()
    expect(other.coins).toBe(60)
    expect(other.plots[0]!.landLevel).toBe(2)
  })

  it('lets earned coins fund many purchases on the same date without a daily resource allowance', () => {
    const farm = createFarm(NOW); farm.coins = 1e9; farm.xp = 1e6
    while (farm.unlocked < MAX_PLOTS) expect(unlockPlot(farm)).toBeNull()
    for (let i = 0; i < MAX_PLOTS; i++) for (let level = 1; level < 3; level++) expect(upgradeLand(farm, i)).toBeNull()
    for (let level = 1; level < 3; level++) expect(upgradeBuilding(farm, 'house')).toBeNull()
    expect(farm.plots.every(p => p.landLevel === 3)).toBe(true)
    expect(farm.buildings.house).toBe(3)
    expect(farm.lastSeen).toBe(NOW)
    expect(levelFor(farm.xp)).toBe(MAX_FARM_LEVEL)
    expect(restoreFarm(JSON.stringify(farm), NOW)).toEqual(farm)
  })

  it('rewards each expansion milestone once without paying again after reload or duplicate confirmation', () => {
    const farm = createFarm(NOW); farm.coins = 1e9; farm.xp = 1e6
    while (farm.unlocked < MAX_PLOTS) {
      const before = structuredClone(farm), price = unlockCost(farm), slot = frontierPlots(farm.landSlots)[0]!
      expect(unlockPlot(farm, slot)).toBeNull()
      const reward = ESTATE_MILESTONES.find(m => m.plots === farm.unlocked)
      expect(farm.coins).toBe(before.coins - price + (reward?.coins ?? 0))
      expect(farm.seeds.carrot).toBe(before.seeds.carrot + (reward?.seeds ?? 0))
      expect(farm.seeds.sunflower).toBe(before.seeds.sunflower + (reward?.seeds ?? 0))
      if (reward) {
        const loaded = restoreFarm(JSON.stringify(farm), NOW)!
        expect(loaded).toEqual(farm)
        expect(unlockPlot(loaded, slot)).not.toBeNull()
        expect(loaded).toEqual(farm)
      }
    }
  })

  it('preserves the 144 old positions and the running helper when migrating v7, converts retired stock only once', () => {
    const farm = createFarm(NOW); farm.unlocked = 144; farm.landSlots = initialLandSlots(144); farm.coins = 100000; farm.xp = 1e5
    farm.plots[0]!.landLevel = 3; farm.irrigation[11] = true; farm.buildings.house = 3
    expect(plant(farm, 0, 'carrot', NOW)).toBeNull()
    expect(hireHelper(farm, 'plant', 'carrot', NOW)).toBeNull()
    const v7 = { ...farm, version: 7, plots: farm.plots.slice(0, 144), irrigation: farm.irrigation.slice(0, 12), construction: { materials: 8, day: 1, earnedToday: 8, totalEarned: 8 } }
    const migrated = restoreFarm(JSON.stringify(v7), NOW)!
    expect(migrated.version).toBe(10)
    expect(migrated.coins).toBe(farm.coins + 480)
    expect(migrated.plots.slice(0, 144)).toEqual(farm.plots.slice(0, 144))
    expect(migrated.landSlots).toEqual(v7.landSlots)
    expect(migrated.irrigation.slice(0, 12)).toEqual(v7.irrigation)
    expect(migrated.buildings).toEqual(farm.buildings)
    expect(migrated.helper).toEqual(farm.helper)
    expect(migrated).not.toHaveProperty('construction')
    expect(migrated.plots).toHaveLength(400)
    expect(restoreFarm(JSON.stringify(migrated), NOW)).toEqual(migrated)
    for (let i = 0; i < 144; i++) { const p = plotCell(i); expect(p.column).toBeGreaterThanOrEqual(-4); expect(p.column).toBeLessThanOrEqual(7); expect(p.row).toBeLessThan(12) }
    expect(unlockPlot(migrated, 144)).toBeNull()
  })

  it('increases later investment smoothly while every new plot remains productive', () => {
    for (let n = 6; n < MAX_PLOTS - 1; n++) {
      expect(expansionPrice(n + 1)).toBeGreaterThan(expansionPrice(n))
      expect(expansionPrice(n + 1) / expansionPrice(n)).toBeLessThan(1.36)
    }
    expect(landUpgradePrice(0, 1)).toBe(120)
    expect(landUpgradePrice(399, 1)).toBeGreaterThan(landUpgradePrice(143, 1))
    expect(expansionPrice(399)).toBeLessThan(500000)
  })
})
