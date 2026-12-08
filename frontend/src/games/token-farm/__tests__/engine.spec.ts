import { describe, expect, it } from 'vitest'
import { editVillage } from '../villageActions'
import { initialLandSlots } from '../land'
import { firstRainBetween } from '../weather'
import { CROPS, NEIGHBORS, ORDERS, createFarm as createFarmWithRandomId, plant, water, tend, weed, fertilize, clearPlot, upgradeLand, buyFertilizer, harvest, careNeeded, plotPhase, growthProgress, settle, restoreFarm, steal, helpNeighbor, claimDaily, neighborPlots, buySeeds, sell, submitOrder, levelFor, unlockPlot, buyDog, dailyTasks, dayKey, weekKey, plantingDuration, cropSellPrice, marketSpecial, claimWeekly, weeklyTheme, MAX_PLOTS, RECIPES, marketOrder, deliverMarketOrder, startProduction, settleWorkshop, sellProduct, claimMastery, buyIrrigation, buyDecoration, type Farm, initialBuildings, upgradeBuilding, nextBuildingUpgrade, workshopCapacity, productionSeconds, BUILDINGS } from '../engine'

// Keep economy assertions independent of the random identity's weather.
function createFarm(now: number): Farm { const farm = createFarmWithRandomId(now); farm.id = 'test-farm'; return farm }

const START = 1794400000000
function grow(farm: Farm, index: number, start: number) {
  let time = start
  for (let step = 0; step < 50; step++) {
    settle(farm, time)
    const p = farm.plots[index]!
    if (plotPhase(p, time, index) === 'ready') return time
    const care = careNeeded(p, time, index)
    if (care && p.plan !== 'steady') expect(({ water, weed, tend })[care](farm, index, time)).toBeNull()
    time += Math.ceil(p.duration / 10)
  }
  throw new Error('A cared-for crop never matured')
}

