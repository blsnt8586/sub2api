import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { createFarmVillagers, VILLAGER_HEIGHT, VILLAGER_SITES } from '../farmVillagers'

const { loadAsync, loadTexture } = vi.hoisted(() => ({ loadAsync: vi.fn(), loadTexture: vi.fn() }))
vi.mock('three/addons/loaders/GLTFLoader.js', () => ({ GLTFLoader: class { loadAsync = loadAsync } }))
function source() {
  const scene = new THREE.Group(), geometry = new THREE.BoxGeometry(.6, 1.8, .4)
  const material = new THREE.MeshStandardMaterial({ map: new THREE.Texture() })
  const mesh = new THREE.Mesh(geometry, material); mesh.position.y = .9; mesh.name = 'body'; scene.add(mesh)
  const head = new THREE.Bone(); head.name = 'head'; head.position.y = 1.5; scene.add(head)
  const hand = new THREE.Bone(); hand.name = 'handslotr'; hand.position.set(-.4, .9, 0); scene.add(hand)
  const animations = [new THREE.AnimationClip('Idle', 1, [new THREE.NumberKeyframeTrack('head.rotation[x]', [0, 1], [0, .1])])]
  return { scene, animations, geometry, material }
}
beforeEach(() => {
  vi.restoreAllMocks(); loadAsync.mockReset(); loadTexture.mockReset()
  loadAsync.mockImplementation(async () => source()); loadTexture.mockImplementation(async () => new THREE.Texture())
  vi.spyOn(THREE.TextureLoader.prototype, 'loadAsync').mockImplementation(loadTexture)
})

describe('world-space farm villagers', () => {
  it('loads the two sculpted characters with independent animations and role props at gardener scale', async () => {
    const villagers = createFarmVillagers(new THREE.Group()); await villagers.ready
    expect(loadAsync.mock.calls.map(([path]) => path)).toEqual([
      '/games/token-farm/models/ahe/ahe.glb', '/games/token-farm/models/xiaoman/xiaoman.glb',
    ]); expect(loadTexture).not.toHaveBeenCalled(); expect(villagers.actors).toHaveLength(2)
    const [merchant, hostess] = villagers.actors
    for (const [index, actor] of villagers.actors.entries()) {
      expect(actor.root.userData.assetStatus).toBe('ready')
      expect(actor.root.position.toArray()).toEqual([VILLAGER_SITES[index]!.x, .27, VILLAGER_SITES[index]!.z])
      const model = actor.root.getObjectByName('villager-model')!
      expect(model.scale.x * 1.8).toBeCloseTo(VILLAGER_HEIGHT)
      expect(actor.action?.getClip().name).toBe('Idle')
    }
    expect(merchant!.root.getObjectByName('villager-basket')).toBeDefined()
    expect(hostess!.root.getObjectByName('villager-gift')).toBeDefined()
    const left = merchant!.root.getObjectByName('body') as THREE.Mesh
    const right = hostess!.root.getObjectByName('body') as THREE.Mesh
    expect(left.geometry).not.toBe(right.geometry); expect(left.material).not.toBe(right.material)
    expect(merchant!.root.getObjectByName('head')).not.toBe(hostess!.root.getObjectByName('head'))
    villagers.update(.05, false, true)
    const animated = merchant!.root.getObjectByName('head')!.rotation.x
    villagers.update(.05, false, true)
    expect(merchant!.root.getObjectByName('head')!.rotation.x).not.toBe(animated)
    villagers.update(.05, true, true)
    const still = merchant!.root.getObjectByName('head')!.rotation.x
    villagers.update(.05, true, true)
    expect(merchant!.root.getObjectByName('head')!.rotation.x).toBe(still)
    const raycaster = new THREE.Raycaster(new THREE.Vector3(VILLAGER_SITES[0].x, 1, 4), new THREE.Vector3(0, 0, -1))
    villagers.root.updateMatrixWorld(true)
    expect(villagers.hitTest(raycaster)).toBe('market')
    expect(villagers.hitTest(raycaster, 1)).toBeNull()
    villagers.update(.05, false, false); expect(villagers.hitTest(raycaster)).toBeNull()
    villagers.dispose(); expect(villagers.root.parent).toBeNull()
  })

  it('releases shared resources exactly once and cleans up late model and palette loads', async () => {
    const model = source(), geometry = vi.spyOn(model.geometry, 'dispose'), material = vi.spyOn(model.material, 'dispose'), texture = vi.spyOn(model.material.map!, 'dispose')
    let resolve!: (value: typeof model) => void
    loadAsync.mockReturnValue(new Promise(done => { resolve = done }))
    const villagers = createFarmVillagers(new THREE.Group()); villagers.dispose(); resolve(model); await villagers.ready
    expect(villagers.root.children).toHaveLength(0)
    expect(geometry).toHaveBeenCalledOnce(); expect(material).toHaveBeenCalledOnce(); expect(texture).toHaveBeenCalledOnce()
    const palette = new THREE.Texture(), paletteDispose = vi.spyOn(palette, 'dispose')
    let finish!: (value: THREE.Texture) => void
    loadAsync.mockImplementation(async (url: string) => { if (url.includes('ahe/')) throw Error('missing'); return source() })
    loadTexture.mockReturnValue(new Promise(done => { finish = done }))
    const delayed = createFarmVillagers(new THREE.Group())
    await vi.waitFor(() => expect(loadTexture).toHaveBeenCalled()); delayed.dispose(); finish(palette); await delayed.ready
    expect(paletteDispose).toHaveBeenCalledOnce(); expect(delayed.root.children).toHaveLength(0)
  })

  it('keeps the other villager active if one character and its fallback both fail', async () => {
    loadAsync.mockImplementation(async (url: string) => { if (!url.includes('xiaoman/')) throw Error('missing'); return source() })
    const villagers = createFarmVillagers(new THREE.Group()); await villagers.ready
    expect(villagers.actors.map(actor => actor.root.userData.assetStatus)).toEqual(['unavailable', 'ready'])
    villagers.dispose()
  })

  it('keeps the scene usable if the optional character model fails', async () => {
    loadAsync.mockRejectedValue(new Error('offline'))
    const villagers = createFarmVillagers(new THREE.Group()); await villagers.ready
    expect(villagers.actors.map(actor => actor.root.userData.assetStatus)).toEqual(['unavailable', 'unavailable'])
    expect(() => villagers.update(.05, false, true)).not.toThrow(); villagers.dispose()
  })
})
