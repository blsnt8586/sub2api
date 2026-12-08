import * as THREE from 'three'
import type { SnowCover } from './snowCover'
import type { CanopyTint } from './canopyTint'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { styleFarmTool } from './toolArtwork'
import { buildCottageShell } from './cottageMasonry'

type Placement = [number, number, number, number]

/** Local licensed scenery and generated surface maps; cultivation works while artwork loads. */
export function createSceneryAssets(parent: THREE.Object3D, onHouse: () => void, tint: CanopyTint, snowCover: SnowCover) {
  const loader = new GLTFLoader(), roots: THREE.Object3D[] = []
  const geometries = new Set<THREE.BufferGeometry>(), materials = new Set<THREE.Material>(), textures = new Set<THREE.Texture>()
  const cache = new Map<string, Promise<THREE.Group>>()
  const instanced: THREE.InstancedMesh[] = []
  const flowerbeds: THREE.Object3D[] = []
  const samples = new Map<string, THREE.Object3D>()
  const counters: THREE.Object3D[] = []
  let revision = 0
  let showFlowerbeds = false, maxZ = 4.1, gardenLevel = 1, minX = -16.3, maxX = 16.3
  const gardenTrees:THREE.Group[]=[], fruits:THREE.Group[]=[]
  let disposed = false
  function release() {
    instanced.splice(0).forEach(batch => batch.dispose())
    geometries.forEach(g => g.dispose()); materials.forEach(m => m.dispose()); textures.forEach(t => t.dispose())
    geometries.clear(); materials.clear(); textures.clear()
  }
  function model(path: string) {
    if (!cache.has(path)) cache.set(path, loader.loadAsync(`/games/token-farm/models/${path}`).then(({ scene }) => {
      scene.traverse(object => {
        if (!(object instanceof THREE.Mesh)) return
        geometries.add(object.geometry); object.castShadow = true; object.receiveShadow = true
        for (const mat of Array.isArray(object.material) ? object.material : [object.material]) {
          materials.add(mat)
          for (const value of Object.values(mat)) if (value instanceof THREE.Texture) textures.add(value)
          if (mat instanceof THREE.MeshStandardMaterial) {
            mat.roughness = .88; mat.metalness = 0
            // This pack stores wind masks in vertex colors, not painted albedo.
            if (path.startsWith('nature-megakit/')) mat.vertexColors = false
            if (/Leaves/.test(mat.name)) {
              object.receiveShadow = false
              mat.emissive.set('#799845'); mat.emissiveMap = mat.map; mat.emissiveIntensity = .12
              mat.onBeforeCompile = shader => {
                tint.apply(shader)
                // Canopy normals face outward even on the back of a two-sided leaf card.
                shader.fragmentShader = shader.fragmentShader.replace('#include <normal_fragment_begin>', '#include <normal_fragment_begin>\nnormal *= faceDirection;')
              }
              mat.customProgramCacheKey = () => 'farm-canopy-normal-v1'
              // Rounded canopy normals keep thin leaf cards softly lit from every view.
              object.geometry.computeBoundingBox()
              const bounds = object.geometry.boundingBox!, center = bounds.getCenter(new THREE.Vector3())
              center.y = bounds.min.y + (bounds.max.y - bounds.min.y) * .35
              const positions = object.geometry.getAttribute('position'), normals = object.geometry.getAttribute('normal'), normal = new THREE.Vector3()
              for (let i = 0; i < positions.count; i++) {
                normal.fromBufferAttribute(positions, i).sub(center).normalize()
                normal.y = Math.abs(normal.y) * .7 + .3; normal.normalize()
                normals.setXYZ(i, normal.x, normal.y, normal.z)
              }
              normals.needsUpdate = true
            }
            if (/Leaves/.test(mat.name)) snowCover.attach(mat, 'canopy')
            else if (path.startsWith('village-megakit/Roof_')) snowCover.attach(mat, 'roof')
            if (/Leaves|Flower|Grass|Vine/.test(mat.name)) { mat.alphaTest = .35; mat.transparent = false; mat.side = THREE.DoubleSide }
          }
        }
      })
      styleFarmTool(scene, path)
      if (disposed) release()
      return scene
    }))
    return cache.get(path)!
  }
  function fit(source: THREE.Object3D, height: number, dimensions?: [number, number, number]) {
    const bounds = new THREE.Box3().setFromObject(source), size = bounds.getSize(new THREE.Vector3()), center = bounds.getCenter(new THREE.Vector3())
    const scale = dimensions ? new THREE.Vector3(...dimensions).divide(size) : new THREE.Vector3().setScalar(height / Math.max(.001, size.y))
    const root = new THREE.Group(), copy = source.clone(true)
    copy.scale.multiply(scale); copy.position.set(-center.x * scale.x, -bounds.min.y * scale.y, -center.z * scale.z); root.add(copy)
    return root
  }
  async function place(path: string, height: number, placements: Placement[], flowerbed = false) {
    const source = await model(path)
    if (disposed) return
    for (const [x, y, z, rotation] of placements) {
      const root = fit(source, height); root.position.set(x, y, z); if(Math.abs(x)>=14&&z>=-6)root.position.x=x<0?minX+1.1:maxX-1.1; root.rotation.y = rotation
      if (flowerbed) { flowerbeds.push(root); root.visible = showFlowerbeds && z < maxZ - .3 } else root.visible = z < maxZ - .3
      parent.add(root); roots.push(root)
      if (!samples.has(path)) samples.set(path, root)
      if (path.startsWith('kenney/')) counters.push(root)
      revision++
    }
  }
  async function cottage() {
    const names = ['Roof_RoundTiles_4x4', 'Door_1_Round', 'Window_Wide_Round1', 'WindowShutters_Wide_Round_Open', 'Prop_Chimney', 'Prop_Vine1']
    const parts = await Promise.all(names.map(name => model(`village-megakit/${name}.gltf`)))
    if (disposed) return
    const root = new THREE.Group(); root.position.set(-6.8, .25, -10)
    const geometry = new RoundedBoxGeometry(1, 1, 1, 2, .035); geometries.add(geometry)
    function surface(name: string, color: string) {
      const map = new THREE.TextureLoader().load(`/games/token-farm/materials/${name}.webp`, texture => { if (disposed) texture.dispose() })
      map.colorSpace = THREE.SRGBColorSpace; textures.add(map)
      const material = new THREE.MeshStandardMaterial({ color, map, roughness: .92 }); materials.add(material); return material
    }
    const plaster = surface('plaster', '#fff3da'), timber = surface('painted-wood', '#c5a48a')
    function box(material: THREE.Material, x: number, y: number, z: number, w: number, h: number, d: number) {
      const mesh = new THREE.Mesh(geometry, material); mesh.position.set(x, y, z); mesh.scale.set(w, h, d); mesh.castShadow = mesh.receiveShadow = true; root.add(mesh); return mesh
    }
    const stone = surface('stone', '#fff3dc'); stone.map!.wrapS = stone.map!.wrapT = THREE.RepeatWrapping
    buildCottageShell(root, plaster, timber, stone, geometries, materials, instanced)
    for (const x of [-1.86, 1.86]) for (const z of [-1.34, 1.34]) box(timber, x, 1.08, z, .13, 2.16, .13)
    box(timber, 0, 2.04, 1.37, 3.9, .13, .13)
    box(timber, -1.53, .48, 1.37, .63, .08, .09)
    box(timber, .80, .48, 1.37, 2.10, .08, .09)
    const roof = fit(parts[0]!, 1.8, [4.5, 1.8, 3.5]); roof.position.y = 1.85; root.add(roof)
    // The gable closes the roof silhouette; the real tile mesh supplies its curved eaves.
    const triangle = new THREE.Shape(); triangle.moveTo(-1.9, 0); triangle.lineTo(1.9, 0); triangle.lineTo(0, 1.5); triangle.closePath()
    const gableGeometry = new THREE.ExtrudeGeometry(triangle, { depth: 2.7, bevelEnabled: false }); geometries.add(gableGeometry)
    const gable = new THREE.Mesh(gableGeometry, plaster); gable.position.set(0, 1.98, -1.35); gable.castShadow = gable.receiveShadow = true; root.add(gable)
    function part(index: number, height: number, x: number, y: number, z: number, rotation = 0) {
      const object = fit(parts[index]!, height); object.position.set(x, y, z); object.rotation.y = rotation; root.add(object)
    }
    part(1, 1.75, -.72, .14, 1.12)
    part(2, 1.13, .91, .77, 1.13); part(3, 1.02, .91, .80, 1.44)
    part(2, 1.04, 1.70, .81, .05, Math.PI / 2); part(3, .94, 2.00, .82, .05, Math.PI / 2)
    part(4, 1.5, 1, 2.55, -.55)
    part(5, 1.9, -1.65, .4, 1.5)
    // The front gable remains visible above the porch when the player upgrades the house.
    const casement = new THREE.MeshStandardMaterial({ color: '#507976', emissive: '#b97d41', emissiveIntensity: .22, roughness: .48 }); materials.add(casement)
    const rimGeometry = new THREE.TorusGeometry(.29, .052, 8, 32), paneGeometry = new THREE.CircleGeometry(.29, 32)
    for (const g of [rimGeometry, paneGeometry]) geometries.add(g)
    const rim = new THREE.Mesh(rimGeometry, timber), pane = new THREE.Mesh(paneGeometry, casement)
    rim.position.set(0, 2.62, 1.405); pane.position.set(0, 2.62, 1.39); root.add(rim, pane)
    box(timber, 0, 2.62, 1.42, .048, .54, .04); box(timber, 0, 2.62, 1.42, .54, .048, .04)
    for (const side of [-1, 1]) box(timber, side * .89, 2.38, 1.39, .09, .98, .09).rotation.z = -side * .78
    // A cross-gable opens onto the visible slope, using the same tile courses as the main roof.
    box(plaster, 1.40, 2.57, .37, 1.05, .85, 1.05)
    // Only the end wall is visible. Keep it below the valleys between curved tiles.
    const dormerGable = new THREE.Mesh(gableGeometry, plaster); dormerGable.scale.set(.274, .235, .013)
    dormerGable.position.set(1.89, 2.975, .37); dormerGable.rotation.y = Math.PI / 2; root.add(dormerGable)
    const dormerRoof = fit(parts[0]!, 1, [1.46, .63, 1.36]); dormerRoof.rotation.y = Math.PI / 2; dormerRoof.position.set(1.46, 2.86, .37); root.add(dormerRoof)
    part(2, .67, 1.96, 2.29, .37, Math.PI / 2); part(3, .63, 1.98, 2.31, .37, Math.PI / 2)
    box(timber, .9, .7, 1.56, 1.22, .18, .34)
    // One instanced bed, rather than a draw per flower or leaf.
    const bloomGeometry = new THREE.IcosahedronGeometry(1, 0), bloomMaterial = new THREE.MeshStandardMaterial({ roughness: .93 })
    geometries.add(bloomGeometry); materials.add(bloomMaterial)
    const blooms = new THREE.InstancedMesh(bloomGeometry, bloomMaterial, 27), sprig = new THREE.Object3D()
    for (let i = 0; i < 27; i++) {
      const green = i < 14, n = green ? i : i - 14
      sprig.position.set(.41 + n * .075, (green ? .82 : .89) + .035 * Math.sin(n * 2), 1.58 + .062 * Math.cos(n * 2.4))
      sprig.scale.set(green ? .11 : .068, green ? .068 : .055, green ? .10 : .069); sprig.rotation.z = n; sprig.updateMatrix()
      blooms.setMatrixAt(i, sprig.matrix); blooms.setColorAt(i, new THREE.Color(green ? '#628052' : n % 3 === 0 ? '#edce7b' : '#c65060'))
    }
    root.add(blooms); instanced.push(blooms)
    parent.add(root); roots.push(root); samples.set('cottage',root); revision++; onHouse()
  }
  async function orchard(){
    const source=await model('nature-megakit/CommonTree_5.gltf')
    if(disposed)return
    const geometry=new THREE.SphereGeometry(.12,12,8),fruitMaterial=new THREE.MeshStandardMaterial({roughness:.64})
    geometries.add(geometry);materials.add(fruitMaterial)
    const placements: [number, number][] = [[-14.1,-9.6],[-11.3,-9.6],[-14.1,-6.4],[-11.3,-6.4]]
    for(let i=0;i<4;i++){
      const root=fit(source,3.3),fruit=new THREE.Group()
      root.position.set(placements[i]![0],.24,placements[i]![1])
      root.traverse(object=>{if(object instanceof THREE.Mesh&&object.material instanceof THREE.MeshStandardMaterial&&/Leaves/.test(object.material.name)){const mat=object.material.clone();mat.onBeforeCompile=object.material.onBeforeCompile;mat.customProgramCacheKey=object.material.customProgramCacheKey;mat.color.set(i%2?'#f1d8c5':'#e9d3d4');object.material=mat;materials.add(mat)}})
      const apples = new THREE.InstancedMesh(geometry,fruitMaterial,26), fruitPose = new THREE.Object3D()
      for(let j=0;j<26;j++) {
        const a=j*2.4+i*.73,r=.63+j%4*.15
        fruitPose.position.set(Math.sin(a)*r,1.41+j%5*.22,Math.cos(a)*r)
        fruitPose.scale.set(1,.92,1); fruitPose.updateMatrix(); apples.setMatrixAt(j,fruitPose.matrix)
        apples.setColorAt(j,new THREE.Color(j%4 ? '#d2774e' : '#e5b356'))
      }
      fruit.add(apples); instanced.push(apples)
      root.add(fruit);fruits.push(fruit);gardenTrees.push(root);roots.push(root);parent.add(root)
    }
    setGardenLevel(gardenLevel)
    revision++
  }
  function setGardenLevel(level:number){gardenLevel=level;gardenTrees.forEach((root,i)=>{root.visible=level>=2&&(i<2||level>=3)&&root.position.z<maxZ-.3});fruits.forEach(root=>{root.visible=level>=3})}
  function setBounds(endZ:number,left=-16.3,right=16.3){
    maxZ=endZ;minX=left;maxX=right
    roots.forEach(root=>{if(Math.abs(root.position.x)>=14&&root.position.z>=-6)root.position.x=root.position.x<0?minX+1.1:maxX-1.1})
    roots.forEach(root=>{if(!gardenTrees.includes(root as THREE.Group))root.visible=root.position.z<maxZ-.3})
    flowerbeds.forEach(root=>{root.visible=showFlowerbeds&&root.position.z<maxZ-.3})
    setGardenLevel(gardenLevel)
  }
  const tasks = [
    place('nature-megakit/Bush_Common_Flowers.gltf', .85, [[-10.4,.24,-10.5,.2],[-9.7,.24,-10.8,.7],[-15.2,.24,5.5,1],[15.2,.24,5,.2],[-15.2,.24,-7.6,1.3]]),
    place('nature-megakit/Fern_1.gltf', .65, [[-11.8,.24,-6.8,.2],[-15.2,.24,2.5,1],[15.2,.24,3.2,.6],[-15.2,.24,10.2,1.4]]),
    place('nature-megakit/Flower_3_Group.gltf', .53, [[-9,.24,-8.1,.2],[-8.2,.24,-8.2,.6],[-7.6,.24,-8.2,1],[15.2,.24,2.8,.4],[-15.2,.24,7.5,.2]]),
    place('nature-megakit/Flower_4_Group.gltf', .58, [[-9.5,.24,-8.3,.5],[-8.6,.24,-8.4,1.3],[-6,.24,-8.2,.6],[15.2,.24,3.2,.9]]),
    place('nature-megakit/Flower_3_Group.gltf', .42, Array.from({ length: 12 }, (_, i): Placement => [i % 2 ? -15.2 : 15.2, .24, -5.6 + i * 1.1, i * 2.4]), true),
    place('nature-megakit/Rock_Medium_1.gltf', .65, [[15.2,.22,2.7,.2],[-12.5,.22,-7.8,1.2]]),
    place('village-megakit/Prop_Wagon.gltf', .88, [[3.2,.25,-9.9,-.7]]),
    place('village-megakit/Window_Wide_Round1.gltf', .58, [[7.44,1.89,-9.48,1.1]]),
    place('avramania/mdvl_props_wheelbarrow_01.glb', .82, [[3.2,.25,-5.9,-.5]]),
    place('avramania/mdvl_props_shovel_01.glb', 1.12, [[2.35,.25,-6.35,.9]]),
    place('avramania/mdvl_props_basket_01.glb', .37, [[4.05,.25,-6.15,-.2]]),
    place('creative-trio/watering-can.glb', .48, [[2.65,.25,-5.3,-.7],[-4.54,.25,-9,.55]]),
    place('jarlan-perez/hand-rake.glb', .92, [[1.8,.25,-6.1,.45]]),
    cottage(), orchard(),
    place('kenney/carrot.glb', .35, [[-1.6,.9,-8.45,.6],[-1.25,.9,-8.45,-.3]]),
    place('kenney/pumpkin.glb', .44, [[-.7,.9,-8.45,.2]]),
    place('kenney/strawberry.glb', .23, [[-.2,.9,-8.45,.3],[.05,.9,-8.45,-.2]]),
    place('kenney/tomato.glb', .26, [[.45,.9,-8.45,.1]]),
    place('kenney/watermelon.glb', .4, [[.9,.9,-8.45,.3]]),
  ]
  // Optional artwork failure leaves the original local geometry playable.
  void Promise.allSettled(tasks)
  return {
    samples, counters, gardenTrees, get revision() { return revision },
    setBounds, setGardenLevel,
    setFlowerbeds(visible: boolean) { showFlowerbeds = visible; flowerbeds.forEach(root => { root.visible = visible && root.position.z < maxZ - .3 }) },
    dispose() { disposed = true; roots.forEach(root => root.removeFromParent()); release() },
  }
}
