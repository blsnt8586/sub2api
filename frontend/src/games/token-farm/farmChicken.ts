import * as THREE from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'

export interface FarmChickenActor {
  root: THREE.Group
  ready: Promise<void>
  update: (elapsed: number, reducedMotion: boolean) => void
  dispose: () => void
}

/** Hen by Poly by Google, CC BY 3.0. Local mesh, with a small runtime neck/leg rig. */
export function createFarmChicken(parent: THREE.Object3D, x: number, z: number, variation = 0): FarmChickenActor {
  const root = new THREE.Group(), geometry = new Set<THREE.BufferGeometry>()
  const materials = new Set<THREE.Material>(), textures = new Set<THREE.Texture>()
  const skeletons: THREE.Skeleton[] = [], heads: THREE.Bone[] = [], legs: THREE.Bone[][] = []
  const height = [.74, .69, .78][variation % 3]!
  let disposed = false, loaded = false
  root.name = 'farm-chicken-' + variation; root.position.set(x, .25, z); parent.add(root)
  root.userData.assetStatus = 'loading'

  function release() {
    geometry.forEach(item => item.dispose()); materials.forEach(item => item.dispose())
    textures.forEach(item => item.dispose()); skeletons.forEach(item => item.dispose())
    geometry.clear(); materials.clear(); textures.clear(); skeletons.length = 0
  }

  const ready = new GLTFLoader().loadAsync('/games/token-farm/models/poly-google/hen.glb').then(({ scene }) => {
    scene.updateMatrixWorld(true)
    const bounds = new THREE.Box3().setFromObject(scene), size = bounds.getSize(new THREE.Vector3())
    const center = bounds.getCenter(new THREE.Vector3()), scale = height / Math.max(.001, size.y)
    scene.traverse(object => {
      if (!(object instanceof THREE.Mesh)) return
      geometry.add(object.geometry)
      const meshGeometry = object.geometry.clone().applyMatrix4(object.matrixWorld)
      meshGeometry.translate(-center.x, -bounds.min.y, -center.z).scale(scale, scale, scale).rotateY(Math.PI)
      geometry.add(meshGeometry)
      for (const mat of Array.isArray(object.material) ? object.material : [object.material]) {
        materials.add(mat)
        for (const value of Object.values(mat)) if (value instanceof THREE.Texture) textures.add(value)
        if (mat instanceof THREE.MeshStandardMaterial) { mat.roughness = .94; mat.metalness = 0; mat.color.set(['#fff1dc', '#e9c7a0', '#f4dcc4'][variation % 3]!) }
      }
      const positions = meshGeometry.getAttribute('position'), indices: number[] = [], weights: number[] = []
      // Feather/neck vertices bend softly instead of separating from the imported body.
      for (let i = 0; i < positions.count; i++) {
        const y = positions.getY(i) / height
        const neck = THREE.MathUtils.smoothstep(y, .54, .77)
        const foot = 1 - THREE.MathUtils.smoothstep(y, .18, .32)
        indices.push(0, 1, positions.getX(i) < 0 ? 2 : 3, 0)
        weights.push(1 - neck - foot, neck, foot, 0)
      }
      meshGeometry.setAttribute('skinIndex', new THREE.Uint16BufferAttribute(indices, 4))
      meshGeometry.setAttribute('skinWeight', new THREE.Float32BufferAttribute(weights, 4))
      const body = new THREE.Bone(), head = new THREE.Bone(), left = new THREE.Bone(), right = new THREE.Bone()
      head.name = 'chicken-head'; head.position.set(0, height * .56, height * .1)
      left.position.set(-height * .1, height * .24, 0); right.position.set(height * .1, height * .24, 0)
      body.add(head, left, right)
      const mesh = new THREE.SkinnedMesh(meshGeometry, object.material), skeleton = new THREE.Skeleton([body, head, left, right])
      mesh.name = 'imported-hen'; mesh.add(body); mesh.bind(skeleton)
      mesh.castShadow = mesh.receiveShadow = true
      mesh.frustumCulled = false; root.add(mesh)
      skeletons.push(skeleton); heads.push(head); legs.push([left, right])
    })
    if (disposed) { root.clear(); release(); return }
    loaded = true; root.userData.assetStatus = 'ready'
  }).catch(() => { if (!disposed) root.userData.assetStatus = 'unavailable' })

  return {
    root, ready,
    update(elapsed, reducedMotion) {
      if (disposed || !loaded) return
      if (reducedMotion) {
        root.position.set(x, .25, z); root.rotation.set(0, variation * 1.9, 0)
        heads.forEach(head => head.rotation.set(0, 0, 0)); legs.flat().forEach(leg => leg.rotation.set(0, 0, 0))
        return
      }
      const time = elapsed + variation * 5.7, cycle = time % 18
      const walk = cycle < 5, progress = THREE.MathUtils.smoothstep(Math.min(cycle, 5), 0, 5)
      const path = (Math.floor(time / 18) + progress) * 1.2 + variation * 1.9
      root.position.set(x + Math.sin(path) * .34, .25 + (walk ? Math.abs(Math.sin(time * 9)) * .012 : 0), z + Math.cos(path) * .24)
      root.rotation.y = Math.atan2(Math.cos(path) * .34, -Math.sin(path) * .24)
      const peck = cycle > 10 && cycle < 13 ? Math.pow(Math.sin((cycle - 10) * Math.PI), 2) : 0
      heads.forEach(head => { head.rotation.x = peck * .72; head.rotation.y = Math.sin(time * .6) * .06 })
      legs.forEach(([left, right]) => { left!.rotation.x = walk ? Math.sin(time * 9) * .26 : 0; right!.rotation.x = -left!.rotation.x })
    },
    dispose() { disposed = true; root.removeFromParent(); release(); root.clear() },
  }
}
