import { describe, expect, it } from 'vitest'
import * as THREE from 'three'
import { createEstateTerrain } from '../terrain'
import { estateBounds } from '../worldLayout'
import { MAX_PLOTS } from '../land'

describe('expanded estate geometry', () => {
  it('edges the custom build grid with a fence, not a raised slab, and leaves a walk-through entrance', () => {
    const root = new THREE.Group(),
      timber = new THREE.MeshBasicMaterial()
    const terrain = createEstateTerrain(
      root,
      () => {
        throw new Error('Custom terrain should have no paving or raised platform')
      },
      timber
    )
    try {
      const bounds = terrain.update(6, true)
      const parcel = root.getObjectByName('estate-terrain')!
      const fence = parcel.getObjectByName('estate-boundary-fence') as THREE.InstancedMesh
      expect(fence).toBeInstanceOf(THREE.InstancedMesh)
      expect(parcel.children).toHaveLength(1)
      fence.geometry.computeBoundingBox()
      const matrix = new THREE.Matrix4(),
        sides = new Set<string>()
      for (let i = 0; i < fence.count; i++) {
        fence.getMatrixAt(i, matrix)
        const part = fence.geometry.boundingBox!.clone().applyMatrix4(matrix)
        const edges = [
          part.max.x < bounds.minX,
          part.min.x > bounds.maxX,
          part.max.z < bounds.minZ,
          part.min.z > bounds.maxZ
        ]
        // Even the gate caps and diagonal struts must stay off player-owned tiles.
        expect(edges.some(Boolean)).toBe(true)
        if (edges[3]) {
          expect(part.max.x < bounds.centerX - 1.5 || part.min.x > bounds.centerX + 1.5).toBe(true)
        }
        // Test for actual rails along the sides, rather than just four corner posts.
        if (part.max.z - part.min.z > 1) {
          if (edges[0]) sides.add('west')
          if (edges[1]) sides.add('east')
        }
        if (part.max.x - part.min.x > 1) {
          if (edges[2]) sides.add('north')
          if (edges[3]) sides.add(part.max.x < bounds.centerX ? 'south-left' : 'south-right')
        }
      }
      expect(sides).toEqual(new Set(['north', 'west', 'east', 'south-left', 'south-right']))
      terrain.update(173, true)
      expect(parcel.getObjectByName('estate-boundary-fence')).toBe(fence)
    } finally {
      terrain.dispose()
      timber.dispose()
    }
  })

  it('rebuilds the estate boundary when width changes without a new row', () => {
    const root = new THREE.Group(),
      shape = new THREE.BoxGeometry(1, 1, 1),
      material = new THREE.MeshBasicMaterial()
    const terrain = createEstateTerrain(
      root,
      (parent, _color, x, y, z, w, h, d) => {
        const mesh = new THREE.Mesh(shape, material)
        mesh.position.set(x, y, z)
        mesh.scale.set(w, h, d)
        parent.add(mesh)
        return mesh
      },
      material
    )
    try {
      let before = estateBounds(6),
        count = 7
      for (; count < MAX_PLOTS; count++) {
        const after = estateBounds(count)
        if (before.rows === after.rows && before.width !== after.width) break
        before = after
      }
      expect(count).toBeLessThan(MAX_PLOTS)
      terrain.update(count - 1)
      const old = new THREE.Box3().setFromObject(root)
      terrain.update(count)
      const expanded = new THREE.Box3().setFromObject(root)
      expect(expanded.max.x).toBeGreaterThan(old.max.x)
      const full = terrain.update(MAX_PLOTS),
        actual = new THREE.Box3().setFromObject(root)
      expect(actual.min.x).toBeLessThanOrEqual(full.minX)
      expect(actual.max.x).toBeGreaterThanOrEqual(full.maxX)
      expect(actual.max.z).toBeGreaterThanOrEqual(full.maxZ)
    } finally {
      terrain.dispose()
      shape.dispose()
      material.dispose()
    }
  })
})
