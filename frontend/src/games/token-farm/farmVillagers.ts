import * as THREE from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { dressFarmCharacter } from './farmCharacterLook'

export type VillagerId = 'market' | 'rewards'
export const VILLAGER_SITES = [
  { id: 'market', x: -5.1, z: -5.1, rotation: .45, palette: 'merchant', model: 'ahe' },
  { id: 'rewards', x: 1.5, z: -5.1, rotation: .35, palette: 'hostess', model: 'xiaoman' },
] as const
export const VILLAGER_HEIGHT = 1.85

/** Two independently sculpted villagers use the same animation rig and world scale as Ashu. */
export function createFarmVillagers(parent: THREE.Object3D) {
  const root = new THREE.Group(); root.name = 'farm-villagers'; parent.add(root)
  const geometries = new Set<THREE.BufferGeometry>(), materials = new Set<THREE.Material>(), textures = new Set<THREE.Texture>()
  const skeletons = new Set<THREE.Skeleton>()
  let disposed = false
  const actors = VILLAGER_SITES.map(site => {
    const actor = new THREE.Group(); actor.name = `farm-villager-${site.id}`
    actor.position.set(site.x, .27, site.z); actor.rotation.y = site.rotation
    actor.userData.villager = site.id; actor.userData.assetStatus = 'loading'; root.add(actor)
    return { id: site.id, root: actor, mixer: null as THREE.AnimationMixer | null, action: null as THREE.AnimationAction | null, greeting: null as THREE.AnimationAction | null }
  })
  function material(color: string) {
    const mat = new THREE.MeshStandardMaterial({ color, roughness: .9 }); materials.add(mat); return mat
  }
  function mesh(parent: THREE.Object3D, geometry: THREE.BufferGeometry, mat: THREE.Material, x: number, y: number, z: number) {
    geometries.add(geometry)
    const item = new THREE.Mesh(geometry, mat); item.position.set(x, y, z); item.castShadow = item.receiveShadow = true; parent.add(item); return item
  }
  function release() {
    actors.forEach(actor => { actor.mixer?.stopAllAction(); if (actor.mixer) actor.mixer.uncacheRoot(actor.mixer.getRoot()) })
    skeletons.forEach(skeleton => skeleton.dispose()); skeletons.clear()
    geometries.forEach(geometry => geometry.dispose()); geometries.clear()
    materials.forEach(mat => mat.dispose()); materials.clear()
    textures.forEach(texture => texture.dispose()); textures.clear()
  }
  const loader = new GLTFLoader()
  async function loadActor(actor: (typeof actors)[number], index: number) {
    const site = VILLAGER_SITES[index]!
    let fallback = false
    const source = await loader.loadAsync(`/games/token-farm/models/${site.model}/${site.model}.glb`).catch(error => {
      if (disposed) throw error
      fallback = true
      return loader.loadAsync('/games/token-farm/models/kaykit-gardener/gardener.glb')
    })
    source.scene.traverse(object => {
      if (!(object instanceof THREE.Mesh)) return
      geometries.add(object.geometry)
      if (object instanceof THREE.SkinnedMesh) skeletons.add(object.skeleton)
      for (const mat of Array.isArray(object.material) ? object.material : [object.material]) {
        materials.add(mat)
        for (const value of Object.values(mat)) if (value instanceof THREE.Texture) textures.add(value)
      }
    })
    if (disposed) return
    const scene = source.scene
    scene.traverse(object => {
      if (!(object instanceof THREE.Mesh)) return
      if (object instanceof THREE.SkinnedMesh) object.frustumCulled = false
      object.castShadow = object.receiveShadow = true
    })
    if (fallback) {
      const palette = await new THREE.TextureLoader().loadAsync(`/games/token-farm/models/kaykit-gardener/${site.palette}-palette.webp`).catch(() => null)
      if (palette) {
        palette.flipY = false; palette.colorSpace = THREE.SRGBColorSpace; textures.add(palette)
        scene.traverse(object => {
          if (!(object instanceof THREE.Mesh)) return
          for (const mat of Array.isArray(object.material) ? object.material : [object.material]) {
            if (mat instanceof THREE.MeshStandardMaterial) mat.map = palette
          }
        })
      }
      if (disposed) return
      await dressFarmCharacter(scene, site.palette, { geometries, materials, textures }, () => disposed)
      if (disposed) return
    }
    scene.updateMatrixWorld(true)
    const bounds = new THREE.Box3().setFromObject(scene), center = bounds.getCenter(new THREE.Vector3())
    const scale = VILLAGER_HEIGHT / bounds.getSize(new THREE.Vector3()).y, unit = 1 / scale
    const model = new THREE.Group(); model.name = 'villager-model'; model.scale.setScalar(scale)
    scene.position.set(-center.x, -bounds.min.y, -center.z); model.add(scene); actor.root.add(model)
    const hand = scene.getObjectByName('handslotr') ?? scene.getObjectByName('handslot.r')
    if (hand) {
      const prop = new THREE.Group(); prop.name = actor.id === 'market' ? 'villager-basket' : 'villager-gift'; hand.add(prop)
      prop.scale.setScalar(unit)
      if (actor.id === 'market') {
        const wicker = material('#aa7853'), binding = material('#d7a66a')
        const profile = [[.005,-.36],[.122,-.36],[.158,-.32],[.181,-.19],[.181,-.177],[.16,-.18],[.107,-.32],[.001,-.326]]
        mesh(prop, new THREE.LatheGeometry(profile.map(([r,y]) => new THREE.Vector2(r,y)),24),wicker,0,0,0)
        for(const [r,y] of [[.179,-.18],[.173,-.215],[.16,-.275],[.139,-.331]]) {
          mesh(prop,new THREE.TorusGeometry(r,.008,5,26),binding,0,y,0).rotation.x=Math.PI/2
        }
        mesh(prop, new THREE.TorusGeometry(.177,.013,8,24,Math.PI),wicker,0,-.177,0)
        for(const [i,paint] of ['#be654a','#82994f','#dab75f'].entries()) {
          const angle=i*2.4, x=.091*Math.cos(angle), z=.091*Math.sin(angle)
          mesh(prop,new THREE.SphereGeometry(.065,12,9),material(paint),x,-.178,z)
          mesh(prop,new THREE.CylinderGeometry(.006,.007,.026,6),wicker,x,-.114,z)
        }
      } else {
        const paper = material('#ebce9e'), ribbon = material('#a95954')
        mesh(prop,new THREE.BoxGeometry(.255,.192,.224),paper,0,-.235,0)
        mesh(prop,new THREE.BoxGeometry(.269,.038,.239),paper,0,-.145,0)
        mesh(prop,new THREE.BoxGeometry(.040,.212,.242),ribbon,0,-.231,0)
        mesh(prop,new THREE.BoxGeometry(.270,.212,.036),ribbon,0,-.231,0)
        const cord=material('#b28a63')
        mesh(prop,new THREE.TorusGeometry(.085,.007,6,22,Math.PI),cord,0,-.087,0)
        for(const side of [-1,1]) {
          const loop=mesh(prop,new THREE.TorusGeometry(.043,.009,7,18),ribbon,side*.031,-.103,.012)
          loop.scale.y=.55; loop.rotation.z=side*.49
        }
        for(const x of [-.085,.085])mesh(prop,new THREE.CylinderGeometry(.007,.007,.052,6),cord,x,-.109,0)
      }
    }
    actor.mixer = new THREE.AnimationMixer(scene)
    const idle = source.animations.find(clip => clip.name === 'Idle')
    if (idle) { actor.action = actor.mixer.clipAction(idle); actor.action.play(); actor.action.time = index * .4; actor.mixer.update(0) }
    // Bind the prop upright in the idle pose. It still follows the wrist through a greeting.
    const item = hand?.children.find(child => child.name === 'villager-basket' || child.name === 'villager-gift')
    if (hand && item) {
      const upright = actor.root.getWorldQuaternion(new THREE.Quaternion())
      item.quaternion.copy(hand.getWorldQuaternion(new THREE.Quaternion()).invert().multiply(upright))
    }
    const greeting = source.animations.find(clip => clip.name === (actor.id === 'market' ? 'Interact' : 'Cheer'))
    if (greeting) {
      actor.greeting = actor.mixer.clipAction(greeting).setLoop(THREE.LoopOnce, 1)
      actor.mixer.addEventListener('finished', () => actor.action?.reset().fadeIn(.15).play())
    }
    actor.root.userData.assetStatus = 'ready'
  }
  const ready = Promise.all(actors.map((actor,index) => loadActor(actor,index).catch(() => {
    if (!disposed) actor.root.userData.assetStatus = 'unavailable'
  }))).then(() => { if (disposed) release() })
  return {
    root, actors, ready,
    greet(id: VillagerId) {
      const actor = actors.find(item => item.id === id)
      if (!actor?.greeting) return
      actor.action?.fadeOut(.12)
      actor.greeting.reset().fadeIn(.12).play()
    },
    update(dt: number, reduced: boolean, visible: boolean) {
      if (disposed) return
      root.visible = visible
      for (const actor of actors) {
        if (reduced && actor.action) { actor.action.time = .3; actor.mixer?.update(0) }
        else actor.mixer?.update(Math.min(.1, dt))
      }
    },
    hitTest(raycaster: THREE.Raycaster, maxDistance = Infinity): VillagerId | null {
      if (!root.visible || disposed) return null
      for (const hit of raycaster.intersectObjects(root.children.filter(actor=>actor.visible), true)) {
        if (hit.distance >= maxDistance) break
        let object: THREE.Object3D | null = hit.object
        while (object && object !== root) {
          if (object.userData.villager) return object.userData.villager as VillagerId
          object = object.parent
        }
      }
      return null
    },
    dispose() { disposed = true; root.removeFromParent(); release(); root.clear() },
  }
}
