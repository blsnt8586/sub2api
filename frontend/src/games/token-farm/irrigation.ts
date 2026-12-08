import { plotCell } from './land'
import type { VillageItem, VillageLayout } from './villageLayout'

export const SPRINKLER_RADIUS = 2
export const SPRINKLER_UNLOCK_INTERVAL = 12
export type Cell = { x: number; z: number }
type IrrigationFarm = { landSlots: number[]; layout?: VillageLayout }

export function reaches(head: Cell, bed: Cell) {
  return (head.x - bed.x) ** 2 + (head.z - bed.z) ** 2 <= SPRINKLER_RADIUS ** 2
}
export function bedCell(slot: number) {
  const { column: x, row: z } = plotCell(slot)
  return { x, z }
}
export function fieldBeds(slots: readonly number[], layout?: VillageLayout): VillageItem[] {
  return layout ? layout.filter(i => i.kind === 'plot') : slots.map(s => ({ id: `plot:${s}`, kind: 'plot', ...bedCell(s), r: 0 }))
}
// Purchase grants inventory; only explicitly placed devices water anything.
export function fieldHeads(layout?: VillageLayout): VillageItem[] {
  return layout?.filter(i => i.kind === 'sprinkler') ?? []
}
export function irrigates(f: IrrigationFarm, index: number) {
  const bed = f.layout?.find(i => i.id === `plot:${f.landSlots[index]}`)
  return !!bed && f.layout!.some(i => i.kind === 'sprinkler' && reaches(i, bed))
}

// Transient presentation receipt from a real irrigation action. Never serialize or replay it on load.
const wateredByHead = new WeakMap<object, number>()
let sequence = 0
export function noteSprinklerWatering(plot: object, irrigated = true) {
  if (irrigated) wateredByHead.set(plot, ++sequence)
  else wateredByHead.delete(plot)
}
export const wateringReceipt = (plot: object) => wateredByHead.get(plot)
