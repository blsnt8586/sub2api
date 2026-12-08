/** Stable position ids shared by saves, gameplay and the Three.js scene. */
export const LEGACY_MAX_PLOTS = 144
export const MAX_PLOTS = 400

export function initialLandSlots(count = 6): number[] {
  return Array.from({ length: Math.max(0, Math.min(MAX_PLOTS, Math.floor(count))) }, (_, i) => i)
}

interface Cell { column: number; row: number }

/** Preserve the first 144 positions, then continue outward to a 20x20 square. */
const CELLS: Cell[] = (() => {
  const cells: Cell[] = []
  let left = 0, right = 2, rows = 2, expandRight = true
  for (let row = 0; row < rows; row++) for (let column = left; column <= right; column++) cells.push({ column, row })
  while (cells.length < MAX_PLOTS) {
    for (let column = left; column <= right; column++) cells.push({ column, row: rows })
    rows++
    if (cells.length >= MAX_PLOTS) break
    const column = expandRight ? ++right : --left
    for (let row = 0; row < rows; row++) cells.push({ column, row })
    expandRight = !expandRight
  }
  return cells
})()
const CELL_INDEX = new Map(CELLS.map((cell, index) => [cell.column + ':' + cell.row, index]))

export function plotCell(index: number) {
  const cell = CELLS[index]
  if (!cell) throw new RangeError('Unknown farm plot: ' + index)
  return { ...cell }
}

/** All unowned cells sharing an edge with any owned cell. */
export function frontierPlots(land: number | readonly number[]): number[] {
  const owned = new Set(typeof land === 'number' ? initialLandSlots(land) : land), frontier = new Set<number>()
  for (const slot of owned) {
    const cell = CELLS[slot]!
    for (const [dx, dz] of [[-1, 0], [1, 0], [0, -1], [0, 1]]) {
      const index = CELL_INDEX.get((cell.column + dx!) + ':' + (cell.row + dz!))
      if (index !== undefined && !owned.has(index)) frontier.add(index)
    }
  }
  return [...frontier].sort((a, b) => a - b)
}
