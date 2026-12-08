import { SPRINKLER_UNLOCK_INTERVAL as REGION_SIZE } from './irrigation'
import { MAX_PLOTS, initialLandSlots, plotCell, frontierPlots } from './land'
export { plotCell, frontierPlots } from './land'

// Ground surface shared by the meadow and its boundary fixtures.
export const MEADOW_GRADE = 0.202
export const POND_CENTER = { x: 11.3, z: -5.6 } as const
export const PLOT_SPACING = { x: 2.2, z: 1.9 } as const
export const FIRST_PLOT_Z = -2.18

export function plotPosition(index: number) {
  const cell = plotCell(index)
  return { x: (cell.column - 1.5) * PLOT_SPACING.x, z: FIRST_PLOT_Z + cell.row * PLOT_SPACING.z }
}

export function farmPlotBounds(land: number | readonly number[], includeFrontier = false) {
  const owned = typeof land === 'number' ? initialLandSlots(Math.max(6, Math.min(MAX_PLOTS, land))) : land
  const ids = [...owned, ...(includeFrontier ? frontierPlots(owned) : [])]
  const positions = ids.map(plotPosition)
  const minX = Math.min(...positions.map(p => p.x)) - 1.02, maxX = Math.max(...positions.map(p => p.x)) + 1.02
  const minZ = Math.min(...positions.map(p => p.z)) - .89, maxZ = Math.max(...positions.map(p => p.z)) + .89
  return { minX, maxX, minZ, maxZ, centerX: (minX + maxX) / 2, centerZ: (minZ + maxZ) / 2, width: maxX - minX, depth: maxZ - minZ }
}

export function estateBounds(land: number | readonly number[]) {
  const count = typeof land === 'number' ? land : land.length, field = farmPlotBounds(land, true)
  const rows = Math.round((field.maxZ - .89 - FIRST_PLOT_Z) / PLOT_SPACING.z) + 1
  const minZ = -13, maxZ = Math.max(5.5, field.maxZ + 1.5)
  const maxX = Math.max(16.3, Math.abs(field.minX) + 3.2, Math.abs(field.maxX) + 3.2, (maxZ - minZ) / 2), minX = -maxX
  return { minX, maxX, minZ, maxZ, centerX: (minX + maxX) / 2, centerZ: (minZ + maxZ) / 2, width: maxX - minX, depth: maxZ - minZ, rows, gardens: Math.ceil(count / REGION_SIZE) }
}
