import { plotCell, MAX_PLOTS, frontierPlots } from './land'
import { reaches, SPRINKLER_RADIUS } from './irrigation'
import type { Farm } from './engine'

// Cell coordinates are independent of the purchase order and of the camera.
export const GRID = { size: 2.2, x: -3.3, z: -2.18, left: -13, right: 15, top: -7, bottom: 22 }
export const CATALOG = {
  plot: ['菜地', 1, 1], house: ['农舍', 4, 3], workshop: ['晨光工坊', 3, 2], windmill: ['风车磨坊', 3, 2],
  pond: ['溪流荷塘', 3, 4], garden: ['庭院果园', 3, 3], gazebo: ['木凉亭', 2, 2],
  oak: ['橡树', 1, 1], birch: ['白桦', 1, 1], apple: ['苹果树', 1, 1], flowers: ['野花', 1, 1],
  fern: ['蕨草', 1, 1], bush: ['花灌木', 1, 1], rock: ['景石', 1, 1], lamp: ['村灯', 1, 1],
  path: ['石板路', 1, 1], fence: ['木围栏', 1, 1], creek: ['溪流支段', 3, 4],
  cart: ['手推车', 1, 1], wagon: ['木货车', 2, 1], tools: ['园艺工具架', 1, 1], hive: ['花径蜂箱', 1, 1],
  wreath: ['丰收花环', 1, 1], flags: ['庆典彩旗', 3, 1], lanterns: ['纪念灯架', 1, 3],
  market: ['阿禾', 1, 1], rewards: ['小满', 1, 1], gardener: ['阿树', 1, 1],
  hen: ['母鸡', 1, 1], dog: ['看门狗', 1, 1], sprinkler: ['喷灌器', 1, 1],
} as const
export type VillageKind = keyof typeof CATALOG
export interface VillageItem { id: string; kind: VillageKind; x: number; z: number; r: number }
export type VillageLayout = VillageItem[]
export interface BuildGhost { item: VillageItem; error: string; selected?: boolean; hidden?: boolean; pinned?: boolean }
/** CSS pixels within the canvas, not drawing-buffer pixels. */
export interface BuildAnchor { id: string; x: number; y: number }
export const UNIQUE = new Set<VillageKind>(['house', 'workshop', 'windmill', 'pond', 'garden', 'market', 'rewards', 'gardener', 'dog'])
export const MAX_ITEMS = 800
export function footprint(item: VillageItem) {
  const [, w, d] = CATALOG[item.kind]
  return item.r % 2 ? { w: d, d: w } : { w, d }
}
export function rotatedInPlace(item: VillageItem): VillageItem {
  const next = { ...item, r: (item.r + 1) % 4 }
  const before = footprint(item), after = footprint(next)
  // Keep the same pivot cell as manual placement, including even-sized footprints.
  next.x += Math.floor((before.w - 1) / 2) - Math.floor((after.w - 1) / 2)
  next.z += Math.floor((before.d - 1) / 2) - Math.floor((after.d - 1) / 2)
  return next
}
export function center(item: VillageItem) {
  const { w, d } = footprint(item)
  return { x: GRID.x + (item.x + (w - 1) / 2) * GRID.size, z: GRID.z + (item.z + (d - 1) / 2) * GRID.size }
}
export function villageBounds() {
  const minX = GRID.x + (GRID.left - .5) * GRID.size, maxX = GRID.x + (GRID.right + .5) * GRID.size
  const minZ = GRID.z + (GRID.top - .5) * GRID.size, maxZ = GRID.z + (GRID.bottom + .5) * GRID.size
  return { minX, maxX, minZ, maxZ, centerX: (minX + maxX) / 2, centerZ: (minZ + maxZ) / 2, width: maxX-minX, depth: maxZ-minZ, rows: GRID.bottom-GRID.top+1, gardens: 1 }
}
export function itemAt(items: VillageLayout, x: number, z: number) {
  return items.find(i => { const { w, d } = footprint(i); return x >= i.x && z >= i.z && x < i.x+w && z < i.z+d })
}
export function placementError(items: VillageLayout, item: VillageItem) {
  const { w, d } = footprint(item)
  if (!Number.isSafeInteger(item.x) || !Number.isSafeInteger(item.z) || item.x < GRID.left || item.z < GRID.top || item.x+w-1 > GRID.right || item.z+d-1 > GRID.bottom) return '超出庄园边界'
  for (const other of items) {
    if (other.id === item.id) continue
    const f = footprint(other)
    if (item.x < other.x+f.w && item.x+w > other.x && item.z < other.z+f.d && item.z+d > other.z) return item.kind === 'sprinkler' && other.kind === 'plot' ? '这里是菜地，请先移走或收起，再在草地上安装。' : `这里已有${CATALOG[other.kind][0]}`
  }
  if (items.length >= MAX_ITEMS && !items.some(i => i.id === item.id)) return '庄园物件已达上限'
  return ''
}
export function validLayout(value: unknown, slots: number[], legacyOnBed = false): value is VillageLayout {
  if (!Array.isArray(value) || value.length > MAX_ITEMS) return false
  const heads = new Set<string>(), beds = new Set<string>()
  const ids = new Set<string>(), cells = new Set<string>(), owned = new Set(slots.map(s => `plot:${s}`))
  for (const i of value as VillageLayout) {
    if (!i || !Object.prototype.hasOwnProperty.call(CATALOG, i.kind) || typeof i.id !== 'string' || ids.has(i.id) || !Number.isInteger(i.r) || i.r < 0 || i.r > 3) return false
    if (i.kind === 'plot' ? !owned.has(i.id) : UNIQUE.has(i.kind) ? i.id !== i.kind : !i.id.startsWith(i.kind+':') || !/^[a-z]+:[a-z0-9-]{1,40}$/.test(i.id)) return false
    if (!Number.isSafeInteger(i.x) || !Number.isSafeInteger(i.z)) return false
    ids.add(i.id)
    const {w,d} = footprint(i)
    if (i.x<GRID.left || i.z<GRID.top || i.x+w-1>GRID.right || i.z+d-1>GRID.bottom) return false
    const cell = `${i.x}:${i.z}`
    if (i.kind === 'plot') beds.add(cell)
    if (i.kind === 'sprinkler' && legacyOnBed) {
      if (heads.has(cell)) return false
      heads.add(cell); continue
    }
    for(let z=i.z;z<i.z+d;z++) for(let x=i.x;x<i.x+w;x++){const key=`${x}:${z}`; if(cells.has(key)) return false; cells.add(key)}
  }
  return [...heads].every(cell => beds.has(cell))
}
/** Only called after validating an old on-bed layout. Never clear crops, soil levels or queued work. */
export function detachLegacySprinklers(items: VillageLayout, farm: Farm): VillageLayout {
  const next = items.filter(i => i.kind !== 'sprinkler')
  const scheduled = new Set(farm.helper?.steps.slice(farm.helper.cursor).map(s => s.slot))
  let bedCount = next.filter(i => i.kind === 'plot').length
  for (const head of items.filter(i => i.kind === 'sprinkler')) {
    const at = next.findIndex(i => i.kind === 'plot' && i.x === head.x && i.z === head.z)
    const slot = Number(next[at]!.id.slice(5)), plot = farm.plots[farm.landSlots.indexOf(slot)]!
    if (bedCount > 1 && !plot.crop && plot.residue === 'none' && !scheduled.has(slot)) {
      next.splice(at, 1); bedCount--; next.push(head); continue
    }
    // Keep a planted / reserved bed. Find the nearest legal patch that still waters it.
    const options: VillageItem[] = []
    for (let dz = -SPRINKLER_RADIUS; dz <= SPRINKLER_RADIUS; dz++) for (let dx = -SPRINKLER_RADIUS; dx <= SPRINKLER_RADIUS; dx++) {
      const site = { ...head, x: head.x+dx, z: head.z+dz }
      if (reaches(head,site) && !placementError(next,site)) options.push(site)
    }
    const distance = (i: VillageItem) => (i.x-head.x)**2 + (i.z-head.z)**2
    options.sort((a,b) => distance(a)-distance(b))
    if (options[0]) next.push(options[0]) // No nearby grass: the unit stays in inventory.
  }
  return next
}
export function initialVillage(f: Pick<Farm,'landSlots'|'dog'|'decorations'|'irrigation'|'weeklyBadges'>): VillageLayout {
  const items: VillageLayout = f.landSlots.map(s => { const c = plotCell(s); return { id:`plot:${s}`,kind:'plot',x:c.column,z:c.row,r:0 } })
  const add = (kind: VillageKind, x:number,z:number,r=0) => {
    const i = { kind, id: UNIQUE.has(kind)?kind:`${kind}:${items.length}`, x,z,r }
    for(let radius=0;radius<=GRID.right-GRID.left;radius++) for(let dz=-radius;dz<=radius;dz++) for(let dx=-radius;dx<=radius;dx++) {
      if(Math.max(Math.abs(dx),Math.abs(dz))!==radius)continue
      const at={...i,x:x+dx,z:z+dz}; if(!placementError(items,at)){items.push(at);return}
    }
  }
  add('house',-4,-6); add('workshop',0,-5); add('windmill',4,-5); add('pond',7,-5); add('garden',-7,-6)
  add('oak',-7,-3); add('birch',10,-5); add('apple',9,2); add('oak',-9,2)
  add('market',-1,-2); add('gardener',1,-2); add('rewards',3,-2); add('cart',4,-2)
  add('wagon',2,-6); add('tools',3,-3)
  add('hen',-3,-2); add('hen',5,-2); add('hen',6,-2); add('lamp',-2,-2); add('lamp',2,-2)
  add('bush',-5,-2); add('fern',-6,-2); add('rock',7,-1); add('flowers',-3,-3)
  for(let x=-7;x<=6;x++) add('path',x,-1)
  for(let x=-7;x<=10;x++) add('fence',x,-7)
  if(f.dog) add('dog',0,-2)
  if(f.decorations.gazebo) add('gazebo',-9,-3)
  if(f.decorations.flowerbeds){add('hive',-10,-3); for(let x=-6;x<=-4;x++) add('flowers',x,-3)}
  if(f.weeklyBadges&1)add('wreath',-4,-3)
  if(f.weeklyBadges&2)add('flags',0,-3)
  if(f.weeklyBadges&4)add('lanterns',-11,-4)
  return items
}
export function nextPlotSlot(slots: number[], items: VillageLayout) {
  const active = new Set(items.filter(i=>i.kind==='plot').map(i=>i.id))
  return slots.find(s=>!active.has(`plot:${s}`)) ?? (slots.length < MAX_PLOTS ? frontierPlots(slots)[0] : undefined)
}
