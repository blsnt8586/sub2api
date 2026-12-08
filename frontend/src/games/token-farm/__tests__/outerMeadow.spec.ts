import * as THREE from 'three'
import { describe, expect, it, vi } from 'vitest'
import { createOuterMeadow } from '../outerMeadow'
import { createSnowCover } from '../snowCover'
import { createCanopyTint } from '../canopyTint'
import { estateBounds } from '../worldLayout'
import { villageBounds } from '../villageLayout'

function setup() {
  const scene = new THREE.Group(),
    texture = new THREE.Texture()
  const turf = new THREE.MeshStandardMaterial({ map: texture })
  const meadow = createOuterMeadow(scene, turf, createCanopyTint(), createSnowCover())
  const batch = (name: string) => scene.getObjectByName(`meadow-${name}`) as THREE.InstancedMesh
  return { scene, texture, turf, meadow, batch }
}

describe('scenery beyond the estate', () => {
  it('keeps a continuous grass surface below the plot tops and beyond the camera range', () => {
    const { scene, texture, meadow } = setup()
    const g = scene.getObjectByName('surrounding-grass') as THREE.Mesh<
      THREE.BufferGeometry,
      THREE.MeshStandardMaterial
    >
    const box = new THREE.Box3().setFromObject(g)
    expect(box.max.y).toBeLessThan(0.21)
    expect(box.max.y).toBeGreaterThan(0)
    expect(box.min.x).toBeLessThan(-600)
    expect(box.max.z).toBeGreaterThan(600)
    expect(g.material.map).toBe(texture)
    expect(g.geometry.getAttribute('normal').getY(0)).toBeCloseTo(1)
    meadow.dispose()
  })
  it('keeps scattered vegetation outside both the editable village and expanding old parcels', () => {
    const { meadow, batch } = setup(),
      m = new THREE.Matrix4()
    for (const bounds of [estateBounds(6), estateBounds(173), villageBounds()]) {
      meadow.update(bounds)
      for (const name of ['leaves', 'herbs', 'flowers']) {
        const instance = batch(name)
        expect(instance.count).toBeGreaterThan(30)
        for (let i = 0; i < instance.count; i++) {
          instance.getMatrixAt(i, m)
          const [x, , z] = m.elements.slice(12)
          expect(x! < bounds.minX || z! < bounds.minZ || x! > bounds.maxX || z! > bounds.maxZ).toBe(true)
        }
      }
      const canopy = batch('leaves')
      meadow.update({ ...bounds })
      expect(batch('leaves')).toBe(canopy)
    }
    meadow.dispose()
  })
  it('preserves scatter positions over reloads/season changes, hides winter blossoms and frees only owned resources', () => {
    const { scene, meadow, batch, texture } = setup(),
      bounds = estateBounds(6)
    meadow.season('#d4d7c6', true)
    meadow.update(bounds)
    const saved = batch('leaves').instanceMatrix.array.slice()
    expect(batch('flowers').visible).toBe(false)
    const old = vi.spyOn(batch('leaves'), 'dispose'),
      model = vi.spyOn(batch('leaves').geometry, 'dispose'),
      shared = vi.spyOn(texture, 'dispose')
    meadow.update(villageBounds())
    expect(old).toHaveBeenCalledOnce()
    expect(batch('flowers').visible).toBe(false)
    meadow.update(bounds)
    meadow.season('#efffd6', false)
    expect(batch('leaves').instanceMatrix.array).toEqual(saved)
    expect(batch('flowers').visible).toBe(true)
    meadow.dispose()
    expect(scene.children).toHaveLength(0)
    expect(model).toHaveBeenCalledOnce()
    expect(shared).not.toHaveBeenCalled()
  })
})
