import { applyIrrigation, type Farm } from './engine'
import { reaches, SPRINKLER_RADIUS } from './irrigation'
import { footprint, GRID, initialVillage, validLayout, type VillageItem, type VillageLayout } from './villageLayout'

export type FieldShape = 'square' | 'wide'
export interface FieldPlan {
  layout: VillageLayout
  moved: number // beds only
  movedHeads: number
  coveredBefore: number
  coveredAfter: number
}

/** Pack only the beds on the map. Prefer a clear rectangle close to the current field. */
function packBeds(items: VillageLayout, shape: FieldShape) {
  const beds = items.filter((item) => item.kind === 'plot')
  if (beds.length < 2) return { layout: items, moved: 0 }
  const width = GRID.right - GRID.left + 1,
    height = GRID.bottom - GRID.top + 1
  const free = new Uint8Array(width * height).fill(1)
  for (const item of items) {
    if (item.kind === 'plot') continue
    const { w, d } = footprint(item)
    for (let z = 0; z < d; z++)
      for (let x = 0; x < w; x++) {
        free[(item.z + z - GRID.top) * width + item.x + x - GRID.left] = 0
      }
  }
  const cols = Math.min(width, Math.ceil(Math.sqrt(beds.length * (shape === 'wide' ? 2 : 1))))
  const rows = Math.ceil(beds.length / cols)
  const avgX = beds.reduce((sum, i) => sum + i.x - GRID.left, 0) / beds.length
  const avgZ = beds.reduce((sum, i) => sum + i.z - GRID.top, 0) / beds.length
  let bestScore = Infinity,
    left = 0,
    top = 0
  for (let z = 0; z <= height - rows; z++)
    for (let x = 0; x <= width - cols; x++) {
      let blocked = 0
      for (let i = 0; i < beds.length; i++)
        blocked += 1 - free[(z + Math.floor(i / cols)) * width + x + (i % cols)]!
      const distance = (x + (cols - 1) / 2 - avgX) ** 2 + (z + (rows - 1) / 2 - avgZ) ** 2
      const score = blocked * (width * width + height * height + 1) + distance
      if (score < bestScore) {
        bestScore = score
        left = x
        top = z
      }
    }
  // If the village has no contiguous room, use the nearest free cells for the remainder.
  const targets = new Set<number>()
  for (let i = 0; i < beds.length; i++) {
    const key = (top + Math.floor(i / cols)) * width + left + (i % cols)
    if (free[key]) targets.add(key)
  }
  if (targets.size < beds.length) {
    const distance = (key: number) =>
      Math.max(left - (key % width), (key % width) - (left + cols - 1), 0) +
      Math.max(top - Math.floor(key / width), Math.floor(key / width) - (top + rows - 1), 0)
    const spare = Array.from(free.keys())
      .filter((key) => free[key] && !targets.has(key))
      .sort((a, b) => distance(a) - distance(b) || a - b)
    for (const key of spare) {
      targets.add(key)
      if (targets.size === beds.length) break
    }
  }
  // Reserve the destinations already occupied by their own beds before moving any others.
  const moving = new Set<string>()
  for (const bed of beds) {
    const cell = (bed.z - GRID.top) * width + bed.x - GRID.left
    if (!targets.delete(cell)) moving.add(bed.id)
  }
  const destinations = targets.values()
  const layout = items.map((item) => {
    if (!moving.has(item.id)) return item
    const key = destinations.next().value!
    return { ...item, x: GRID.left + (key % width), z: GRID.top + Math.floor(key / width) }
  })
  return { layout, moved: moving.size }
}

const width = GRID.right - GRID.left + 1
const cell = (i: { x: number; z: number }) => (i.z - GRID.top) * width + i.x - GRID.left
const pos = (key: number) => ({ x: GRID.left + key % width, z: GRID.top + Math.floor(key / width) })
const map = Array.from({ length: width * (GRID.bottom - GRID.top + 1) }, (_, key) => pos(key))
const neighbors = map.map(site => {
  const result: number[] = []
  for (let dz = -SPRINKLER_RADIUS; dz <= SPRINKLER_RADIUS; dz++) for (let dx = -SPRINKLER_RADIUS; dx <= SPRINKLER_RADIUS; dx++) {
    const p = { x: site.x + dx, z: site.z + dz }
    if ((dx || dz) && p.x >= GRID.left && p.x <= GRID.right && p.z >= GRID.top && p.z <= GRID.bottom && reaches(site, p)) result.push(cell(p))
  }
  return result
})
// Keep as many IDs in their own cells as possible. Moving a bed must never exchange crops or land deeds.
function assign(items: VillageItem[], sites: Set<number>, moves: Map<string, number>) {
  const moving = items.filter(i => !sites.delete(cell(i)))
  const rest = sites.values()
  for (const i of moving) moves.set(i.id, rest.next().value!)
}
function spanCost(sites: Set<number>, aspect: number) {
  let left = Infinity, right = -Infinity, top = Infinity, bottom = -Infinity
  for (const k of sites) { const p = map[k]!; left = Math.min(left,p.x); right = Math.max(right,p.x); top = Math.min(top,p.z); bottom = Math.max(bottom,p.z) }
  const w = right-left+1, d = bottom-top+1
  return Math.max(w/aspect,d)*1000 + w*d
}

