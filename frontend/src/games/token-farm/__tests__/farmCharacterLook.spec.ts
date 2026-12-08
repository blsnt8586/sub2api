import { afterEach, describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { dressFarmCharacter, type CharacterResources } from '../farmCharacterLook'

function fixture() {
  const scene = new THREE.Group(), head = new THREE.Bone(), chest = new THREE.Bone()
  head.name = 'head'; chest.name = 'chest'; head.position.y = 1.25
  scene.add(head, chest)
  for (const name of ['Rogue_Head', 'Rogue_Body', 'Rogue_ArmLeft', 'Rogue_ArmRight']) {
    const mesh = new THREE.Mesh(new THREE.BoxGeometry(), new THREE.MeshStandardMaterial()); mesh.name = name; scene.add(mesh)
  }
  const resources: CharacterResources = { geometries: new Set(), materials: new Set(), textures: new Set() }
  return { scene, head, resources }
}
afterEach(() => vi.restoreAllMocks())

describe('farm character appearance', () => {
  it('keeps the original complete character if optional face artwork fails', async () => {
    vi.spyOn(THREE.TextureLoader.prototype, 'loadAsync').mockRejectedValue(new Error('offline'))
    const { scene, resources } = fixture()
    await dressFarmCharacter(scene, 'gardener', resources)
    expect(scene.getObjectByName('Rogue_Head')!.visible).toBe(true)
    expect(scene.getObjectByName('Rogue_Body')!.visible).toBe(true)
    expect(scene.getObjectByName('farm-character-head')).toBeUndefined()
  })
  it('attaches curved AI faces and workwear to the rig and replaces the old outfit', async () => {
    vi.spyOn(THREE.TextureLoader.prototype, 'loadAsync').mockImplementation(async () => new THREE.Texture())
    const { scene, head, resources } = fixture()
    await dressFarmCharacter(scene, 'hostess', resources)
    expect(scene.getObjectByName('Rogue_Head')!.visible).toBe(false)
    expect(scene.getObjectByName('Rogue_Body')!.visible).toBe(false)
    const face = scene.getObjectByName('farm-character-face') as THREE.Mesh
    const position = face.geometry.getAttribute('position')
    expect(position.getZ(0)).not.toBeCloseTo(position.getZ(Math.floor(position.count / 2)))
    scene.updateMatrixWorld(true)
    const before = face.getWorldQuaternion(new THREE.Quaternion())
    head.rotation.y = .5; scene.updateMatrixWorld(true)
    expect(face.getWorldQuaternion(new THREE.Quaternion()).angleTo(before)).toBeCloseTo(.5)
    expect(scene.getObjectByName('farm-character-workwear')!.parent!.name).toBe('chest')
    expect(scene.getObjectByName('hostess-daisy-kerchief')?.parent?.name).toBe('farm-character-head')
    expect(resources.textures.size).toBe(3)
  })
  it('disposes late look textures without adding meshes to an abandoned rig', async () => {
    let finish!: (value: THREE.Texture) => void
    const face = new THREE.Texture(), cloth = new THREE.Texture(), weave = new THREE.Texture()
    const disposedFace = vi.spyOn(face, 'dispose'), disposedCloth = vi.spyOn(cloth, 'dispose'), disposedWeave = vi.spyOn(weave, 'dispose')
    vi.spyOn(THREE.TextureLoader.prototype, 'loadAsync').mockReturnValueOnce(new Promise(resolve => { finish = resolve })).mockResolvedValueOnce(cloth).mockResolvedValueOnce(weave)
    const { scene, resources } = fixture()
    let disposed = false
    const ready = dressFarmCharacter(scene, 'merchant', resources, () => disposed)
    disposed = true; finish(face); await ready
    expect(disposedFace).toHaveBeenCalledOnce(); expect(disposedCloth).toHaveBeenCalledOnce()
    expect(disposedWeave).toHaveBeenCalledOnce()
    expect(resources.textures.size).toBe(0)
    expect(scene.getObjectByName('farm-character-head')).toBeUndefined()
  })
})
