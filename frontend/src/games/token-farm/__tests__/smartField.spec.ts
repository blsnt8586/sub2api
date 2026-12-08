import { describe, expect, it } from 'vitest'
import { createFarm, plant } from '../engine'
import { initialLandSlots } from '../land'
import { applyFieldPlan, planField } from '../smartField'
import { reaches } from '../irrigation'
import { GRID, initialVillage, validLayout, type VillageLayout } from '../villageLayout'

const now = Date.now()

describe('smart field arrangement', () => {
  it.each(['wide', 'square'] as const)('fits 400 beds around immovable obstacles (%s)', (shape) => {
    const farm = createFarm(now)
    farm.landSlots = initialLandSlots(400)
    const items: VillageLayout = []
    let beds = 0
    // Alternating obstacle columns leave no clear rectangle of either requested shape.
    for (let z = GRID.top; z <= GRID.bottom; z++) {
      for (let x = GRID.left; x <= GRID.right; x++) {
        if (x % 3 === 0) items.push({ id: `rock:${items.length}`, kind: 'rock', x, z, r: 0 })
        else if (beds < 400) items.push({ id: `plot:${beds++}`, kind: 'plot', x, z, r: 1 })
      }
    }
    Object.assign(items.find((item) => item.id === 'plot:0')!, { x: GRID.left, z: GRID.bottom })
    expect(validLayout(items, farm.landSlots)).toBe(true)
    const before = JSON.stringify(items)
    const result = planField(items, shape)
    expect(result.moved).toBeGreaterThan(0)
    expect(JSON.stringify(items)).toBe(before)
    expect(validLayout(result.layout, farm.landSlots)).toBe(true)
    expect(result.layout.map((i) => i.id)).toEqual(items.map((i) => i.id))
    expect(result.layout.filter((i) => i.kind === 'rock')).toEqual(items.filter((i) => i.kind === 'rock'))
  })

  it('keeps crops, timers, coins and owned slots through preview and apply', () => {
    const farm = createFarm(now)
    plant(farm, 0, 'carrot', now)
    const items = initialVillage(farm).filter((i) => i.id !== 'plot:4')
    Object.assign(items[0]!, { x: 10, z: 12 })
    farm.layout = items
    const before = JSON.parse(JSON.stringify(farm))
    const plan = planField(items, 'square')
    expect(farm).toEqual(before)
    expect(applyFieldPlan(farm, 'square', plan)).toBeNull()
    expect(farm).toEqual({ ...before, version: 12, layout: plan.layout })
    expect(farm.layout.some((i) => i.id === 'plot:4')).toBe(false)
    expect(planField(farm.layout, 'square').moved).toBe(0)
  })

  it('rejects an outdated preview without overwriting edits', () => {
    const farm = createFarm(now)
    farm.layout = initialVillage(farm)
    Object.assign(farm.layout[0]!, { x: 12, z: 12 })
    const preview = planField(farm.layout, 'wide')
    farm.layout = farm.layout.filter((i) => i.kind !== 'house')
    const before = JSON.stringify(farm)
    expect(applyFieldPlan(farm, 'wide', preview)).toMatch(/重新预览/)
    expect(JSON.stringify(farm)).toBe(before)
  })

  it('needs no changes with zero or one bed', () => {
    const items = initialVillage(createFarm(now)).slice(0, 1)
    for (const layout of [[], items]) expect(planField(layout, 'square')).toMatchObject({ layout, moved: 0, movedHeads: 0, coveredAfter: 0 })
  })
})

it.each([[173,15,'square'],[173,12,'wide'],[400,34,'square']] as const)('co-plans %i beds and %i disjoint sprinklers (%s)', (n, units, shape) => {
  const farm = createFarm(now); farm.landSlots = initialLandSlots(n)
  const items = initialVillage(farm)
  for (let i=0; i<units; i++) items.push({kind:'sprinkler', id:`sprinkler:${i}`, x:-13+Math.floor(i/20), z:GRID.top+i%20, r:i%4})
  expect(validLayout(items,farm.landSlots)).toBe(true)
  const text = JSON.stringify(items), plan = planField(items,shape)
  expect(JSON.stringify(items)).toBe(text)
  expect(plan.coveredAfter).toBe(Math.min(n,12*units))
  expect(plan.movedHeads).toBeGreaterThan(0)
  expect(validLayout(plan.layout,farm.landSlots)).toBe(true)
  expect(plan.layout.map(i=>[i.kind,i.id,i.r])).toEqual(items.map(i=>[i.kind,i.id,i.r]))
  const fixed = (list:VillageLayout) => list.filter(i => i.kind !== 'plot' && i.kind !== 'sprinkler')
  expect(fixed(plan.layout)).toEqual(fixed(items))
  const heads = plan.layout.filter(i=>i.kind==='sprinkler')
  expect(plan.layout.filter(i=>i.kind==='plot' && heads.some(h=>reaches(h,i)))).toHaveLength(plan.coveredAfter)
  expect(planField(items,shape)).toEqual(plan)
})
it('applies a head-only improvement with one planted bed; applying it twice does not move or repay anything', () => {
  const farm = createFarm(now); farm.irrigation[0]=true; farm.weatherSince=now+1
  farm.layout=[{kind:'plot',id:'plot:0',x:1,z:2,r:0},{kind:'sprinkler',id:'sprinkler:a',x:9,z:5,r:3}]
  plant(farm,0,'carrot',now,'quick'); const before={ ...farm.plots[0]! }, coins=farm.coins
  const plan=planField(farm.layout,'wide'); expect(plan).toMatchObject({ moved:0, movedHeads:1, coveredBefore:0, coveredAfter:1 })
  expect(farm.plots[0]).toEqual(before)
  expect(applyFieldPlan(farm,'wide',plan)).toBeNull(); expect(farm.plots[0]).toMatchObject({crop:before.crop,readyAt:before.readyAt,watered:true})
  expect(farm.coins).toBe(coins); expect(planField(farm.layout,'wide')).toMatchObject({moved:0,movedHeads:0})
})