export function planField(items: VillageLayout, shape: FieldShape): FieldPlan {
  const heads = items.filter(i => i.kind === 'sprinkler'), beds = items.filter(i => i.kind === 'plot')
  if (!heads.length || !beds.length) return { ...packBeds(items,shape), movedHeads: 0, coveredBefore: 0, coveredAfter: 0 }
  const originalBeds = new Set(beds.map(cell)), originalHeads = new Set(heads.map(cell))
  const irrigation = (sites: Set<number>) => new Set([...sites].flatMap(k => neighbors[k]!))
  const covered = (plots: Set<number>, wet: Set<number>) => [...plots].reduce((n,k) => n + Number(wet.has(k)),0)
  const before = covered(originalBeds,irrigation(originalHeads)), aspect = shape === 'wide' ? 2 : 1
  let best: FieldPlan = { layout: items, moved: 0, movedHeads: 0, coveredBefore: before, coveredAfter: before }
  let bestShape = spanCost(originalBeds,aspect)
  const free = new Uint8Array(map.length).fill(1)
  for (const item of items) if (item.kind !== 'plot' && item.kind !== 'sprinkler') {
    const { w, d } = footprint(item)
    for (let z = 0; z < d; z++) for (let x = 0; x < w; x++) free[cell(item) + z*width + x] = 0
  }
  const cells = map.map((_,k) => k).filter(k => free[k])
  const adjacent = neighbors.map(ns => ns.filter(k => free[k]))
  const base = packBeds(items.filter(i => i.kind !== 'sprinkler'),shape).layout.filter(i => i.kind === 'plot')
  const cx = base.reduce((n,i) => n+i.x,0)/base.length, cz = base.reduce((n,i) => n+i.z,0)/base.length
  const rank = map.map(({x,z}) => Math.max(Math.abs(x-cx)/aspect,Math.abs(z-cz))*100 + Math.abs(x-cx)/aspect+Math.abs(z-cz))
  cells.sort((a,b) => rank[a]! - rank[b]! || a-b)

  function consider(plots: Set<number>, sites: Set<number>) {
    // If all plots are already served, leave spare units where they were whenever possible.
    for (const k of [...originalHeads,...cells]) {
      if (sites.size === heads.length) break
      if (!plots.has(k)) sites.add(k)
    }
    const count = covered(plots,irrigation(sites)), cost = spanCost(plots,aspect)
    if (count < best.coveredAfter || (count === best.coveredAfter && cost > bestShape)) return
    const moves = new Map<string, number>()
    assign(beds,plots,moves); const moved = moves.size
    assign(heads,sites,moves)
    if (count === best.coveredAfter && cost === bestShape && moves.size >= best.moved+best.movedHeads) return
    bestShape = cost
    best = { layout: items.map(i => moves.has(i.id) ? { ...i,...map[moves.get(i.id)!]! } : i), moved, movedHeads: moves.size-moved, coveredBefore: before, coveredAfter: count }
  }
  // Try moving only devices first. A well-designed field need not be rebuilt to reach one more bed.
  const dry = new Set(originalBeds), fixedSites = new Set<number>(), grass = cells.filter(k => !dry.has(k))
  while (dry.size && fixedSites.size < heads.length) {
    let winner = -1, gain = 0
    for (const k of grass) {
      const n = adjacent[k]!.reduce((sum,b) => sum + Number(dry.has(b)),0)
      if (n > gain || (n && n === gain && originalHeads.has(k) && !originalHeads.has(winner))) { winner = k; gain = n }
    }
    if (!gain) break
    fixedSites.add(winner); for (const b of adjacent[winner]!) dry.delete(b)
  }
  consider(new Set(originalBeds),fixedSites)

  // A radius-2 cross has 12 planting sites + its nozzle. Try translations of both staggered
  // orientations: same-colour centers have disjoint footprints. Rank fertile, compact blocks first.
  const diameter = 2*SPRINKLER_RADIUS+1, period = 1+2*SPRINKLER_RADIUS*(SPRINKLER_RADIUS+1)
  const centers = [...cells].sort((a,b) => adjacent[b]!.length-adjacent[a]!.length || rank[a]!-rank[b]! || a-b)
  for (const sign of [-1,1]) {
    const groups: number[][] = Array.from({length:period},() => [])
    for (const k of centers) { const { x,z } = map[k]!; groups[((x+sign*diameter*z)%period+period)%period]!.push(k) }
    for (const group of groups) {
      const sites = new Set<number>(), wet = new Set<number>()
      for (const k of group) {
        if (sites.size === heads.length || wet.size >= beds.length || !adjacent[k]!.length) break
        sites.add(k); for (const b of adjacent[k]!) wet.add(b)
      }
      const plots = new Set<number>()
      for (const useWater of [true,false]) for (const k of cells) {
        if (plots.size === beds.length) break
        if (!sites.has(k) && wet.has(k) === useWater) plots.add(k)
      }
      consider(plots,sites)
    }
  }
  return best
}

export function applyFieldPlan(farm: Farm, shape: FieldShape, preview: FieldPlan): string | null {
  const fresh = planField(farm.layout ?? initialVillage(farm), shape)
  if (
    (!fresh.moved && !fresh.movedHeads) ||
    JSON.stringify(preview.layout) !== JSON.stringify(fresh.layout) ||
    !validLayout(fresh.layout, farm.landSlots)
  )
    return '布局已变化，请重新预览'
  farm.layout = fresh.layout
  farm.version = 12
  applyIrrigation(farm, Date.now())
  return null
}
