import * as THREE from 'three'
import { estateBounds, farmPlotBounds, frontierPlots, plotPosition } from './worldLayout'
import { initialLandSlots } from './land'
import { center, footprint, GRID, type VillageLayout } from './villageLayout'

/** Fit the crops into the space between the HUD and tools, independently of the estate size. */
export function farmCameraLayout(land: number | readonly number[], width: number, height: number, overview = false, layout?: VillageLayout, editing = false) {
  width = Math.max(1, width); height = Math.max(1, height)
  const compact = width < 560, bounds = overview ? estateBounds(land) : farmPlotBounds(land, true)
  let subjects=layout?.filter(i=>overview||i.kind==='plot')
  if(layout&&!subjects?.length)subjects=layout
  const actual=subjects?.map(i=>{const p=center(i), f=footprint(i);return {minX:p.x-f.w*GRID.size/2,maxX:p.x+f.w*GRID.size/2,minZ:p.z-f.d*GRID.size/2,maxZ:p.z+f.d*GRID.size/2}})
  if(actual?.length){const minX=Math.min(...actual.map(b=>b.minX)),maxX=Math.max(...actual.map(b=>b.maxX)),minZ=Math.min(...actual.map(b=>b.minZ)),maxZ=Math.max(...actual.map(b=>b.maxZ));Object.assign(bounds,{centerX:(minX+maxX)/2,centerZ:(minZ+maxZ)/2,width:maxX-minX,depth:maxZ-minZ})}
  const target = new THREE.Vector3(bounds.centerX, .45, bounds.centerZ)
  const distance = Math.max(1, Math.max(bounds.width, bounds.depth) / 32)
  const direction = compact ? new THREE.Vector3(1.8, 20, 17) : new THREE.Vector3(10, 19, 20)
  const position = target.clone().add(direction.multiplyScalar(distance))
  const view = new THREE.OrthographicCamera(); view.position.copy(position); view.lookAt(target); view.updateMatrixWorld(true)
  const points: THREE.Vector3[] = []
  const footprints = actual?.length ? actual : overview ? [bounds] : (() => {
    const owned = typeof land === 'number' ? initialLandSlots(land) : land
    return [...owned, ...frontierPlots(owned)].map(slot => { const p = plotPosition(slot); return { minX: p.x - 1.02, maxX: p.x + 1.02, minZ: p.z - .89, maxZ: p.z + .89 } })
  })()
  // Fit real beds rather than empty corners of the bounding rectangle of an irregular field.
  for (const box of footprints) for (const x of [box.minX, box.maxX]) for (const z of [box.minZ, box.maxZ]) for (const y of [.2, overview ? 5.2 : 2.25]) points.push(new THREE.Vector3(x, y, z).applyMatrix4(view.matrixWorldInverse))
  const minX = Math.min(...points.map(p => p.x)), maxX = Math.max(...points.map(p => p.x))
  const minY = Math.min(...points.map(p => p.y)), maxY = Math.max(...points.map(p => p.y))
  const padding = {
    left: compact ? 15 : Math.min(65, width * .06),
    right: compact ? 15 : Math.min(65, width * .06),
    top: Math.min(compact ? 154 : 112, height * .22),
    bottom: editing ? Math.min(245, height * .42) : Math.min(compact ? 175 : 155, height * .29),
  }
  const scale = Math.max(1 / 52, (maxX - minX) / Math.max(1, width - padding.left - padding.right), (maxY - minY) / Math.max(1, height - padding.top - padding.bottom))
  const centerX = (minX + maxX) / 2 - (padding.left - padding.right) * scale / 2
  const centerY = (minY + maxY) / 2 + (padding.top - padding.bottom) * scale / 2
  return {
    target, position, padding,
    left: centerX - width * scale / 2, right: centerX + width * scale / 2,
    top: centerY + height * scale / 2, bottom: centerY - height * scale / 2,
  }
}
