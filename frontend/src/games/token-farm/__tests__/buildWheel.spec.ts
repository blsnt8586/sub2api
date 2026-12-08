import { describe, expect, it } from 'vitest'
import { buildWheelPoints, placementArc } from '../buildWheel'
import { createFarm } from '../engine'
import { editVillage } from '../villageActions'
import { initialVillage, rotatedInPlace, type VillageItem } from '../villageLayout'

describe('object action wheel', () => {
  const bounds = { width: 390, top: 140, bottom: 730 }
  it('puts actions around an open center', () => {
    expect(buildWheelPoints({ x: 195, y: 400 }, bounds)).toEqual([
      { x: 135, y: 400 }, { x: 195, y: 340 }, { x: 255, y: 400 }, { x: 195, y: 460 }
    ])
  })
  it.each([[12, 310], [378, 310], [195, 155], [195, 722], [12, 149]])('fits distinct touch targets near %i,%i', (x, y) => {
    const points = buildWheelPoints({ x, y }, bounds)
    expect(points).toHaveLength(4)
    for (const [i, p] of points!.entries()) {
      expect(p.x).toBeGreaterThanOrEqual(23); expect(p.x).toBeLessThanOrEqual(bounds.width - 23)
      expect(p.y).toBeGreaterThanOrEqual(bounds.top + 23); expect(p.y).toBeLessThanOrEqual(bounds.bottom - 23)
      expect(points!.slice(i + 1).every(q => Math.max(Math.abs(p.x-q.x), Math.abs(p.y-q.y)) >= 46)).toBe(true)
    }
  })
  it('switches to the accessible dock when the target is offscreen or there is no room', () => {
    expect(buildWheelPoints(null, bounds)).toBeNull()
    expect(buildWheelPoints({ x: 75, y: 75 }, { width: 150, top: 50, bottom: 80 })).toBeNull()
  })
  it('keeps the rotation pivot stable across four turns and rejects occupied cells without mutating the save', () => {
    const item: VillageItem = { kind: 'flags', id: 'flags:test', x: 1, z: 1, r: 0 }
    let rotated = item
    for (let i = 0; i < 4; i++) rotated = rotatedInPlace(rotated)
    expect(rotated).toEqual(item)
    const farm = createFarm(Date.now())
    farm.layout = [initialVillage(farm)[0]!, { ...item, x: -1, z: -1 }]
    const before = JSON.stringify(farm)
    expect(editVillage(farm, rotatedInPlace(farm.layout[1]!))).toContain('已有菜地')
    expect(JSON.stringify(farm)).toBe(before)
  })
})

describe('placement preview arc', () => {
  const bounds = { width: 360, top: 150, bottom: 710 }, size = { width: 196, height: 92 }
  it.each([
    [180, 400, 'above'], [10, 160, 'below'], [350, 705, 'above']
  ] as const)('fits the visible map at %i,%i without covering the tile', (x,y,side) => {
    const arc = placementArc({ x, y }, bounds, size)
    expect(arc.side).toBe(side)
    expect(arc.x).toBeGreaterThanOrEqual(0)
    expect(arc.x + size.width).toBeLessThanOrEqual(bounds.width)
    expect(arc.y).toBeGreaterThanOrEqual(bounds.top)
    expect(arc.y + size.height).toBeLessThanOrEqual(bounds.bottom)
    expect(side === 'above' ? arc.y + size.height < y : arc.y > y).toBe(true)
  })
})
