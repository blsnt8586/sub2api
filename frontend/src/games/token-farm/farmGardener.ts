import * as THREE from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { HELPER_HOME, helperPose, type HelperJob } from './helperModel'
import { dressFarmCharacter } from './farmCharacterLook'

/** Ashu's sculpted work clothes follow the KayKit skeleton and saved work schedule. */
export function createFarmGardener(parent: THREE.Object3D) {
  const root = new THREE.Group(), geometries = new Set<THREE.BufferGeometry>(), materials = new Set<THREE.Material>(), textures = new Set<THREE.Texture>()
  root.name = 'farm-gardener'; root.position.set(HELPER_HOME.x, .27, HELPER_HOME.z); root.userData.assetStatus = 'loading'; parent.add(root)
  let disposed = false, job: HelperJob | null = null, mixer: THREE.AnimationMixer | null = null, current: THREE.AnimationAction | null = null
  const actions = new Map<string, THREE.AnimationAction>(), tools = new Map<string, THREE.Group>()
  function material(color: string) { const m = new THREE.MeshStandardMaterial({ color, roughness: .91 }); materials.add(m); return m }
  const ribbon = material('#728756'), wood = material('#9b7950'), metal = material('#7e9b98'), seed = material('#d4ba7a')
  function mesh(group: THREE.Object3D, geometry: THREE.BufferGeometry, mat: THREE.Material, x: number, y: number, z: number) {
    geometries.add(geometry); const m = new THREE.Mesh(geometry, mat); m.position.set(x, y, z); m.castShadow = true; group.add(m); return m
  }
  const loader = new GLTFLoader()
  const ready = loader.loadAsync('/games/token-farm/models/ashu/ashu.glb').catch(error => {
    if (disposed) throw error
    return loader.loadAsync('/games/token-farm/models/kaykit-gardener/gardener.glb')
  }).then(async ({ scene, animations }) => {
    const sculpted = !!scene.getObjectByName('Ashu')
    scene.updateMatrixWorld(true)
    const bounds = new THREE.Box3().setFromObject(scene), size = bounds.getSize(new THREE.Vector3()), center = bounds.getCenter(new THREE.Vector3())
    const height = 1.85, scale = height / size.y
    const model = new THREE.Group(); model.scale.setScalar(scale); model.add(scene); root.add(model)
    scene.position.set(-center.x, -bounds.min.y, -center.z)
    scene.traverse(object => {
      if (!(object instanceof THREE.Mesh)) return
      geometries.add(object.geometry); object.castShadow = object.receiveShadow = true
      if (object instanceof THREE.SkinnedMesh) object.frustumCulled = false
      for (const mat of Array.isArray(object.material) ? object.material : [object.material]) {
        materials.add(mat)
        for (const value of Object.values(mat)) if (value instanceof THREE.Texture) textures.add(value)
        if (!sculpted && mat instanceof THREE.MeshStandardMaterial) { mat.roughness = .9; mat.metalness = 0 }
      }
    })
    // GLTFLoader sanitizes dots in bone names (handslot.r becomes handslotr).
    const hand = scene.getObjectByName('handslotr') ?? scene.getObjectByName('handslot.r') ?? scene.getObjectByName('handr') ?? scene.getObjectByName('hand.r')
    if (!sculpted) await dressFarmCharacter(scene, 'gardener', { geometries, materials, textures }, () => disposed)
    if (disposed) { release(); root.clear(); return }
    if (hand) {
      const unit = 1 / scale
      const watering = new THREE.Group(); watering.name = 'gardener-watering-can'; hand.add(watering); tools.set('water', watering)
      const can = new THREE.Group(); watering.add(can); can.scale.setScalar(unit)
      const shell = new THREE.LatheGeometry([[.003,-.315],[.125,-.315],[.143,-.302],[.137,-.285],[.12,-.121],[.124,-.112],[.115,-.101],[.105,-.108],[.102,-.138]].map(([r,y]) => new THREE.Vector2(r,y)), 24)
      const enamel = material('#537d78')
      mesh(can, shell, enamel, 0, 0, 0)
      mesh(can, new THREE.TorusGeometry(.099, .014, 8, 24, Math.PI), metal, 0, -.105, 0)
      const spout = mesh(can, new THREE.CylinderGeometry(.023, .045, .246, 14), enamel, .163, -.17, 0); spout.rotation.z = -.86
      const rose = mesh(can, new THREE.CylinderGeometry(.055, .036, .035, 16), metal, .263, -.083, 0); rose.rotation.z = -.86
      const hoe = new THREE.Group(); hoe.name = 'gardener-hoe'; hand.add(hoe); tools.set('clear', hoe)
      mesh(hoe, new THREE.CylinderGeometry(.018 * unit, .018 * unit, .8 * unit, 8), wood, 0, -.25 * unit, 0)
      mesh(hoe, new THREE.BoxGeometry(.2 * unit, .03 * unit, .13 * unit), metal, .06 * unit, -.64 * unit, 0)
      const bag = new THREE.Group(); bag.name = 'gardener-seeds'; hand.add(bag); tools.set('plant', bag)
      const sack = mesh(bag, new THREE.SphereGeometry(.13 * unit, 10, 8), seed, 0, -.11 * unit, 0); sack.scale.set(1, 1.3, .8)
      const basket = new THREE.Group(); basket.name = 'gardener-basket'; hand.add(basket); tools.set('harvest', basket)
      mesh(basket, new THREE.CylinderGeometry(.19 * unit, .15 * unit, .16 * unit, 10), wood, 0, -.15 * unit, 0)
      for (let i = 0; i < 3; i++) mesh(basket, new THREE.SphereGeometry(.065 * unit, 8, 6), ribbon, (i - 1) * .08 * unit, -.05 * unit, 0)
    }
    mixer = new THREE.AnimationMixer(scene)
    for (const clip of animations) actions.set(clip.name, mixer.clipAction(clip))
    root.userData.assetStatus = 'ready'
    if (disposed) { release(); root.clear() }
  }).catch(() => { if (!disposed) root.userData.assetStatus = 'unavailable' })
  function play(name: string) {
    const action = actions.get(name) ?? actions.get('Idle')
    if (!action || action === current) return
    current?.fadeOut(.16); action.reset().fadeIn(.16).play(); current = action
  }
  function release() {
    mixer?.stopAllAction(); geometries.forEach(g => g.dispose()); materials.forEach(m => m.dispose()); textures.forEach(t => t.dispose())
    const skeletons = new Set<THREE.Skeleton>()
    root.traverse(object => { if (object instanceof THREE.SkinnedMesh) skeletons.add(object.skeleton) }); skeletons.forEach(skeleton => skeleton.dispose())
    geometries.clear(); materials.clear(); textures.clear()
  }
  return {
    root, ready,
    setJob(value: HelperJob | null | undefined) { job = value ?? null },
    update(now: number, dt: number, reduced: boolean, visible: boolean, stand?: (slot:number)=>{x:number;z:number}, home?: {x:number;z:number}) {
      if (disposed) return
      root.visible = visible
      const pose = helperPose(job, now, stand, home)
      root.position.set(pose.x, .27, pose.z); root.rotation.y = pose.rotation
      root.userData.phase = pose.phase; root.userData.slot = pose.slot
      const tool = pose.tool === 'weed' || pose.tool === 'tend' ? 'clear' : pose.tool
      tools.forEach((item, key) => { item.visible = pose.phase !== 'idle' && key === tool })
      play(pose.phase === 'walking' ? 'Walking_A' : pose.phase === 'working' ? pose.tool === 'water' ? 'Use_Item' : 'Interact' : 'Idle')
      if (mixer) {
        if (reduced) {
          actions.forEach(action => { if (action !== current) action.stop() })
          if (current) { current.stopFading(); current.setEffectiveWeight(1); current.time = .3 }
          mixer.update(0)
        }
        else mixer.update(Math.min(.1, dt))
      }
      if (pose.phase === 'working' && !reduced) root.rotation.x = Math.sin(now / 180) * .035
      else root.rotation.x = 0
    },
    dispose() { disposed = true; root.removeFromParent(); release(); root.clear() },
  }
}
