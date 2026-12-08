import { describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { createFarmBeehive } from '../farmBeehive'
import { createSnowCover } from '../snowCover'
import { GRID } from '../villageLayout'

// The foragers must follow moved / rotated legacy copies without expanding the editor's pick target.
describe('flower-path beehive', () => {
  it('keeps the roof, lavender and landing board inside the paid cell in every orientation', () => {
    const hive = createFarmBeehive(createSnowCover())
    try {
      const copy = hive.root.clone()
      expect(copy.children).toHaveLength(3)
      expect(copy.getObjectByName('glazed-shingles')).toBeTruthy()
      for (let r = 0; r < 4; r++) {
        copy.rotation.y = (-r * Math.PI) / 2
        const bounds = new THREE.Box3().setFromObject(copy)
        for (const axis of ['x', 'z'] as const) {
          expect(bounds.min[axis]).toBeGreaterThan(-GRID.size / 2)
          expect(bounds.max[axis]).toBeLessThan(GRID.size / 2)
        }
        expect(bounds.min.y).toBeCloseTo(0.215, 3)
      }
    } finally {
      hive.dispose()
    }
  })

  it('translates and rotates one shared flight batch, pauses it, and releases it on storage', () => {
    const hive = createFarmBeehive(createSnowCover())
    const matrix = new THREE.Matrix4()
    const beeAt = (mesh: THREE.InstancedMesh) => {
      mesh.getMatrixAt(0, matrix)
      return new THREE.Vector3().setFromMatrixPosition(matrix)
    }
    try {
      hive.setSites([{ x: 0, z: 0, r: 0 }])
      hive.update(1, true)
      const swarm = hive.swarm.children[0] as THREE.InstancedMesh
      const previous = beeAt(swarm)
      hive.update(2, true)
      const original = beeAt(swarm)
      expect(original.distanceTo(previous)).toBeGreaterThan(0.1)
      hive.setSites([{ x: 4, z: -3, r: 1 }])
      hive.update(2, true)
      expect(
        beeAt(swarm).distanceTo(new THREE.Vector3(4 - original.z, original.y, -3 + original.x)),
      ).toBeLessThan(0.00001)
      const version = swarm.instanceMatrix.version
      hive.update(4, false)
      expect(swarm.visible).toBe(false)
      expect(swarm.instanceMatrix.version).toBe(version)
      const released = vi.fn()
      swarm.addEventListener('dispose', released)
      hive.setSites([
        { x: 4, z: -3, r: 1 },
        { x: 9, z: 7, r: 3 },
      ])
      hive.update(5, true)
      expect(released).toHaveBeenCalledOnce()
      expect(hive.swarm.children).toHaveLength(1)
      expect((hive.swarm.children[0] as THREE.InstancedMesh).count).toBe(6)
      hive.setSites([])
      hive.update(6, true)
      expect(hive.swarm.children).toHaveLength(0)
    } finally {
      hive.dispose()
    }
  })
})
