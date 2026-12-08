import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { createFarmGardener } from '../farmGardener'
import { createFarm } from '../engine'
import { hireHelper } from '../farmHelper'

const { loadAsync } = vi.hoisted(() => ({ loadAsync: vi.fn() }))
vi.mock('three/addons/loaders/GLTFLoader.js', () => ({ GLTFLoader: class { loadAsync = loadAsync } }))
function source() {
  const scene = new THREE.Group(), geometry = new THREE.BoxGeometry(.5, 1.6, .3), material = new THREE.MeshStandardMaterial({ map: new THREE.Texture() })
  const body = new THREE.Mesh(geometry, material); body.position.y = .8; scene.add(body)
  const face = new THREE.Mesh(new THREE.BoxGeometry(.6, .5, .5), material); face.name = 'Rogue_Head'; face.position.y = 1.5; scene.add(face)
  const head = new THREE.Bone(); head.name = 'head'; head.position.y = 1.4; scene.add(head)
  const hand = new THREE.Bone(); hand.name = 'handslotr'; scene.add(hand)
  const animations = ['Idle','Walking_A','Interact','Use_Item'].map(name => new THREE.AnimationClip(name, 1, [new THREE.NumberKeyframeTrack('head.rotation[x]', [0,1], [0,.1])]))
  return { scene, animations, geometry, material }
}
beforeEach(() => {
  loadAsync.mockReset(); loadAsync.mockImplementation(async () => source())
  vi.spyOn(THREE.TextureLoader.prototype, 'loadAsync').mockImplementation(async () => new THREE.Texture())
})
afterEach(() => vi.restoreAllMocks())
describe('farm gardener actor', () => {
  it('loads the local rig with visible tools, walks to a job and uses its actual work phase', async () => {
    loadAsync.mockRejectedValueOnce(new Error('sculpted mesh offline'))
    const actor = createFarmGardener(new THREE.Group()); await actor.ready
    expect(loadAsync.mock.calls.map(args => args[0])).toEqual(['/games/token-farm/models/ashu/ashu.glb','/games/token-farm/models/kaykit-gardener/gardener.glb'])
    expect(actor.root.userData.assetStatus).toBe('ready')
    actor.root.updateWorldMatrix(true, true)
    const hat = actor.root.getObjectByName('gardener-straw-hat')!.getWorldPosition(new THREE.Vector3())
    const head = actor.root.getObjectByName('farm-character-head')!.getWorldPosition(new THREE.Vector3())
    expect(Math.abs(hat.x - head.x)).toBeLessThan(.1)
    expect(Math.abs(hat.z - head.z)).toBeLessThan(.1)
    expect(hat.y).toBeGreaterThan(head.y)
    expect(actor.root.getObjectByName('Rogue_Head')!.visible).toBe(false)
    const f = createFarm(1000000); hireHelper(f, 'plant', 'carrot', 1000000); actor.setJob(f.helper)
    actor.update(1000100, .05, false, true); const before = actor.root.position.clone()
    actor.update(1001000, .05, false, true)
    expect(actor.root.position.distanceTo(before)).toBeGreaterThan(.1)
    expect(actor.root.userData.phase).toBe('walking')
    actor.update(f.helper!.steps[0]!.arriveAt + 200, .05, false, true)
    expect(actor.root.userData.phase).toBe('working')
    expect(actor.root.getObjectByName('gardener-seeds')!.visible).toBe(true)
    expect(actor.root.getObjectByName('gardener-watering-can')!.visible).toBe(false)
    actor.update(f.helper!.steps[0]!.arriveAt + 300, .05, true, false)
    expect(actor.root.visible).toBe(false); expect(actor.root.rotation.x).toBe(0)
    // Reduced motion samples a real pose, even when an action's fade has just started.
    expect(actor.root.getObjectByName('head')!.rotation.x).toBeCloseTo(.03)
    actor.dispose(); expect(actor.root.parent).toBeNull()
  })
  it('uses the sculpted skin directly and keeps its embedded materials', async () => {
    const sculpt = source(); sculpt.scene.children[0]!.name = 'Ashu'; sculpt.material.roughness = .54
    loadAsync.mockResolvedValueOnce(sculpt)
    const actor = createFarmGardener(new THREE.Group()); await actor.ready
    expect(loadAsync).toHaveBeenCalledOnce(); expect(actor.root.getObjectByName('Ashu')).toBeDefined()
    expect(THREE.TextureLoader.prototype.loadAsync).not.toHaveBeenCalled(); expect(sculpt.material.roughness).toBe(.54)
    expect(actor.root.userData.assetStatus).toBe('ready'); actor.dispose()
  })
  it('releases late asset loads after leaving the farm', async () => {
    const model = source(), dispose = vi.spyOn(model.geometry, 'dispose'), disposeTexture = vi.spyOn(model.material.map!, 'dispose')
    let resolve!: (value: typeof model) => void
    loadAsync.mockReturnValue(new Promise(done => { resolve = done }))
    const actor = createFarmGardener(new THREE.Group()); actor.dispose(); resolve(model); await actor.ready
    expect(actor.root.children).toHaveLength(0); expect(dispose).toHaveBeenCalledOnce(); expect(disposeTexture).toHaveBeenCalledOnce()
  })
  it('does not break cultivation if an optional character asset fails', async () => {
    loadAsync.mockRejectedValue(new Error('offline'))
    const actor = createFarmGardener(new THREE.Group()); await actor.ready
    expect(actor.root.userData.assetStatus).toBe('unavailable')
    expect(() => actor.update(1000000, .05, false, true)).not.toThrow(); actor.dispose()
  })
})
