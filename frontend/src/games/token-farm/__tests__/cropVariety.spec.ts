import { describe, expect, it } from 'vitest'
import { CROPS, CROP_UNLOCK_RULES, ADDED_CROP_IDS, EXPANDED_CROP_IDS } from '../crops'
import { createFarm, cropUnlock, buySeeds, plant, upgradeLand, unlockPlot, harvest, clearPlot, settle, restoreFarm, seasonsFor, claimMastery, sell, marketOrder, type Farm } from '../engine'
import { helperQuote, hireHelper } from '../farmHelper'
import { initialLandSlots } from '../land'

const NOW = 1794820000000
function estate(count = 6) { const f = createFarm(NOW); f.unlocked = count; f.landSlots = initialLandSlots(count); f.xp = 1e6; f.coins = 1e7; return f }

describe('new crop discovery and longer cycles', () => {
  it('opens each new species by either acreage or upgraded owned land, and counts higher soil tiers', () => {
    expect(CROPS).toHaveLength(60)
    for (const id of ADDED_CROP_IDS) {
      const rule = CROP_UNLOCK_RULES[id]!, area = estate(rule.plots - 1)
      expect(cropUnlock(area, id).unlocked).toBe(false)
      expect(unlockPlot(area)).toBeNull()
      expect(cropUnlock(area, id).unlocked).toBe(true)
      const soil = estate(Math.max(6, rule.soilCount))
      for (let i = 0; i < rule.soilCount - 1; i++) soil.plots[i]!.landLevel = 3
      expect(cropUnlock(soil, id).unlocked).toBe(false)
      for (let i = soil.unlocked; i < soil.plots.length; i++) soil.plots[i]!.landLevel = 3
      expect(cropUnlock(soil, id).unlocked).toBe(false)
      soil.plots[rule.soilCount - 1]!.landLevel = rule.soilLevel
      expect(cropUnlock(soil, id).unlocked).toBe(true)
      expect(restoreFarm(JSON.stringify(soil), NOW)).not.toBeNull()
    }
  })
  it('checks buying, direct planting and mixed helper contracts before spending coins or seeds', () => {
    const f = estate(); f.seeds.hydrangea = 10
    const before = structuredClone(f)
    expect(buySeeds(f,'hydrangea',1)).toContain('180')
    expect(plant(f,0,'hydrangea',NOW)).toContain('三级地')
    expect(helperQuote(f,'plant',['carrot','hydrangea'],NOW).error).toContain('三级地')
    expect(hireHelper(f,'plant',['carrot','hydrangea'],NOW)).not.toBeNull()
    expect(f).toEqual(before)
    for (let i=0;i<3;i++) expect(upgradeLand(f,i)).toBeNull()
    expect(cropUnlock(f,'daisy').unlocked).toBe(true)
    expect(buySeeds(f,'daisy',1)).toBeNull()
    expect(plant(f,5,'daisy',NOW)).toBeNull() // Discovery applies farm-wide, even to a level-one bed.
    expect(f.plots[5]!.duration).toBe(50*60000)
  })
  it('preserves v8 inventory, current crop duration, upgrades and an active helper while adding empty stocks once', () => {
    const f = estate(64); f.plots[0]!.landLevel=3; f.buildings.house=2; f.irrigation[1]=true
    plant(f,0,'carrot',NOW); f.plots[0]!.duration=456000; f.plots[0]!.readyAt=NOW+456000; f.inventory.rose=13
    expect(hireHelper(f,'plant','carrot',NOW)).toBeNull()
    const legacy=JSON.parse(JSON.stringify(f));legacy.version=8
    for (const field of ['seeds','inventory','collection','collectionClaims']) for(const id of ADDED_CROP_IDS) delete legacy[field][id]
    const loaded=restoreFarm(JSON.stringify(legacy),NOW)!
    expect(loaded.version).toBe(10); expect(loaded.plots).toEqual(f.plots); expect(loaded.helper).toEqual(f.helper)
    expect(loaded.coins).toBe(f.coins); expect(loaded.inventory.rose).toBe(13); expect(loaded.buildings).toEqual(f.buildings); expect(loaded.irrigation).toEqual(f.irrigation)
    for(const id of ADDED_CROP_IDS){expect(loaded.seeds[id]).toBe(0);expect(loaded.inventory[id]).toBe(0);expect(loaded.collection[id]).toBe(0);expect(loaded.collectionClaims[id]).toBe(0)}
    expect(restoreFarm(JSON.stringify(loaded),NOW)).toEqual(loaded)
    const broken=structuredClone(loaded); delete (broken.seeds as Partial<Farm['seeds']>).daisy
    expect(restoreFarm(JSON.stringify(broken),NOW)).toBeNull()
  })
  it('keeps mature and active old crops intact and applies the longer duration only when planting again', () => {
    const f=estate();plant(f,0,'carrot',NOW)
    f.plots[0]!.duration=600000;f.plots[0]!.readyAt=NOW+600000
    const loaded=restoreFarm(JSON.stringify({...f,version:8}),NOW+600000)!
    settle(loaded,NOW+600000)
    expect(harvest(loaded,0,NOW+600000)).not.toHaveProperty('error')
    expect(clearPlot(loaded,0,NOW+600000)).toBeNull()
    expect(plant(loaded,0,'carrot',NOW+600000)).toBeNull()
    expect(loaded.plots[0]!.duration).toBe(12*60000)
  })
  it.each(ADDED_CROP_IDS)('grows %s through all seasons offline, preserves its stock and credits collection once', id => {
    const f=estate(400);expect(buySeeds(f,id,1)).toBeNull();expect(plant(f,0,id,NOW)).toBeNull()
    const seedCount=f.seeds[id];let now=NOW
    for(let season=1;season<=seasonsFor(id);season++){
      now+=f.plots[0]!.duration;settle(f,now)
      expect(harvest(f,0,now)).toMatchObject({crop:id})
      expect(f.seeds[id]).toBe(seedCount)
      const loaded=restoreFarm(JSON.stringify(f),now)!;expect(loaded).not.toBeNull();expect(loaded.inventory[id]).toBe(f.inventory[id])
    }
    const stock=f.inventory[id], coins=f.coins
    expect(harvest(f,0,now)).toHaveProperty('error');expect(f.inventory[id]).toBe(stock)
    expect(f.collection[id]).toBe(stock);expect(claimMastery(f,id)).not.toBeNull()
    expect(sell(f,id,now)).toBeGreaterThan(0);expect(f.coins).toBeGreaterThan(coins);expect(f.inventory[id]).toBe(0)
  })
  it('migrates a real v9 catalog without clearing its flowers, seed stock, current crop or helper', () => {
    const f=estate(144);f.plots.slice(0,80).forEach(p=>{p.landLevel=3});f.seeds.dahlia=3;f.inventory.peony=11;f.collection.rose=80;f.collectionClaims.rose=1
    expect(plant(f,0,'dahlia',NOW)).toBeNull()
    expect(hireHelper(f,'plant','carrot',NOW)).toBeNull()
    const old=JSON.parse(JSON.stringify(f));old.version=9
    for(const field of ['seeds','inventory','collection','collectionClaims'])for(const id of EXPANDED_CROP_IDS)delete old[field][id]
    const restored=restoreFarm(JSON.stringify(old),NOW)!
    expect(restored.version).toBe(10);expect(restored.plots).toEqual(f.plots);expect(restored.helper).toEqual(f.helper)
    expect(restored.inventory.peony).toBe(11);expect(restored.seeds.dahlia).toBe(2);expect(restored.coins).toBe(f.coins)
    expect(restored.collection.rose).toBe(80);expect(restored.collectionClaims.rose).toBe(1)
    for(const id of EXPANDED_CROP_IDS)expect([restored.seeds[id],restored.inventory[id],restored.collection[id],restored.collectionClaims[id]]).toEqual([0,0,0,0])
    expect(restoreFarm(JSON.stringify(restored),NOW)).toEqual(restored)
    delete old.inventory.daisy
    expect(restoreFarm(JSON.stringify(old),NOW)).toBeNull()
  })
  it('keeps an existing town order stable when expansion unlocks additional crops', () => {
    const f=estate(11),order=marketOrder(f);expect(unlockPlot(f)).toBeNull();expect(marketOrder(f)).toEqual(order)
  })
})
