import { describe, expect, it } from 'vitest'
import { createFarm as createFarmWithRandomId, plant, restoreFarm, settle, clearPlot, water, type Farm } from '../engine'
import { helperQuote, hireHelper, settleHelper } from '../farmHelper'
import { HELPER_HOME, helperPose, helperStand } from '../helperModel'
import { initialLandSlots } from '../land'

// A stable farm keeps these care/irrigation fixtures dry at creation.
function createFarm(now: number) { const farm = createFarmWithRandomId(now); farm.id = 'test-farm'; return farm }

const START = 1794400000000
function hired(action: 'plant' | 'care' | 'clear' | 'harvest' = 'plant', setup?: (farm: Farm) => void) {
  const f = createFarm(START); setup?.(f)
  expect(hireHelper(f, action, 'carrot', START)).toBeNull()
  return f
}
describe('hired farm helper', () => {
  it('charges once, reserves only available seeds and visits plots over time', () => {
    const f = hired(), j = f.helper!
    expect(j.steps).toHaveLength(6); expect(f.coins).toBe(162); expect(f.seeds.carrot).toBe(2)
    expect(f.plots.slice(0, 6).every(p => p.crop === null)).toBe(true)
    expect(hireHelper(f, 'plant', 'carrot', START)).not.toBeNull()
    expect(f.coins).toBe(162)
    settleHelper(f, j.steps[0]!.finishAt - 1); expect(f.plots[0]!.crop).toBeNull()
    settleHelper(f, j.steps[0]!.finishAt); expect(f.plots[0]!.crop).toBe('carrot'); expect(f.plots[1]!.crop).toBeNull()
    expect(f.seeds.carrot).toBe(2); expect(j.cursor).toBe(1)
    const xp = f.xp
    settleHelper(f, j.steps[0]!.finishAt); expect(f.xp).toBe(xp)
    settleHelper(f, j.homeAt); expect(f.helper).toBeNull()
    expect(f.plots.slice(0, 6).every(p => p.crop === 'carrot')).toBe(true)
    expect(f.plots.slice(6).every(p => p.crop === null)).toBe(true)
  })
  it('restores running work without charging again, then settles offline visits exactly once', () => {
    const f = hired(), j = f.helper!
    settleHelper(f, j.steps[1]!.finishAt)
    const loaded = restoreFarm(JSON.stringify(f), j.steps[1]!.finishAt)!
    expect(loaded).not.toBeNull(); expect(loaded.helper!.cursor).toBe(2)
    settleHelper(loaded, j.homeAt + 720000); settle(loaded, j.homeAt + 720000)
    expect(loaded.helper).toBeNull(); expect(loaded.coins).toBe(162); expect(loaded.seeds.carrot).toBe(2)
    const xp = loaded.xp
    expect(settleHelper(loaded, j.homeAt + 720001).changed).toBe(false); expect(loaded.xp).toBe(xp)
    expect(restoreFarm(JSON.stringify(loaded), j.homeAt + 720001)).not.toBeNull()
  })
  it('skips a manually planted crop and refunds its reserved seed and wage', () => {
    const f = hired(), j = f.helper!
    plant(f, 0, 'cabbage', START + 1)
    settleHelper(f, j.homeAt)
    expect(f.plots[0]!.crop).toBe('cabbage'); expect(f.seeds.carrot).toBe(3); expect(f.coins).toBe(164)
    expect(j.skipped).toBe(1); expect(j.refunded).toBe(2)
  })
  it('quotes limited seeds and refuses empty work or insufficient coins without charging', () => {
    const f = createFarm(START); f.seeds.carrot = 2
    expect(helperQuote(f, 'plant', 'carrot', START)).toMatchObject({ count: 2, cost: 10 })
    f.coins = 9
    expect(hireHelper(f, 'plant', 'carrot', START)).not.toBeNull()
    expect(f.coins).toBe(9); expect(f.seeds.carrot).toBe(2); expect(f.helper).toBeNull()
    f.coins = 100; f.seeds.carrot = 0
    expect(hireHelper(f, 'plant', 'carrot', START)).not.toBeNull()
    expect(hireHelper(f, 'care', 'carrot', START)).not.toBeNull()
    expect(hireHelper(f, 'clear', 'carrot', START)).not.toBeNull()
    expect(hireHelper(f, 'harvest', 'carrot', START)).not.toBeNull()
    expect(f.coins).toBe(100)
  })
  it('only works on the selected free-shaped owned plots, including plot 400', () => {
    const f = createFarm(START); f.unlocked = 400; f.landSlots = initialLandSlots(400); f.seeds.carrot = 400; f.coins = 1000
    expect(hireHelper(f, 'plant', 'carrot', START)).toBeNull()
    const j = f.helper!; expect(restoreFarm(JSON.stringify(f), START)?.helper).toEqual(j); expect(new TextEncoder().encode(JSON.stringify(f)).length).toBeLessThan(512 * 1024); settleHelper(f, j.homeAt)
    expect(f.plots.every(p => p.crop === 'carrot')).toBe(true)
    expect(f.seeds.carrot).toBe(0); expect(f.coins).toBe(194)
    expect(f.weeklyBoard.score).toBe(10)
    expect(f.weekly.score).toBe(400)
  })
  it('waters without spending fertilizer or changing mature crops', () => {
    const f = createFarm(START); plant(f, 0, 'carrot', START)
    const at = START + 1000, seeds = f.seeds.carrot, fertilizer = f.fertilizer
    expect(hireHelper(f, 'care', 'carrot', at)).toBeNull()
    settleHelper(f, f.helper!.homeAt)
    expect(f.plots[0]!.watered).toBe(true); expect(f.seeds.carrot).toBe(seeds); expect(f.fertilizer).toBe(fertilizer)
    expect(helperQuote(f, 'care', 'carrot', at + 10000).count).toBe(0)
  })
  it('refunds care already completed by the player and never awards it twice', () => {
    const f = createFarm(START); plant(f, 0, 'carrot', START)
    hireHelper(f, 'care', 'carrot', START + 1)
    water(f, 0, START + 2); const xp = f.xp, j = f.helper!
    settleHelper(f, j.homeAt)
    expect(j.skipped).toBe(1); expect(f.xp).toBe(xp); expect(f.coins).toBe(174)
  })
  it('harvests real stock once and never clears a later planting', () => {
    const f = createFarm(START); plant(f, 0, 'carrot', START)
    const now = START + 720001; settle(f, now)
    expect(hireHelper(f, 'harvest', 'carrot', now)).toBeNull()
    const j = f.helper!; settleHelper(f, j.homeAt)
    expect(f.inventory.carrot).toBeGreaterThan(0); const stock = f.inventory.carrot
    settleHelper(f, j.homeAt); expect(f.inventory.carrot).toBe(stock)
    expect(hireHelper(f, 'clear', 'carrot', j.homeAt)).toBeNull()
    const clearing = f.helper!
    clearPlot(f, 0, j.homeAt + 1); plant(f, 0, 'cabbage', j.homeAt + 2)
    settleHelper(f, clearing.homeAt)
    expect(f.plots[0]!.crop).toBe('cabbage'); expect(clearing.skipped).toBe(1)
  })
  it('loads older saves without helper fields and rejects forged work positions or accounting', () => {
    const legacy = createFarm(START); delete (legacy as Partial<Farm>).helper
    expect(restoreFarm(JSON.stringify(legacy), START)!.helper).toBeNull()
    const f = hired(), job = f.helper!
    for (const patch of [{ paid: 0 }, { cursor: 3 }, { steps: [{ ...job.steps[0], slot: 143 }] }, { homeAt: START }, { refunded: 8 }]) {
      expect(restoreFarm(JSON.stringify({ ...f, helper: { ...job, ...patch } }), START)).toBeNull()
    }
  })
  it('derives walking, working and return poses from the same saved visit timeline', () => {
    const f = hired(), j = f.helper!, step = j.steps[0]!
    expect(helperPose(j, START).phase).toBe('walking')
    const working = helperPose(j, step.arriveAt + 400)
    expect(working).toMatchObject({ ...helperStand(step.slot), phase: 'working', slot: step.slot })
    expect(helperPose(j, j.steps.at(-1)!.finishAt + 1).phase).toBe('walking')
    expect(helperPose(j, j.homeAt + 1)).toMatchObject({ ...HELPER_HOME, phase: 'idle' })
  })
  it('balances multiple crop choices over empty plots and reserves each actual seed stock once', () => {
    const f = createFarm(START), selection = ['carrot', 'cabbage', 'sunflower'] as const
    const before = { ...f.seeds }
    expect(helperQuote(f, 'plant', selection, START).allocations).toEqual(selection.map(crop => ({ crop, count: 2 })))
    expect(hireHelper(f, 'plant', selection, START)).toBeNull()
    const j = f.helper!
    expect(j.steps.map(step => step.crop)).toEqual(['carrot', 'cabbage', 'sunflower', 'carrot', 'cabbage', 'sunflower'])
    for (const crop of selection) expect(f.seeds[crop]).toBe(before[crop] - 2)
    expect(f.coins).toBe(162)
    settleHelper(f, j.homeAt)
    expect(f.plots.slice(0, 6).map(plot => plot.crop)).toEqual(j.steps.map(step => step.crop))
    for (const crop of selection) expect(f.seeds[crop]).toBe(before[crop] - 2)
  })
  it('redistributes when one crop runs out and ignores repeated selections', () => {
    const f = createFarm(START); f.seeds.carrot = 1; f.seeds.cabbage = 8
    const quote = helperQuote(f, 'plant', ['carrot', 'cabbage', 'carrot'], START)
    expect(quote).toMatchObject({ count: 6, cost: 18, allocations: [{ crop: 'carrot', count: 1 }, { crop: 'cabbage', count: 5 }] })
    hireHelper(f, 'plant', ['carrot', 'cabbage'], START)
    expect(f.seeds.carrot).toBe(0); expect(f.seeds.cabbage).toBe(3)
  })
  it('restores mixed sowing and refunds the exact skipped crop without duplicate seeds or payment', () => {
    const f = createFarm(START), before = { ...f.seeds }
    hireHelper(f, 'plant', ['carrot', 'cabbage'], START)
    const j = f.helper!
    settleHelper(f, j.steps[0]!.finishAt)
    plant(f, 1, 'sunflower', j.steps[0]!.finishAt + 1)
    const loaded = restoreFarm(JSON.stringify(f), j.steps[0]!.finishAt + 1)!
    expect(loaded).not.toBeNull()
    settleHelper(loaded, j.homeAt)
    expect(loaded.plots.slice(0, 6).map(plot => plot.crop)).toEqual(['carrot', 'sunflower', 'carrot', 'cabbage', 'carrot', 'cabbage'])
    expect(loaded.coins).toBe(164); expect(loaded.seeds.carrot).toBe(before.carrot - 3); expect(loaded.seeds.cabbage).toBe(before.cabbage - 2)
    const seeds = { ...loaded.seeds }; settleHelper(loaded, j.homeAt + 1)
    expect(loaded.seeds).toEqual(seeds); expect(restoreFarm(JSON.stringify(loaded), j.homeAt + 1)).not.toBeNull()
  })
  it('explains empty or locked choices and rechecks stock at confirmation', () => {
    const f = createFarm(START)
    expect(helperQuote(f, 'plant', [], START).error).toContain('请选择')
    expect(hireHelper(f, 'plant', ['carrot', 'corn'], START)).toContain('2')
    expect(f.coins).toBe(180); expect(f.helper).toBeNull()
    expect(helperQuote(f, 'plant', ['carrot', 'cabbage'], START).count).toBe(6)
    f.seeds.carrot = 0; f.seeds.cabbage = 1
    expect(hireHelper(f, 'plant', ['carrot', 'cabbage'], START)).toBeNull()
    expect(f.coins).toBe(172); expect(f.helper!.steps.map(step => step.crop)).toEqual(['cabbage'])
  })
  it('keeps single-crop contracts compatible and rejects unknown per-plot crop data', () => {
    const f = hired(), j = f.helper!
    for (const step of j.steps) delete step.crop
    const legacy = restoreFarm(JSON.stringify(f), START)!
    expect(legacy).not.toBeNull(); settleHelper(legacy, j.homeAt)
    expect(legacy.plots.slice(0, 6).every(plot => plot.crop === 'carrot')).toBe(true)
    j.steps[0]!.crop = 'invalid' as 'carrot'
    expect(restoreFarm(JSON.stringify(f), START)).toBeNull()
  })
})
