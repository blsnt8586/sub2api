import * as THREE from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import { estateBounds } from './worldLayout'
import { villageBounds } from './villageLayout'
import { createEstateFence } from './estateFence'

type Box = (
  parent: THREE.Object3D,
  color: string,
  x: number,
  y: number,
  z: number,
  w: number,
  h: number,
  d: number
) => THREE.Mesh

/** The visible boundary follows the parcel; player-built fences live in the village layout. */
export function createEstateTerrain(parent: THREE.Object3D, box: Box, timber: THREE.Material) {
  const root = new THREE.Group()
  root.name = 'estate-terrain'
  parent.add(root)
  const board = new RoundedBoxGeometry(1, 1, 1, 1, 0.06)
  let signature = ''
  let fence: THREE.InstancedMesh | undefined
  const ownedGeometry: THREE.BufferGeometry[] = []
  function update(land: number | readonly number[], custom = false) {
    const bounds = custom ? villageBounds() : estateBounds(land)
    const nextSignature = `${custom}:${bounds.minX}:${bounds.maxX}:${bounds.minZ}:${bounds.maxZ}`
    if (signature === nextSignature) return bounds
    signature = nextSignature
    ownedGeometry.forEach((g) => g.dispose())
    ownedGeometry.length = 0
    root.clear()
    // The meadow supplies a continuous ground surface through the entrance and under every bed.
    fence?.dispose()
    fence = createEstateFence(bounds, timber, board)
    if (custom) {
      root.add(fence)
      return bounds
    }
    const pathExtent = bounds.maxX - 0.55,
      south = bounds.maxZ - 0.8
    for (let z = -7.8, i = 0; z < -4.3; z += 0.7, i++) {
      const tile = box(root, i % 2 ? '#d8c7a2' : '#e3d4b2', 0, 0.26, z, 0.94, 0.075, 0.47)
      tile.rotation.y = Math.sin(i) * 0.18
    }
    // The village entrance and side paths stay clear of the continuous planting field.
    for (let x = -pathExtent, i = 0; x < pathExtent; x += 0.7, i++) {
      const tile = box(root, i % 2 ? '#e3d4b2' : '#d8c7a2', x, 0.26, -4.7, 0.5, 0.075, 0.72)
      tile.rotation.y = Math.sin(i * 0.7) * 0.08
    }
    for (let z = -4, i = 0; z < south; z += 0.7, i++)
      for (const x of [bounds.minX + 2, bounds.maxX - 2]) {
        const tile = box(root, i % 3 ? '#e0d0af' : '#d4c19b', x, 0.25, z, 0.65, 0.065, 0.43)
        tile.rotation.y = Math.sin(i * 1.7) * 0.08
      }
    // Batch the original estate paths by material.
    root.updateMatrixWorld(true)
    const batches = new Map<THREE.Material, THREE.BufferGeometry[]>()
    root.traverse((object) => {
      if (!(object instanceof THREE.Mesh)) return
      const material = object.material as THREE.Material
      const geometry = (
        object.geometry.index ? object.geometry.toNonIndexed() : object.geometry.clone()
      ).applyMatrix4(object.matrixWorld)
      if (!batches.has(material)) batches.set(material, [])
      batches.get(material)!.push(geometry)
    })
    root.clear()
    for (const [material, parts] of batches) {
      const geometry = mergeGeometries(parts, false)
      parts.forEach((g) => g.dispose())
      if (!geometry) continue
      ownedGeometry.push(geometry)
      const mesh = new THREE.Mesh(geometry, material)
      mesh.castShadow = mesh.receiveShadow = true
      root.add(mesh)
    }
    root.add(fence)
    return bounds
  }
  return {
    update,
    dispose() {
      board.dispose()
      fence?.dispose()
      ownedGeometry.forEach((g) => g.dispose())
      root.removeFromParent()
    }
  }
}
