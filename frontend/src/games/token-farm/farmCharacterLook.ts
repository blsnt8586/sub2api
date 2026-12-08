import * as THREE from 'three'
import { millinery, textileUrl } from './villageTextiles'

export type CharacterRole = 'gardener' | 'merchant' | 'hostess'
export interface CharacterResources {
  geometries: Set<THREE.BufferGeometry>
  materials: Set<THREE.Material>
  textures: Set<THREE.Texture>
}
const BASE = '/games/token-farm/models/kaykit-gardener/look'

/** Original rounded head/hair and workwear, fitted to the existing animated CC0 rig. */
export async function dressFarmCharacter(scene: THREE.Object3D, role: CharacterRole, resources: CharacterResources, isDisposed: () => boolean = () => false) {
  const head = scene.getObjectByName('head'), chest = scene.getObjectByName('chest')
  if (!head) return
  const load = async (url: string) => {
    const texture = await new THREE.TextureLoader().loadAsync(url).catch(() => null)
    if (texture) texture.colorSpace = THREE.SRGBColorSpace
    return texture
  }
  const [face, cloth, weave] = await Promise.all([
    load(`${BASE}/${role}-face.webp`), load(`${BASE}/${role === 'gardener' ? 'sage-linen' : role === 'merchant' ? 'flax-linen' : 'flower-cotton'}.webp`),
    load(textileUrl(role === 'gardener' ? 'straw-coil' : role === 'merchant' ? 'russet-tweed' : 'indigo-daisy')),
  ])
  if (isDisposed()) {
    for (const texture of new Set([face, cloth, weave])) texture?.dispose()
    return
  }
  for (const texture of [face, cloth, weave]) if (texture) resources.textures.add(texture)
  // A failed optional decal keeps the original complete face, never a featureless head.
  if (!face) return
  const mat = (color: string, map?: THREE.Texture | null) => {
    const material = new THREE.MeshStandardMaterial({ color, map: map ?? null, roughness: .88, metalness: 0 })
    resources.materials.add(material); return material
  }
  const add = (parent: THREE.Object3D, geometry: THREE.BufferGeometry, material: THREE.Material, x: number, y: number, z: number) => {
    resources.geometries.add(geometry)
    const mesh = new THREE.Mesh(geometry, material); mesh.position.set(x, y, z)
    mesh.castShadow = mesh.receiveShadow = true; parent.add(mesh); return mesh
  }
  const sphere = new THREE.SphereGeometry(1, 24, 16)
  const oval = (parent: THREE.Object3D, material: THREE.Material, x: number, y: number, z: number, sx: number, sy: number, sz: number) => {
    const mesh = add(parent, sphere, material, x, y, z)
    mesh.scale.set(sx, sy, sz); return mesh
  }
  // Positions are specified in the rig's rest-pose coordinates and then attached to a bone.
  const attach = (bone: THREE.Object3D, name: string, position: THREE.Vector3) => {
    scene.updateWorldMatrix(true, true)
    const group = new THREE.Group(); group.name = name; bone.add(group)
    group.position.copy(bone.worldToLocal(scene.localToWorld(position)))
    return group
  }
  const oldHead = scene.getObjectByName('Rogue_Head')
  if (oldHead) oldHead.visible = false
  const look = attach(head, 'farm-character-head', new THREE.Vector3(0, 1.71, .015))
  const skin = mat(role === 'merchant' ? '#e7ad7e' : '#f1c39e')
  const hair = mat(role === 'gardener' ? '#61412d' : role === 'merchant' ? '#75503a' : '#643b29')
  const hairLight = mat(role === 'hostess' ? '#805031' : '#896047')
  const green = mat('#657f59'), ochre = mat('#c0914b'), ivory = mat('#f4dfb3')
  const textile = mat(weave ? '#ffffff' : role === 'gardener' ? '#dfb575' : role === 'merchant' ? '#97543a' : '#456480', weave)
  textile.side = THREE.DoubleSide
  oval(look, skin, 0, 0, 0, .435, .435, .385)
  oval(look, skin, -.425, -.035, 0, .085, .12, .085)
  oval(look, skin, .425, -.035, 0, .085, .12, .085)
  // The AI face conforms to the curved head, so it turns/occludes with the character.
  const decal = new THREE.PlaneGeometry(.77, .64, 24, 20), positions = decal.getAttribute('position')
  for (let i = 0; i < positions.count; i++) {
    const x = positions.getX(i), y = positions.getY(i) - .045
    positions.setXYZ(i, x, y, .385 * Math.sqrt(Math.max(.025, 1 - (x / .435) ** 2 - (y / .435) ** 2)) + .004)
  }
  decal.computeVertexNormals()
  const faceMaterial = mat('#ffffff', face); faceMaterial.transparent = true; faceMaterial.depthWrite = false
  const features = add(look, decal, faceMaterial, 0, 0, 0); features.name = 'farm-character-face'; features.castShadow = false
  // A fitted back cap and swept, tapered locks replace the single angular rogue haircut.
  oval(look, hair, 0, .11, -.09, .452, .365, .355)
  for (let i = 0; i < 3; i++) {
    const lock = oval(look, hair, -.205 + i * .183, .224 + i * .014, .259,
      .172, .080, .102)
    lock.rotation.z = -.24
  }
  oval(look, hair, -.39, .04, .085, .075, .23, .12)
  oval(look, hair, .39, .04, .085, .075, .23, .12)
  if (role === 'hostess') {
    const scarf = add(look, millinery([[.456, .07], [.468, .14], [.434, .24], [.34, .365], [.19, .438], [.001, .468]], 'kerchief'), textile, 0, .015, -.05)
    scarf.name = 'hostess-daisy-kerchief'
    for (const side of [-1, 1]) {
      const tail = oval(look, textile, side * .165, -.105, -.34, .205, .078, .085)
      tail.rotation.z = side * -.5
    }
    // Two overlapping tapered braid chains have a clear silhouette at playing distance.
    for (const side of [-1, 1]) {
      for (let i = 0; i < 5; i++) {
        const size = .105 - i * .01
        oval(look, i % 2 ? hairLight : hair, side * (.41 + Math.sin(i * .7) * .055), -.16 - i * .09,
          -.055 + (i % 2) * .045, size, .085, size)
      }
      const tie = oval(look, green, side * .43, -.55, -.02, .11, .04, .09)
      tie.rotation.z = side * .25
    }
    const flower = new THREE.Group(); flower.position.set(.34, .24, .28); flower.rotation.z = -.3; look.add(flower)
    for (let i = 0; i < 6; i++) oval(flower, ivory, Math.cos(i * Math.PI / 3) * .062, Math.sin(i * Math.PI / 3) * .062, 0, .043, .043, .018)
    oval(flower, ochre, 0, 0, .02, .03, .03, .02)
  } else if (role === 'gardener') {
    const hat = new THREE.Group(); hat.name = 'gardener-straw-hat'; hat.position.y = .35; hat.rotation.z = -.07; look.add(hat)
    add(hat, millinery([[.33, -.025], [.59, -.022], [.635, -.007], [.626, .013], [.51, .017], [.37, .046], [.355, .08], [.345, .185], [.29, .228], [.17, .245], [.001, .23]], 'straw'), textile, 0, 0, 0)
    const band = add(hat, new THREE.CylinderGeometry(.351, .36, .067, 40), green, 0, .104, 0); band.scale.z = .89
    const leaf = oval(hat, green, .28, .19, .16, .048, .12, .027); leaf.rotation.z = -.5
  } else {
    const cap = new THREE.Group(); cap.name = 'merchant-flat-cap'; cap.position.set(0, .29, -.018); cap.rotation.z = .105; look.add(cap)
    oval(cap, mat('#65452e'), 0, -.035, .254, .40, .035, .285)
    add(cap, millinery([[.38, -.035], [.432, -.02], [.5, .022], [.485, .116], [.4, .188], [.26, .222], [.001, .23]], 'tweed'), textile, 0, 0, 0)
    oval(cap, ochre, .03, .227, -.03, .039, .015, .039)
  }
  if (!chest) return
  const oldBody = scene.getObjectByName('Rogue_Body')
  if (oldBody) oldBody.visible = false
  const outfit = attach(chest, 'farm-character-workwear', new THREE.Vector3(0, .87, 0))
  const linen = mat(role === 'gardener' ? '#91ad95' : role === 'merchant' ? '#e8cda4' : '#fffaf0', cloth)
  const shirt = mat(role === 'gardener' ? '#e8d9b7' : role === 'merchant' ? '#994f3d' : '#608899')
  oval(outfit, shirt, 0, .015, -.025, .32, .34, .245)
  add(outfit, new THREE.CylinderGeometry(.10, .115, .18, 20), skin, 0, .36, 0)
  // Hide the old utility belt and pouches by replacing the torso, not layering over them.
  const hem = add(outfit, new THREE.CylinderGeometry(.27, .31, .16, 24), role === 'hostess' ? linen : green, 0, -.27, -.01)
  hem.scale.z = .85
  for (const side of ['Left', 'Right']) {
    const arm = scene.getObjectByName(`Rogue_Arm${side}`)
    if (!(arm instanceof THREE.Mesh)) continue
    const geometry = arm.geometry.clone(), vertices = geometry.getAttribute('position'), indices = geometry.getIndex()
    // Existing rest-pose arm coordinates identify the mittens/cuffs without changing skin weights.
    const groups: number[][] = [[], [], []]
    for (let i = 0; i < (indices?.count ?? vertices.count); i += 3) {
      const triangle = [0, 1, 2].map(offset => indices ? indices.getX(i + offset) : i + offset)
      const x = triangle.reduce((sum, vertex) => sum + Math.abs(vertices.getX(vertex)), 0) / 3
      groups[x > .78 ? 1 : x > .68 ? 2 : 0]!.push(...triangle)
    }
    geometry.setIndex(groups.flat()); geometry.clearGroups()
    let offset = 0
    groups.forEach((triangles, materialIndex) => { geometry.addGroup(offset, triangles.length, materialIndex); offset += triangles.length })
    resources.geometries.add(geometry); arm.geometry = geometry; arm.material = [shirt, skin, ivory]
  }
  // A shaped, curved apron follows the torso. The lower hem covers the adventurer belt.
  const apron = new THREE.PlaneGeometry(1, 1, 16, 16), points = apron.getAttribute('position')
  for (let i = 0; i < points.count; i++) {
    const u = points.getX(i), v = points.getY(i), t = .5 - v
    const halfWidth = t < .38 ? .20 : .20 + (t - .38) * .22
    const x = u * halfWidth * 2, y = .28 - t * (role === 'hostess' ? .71 : .65)
    const flare = role === 'hostess' ? .105 * t ** 2 : 0
    points.setXYZ(i, x, y, .265 + flare - .06 * (x / halfWidth) ** 2 + .012 * Math.cos(t * Math.PI * 3))
  }
  apron.computeVertexNormals()
  add(outfit, apron, linen, 0, 0, 0)
  // Stitched shoulder straps and a front pocket make workwear readable even at overview scale.
  for (const side of [-1, 1]) {
    const strap = add(outfit, new THREE.BoxGeometry(.065, .27, .035), role === 'hostess' ? green : ivory, side * .17, .23, .21)
    strap.rotation.z = side * -.12
    oval(outfit, ochre, side * .17, .15, .26, .023, .023, .012)
  }
  const pocketColor = role === 'merchant' ? mat('#975732') : role === 'hostess' ? mat('#526e89') : mat('#536f56')
  const pocketShape = new THREE.Shape(); pocketShape.moveTo(-.115, .075); pocketShape.lineTo(-.105, -.035); pocketShape.quadraticCurveTo(0, -.13, .105, -.035); pocketShape.lineTo(.115, .075); pocketShape.closePath()
  const pocket = add(outfit, new THREE.ShapeGeometry(pocketShape), pocketColor, 0, -.16, role === 'hostess' ? .315 : .284)
  if (role === 'hostess') pocket.rotation.x = -.17
  pocket.name = 'apron-pocket'
  if (role === 'hostess') {
    const skirt = add(outfit, new THREE.CylinderGeometry(.27, .415, .38, 32, 1, true), shirt, 0, -.31, 0)
    skirt.scale.z = .85
  }
  if (role === 'merchant') {
    const scarf = mat('#327778')
    const collar = add(outfit, new THREE.TorusGeometry(.14, .052, 8, 28), scarf, 0, .325, .009)
    collar.rotation.x = Math.PI * .40
    const tie = oval(outfit, scarf, .115, .245, .158, .055, .101, .03); tie.rotation.z = .44
  }
}
