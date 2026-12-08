import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { createFarmChicken } from '../farmChicken'

const { loadAsync } = vi.hoisted(() => ({ loadAsync: vi.fn() }))
vi.mock('three/addons/loaders/GLTFLoader.js', () => ({
  GLTFLoader: class { loadAsync = loadAsync },
}))

function source() {
  const scene = new THREE.Group(), geometry = new THREE.BoxGeometry(.4, 1, .6)
  const material = new THREE.MeshStandardMaterial({ map: new THREE.Texture() })
  scene.add(new THREE.Mesh(geometry, material))
  return { scene, geometry, material }
}

beforeEach(() => { loadAsync.mockReset(); loadAsync.mockImplementation(async () => source()) })

describe('farm chickens', () => {
  it('fits the locally loaded hen to scene scale and gives it a continuous skinned neck and feet', async () => {
    const world = new THREE.Group(), chicken = createFarmChicken(world, 2, 3)
    await chicken.ready
    world.updateMatrixWorld(true)
    const bounds = new THREE.Box3().setFromObject(chicken.root), size = bounds.getSize(new THREE.Vector3())
    const mesh = chicken.root.getObjectByName('imported-hen') as THREE.SkinnedMesh
    expect(loadAsync).toHaveBeenCalledWith('/games/token-farm/models/poly-google/hen.glb')
    expect(chicken.root.userData.assetStatus).toBe('ready')
    expect(size.y).toBeCloseTo(.74)
    expect(bounds.min.y).toBeCloseTo(.25)
    expect(mesh.isSkinnedMesh).toBe(true)
    const weights = mesh.geometry.getAttribute('skinWeight')
    for (let i = 0; i < weights.count; i++) {
      expect(weights.getX(i) + weights.getY(i) + weights.getZ(i) + weights.getW(i)).toBeCloseTo(1)
    }
    chicken.dispose()
    expect(chicken.root.parent).toBeNull()
  })

  it('walks within a small footprint, pecks, and respects reduced motion', async () => {
    const chicken = createFarmChicken(new THREE.Group(), 2, 3)
    await chicken.ready
    const head = chicken.root.getObjectByName('chicken-head')!
    chicken.update(2, false)
    expect(chicken.root.position.distanceTo(new THREE.Vector3(2, .25, 3))).toBeLessThan(.43)
    chicken.update(10.5, false)
    expect(head.rotation.x).toBeGreaterThan(.6)
    chicken.update(10.5, true)
    expect(head.rotation.x).toBe(0)
    expect(chicken.root.position.toArray()).toEqual([2, .25, 3])
    chicken.dispose()
  })

  it('releases resources from an artwork request that resolves after the scene is closed', async () => {
    const model = source(), disposeGeometry = vi.spyOn(model.geometry, 'dispose')
    const disposeMaterial = vi.spyOn(model.material, 'dispose'), disposeTexture = vi.spyOn(model.material.map!, 'dispose')
    let resolve!: (value: typeof model) => void
    loadAsync.mockReturnValue(new Promise<typeof model>(done => { resolve = done }))
    const chicken = createFarmChicken(new THREE.Group(), 0, 0)
    chicken.dispose(); resolve(model)
    await chicken.ready
    expect(chicken.root.children).toHaveLength(0)
    expect(chicken.root.parent).toBeNull()
    expect(disposeGeometry).toHaveBeenCalledOnce()
    expect(disposeMaterial).toHaveBeenCalledOnce()
    expect(disposeTexture).toHaveBeenCalledOnce()
  })

  it('keeps a missing optional animal asset from breaking cultivation', async () => {
    loadAsync.mockRejectedValue(new Error('unavailable'))
    const chicken = createFarmChicken(new THREE.Group(), 0, 0)
    await expect(chicken.ready).resolves.toBeUndefined()
    expect(chicken.root.userData.assetStatus).toBe('unavailable')
    expect(() => chicken.update(2, false)).not.toThrow()
    chicken.dispose()
  })
})
