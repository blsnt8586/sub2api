import * as THREE from 'three'

/** Shared by the local model renders and the in-world props. */
export function styleFarmTool(object: THREE.Object3D, path: string) {
  object.traverse(part => {
    if (!(part instanceof THREE.Mesh)) return
    for (const material of Array.isArray(part.material) ? part.material : [part.material]) {
      if (!(material instanceof THREE.MeshStandardMaterial)) continue
      material.metalness = .05; material.roughness = .8
      if (path.endsWith('watering-can.glb')) {
        // The source uses the black swatch of a shared palette. Use sage enamel for this farm.
        material.map = null; material.color.set('#8baa97'); material.metalness = .24; material.roughness = .46
      } else if (path.endsWith('spray-bottle.glb')) {
        material.color.set(material.name === 'spray_top' ? '#425950' : '#a8bd8b')
        material.roughness = .64
      }
    }
  })
}