describe('TOKEN Farm cultivation and economy', () => {
  it('shows six growth stages from actual progress and retains established plants between seasons', () => {
    const farm = createFarm(START)
    expect(plant(farm, 0, 'carrot', START, 'afternoon')).toBeNull()
    const p = farm.plots[0]!
    const stages = [[0, 'seed'], [.07, 'sprout'], [.23, 'young'], [.46, 'flower'], [.68, 'grown'], [1, 'ready']] as const
    for (const [fraction, phase] of stages) expect(plotPhase(p, START + Math.ceil(p.duration * fraction), 0)).toBe(phase)
    expect(plotPhase(p, START + Math.ceil(p.duration * .07) - 1, 0)).toBe('seed')
    farm.xp = 450; farm.seeds.strawberry = 1
    expect(plant(farm, 1, 'strawberry', START, 'afternoon')).toBeNull()
    const ready = START + farm.plots[1]!.duration
    expect(harvest(farm, 1, ready)).not.toHaveProperty('error')
    expect(farm.plots[1]!.season).toBe(2)
    expect(plotPhase(farm.plots[1]!, ready, 1)).toBe('flower')
    expect(plotPhase(farm.plots[1]!, ready + farm.plots[1]!.duration, 1)).toBe('ready')
  })

  it('starts without free produce or a completable order', () => {
    const farm = createFarm(START)
    expect(Object.values(farm.inventory).every(n => n === 0)).toBe(true)
    expect(submitOrder(farm)).toContain('还需要')
    expect(farm.completed).toBe(false)
    expect(farm.fertilizer).toBe(5)
  })

  it('retains the old quick-cycle care stops in existing plots', () => {
    const farm = createFarm(START)
    plant(farm, 2, 'carrot', START, 'quick')
    let time = START + 3600000
    settle(farm, time)
    expect(farm.plots[2]!.progress).toBe(45000 * .22)
    expect(careNeeded(farm.plots[2]!, time, 2)).toBe('water')
    expect(harvest(farm, 2, time)).toHaveProperty('error')
    expect(water(farm, 2, time)).toBeNull()
    const xp = farm.xp
    expect(water(farm, 2, time)).not.toBeNull()
    expect(farm.xp).toBe(xp)
    time += 3600000; settle(farm, time)
    expect(careNeeded(farm.plots[2]!, time, 2)).toBe('weed')
    expect(tend(farm, 2, time)).not.toBeNull()
    expect(weed(farm, 2, time)).toBeNull()
    time += 3600000; settle(farm, time)
    expect(careNeeded(farm.plots[2]!, time, 2)).toBe('tend')
    expect(tend(farm, 2, time)).toBeNull()
    expect(tend(farm, 2, time)).not.toBeNull()
    time += 18000
    expect(harvest(farm, 2, time)).toEqual({ crop: 'carrot', amount: 5 })
  })

  it('grows new crops while away and rewards optional care with extra produce', () => {
    const unattended = createFarm(START), caredFor = createFarm(START)
    expect(plant(unattended, 0, 'carrot', START)).toBeNull()
    expect(unattended.plots[0]!.plan).toBe('steady')
    expect(unattended.plots[0]!.duration).toBe(12 * 60000)
    expect(plant(caredFor, 2, 'carrot', START)).toBeNull()
    const duration = caredFor.plots[2]!.duration
    expect(growthProgress(unattended.plots[0]!, START + duration, 0)).toBe(duration)
    expect(growthProgress(caredFor.plots[2]!, START + duration, 2)).toBe(duration)
    expect(water(caredFor, 2, START + duration * .3)).toBeNull()
    expect(weed(caredFor, 2, START + duration * .5)).toBeNull()
    expect(tend(caredFor, 2, START + duration * .7)).toBeNull()
    expect(harvest(unattended, 0, START + duration)).toEqual({ crop: 'carrot', amount: 5 })
    expect(harvest(caredFor, 2, START + duration)).toEqual({ crop: 'carrot', amount: 8 })
  })

  it('stretches crop cycles from a short first harvest to multi-hour late crops', () => {
    expect(CROPS.slice(0, 8).map(crop => plantingDuration(crop.id, 'steady'))).toEqual([
      12 * 60000, 18 * 60000, 35 * 60000, 50 * 60000,
      75 * 60000, 150 * 60000, 5 * 60 * 60000, 10 * 60 * 60000,
    ])
    expect(plantingDuration('carrot', 'quick')).toBe(45_000)
  })

  it('extends the growing time of legacy quick crops once without losing their progress', () => {
    const farm = createFarm(START)
    expect(plant(farm, 0, 'carrot', START, 'quick')).toBeNull()
    settle(farm, START + 22000)
    const loaded = restoreFarm(JSON.stringify(farm), START + 22000)!
    expect(loaded.plots[0]!.plan).toBe('steady')
    expect(loaded.plots[0]!.duration).toBe(12 * 60000)
    expect(loaded.plots[0]!.progress).toBe(12 * 60000 * .22)
    expect(plant(loaded, 1, 'carrot', START + 22000)).toBeNull()
    expect(loaded.plots[1]!.plan).toBe('steady')
    expect(loaded.plots[1]!.duration).toBe(12 * 60000)
    expect(restoreFarm(JSON.stringify(loaded), START + 22000)!.plots[0]!.duration).toBe(12 * 60000)
  })

  it('accounts for seeds, produce and residue once and requires cleanup before replanting', () => {
    const farm = createFarm(START), seeds = farm.seeds.carrot
    expect(plant(farm, 0, 'carrot', START)).toBeNull()
    expect(plant(farm, 0, 'carrot', START)).not.toBeNull()
    expect(farm.seeds.carrot).toBe(seeds - 1)
    expect(harvest(farm, 0, START + 1000)).toHaveProperty('error')
    const ready = grow(farm, 0, START)
    expect(harvest(farm, 0, ready)).toEqual({ crop: 'carrot', amount: 5 })
    expect(harvest(farm, 0, ready)).toHaveProperty('error')
    expect(plant(farm, 0, 'carrot', ready)).not.toBeNull()
    expect(plotPhase(farm.plots[0]!, ready)).toBe('spent')
    expect(clearPlot(farm, 0, ready)).toBeNull()
    expect(clearPlot(farm, 0, ready)).not.toBeNull()
    const earned = Math.round(5 * cropSellPrice(farm, 'carrot'))
    expect(sell(farm, 'carrot')).toBe(earned)
    expect(sell(farm, 'carrot')).toBe(0)
    expect(farm.coins).toBe(180 + earned)
    expect(plant(farm, 0, 'carrot', ready)).toBeNull()
  })

  it('consumes finite fertilizer once per season and cannot bypass care requirements', () => {
    const farm = createFarm(START)
    plant(farm, 0, 'carrot', START, 'quick')
    const careAt = START + plantingDuration('carrot', 'quick') * .22
    settle(farm, careAt)
    expect(fertilize(farm, 0, careAt)).not.toBeNull()
    expect(farm.fertilizer).toBe(5)
    water(farm, 0, careAt)
    expect(fertilize(farm, 0, careAt)).toBeNull()
    expect(farm.fertilizer).toBe(4)
    expect(farm.plots[0]!.progress).toBe(plantingDuration('carrot', 'quick') * .42)
    expect(careNeeded(farm.plots[0]!, careAt, 0)).toBe('weed')
    expect(fertilize(farm, 0, careAt)).not.toBeNull()
    weed(farm, 0, careAt)
    expect(fertilize(farm, 0, careAt)).not.toBeNull()
    expect(farm.fertilizer).toBe(4)
    const coins = farm.coins
    expect(buyFertilizer(farm)).toBeNull()
    expect(farm.coins).toBe(coins - 30)
    expect(farm.fertilizer).toBe(7)
  })

  it('regrows multi-season crops without spending new seeds and stops at the last harvest', () => {
    const farm = createFarm(START); farm.xp = 450; farm.seeds.strawberry = 1
    plant(farm, 1, 'strawberry', START)
    let time = START, total = 0
    for (let season = 1; season <= 3; season++) {
      expect(farm.plots[1]!.season).toBe(season)
      time = grow(farm, 1, time)
      const amount = 6 + Number(farm.plots[1]!.rainWatered); total += amount
      expect(harvest(farm, 1, time)).toEqual({ crop: 'strawberry', amount })
      expect(farm.seeds.strawberry).toBe(0)
      expect(harvest(farm, 1, time)).toHaveProperty('error')
    }
    expect(farm.inventory.strawberry).toBe(total)
    expect(farm.plots[1]!.residue).toBe('spent')
  })

  it('applies fixed theft once, protects with a dog and keeps mature crops while away', () => {
    const farm = createFarm(START)
    let time = START
    while (Math.floor(time / 1000) % 3 !== 0) time += 1000
    plant(farm, 0, 'carrot', time, 'quick')
    const mature = grow(farm, 0, time), at = farm.plots[0]!.maturedAt
    const protectedFarm = restoreFarm(JSON.stringify(farm), mature)!
    protectedFarm.dog = true
    expect(settle(farm, at + 100000)).toBe(1)
    expect(settle(farm, at + 200000)).toBe(0)
    expect(harvest(farm, 0, at + 200000)).toEqual({ crop: 'carrot', amount: 4 })
    expect(settle(protectedFarm, at + 100000)).toBe(0)
    settle(protectedFarm, at + 600000)
    expect(plotPhase(protectedFarm.plots[0]!, at + 600000)).toBe('ready')
    expect(harvest(protectedFarm, 0, at + 600000)).toEqual({ crop: 'carrot', amount: 5 })
    expect(clearPlot(protectedFarm, 0, at + 600000)).toBeNull()
  })

  it('upgrades empty land with gold and preserves its yield and speed bonuses after clearing', () => {
    const farm = createFarm(START)
    expect(upgradeLand(farm, 0)).not.toBeNull()
    farm.xp = 50
    expect(upgradeLand(farm, 0)).toBeNull()
    expect(farm.coins).toBe(60)
    plant(farm, 0, 'carrot', START, 'quick')
    expect(farm.plots[0]!.duration).toBe(39600)
    expect(upgradeLand(farm, 0)).not.toBeNull()
    const time = grow(farm, 0, START)
    expect(harvest(farm, 0, time)).toEqual({ crop: 'carrot', amount: 6 })
    clearPlot(farm, 0, time)
    expect(farm.plots[0]!.landLevel).toBe(2)
  })

  it('keeps neighbor stealing and helping capped per plot per cycle across reloads', () => {
    const farm = createFarm(START), neighbor = NEIGHBORS[0]!
    const plot = neighborPlots(neighbor, START)[0]!, ripe = plot.readyAt + 1000
    expect(steal(farm, neighbor, 0, ripe)).toEqual({ crop: plot.crop, caught: false })
    const loaded = restoreFarm(JSON.stringify(farm), START + 240000)!
    expect(steal(loaded, neighbor, 0, ripe)).toHaveProperty('error')
    const green = plot.cycle * 240000 + 1000
    expect(helpNeighbor(loaded, neighbor, 0, green)).toBeNull()
    const xp = loaded.xp
    expect(helpNeighbor(loaded, neighbor, 0, green)).not.toBeNull()
    expect(loaded.xp).toBe(xp)
    expect(loaded.inventory[plot.crop]).toBe(1)
  })

  it('resolves a reactive neighbor by stable id when generating visitor plots', () => {
    const neighbor = NEIGHBORS[1]!
    const reactiveNeighbor = new Proxy(neighbor, { get: (target, key) => Reflect.get(target, key) })
    expect(neighborPlots(reactiveNeighbor, START)).toEqual(neighborPlots(neighbor, START))
    expect(neighborPlots({ ...neighbor, id: 'unknown-neighbor' } as typeof neighbor, START)).toEqual([])
  })

  it('awards rotating daily wishes once and resets on a later Shanghai day', () => {
    const farm = createFarm(START)
    expect(claimDaily(farm, START)).not.toBeNull()
    for (const task of dailyTasks(farm)) farm.daily[task.key] = task.target
    expect(claimDaily(farm, START)).toBeNull()
    const coins = farm.coins
    expect(claimDaily(farm, START)).not.toBeNull()
    expect(farm.coins).toBe(coins)
    const restored = restoreFarm(JSON.stringify(farm), START)!
    expect(claimDaily(restored, START)).not.toBeNull()
    settle(restored, START + 86400000)
    expect(restored.daily).toMatchObject({ water: 0, harvest: 0, help: 0, claimed: false })
  })

  it('migrates legacy saves without deleting stock, land or accrued growth', () => {
    const farm = createFarm(START); plant(farm, 0, 'carrot', START, 'quick')
    const legacy = JSON.parse(JSON.stringify(farm))
    legacy.version = 1; delete legacy.fertilizer; delete legacy.helps; delete legacy.daily
    legacy.plots = legacy.plots.slice(0, 12).map((p: Record<string, unknown>) => Object.fromEntries(['crop', 'plantedAt', 'readyAt', 'watered', 'tended', 'stolen', 'checked', 'yield'].map(k => [k, p[k]])))
    const loaded = restoreFarm(JSON.stringify(legacy), START + 46000)!
    expect(loaded.version).toBe(10)
    expect(loaded.seeds).toEqual(farm.seeds)
    expect(harvest(loaded, 0, START + 46000)).toEqual({ crop: 'carrot', amount: 5 })
  })

  it('rejects locked crops and land, invalid purchases and malformed save data', () => {
    const farm = createFarm(START)
    expect(plant(farm, 0, 'watermelon', START)).not.toBeNull()
    expect(plant(farm, 10, 'carrot', START)).not.toBeNull()
    expect(buySeeds(farm, 'carrot', -1)).not.toBeNull()
    expect(buySeeds(farm, 'carrot', Infinity)).not.toBeNull()
    for (const patch of [{ coins: -1 }, { plots: [] }, { seeds: {} }, { neighbors: [] }, { helps: [] }, { orders: 13 }, { xp: '20' }, { fertilizer: -1 }, { daily: null }]) expect(restoreFarm(JSON.stringify({ ...farm, ...patch }), START)).toBeNull()
    farm.plots[0]!.progress = -1
    expect(restoreFarm(JSON.stringify(farm), START)).toBeNull()
  })

  it('can finish all twelve orders using legal cultivation, multi-season harvests and trading', () => {
    const farm = createFarm(START)
    let time = START, harvests = 0
    for (const order of ORDERS) {
      while (levelFor(farm.xp) < CROPS.find(c => c.id === order.crop)!.level || farm.inventory[order.crop] < order.amount) {
        const crop = levelFor(farm.xp) >= CROPS.find(c => c.id === order.crop)!.level ? order.crop : 'carrot'
        if (!farm.seeds[crop]) expect(buySeeds(farm, crop, 1)).toBeNull()
        expect(plant(farm, 0, crop, time)).toBeNull()
        do {
          time = grow(farm, 0, time)
          expect(harvest(farm, 0, time)).not.toHaveProperty('error')
          expect(++harvests).toBeLessThan(200)
        } while (farm.plots[0]!.crop)
        expect(clearPlot(farm, 0, time)).toBeNull()
        if (crop !== order.crop) sell(farm, crop)
        time += 1000
      }
      expect(submitOrder(farm)).toBeNull()
    }
    expect(farm.orders).toBe(12)
    expect(farm.completed).toBe(true)
    expect(harvests).toBeGreaterThan(35)
    expect(unlockPlot(farm)).toBeNull()
    expect(buyDog(farm)).toBeNull()
    expect(buyDog(farm)).not.toBeNull()
    expect(restoreFarm(JSON.stringify(farm), time)).not.toBeNull()
  })
  it('migrates v2 twelve-plot farms to 48 plots without losing unlocked land or crop state', () => {
    const farm = createFarm(START); farm.unlocked = 12; farm.landSlots = Array.from({ length: 12 }, (_, i) => i); farm.coins = 789
    plant(farm, 11, 'carrot', START, 'quick')
    const saved = { ...farm, version: 2, plots: farm.plots.slice(0, 12) }
    const loaded = restoreFarm(JSON.stringify(saved), START)!
    expect(loaded.plots).toHaveLength(MAX_PLOTS)
    expect(loaded.unlocked).toBe(12)
    expect(loaded.coins).toBe(789)
    expect(loaded.plots[11]!.crop).toBe('carrot')
    expect(loaded.plots[11]!.duration).toBe(12 * 60000)
    expect(loaded.plots[11]!.progress).toBe(0)
    expect(loaded.plots[11]!.plan).toBe('steady')
    expect(loaded.plots.slice(12).every(p => !p.crop && p.landLevel === 1)).toBe(true)
    expect(loaded.products.flour).toBe(0)
  })

  it('expands through twelve gardens to 400 plots and then stops without charging again', () => {
    const farm = createFarm(START); farm.xp = 1000000; farm.coins = 1000000000
    for (let i = 6; i < MAX_PLOTS; i++) expect(unlockPlot(farm)).toBeNull()
    expect(farm.unlocked).toBe(MAX_PLOTS)
    const coins = farm.coins
    expect(unlockPlot(farm)).not.toBeNull()
    expect(farm.coins).toBe(coins)
    expect(restoreFarm(JSON.stringify(farm), START)?.unlocked).toBe(MAX_PLOTS)
  })

  it('consumes recipe ingredients on enqueue, keeps a serial queue and finishes offline only once', () => {
    const farm = createFarm(START); farm.xp = 50; farm.inventory.wheat = 9
    expect(startProduction(farm, 'jam', START)).not.toBeNull()
    for (let i = 0; i < 3; i++) expect(startProduction(farm, 'flour', START)).toBeNull()
    expect(farm.inventory.wheat).toBe(0)
    expect(farm.jobs.map(j => j.readyAt)).toEqual([START + 45000, START + 90000, START + 135000])
    expect(startProduction(farm, 'flour', START)).not.toBeNull()
    expect(settleWorkshop(farm, START + 44999)).toBe(0)
    const loaded = restoreFarm(JSON.stringify(farm), START + 200000)!
    expect(settleWorkshop(loaded, START + 200000)).toBe(3)
    expect(settleWorkshop(loaded, START + 300000)).toBe(0)
    expect(loaded.products.flour).toBe(3)
    expect(sellProduct(loaded, 'flour')).toBe(216)
    expect(sellProduct(loaded, 'flour')).toBe(0)
  })

  it('keeps market requests stable over saves and deducts crops or products before advancing', () => {
    const farm = createFarm(START), order = marketOrder(farm)
    expect(deliverMarketOrder(farm)).not.toBeNull()
    expect(marketOrder(restoreFarm(JSON.stringify(farm), START)!)).toEqual(order)
    farm.inventory[order.crop!] = order.amount
    const coins = farm.coins
    expect(deliverMarketOrder(farm)).toBeNull()
    expect(farm.inventory[order.crop!]).toBe(0)
    expect(farm.coins).toBe(coins + order.coins)
    farm.marketRound = 8
    const madeOrder = marketOrder(farm)
    expect(madeOrder.product).toBeDefined()
    farm.products[madeOrder.product!] = madeOrder.amount
    expect(deliverMarketOrder(farm)).toBeNull()
    expect(farm.products[madeOrder.product!]).toBe(0)
    expect(farm.marketRound).toBe(9)
  })

  it('counts only own harvested produce for mastery and caps all three tier claims', () => {
    const farm = createFarm(START)
    const n = NEIGHBORS[0]!, p = neighborPlots(n, START)[0]!
    steal(farm, n, 0, p.readyAt + 1000)
    expect(Object.values(farm.collection).every(v => v === 0)).toBe(true)
    expect(claimMastery(farm, 'carrot')).not.toBeNull()
    farm.collection.carrot = 150
    const seeds = farm.seeds.carrot
    for (let i = 0; i < 3; i++) expect(claimMastery(farm, 'carrot')).toBeNull()
    expect(farm.seeds.carrot).toBe(seeds + 6)
    const coins = farm.coins
    expect(claimMastery(farm, 'carrot')).not.toBeNull()
    expect(farm.coins).toBe(coins)
    expect(restoreFarm(JSON.stringify(farm), START)?.collectionClaims.carrot).toBe(3)
  })

  it('installs regional irrigation once without granting repeat care XP and persists estate upgrades', () => {
    const farm = createFarm(START); farm.xp = 800; farm.coins = 10000
    plant(farm, 0, 'carrot', START, 'quick')
    expect(buyIrrigation(farm, 1, START + 50000)).not.toBeNull()
    expect(buyIrrigation(farm, 0, START + 50000)).toBeNull()
    expect(farm.plots[0]!.watered).toBe(false) // Owning inventory alone does not irrigate.
    expect(editVillage(farm,{kind:'sprinkler',id:'sprinkler:0',x:-1,z:0,r:0},false,false,{now:START+50000})).toBeNull()
    expect(farm.plots[0]!.progress).toBe(45000 * .22)
    expect(farm.plots[0]!.watered).toBe(true)
    const xp = farm.xp, coins = farm.coins
    expect(buyIrrigation(farm, 0, START + 50000)).not.toBeNull()
    expect(water(farm, 0, START + 50000)).not.toBeNull()
    expect(farm.xp).toBe(xp); expect(farm.coins).toBe(coins)
    plant(farm, 1, 'carrot', START + 50000)
    expect(farm.plots[1]!.watered).toBe(true)
    expect(buyDecoration(farm, 'flowerbeds')).toBeNull()
    expect(buyDecoration(farm, 'gazebo')).toBeNull()
    expect(buyDecoration(farm, 'gazebo')).not.toBeNull()
    const loaded = restoreFarm(JSON.stringify(farm), START + 50000)!
    expect(loaded.irrigation[0]).toBe(true)
    expect(loaded.decorations.gazebo).toBe(true)
  })

  it('rejects malformed v3 production, collection and regional upgrade saves', () => {
    const farm = createFarm(START)
    for (const patch of [{ products: {} }, { jobs: [{ product: 'fake', readyAt: START }] }, { collection: {} }, { collectionClaims: { ...farm.collectionClaims, carrot: 4 } }, { marketRound: -1 }, { irrigation: [] }, { decorations: { flowerbeds: 'yes', gazebo: false } }]) expect(restoreFarm(JSON.stringify({ ...farm, ...patch }), START)).toBeNull()
    expect(RECIPES.every(r => Object.entries(r.ingredients).reduce((sum, [crop, amount]) => sum + CROPS.find(c => c.id === crop)!.price * amount, 0) < r.price)).toBe(true)
  })

  it('grows afternoon and overnight crops while away and preserves their cycle across reloads', () => {
    for (const plan of ['afternoon', 'overnight'] as const) {
      const farm = createFarm(START); farm.dog = true
      expect(plant(farm, 2, 'carrot', START, plan)).toBeNull()
      const duration = farm.plots[2]!.duration
      expect(duration).toBe(plan === 'afternoon' ? 35 * 60000 : 6 * 3600000)
      const loaded = restoreFarm(JSON.stringify(farm), START + duration + 1)!
      expect(loaded.plots[2]!.plan).toBe(plan)
      settle(loaded, START + duration + 1)
      expect(plotPhase(loaded.plots[2]!, START + duration + 1, 2)).toBe('ready')
      expect(careNeeded(loaded.plots[2]!, START + duration + 1, 2)).toBeNull()
      const rainBonus = Number(firstRainBetween(START, START + duration, farm.id, START) !== null)
      expect(harvest(loaded, 2, START + duration + 1)).toEqual({ crop: 'carrot', amount: (plan === 'afternoon' ? 15 : 30) + rainBonus })
      expect(harvest(loaded, 2, START + duration + 1)).toHaveProperty('error')
    }
  })

  it('gives cared-for long crops extra produce without making care stop their growth', () => {
    const farm = createFarm(START); farm.dog = true
    plant(farm, 2, 'carrot', START, 'afternoon')
    const duration = farm.plots[2]!.duration
    expect(water(farm, 2, START)).toBeNull()
    settle(farm, START + duration * .5)
    expect(weed(farm, 2, START + duration * .5)).toBeNull()
    settle(farm, START + duration * .7)
    expect(tend(farm, 2, START + duration * .7)).toBeNull()
    expect(harvest(farm, 2, START + duration)).toEqual({ crop: 'carrot', amount: 18 })
  })

  it('keeps each season of a long-lived strawberry on the chosen growing schedule', () => {
    const farm = createFarm(START); farm.xp = 450; farm.seeds.strawberry = 1; farm.dog = true
    plant(farm, 1, 'strawberry', START, 'overnight')
    let now = START, total = 0
    for (let season = 1; season <= 3; season++) {
      now += farm.plots[1]!.duration
      settle(farm, now)
      const amount = 36 + Number(farm.plots[1]!.rainWatered); total += amount
      expect(harvest(farm, 1, now)).toEqual({ crop: 'strawberry', amount })
      if (season < 3) {
        expect(farm.plots[1]!.plan).toBe('overnight')
        expect(farm.plots[1]!.duration).toBe(Math.round(plantingDuration('strawberry', 'overnight') * .65))
      }
    }
    expect(farm.inventory.strawberry).toBe(total)
    expect(restoreFarm(JSON.stringify(farm), now)).not.toBeNull()
  })

  it('rotates daily tasks and selling bonuses at Shanghai midnight and locks the task list during leveling', () => {
    const beforeMidnight = Date.parse('2026-11-12T15:59:59Z'), midnight = beforeMidnight + 1000
    const farm = createFarm(beforeMidnight), tasks = dailyTasks(farm), special = marketSpecial(farm).id
    farm.xp = 800
    expect(dailyTasks(farm)).toEqual(tasks)
    settle(farm, beforeMidnight + 500)
    expect(dailyTasks(farm)).toEqual(tasks)
    expect(dayKey(midnight)).toBe(dayKey(beforeMidnight) + 1)
    settle(farm, midnight)
    expect(dailyTasks(farm)).not.toEqual(tasks)
    expect(farm.daily.tier).toBe(5)
    expect(new Set(dailyTasks(farm).map(t => t.key)).size).toBe(3)
    const seed = marketSpecial(farm).id
    farm.inventory[seed] = 2
    const price = cropSellPrice(farm, seed)
    expect(price).toBe(CROPS.find(c => c.id === seed)!.price * 1.25)
    expect(sell(farm, seed, midnight)).toBe(Math.round(price * 2))
    expect(sell(farm, seed, midnight)).toBe(0)
    expect(special).toBeDefined()
  })

  it('rewards weekly milestones once, keeps souvenirs and resets progress on Monday', () => {
    const sunday = Date.parse('2026-11-15T15:59:59Z'), monday = sunday + 1000
    const farm = createFarm(sunday), theme = weeklyTheme(farm)
    expect(claimWeekly(farm, sunday)).not.toBeNull()
    farm.weekly.score = 25
    expect(claimWeekly(farm, sunday)).toBeNull()
    expect(claimWeekly(farm, sunday)).not.toBeNull()
    const restored = restoreFarm(JSON.stringify(farm), sunday)!
    expect(restored.weekly.claimed).toBe(1)
    restored.weekly.score = 120
    expect(claimWeekly(restored, sunday)).toBeNull()
    expect(claimWeekly(restored, sunday)).toBeNull()
    expect(claimWeekly(restored, sunday)).not.toBeNull()
    const keepsakes = restored.weeklyBadges
    expect(keepsakes).toBeGreaterThan(0)
    expect(weekKey(monday)).toBe(weekKey(sunday) + 1)
    settle(restored, monday)
    expect(restored.weekly.score).toBe(0)
    expect(restored.weekly.claimed).toBe(0)
    expect(restored.weeklyBadges).toBe(keepsakes)
    expect(weeklyTheme(restored).name).not.toBe(theme.name)
    expect(claimWeekly(restored, monday)).not.toBeNull()
  })

  it('caps leaderboard work by activity per day and starts a fresh score on Monday', () => {
    const sunday = Date.parse('2026-11-15T15:59:00Z'), monday = sunday + 60000
    const farm = createFarm(sunday)
    farm.unlocked = 13; farm.landSlots = initialLandSlots(13); farm.seeds.carrot = 20
    for (let i = 0; i < 12; i++) expect(plant(farm, i, 'carrot', sunday + i)).toBeNull()
    expect(farm.weeklyBoard.score).toBe(10)
    expect(farm.weekly.score).toBe(12)
    expect(farm.weeklyBoard.days[6]!.water).toBe(10)
    const loaded = restoreFarm(JSON.stringify(farm), sunday + 20)!
    expect(loaded.weeklyBoard.score).toBe(10)
    expect(plant(loaded, 12, 'carrot', monday)).toBeNull()
    expect(loaded.weeklyBoard.week).toBe(weekKey(monday))
    expect(loaded.weeklyBoard.score).toBe(1)
    const old = JSON.parse(JSON.stringify(farm))
    delete old.weeklyBoard
    expect(restoreFarm(JSON.stringify(old), sunday + 20)!.weeklyBoard.score).toBe(0)
    old.weeklyBoard = { ...farm.weeklyBoard, score: 1191 }
    expect(restoreFarm(JSON.stringify(old), sunday + 20)).toBeNull()
  })

  it('credits offline workshop activity to the completion day rather than to the day of login', () => {
    const sunday = Date.parse('2026-11-15T15:58:00Z'), monday = sunday + 120000
    const farm = createFarm(sunday); farm.xp = 50; farm.inventory.wheat = 3
    expect(startProduction(farm, 'flour', sunday)).toBeNull()
    settle(farm, monday)
    expect(farm.products.flour).toBe(1)
    expect(farm.daily.produce).toBe(0)
    expect(farm.weekly.score).toBe(0)
    expect(farm.xp).toBe(58)
    expect(farm.weeklyBoard.score).toBe(0)
  })

  it('keeps separate daily caps when yesterday\'s production settles after today\'s planting', () => {
    const monday = Date.parse('2026-11-16T15:58:00Z'), tuesday = monday + 120000
    const farm = createFarm(monday)
    farm.xp = 50; farm.inventory.wheat = 3
    expect(startProduction(farm, 'flour', monday)).toBeNull()
    expect(plant(farm, 0, 'carrot', tuesday)).toBeNull()
    settleWorkshop(farm, tuesday)
    expect(farm.weeklyBoard.days[0]!.produce).toBe(1)
    expect(farm.weeklyBoard.days[1]!.water).toBe(1)
    expect(farm.weeklyBoard.score).toBe(5)
    settleWorkshop(farm, tuesday)
    expect(farm.weeklyBoard.score).toBe(5)
    const loaded = restoreFarm(JSON.stringify(farm), tuesday)!
    expect(loaded.weeklyBoard).toEqual(farm.weeklyBoard)
    settle(loaded, tuesday + 7 * 86400000)
    expect(loaded.weeklyBoard.score).toBe(0)
  })

  it('renews the daily cap without dropping the earlier days of the same week', () => {
    const monday = Date.parse('2026-11-16T04:00:00Z'), tuesday = monday + 86400000
    const farm = createFarm(monday)
    farm.unlocked = 24; farm.landSlots = initialLandSlots(24); farm.seeds.carrot = 24
    for (let i = 0; i < 24; i++) expect(plant(farm, i, 'carrot', i < 12 ? monday : tuesday)).toBeNull()
    expect(farm.weeklyBoard.score).toBe(20)
    expect(farm.weeklyBoard.days[0]!.water).toBe(10)
    expect(farm.weeklyBoard.days[1]!.water).toBe(10)
    expect(farm.weekly.score).toBe(24)
    const raw = JSON.parse(JSON.stringify(farm))
    raw.weeklyBoard.days[1].water = 11
    expect(restoreFarm(JSON.stringify(raw), tuesday)).toBeNull()
    raw.weeklyBoard.days = null
    expect(restoreFarm(JSON.stringify(raw), tuesday)).toBeNull()
  })

  it('migrates v3 progress with the same crops, duration, stock and already claimed daily reward', () => {
    const farm = createFarm(START)
    plant(farm, 0, 'carrot', START, 'quick')
    const legacy = JSON.parse(JSON.stringify(farm))
    legacy.version = 3; legacy.daily.claimed = true
    legacy.plots = legacy.plots.slice(0, 48); legacy.irrigation = legacy.irrigation.slice(0, 4)
    delete legacy.weekly; delete legacy.weeklyBadges
    legacy.plots.forEach((p: Record<string, unknown>) => { delete p.plan })
    const loaded = restoreFarm(JSON.stringify(legacy), START)!
    expect(loaded.version).toBe(10)
    expect(loaded.plots[0]!.duration).toBe(12 * 60000)
    expect(loaded.plots[0]!.plan).toBe('steady')
    expect(loaded.seeds).toEqual(farm.seeds)
    expect(loaded.daily.claimed).toBe(true)
    expect(claimDaily(loaded, START)).not.toBeNull()
    expect(loaded.weekly.score).toBe(0)
  })

  it('rejects malformed schedules and daily or weekly ledgers', () => {
    const farm = createFarm(START)
    for (const patch of [{ weekly: null }, { weeklyBadges: 8 }, { weekly: { ...farm.weekly, claimed: 4 } }, { weekly: { ...farm.weekly, score: -1 } }, { daily: { ...farm.daily, tier: 0 } }, { daily: { ...farm.daily, produce: -1 } }]) expect(restoreFarm(JSON.stringify({ ...farm, ...patch }), START)).toBeNull()
    farm.plots[0]!.plan = 'invalid' as 'quick'
    expect(restoreFarm(JSON.stringify(farm), START)).toBeNull()
  })

  it('migrates a real v4 forty-eight-plot save without changing its money, crops or irrigation', () => {
    const farm = createFarm(START)
    farm.coins = 765; farm.unlocked = 24; farm.landSlots = Array.from({ length: 24 }, (_, i) => i); farm.xp = 800; farm.irrigation[1] = true; farm.seeds.strawberry = 1
    expect(plant(farm, 13, 'strawberry', START)).toBeNull()
    const legacy = JSON.parse(JSON.stringify(farm))
    legacy.version = 4; legacy.plots = legacy.plots.slice(0, 48); legacy.irrigation = legacy.irrigation.slice(0, 4)
    for (const crop of CROPS.filter(c => c.category === 'flower')) {
      for (const field of ['seeds', 'inventory', 'collection', 'collectionClaims']) delete legacy[field][crop.id]
    }
    delete legacy.products.bouquet
    const loaded = restoreFarm(JSON.stringify(legacy), START)!
    expect(loaded.version).toBe(10)
    expect(loaded.plots).toHaveLength(400)
    expect(loaded.coins).toBe(765); expect(loaded.unlocked).toBe(24)
    expect(loaded.plots[13]).toEqual(farm.plots[13])
    expect(loaded.irrigation).toHaveLength(34); expect(loaded.irrigation[1]).toBe(true)
    expect(loaded.seeds.sunflower).toBe(0); expect(loaded.products.bouquet).toBe(0)
    expect(restoreFarm(JSON.stringify(loaded), START)).toEqual(loaded)
    const malformed = JSON.parse(JSON.stringify(loaded))
    delete malformed.inventory.rose
    expect(restoreFarm(JSON.stringify(malformed), START)).toBeNull()
  })

  it('grows flowers, preserves the harvest and consumes actual flowers for a bouquet once', () => {
    const farm = createFarm(START); farm.xp = 450
    farm.seeds.rose = 1; farm.seeds.tulip = 1
    for (const [index, crop] of [[0, 'rose'], [1, 'tulip']] as const) {
      expect(plant(farm, index, crop, START)).toBeNull()
      const ready = START + farm.plots[index]!.duration
      expect(plotPhase(farm.plots[index]!, ready - 1, index)).not.toBe('ready')
      const rainBonus = Number(firstRainBetween(START, ready, farm.id, START) !== null)
      expect(harvest(farm, index, ready)).toEqual({ crop, amount: 5 + index + rainBonus })
    }
    const at = START + 4 * 3600000
    expect(startProduction(farm, 'bouquet', at)).toBeNull()
    expect(farm.inventory.rose).toBe(farm.collection.rose - 2); expect(farm.inventory.tulip).toBe(farm.collection.tulip - 3)
    expect(settleWorkshop(farm, at + 180000)).toBe(1)
    expect(sellProduct(farm, 'bouquet')).toBe(480)
    expect(sellProduct(farm, 'bouquet')).toBe(0)
    expect(restoreFarm(JSON.stringify(farm), at + 180000)?.collection.rose).toBe(farm.collection.rose)
  })

  it('migrates v5 buildings without touching crops, balances or queued jobs', () => {
    const farm=createFarm(START);farm.unlocked=61; farm.landSlots = Array.from({ length: 61 }, (_, i) => i);farm.xp=5000;farm.coins=3210;farm.seeds.tomato=1
    plant(farm,60,'tomato',START);farm.jobs=[{product:'flour',readyAt:START+45000}]
    const legacy=JSON.parse(JSON.stringify(farm));legacy.version=5;legacy.plots=legacy.plots.slice(0,144);legacy.irrigation=legacy.irrigation.slice(0,12);delete legacy.buildings
    const loaded=restoreFarm(JSON.stringify(legacy),START)!
    expect(loaded.version).toBe(10);expect(loaded.buildings).toEqual(initialBuildings())
    expect(loaded.plots).toEqual(farm.plots);expect(loaded.irrigation).toEqual(farm.irrigation)
    expect(loaded.coins).toBe(3210);expect(loaded.seeds).toEqual(farm.seeds);expect(loaded.jobs).toEqual(farm.jobs)
    expect(restoreFarm(JSON.stringify(loaded),START)).toEqual(loaded)
  })
  it('requires levels and coins for construction and never charges after the final stage', () => {
    const farm=createFarm(START)
    expect(upgradeBuilding(farm,'house')).toContain('3 级');expect(farm.coins).toBe(180)
    farm.xp=10000;expect(upgradeBuilding(farm,'house')).toContain('600 金币');expect(farm.buildings.house).toBe(1)
    farm.coins=10000000
    expect(buyDecoration(farm, 'gazebo')).toBeNull()
    for(const item of BUILDINGS){
      for(let stage=1;stage<3;stage++){
        const before=farm.coins,next=nextBuildingUpgrade(farm,item.id)!
        expect(upgradeBuilding(farm,item.id)).toBeNull();expect(farm.coins).toBe(before-next.cost);expect(farm.buildings[item.id]).toBe(stage+1)
      }
      const coins=farm.coins;expect(upgradeBuilding(farm,item.id)).not.toBeNull();expect(farm.coins).toBe(coins)
    }
    expect(restoreFarm(JSON.stringify(farm),START)?.buildings).toEqual(farm.buildings)
  })
  it('migrates the old gazebo purchase without charging or granting an unowned pavilion', () => {
    for (const owned of [false, true]) {
      const farm = createFarm(START); farm.decorations.gazebo = owned; farm.buildings.garden = 3
      const legacy = JSON.parse(JSON.stringify(farm)); delete legacy.buildings.gazebo
      const loaded = restoreFarm(JSON.stringify(legacy), START)!
      expect(loaded).toEqual(farm)
      for (const bad of [0, 4, null, 1.5, '2', ...(owned ? [] : [2, 3])]) {
        legacy.buildings.gazebo = bad
        expect(restoreFarm(JSON.stringify(legacy), START)).toBeNull()
      }
    }
  })
  it('prices the pavilion by its own stage, never by the orchard', () => {
    const f = createFarm(START); f.buildings.garden = 3; f.coins = 15000
    expect(nextBuildingUpgrade(f, 'gazebo')).toBeNull()
    expect(upgradeBuilding(f, 'gazebo')).toContain('先')
    expect(buyDecoration(f, 'gazebo')).toContain('4 级')
    f.xp = 450
    expect(buyDecoration(f, 'gazebo')).toBeNull(); expect(f.coins).toBe(14350)
    expect(upgradeBuilding(f, 'gazebo')).toContain('6 级'); expect(f.coins).toBe(14350)
    f.xp = 1250; f.coins = 1799
    expect(upgradeBuilding(f, 'gazebo')).toContain('1800 金币'); expect(f.coins).toBe(1799)
    f.coins = 13800
    expect(upgradeBuilding(f, 'gazebo')).toBeNull(); expect(f.coins).toBe(12000)
    expect(upgradeBuilding(f, 'gazebo')).toContain('8 级')
    f.xp = 2450
    expect(upgradeBuilding(f, 'gazebo')).toBeNull(); expect(f.coins).toBe(0)
    expect(nextBuildingUpgrade(f, 'gazebo')).toBeNull(); expect(upgradeBuilding(f, 'gazebo')).toContain('完成')
    expect(f.buildings).toEqual({ ...initialBuildings(), garden: 3, gazebo: 3 })
  })
  it('expands the workshop queue and speeds only new grain jobs after upgrading the windmill', () => {
    const farm=createFarm(START);farm.xp=10000;farm.coins=10000000;farm.inventory.wheat=30;farm.inventory.corn=30
    expect(workshopCapacity(farm)).toBe(3)
    for(let i=0;i<3;i++)expect(startProduction(farm,'flour',START)).toBeNull()
    expect(startProduction(farm,'flour',START)).toContain('排满')
    const queue=structuredClone(farm.jobs)
    expect(upgradeBuilding(farm,'workshop')).toBeNull();expect(workshopCapacity(farm)).toBe(4)
    expect(upgradeBuilding(farm,'windmill')).toBeNull();expect(productionSeconds(farm,'flour')).toBe(40.5);expect(farm.jobs).toEqual(queue)
    expect(startProduction(farm,'flour',START)).toBeNull();expect(farm.jobs[3]!.readyAt-queue[2]!.readyAt).toBe(40500)
    expect(upgradeBuilding(farm,'workshop')).toBeNull();expect(upgradeBuilding(farm,'windmill')).toBeNull()
    expect(workshopCapacity(farm)).toBe(5);expect(productionSeconds(farm,'popcorn')).toBe(48)
    expect(productionSeconds(farm,'soup')).toBe(75);expect(productionSeconds(farm,'bouquet')).toBe(180)
    expect(startProduction(farm,'popcorn',START)).toBeNull();expect(restoreFarm(JSON.stringify(farm),START)?.jobs).toHaveLength(5)
    const stock=farm.inventory.wheat;expect(startProduction(farm,'flour',START)).not.toBeNull();expect(farm.inventory.wheat).toBe(stock)
  })
  it('rejects missing or invalid building levels and queues beyond the purchased capacity', () => {
    const farm=createFarm(START)
    for(const buildings of [undefined,[],{}, {...initialBuildings(),house:0},{...initialBuildings(),pond:4},{...initialBuildings(),garden:1.5},{...initialBuildings(),windmill:'2'}])expect(restoreFarm(JSON.stringify({...farm,buildings}),START)).toBeNull()
    const jobs=Array.from({length:4},(_,i)=>({product:'flour',readyAt:START+(i+1)*45000}))
    expect(restoreFarm(JSON.stringify({...farm,jobs}),START)).toBeNull()
  })

})
