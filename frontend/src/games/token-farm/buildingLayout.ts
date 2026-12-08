import * as THREE from 'three'
import type { BuildingId } from './engine'
import { POND_CENTER } from './worldLayout'

/** Base footprints stay north of the field. Upgrade additions extend these picking bounds. */
export const BUILDING_SITES: Record<BuildingId, { x: number; z: number; width: number; depth: number; height: number }> = {
  house: { x: -6.8, z: -10, width: 4.5, depth: 3.8, height: 4.15 },
  workshop: { x: -1, z: -9.6, width: 3.6, depth: 3.1, height: 2.8 },
  windmill: { x: 6.8, z: -9.8, width: 3.8, depth: 3.4, height: 4.65 },
  pond: { x: POND_CENTER.x, z: POND_CENTER.z, width: 3.2, depth: 4.5, height: .9 },
  garden: { x: -12.7, z: -7.8, width: 5.8, depth: 6.2, height: 3.8 },
  gazebo: { x: -12.5, z: -5.5, width: 3.8, depth: 3.2, height: 3.25 },
}

export function buildingPickBounds(id: BuildingId, additions?: THREE.Box3) {
  const site = BUILDING_SITES[id]
  const bounds = new THREE.Box3(new THREE.Vector3(site.x - site.width / 2, .2, site.z - site.depth / 2), new THREE.Vector3(site.x + site.width / 2, .2 + site.height, site.z + site.depth / 2))
  // Garden border hedges run around the entire field; its entrance remains the picking area.
  if (id !== 'garden' && additions && !additions.isEmpty()) bounds.union(additions)
  return bounds
}
