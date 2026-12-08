import { describe, expect, it } from 'vitest'
import { createFarm, MAX_PLOTS, restoreFarm, unlockPlot } from '../engine'
import { estateBounds, farmPlotBounds, frontierPlots, plotCell, plotPosition } from '../worldLayout'
import { initialLandSlots } from '../land'

function neighbors(a: number, b: number) {
  const x = plotCell(a), y = plotCell(b)
  return Math.abs(x.column - y.column) + Math.abs(x.row - y.row) === 1
}

describe('continuous farm land', () => {
  it('places every newly purchased plot beside existing land, including the thirteenth', () => {
    for (let i = 6; i < MAX_PLOTS; i++) {
      expect(Array.from({ length: i }, (_, j) => j).some(j => neighbors(i, j)), 'plot ' + i).toBe(true)
    }
    expect(neighbors(12, 6)).toBe(true)
    const cells = Array.from({ length: MAX_PLOTS }, (_, i) => plotCell(i))
    expect(new Set(cells.map(p => p.column + ':' + p.row)).size).toBe(MAX_PLOTS)
    expect(new Set(cells.map(p => p.column)).size).toBe(20)
    expect(new Set(cells.map(p => p.row)).size).toBe(20)
  })

  it('keeps exactly one surrounding layer of rough land for existing sequential saves', () => {
    for (let unlocked = 6; unlocked < MAX_PLOTS; unlocked++) {
      const frontier = frontierPlots(unlocked)
      expect(frontier).toContain(unlocked)
      for (const i of frontier) {
        expect(i).toBeGreaterThanOrEqual(unlocked)
        expect(Array.from({ length: unlocked }, (_, j) => j).some(j => neighbors(i, j))).toBe(true)
      }
      const cells = new Set(Array.from({ length: unlocked }, (_, i) => { const p = plotCell(i); return `${p.column}:${p.row}` }))
      for (let i = unlocked; i < MAX_PLOTS; i++) {
        const p = plotCell(i), adjacent = [[-1,0],[1,0],[0,-1],[0,1]].some(([dx,dz]) => cells.has(`${p.column+dx!}:${p.row+dz!}`))
        expect(frontier.includes(i)).toBe(adjacent)
      }
    }
    expect(frontierPlots(MAX_PLOTS)).toEqual([])
  })

  it('contains all owned and frontier beds, grows when needed and stays compact at full size', () => {
    for (let unlocked = 6; unlocked <= MAX_PLOTS; unlocked++) {
      const bounds = estateBounds(unlocked), ids = [...Array.from({ length: unlocked }, (_, i) => i), ...frontierPlots(unlocked)]
      for (const i of ids) {
        const p = plotPosition(i)
        expect(p.x - 1.02).toBeGreaterThan(bounds.minX + 1)
        expect(p.x + 1.02).toBeLessThan(bounds.maxX - 1)
        expect(p.z - .89).toBeGreaterThan(bounds.minZ)
        expect(p.z + .89).toBeLessThan(bounds.maxZ - .8)
      }
      if (unlocked > 6) expect(bounds.maxZ).toBeGreaterThanOrEqual(estateBounds(unlocked - 1).maxZ)
    }
    expect(estateBounds(MAX_PLOTS).depth).toBeGreaterThan(estateBounds(6).depth)
    const full = estateBounds(MAX_PLOTS)
    expect(Math.abs(full.width - full.depth)).toBeLessThan(2)
    expect(farmPlotBounds(13).width).toBeGreaterThan(6)
  })

  it('preserves saved crops, land upgrades and irrigation while expansion adds exactly one plot', () => {
    const farm = createFarm(1794400000000)
    farm.unlocked = 12; farm.landSlots = Array.from({ length: 12 }, (_, i) => i); farm.coins = 10000; farm.xp = 5000
    farm.plots[0]!.landLevel = 3; farm.irrigation[0] = true
    const restored = restoreFarm(JSON.stringify(farm), farm.lastSeen)!
    const positions = Array.from({ length: 12 }, (_, i) => plotPosition(i))
    expect(unlockPlot(restored)).toBeNull()
    expect(restored.unlocked).toBe(13)
    expect(restored.coins).toBe(9690)
    expect(restored.plots).toEqual(farm.plots)
    expect(restored.irrigation).toEqual(farm.irrigation)
    expect(Array.from({ length: 12 }, (_, i) => plotPosition(i))).toEqual(positions)
  })

  it('contains a farm extended in any direction and exposes the exact edge of its chosen shape', () => {
    for (const seed of [3, 19, 71]) {
      const owned = initialLandSlots()
      while (owned.length < MAX_PLOTS) {
        const frontier = frontierPlots(owned), count = owned.length
        for (const slot of frontier) expect(owned.some(id => neighbors(slot, id))).toBe(true)
        const slot = frontier[(seed * count + count ** 2) % frontier.length]!
        const originalPositions = owned.map(plotPosition)
        owned.push(slot)
        const bounds = estateBounds(owned)
        for (const id of [...owned, ...frontierPlots(owned)]) {
          const p = plotPosition(id)
          expect(p.x - 1.02).toBeGreaterThan(bounds.minX + 1)
          expect(p.x + 1.02).toBeLessThan(bounds.maxX - 1)
          expect(p.z + .89).toBeLessThan(bounds.maxZ - .8)
        }
        expect(owned.slice(0, count).map(plotPosition)).toEqual(originalPositions)
      }
      expect(new Set(owned).size).toBe(MAX_PLOTS)
      expect(frontierPlots(owned)).toEqual([])
    }
  })
})
