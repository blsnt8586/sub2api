import * as THREE from 'three'
import { clone as cloneRig } from 'three/addons/utils/SkeletonUtils.js'
import { center, GRID, type BuildAnchor, type BuildGhost, type VillageItem, type VillageLayout } from './villageLayout'
import { fieldBeds, fieldHeads } from './irrigation'
import { initialLandSlots } from './land'
import { createSprinklerSpray, nearestSprinkler } from './sprinklerSpray'
import { createIrrigationOverlay } from './irrigationOverlay'
import { createVillageScene } from './villageScene'
import { HELPER_HOME } from './helperModel'
import { createEstateTerrain } from './terrain'
import { createOuterMeadow } from './outerMeadow'
import { BUILDING_SITES, buildingPickBounds } from './buildingLayout'
import { createEstateUpgrades } from './estateModels'
import { estateBounds, plotPosition, PLOT_SPACING } from './worldLayout'
import { createSnowCover } from './snowCover'
import { createCanopyTint } from './canopyTint'
import { furnishVillage } from './villageArchitecture'
import { createFarmCreek, onCreekBank } from './farmCreek'
import { createFarmTrees } from './trees'
import { createFarmBeehive, HIVE_SITE } from './farmBeehive'
import { createSceneryAssets } from './sceneryAssets'
import { textileUrl, workshopAwning } from './villageTextiles'
import { createFarmChicken } from './farmChicken'
import { createFarmGardener } from './farmGardener'
import { createFarmVillagers, VILLAGER_SITES, type VillagerId } from './farmVillagers'
import type { HelperJob } from './helperModel'
import { createCropLeafGeometry, createCropModels } from './cropModels'
import { farmCameraLayout } from './cameraLayout'
import { createPlotVisualCache, type PlotMeshPart } from './plotVisualCache'
import { createFarmWeatherScene } from './farmWeatherScene'
import { FARM_WEATHER, snowfall, type FarmCalendar, type FarmWeather, type WeatherId } from './weather'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { BUILDINGS, SCENE_PLOTS, type CropId, type FarmTool, type BuildingLevels, type BuildingId } from './engine'

export interface ScenePlot {
  crop: CropId | null
  phase: string
  spray?: number
  wet: boolean
  care: string | null
  locked: boolean
  expandable?: boolean
  frontier?: boolean
  number?: number
  selected?: boolean
  planned?: boolean
  action?: FarmTool | null
  level: number
  upgradeCost?: number
  label: string
}
export interface FarmSceneState {
  layout?: VillageLayout
  smartPreview?: boolean
  editing?: boolean
  gardenPage: number
  unlocked: number
  farmId?: string
  loading?: boolean
  richWeather?: boolean
  weather?: WeatherId
  landSlots?: number[]
  ownedPlots?: number
  helper?: HelperJob | null
  readyReward?: boolean
  buildings: BuildingLevels
  plots: ScenePlot[]; dog: boolean; visiting: boolean; focus: number | null; badges: number
  irrigation: boolean[]; decorations: { flowerbeds: boolean; gazebo: boolean }
}
export interface BuildingAnchor { id: BuildingId; key: string; x: number; y: number; visible: boolean }
export interface ActivityAnchor { id: VillagerId; x: number; y: number; visible: boolean; compact: boolean; assetStatus: string }
interface BuildingInteraction { onPick: (id: BuildingId, key: string) => void; onProject: (anchors: BuildingAnchor[]) => void }
export interface PlotAnchor { x: number; y: number; visible: boolean; hitSize: number }
export interface HelperAnchor { x: number; y: number; visible: boolean; phase: string; slot: number | null; assetStatus: string }

/** Browser-rendered diorama. All artwork is served locally; no remote render service is required. */
export function createFarmScene(canvas: HTMLCanvasElement, onPick: (index: number) => void, onProject: (anchors: PlotAnchor[]) => void, buildings?: BuildingInteraction, onHelperProject?: (anchor: HelperAnchor) => void, onActivityProject?: (anchors: ActivityAnchor[]) => void, onActivityPick?: (id: VillagerId) => void, onBuildPoint?: (x:number,z:number,click:boolean,id?:string)=>void, onBuildAnchor?: (anchor: BuildAnchor | null) => void, onHeadPick?: (id: string | null) => void) {
  const POSITIONS = Array.from({ length: SCENE_PLOTS }, (_, i) => { const p=plotPosition(i); return new THREE.Vector3(p.x,.48,p.z) })
  let layout: VillageLayout | undefined, editing = false, ghost: BuildGhost | null = null
  let workerHome = HELPER_HOME, workerVisible = true, layoutStamp = ''
  let workerHomeTurn = 0
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: true, alpha: false, powerPreference: 'low-power' })
  renderer.setPixelRatio(Math.min(window.devicePixelRatio, 1.5))
  renderer.shadowMap.enabled = true; renderer.shadowMap.autoUpdate = false; renderer.shadowMap.type = THREE.PCFShadowMap
  renderer.outputColorSpace = THREE.SRGBColorSpace
  renderer.toneMapping = THREE.ACESFilmicToneMapping; renderer.toneMappingExposure = 1.12
  const scene = new THREE.Scene(); scene.background = new THREE.Color('#d8e3d5')
  // An orthographic lens can see ground behind its old eye at minimum zoom (especially
  // in portrait). Back it along the same ray; framing, controls and fog at the farm stay unchanged.
  const sceneryDepth = 640
  scene.fog = new THREE.Fog('#dcebdc', sceneryDepth + 80, sceneryDepth + 140)
  const camera = new THREE.OrthographicCamera(-12, 12, 8, -8, .1, sceneryDepth + 180)
  const controls = new OrbitControls(camera, canvas)
  // OrbitControls initializes an inline cursor; the farm CSS owns tool/drag cursors.
  canvas.style.removeProperty('cursor')
  controls.target.set(0, 0, -.6); controls.enableDamping = true; controls.dampingFactor = .08
  controls.enablePan = true; controls.screenSpacePanning = false; controls.minPolarAngle = .35; controls.maxPolarAngle = 1.08
  controls.minZoom = .75; controls.maxZoom = 1.8
  canvas.style.touchAction = 'none'
  // The game owns its viewport; single-finger drags move the map rather than the page.
  controls.enableZoom = false; controls.touches.ONE = THREE.TOUCH.ROTATE; controls.touches.TWO = THREE.TOUCH.DOLLY_PAN
  let inspecting = false
  let focus: number | null = 0, bounds = estateBounds(6), land: number | readonly number[] = 6, initialized = false, visiting = false
  let farmId: string | undefined, wasLoading = false, zoomTarget = 1
  let buildingEnabled = true, buildingSignature = ''
  const buildingBounds = new Map<string, { id: BuildingId; box: THREE.Box3 }>()
  const buildingKinds = new Set<string>(BUILDINGS.map(b => b.id))
  function setNavigation(mode: 'move' | 'rotate') { controls.mouseButtons.LEFT = mode === 'move' ? THREE.MOUSE.PAN : THREE.MOUSE.ROTATE; controls.enableRotate = mode === 'rotate'; controls.touches.ONE = mode === 'move' ? THREE.TOUCH.PAN : THREE.TOUCH.ROTATE }
  setNavigation('move')
  function reset() {
    inspecting = false
    const frame = farmCameraLayout(land, canvas.clientWidth, canvas.clientHeight, focus === null, layout, editing)
    camera.position.copy(frame.position).addScaledVector(frame.position.clone().sub(frame.target).normalize(), sceneryDepth); controls.target.copy(frame.target)
    camera.zoom = zoomTarget = 1; camera.updateProjectionMatrix(); controls.update()
  }
  function setFrustum() {
    const width = canvas.clientWidth, height = canvas.clientHeight
    if (!width || !height) return
    if (inspecting) {
      const aspect = width / height, halfHeight = aspect < 1 ? 7.8 / aspect : 7.8
      camera.left = -halfHeight * aspect; camera.right = halfHeight * aspect
      camera.top = halfHeight * .91; camera.bottom = -halfHeight * 1.09
    } else {
      const frame = farmCameraLayout(land, width, height, focus === null, layout, editing)
      camera.left = frame.left; camera.right = frame.right; camera.top = frame.top; camera.bottom = frame.bottom
    }
    camera.updateProjectionMatrix()
  }
  reset()
  const ambient = new THREE.HemisphereLight('#fff7df', '#7b856b', 1.8); scene.add(ambient)
  const sun = new THREE.DirectionalLight('#fff0d4', 2.4); sun.position.set(-12, 22, 13); sun.castShadow = true
  sun.shadow.mapSize.set(2048, 2048); sun.shadow.radius = 3; sun.shadow.camera.left = -22; sun.shadow.camera.right = 22; sun.shadow.camera.top = 22; sun.shadow.camera.bottom = -22
  sun.shadow.normalBias = .04; sun.shadow.bias = -.0002; scene.add(sun)
  const textures: THREE.Texture[] = []
  const materials = new Map<string, THREE.MeshStandardMaterial>()
  function material(color: string, roughness = .85) {
    const key = `${color}:${roughness}`
    if (!materials.has(key)) materials.set(key, new THREE.MeshStandardMaterial({ color, roughness }))
    return materials.get(key)!
  }
  const box = new RoundedBoxGeometry(1, 1, 1, 2, .09)
  const sphere = new THREE.SphereGeometry(1, 12, 8)
  const cone = new THREE.ConeGeometry(1, 1, 16)
  const cylinder = new THREE.CylinderGeometry(1, 1, 1, 16)
  const geoms: THREE.BufferGeometry[] = [box, sphere, cone, cylinder]
  function mesh(parent: THREE.Object3D, geometry: THREE.BufferGeometry, color: string, x: number, y: number, z: number, sx: number, sy: number, sz: number, shadow = true) {
    const m = new THREE.Mesh(geometry, material(color)); m.position.set(x, y, z); m.scale.set(sx, sy, sz)
    m.castShadow = shadow; m.receiveShadow = true; parent.add(m); return m
  }
  function cube(parent: THREE.Object3D, color: string, x: number, y: number, z: number, sx: number, sy: number, sz: number) { return mesh(parent, box, color, x, y, z, sx, sy, sz) }
  function ball(parent: THREE.Object3D, color: string, x: number, y: number, z: number, sx: number, sy = sx, sz = sx) { return mesh(parent, sphere, color, x, y, z, sx, sy, sz) }
  function stem(parent: THREE.Object3D, x: number, y: number, z: number, h: number, color = '#5d833a') { return mesh(parent, cylinder, color, x, y + h / 2, z, .035, h, .035) }
  function leaf(parent: THREE.Object3D, x: number, y: number, z: number, angle: number, size = .35, color = '#609b49') {
    const m = ball(parent, color, x + Math.sin(angle) * size * .5, y, z + Math.cos(angle) * size * .5, .1, .055, size)
    m.rotation.set(-.25, angle, .3); return m
  }
  const world = new THREE.Group(); scene.add(world)
  const terrain = createEstateTerrain(scene, cube, material('#f2e5c6'))
  terrain.update(6)
  // Cottage with layered roof tiles, chimney, porch and warm windows.
  const house = new THREE.Group(); house.position.set(-6.8, .25, -9.8); world.add(house)
  cube(house, '#f6dfac', 0, 1.15, 0, 3.2, 2.3, 2.15)
  for (const sign of [-1, 1]) {
    const roof = cube(house, '#bc6048', sign * .83, 2.62, 0, 1.94, .19, 2.7); roof.rotation.z = -sign * .47
    for (let i = 0; i < 5; i++) { const tile = cube(house, i % 2 ? '#cc7554' : '#d57c59', sign * (.19 + i * .32), 2.96 - i * .16, 0, .09, .06, 2.65); tile.rotation.z = -sign * .47 }
  }
  cube(house, '#e7c8a2', .9, 3.12, -.48, .38, 1.12, .42); cube(house, '#8e5f4b', .9, 3.68, -.48, .5, .12, .54)
  cube(house, '#826044', .05, .67, 1.11, .65, 1.34, .1); ball(house, '#f7d892', .25, .65, 1.19, .05)
  for (const x of [-1, 1]) { cube(house, '#bd8d57', x, 1.35, 1.11, .7, .8, .12); cube(house, '#a5d7cd', x, 1.35, 1.19, .53, .63, .05); cube(house, '#fff0c7', x, 1.35, 1.23, .04, .66, .03); cube(house, '#fff0c7', x, 1.35, 1.23, .55, .04, .03) }
  cube(house, '#a9855b', .02, .12, 1.55, 1.7, .2, .8)
  // Windmill is animated independently of the farming UI.
  const mill = new THREE.Group(); mill.position.set(6.8, .25, -9.8); world.add(mill)
  const tower = new THREE.CylinderGeometry(.6, .96, 3, 20); geoms.push(tower)
  mesh(mill, tower, '#ece4c8', 0, 1.5, 0, 1, 1, 1); mesh(mill, cone, '#a66b50', 0, 3.3, 0, 1.05, 1, 1.05)
  cube(mill, '#826044', 0, .5, .91, .46, 1, .09)
  for (const y of [.12, 1.6, 2.95]) {
    const ring = new THREE.TorusGeometry(.95 - y * .12, .035, 6, 28); geoms.push(ring)
    mesh(mill, ring, '#96714b', 0, y, 0, 1, 1, 1).rotation.x = Math.PI / 2
  }
  const blades = new THREE.Group(); blades.position.set(0, 2.7, .99); mill.add(blades)
  const sail = new THREE.PlaneGeometry(1, 1, 6, 12), sailPoints = sail.getAttribute('position')
  for (let i = 0; i < sailPoints.count; i++) {
    const u = sailPoints.getX(i) + .5, t = sailPoints.getY(i) + .5
    sailPoints.setXYZ(i, -.07 + u * (.26 + .29 * t), .36 + 1.4 * t + .05 * u, .04 + .09 * Math.sin(Math.PI * u) * Math.sin(Math.PI * t))
  }
  sail.computeVertexNormals(); geoms.push(sail); material('#ecd9ae').side = THREE.DoubleSide
  for (let i = 0; i < 4; i++) {
    const arm = new THREE.Group(); arm.rotation.z = i * Math.PI / 2 + .53; blades.add(arm)
    mesh(arm, sail, '#ecd9ae', 0, 0, 0, 1, 1, 1)
    cube(arm, '#79583e', -.075, .89, .075, .065, 1.82, .07)
    for (const t of [.10, .53, .96]) {
      const w = .26 + .29 * t
      cube(arm, '#b59870', w / 2 - .07, .39 + 1.4 * t, .106, w + .035, .031, .04).rotation.z = .08
    }
  }
  ball(blades, '#ad7750', 0, 0, .1, .18); ball(blades, '#665244', 0, 0, .23, .075)
  for (let i = 0; i < 145; i++) {
    const x = Math.sin(i * 12.7) * 13.4, z = -4 + Math.cos(i * 8.13) * 6.5
    if (z > -3.2 || (Math.abs(x) < 10.7 && z > -7) || onCreekBank(x,z)) continue
    stem(world, x, .25, z, .12)
    ball(world, ['#f5dc81', '#faf1d5', '#e9a6a1'][i % 3]!, x, .42, z, .07, .045, .07)
  }
  const chickens = [createFarmChicken(world, -9.7, -5.5), createFarmChicken(world, 5.7, -4.8, 1), createFarmChicken(world, 7.5, -5.5, 2)]
  const gardener = createFarmGardener(scene)
  const villagers = createFarmVillagers(scene)
  const dog = new THREE.Group(); dog.position.set(-1.5, .35, -8.8); world.add(dog)
  ball(dog, '#ad7d4f', 0, .36, 0, .25, .3, .48); ball(dog, '#c99c67', 0, .65, .36, .27)
  ball(dog, '#6b4d36', -.22, .67, .3, .1, .24, .11); ball(dog, '#6b4d36', .22, .67, .3, .1, .24, .11)
  ball(dog, '#e5c8a0', 0, .59, .58, .16, .11, .13); ball(dog, '#3f3932', 0, .63, .7, .07)
  for (const x of [-.13, .13]) { ball(dog, '#272c27', x, .74, .57, .034); cube(dog, '#ad7d4f', x, .13, -.25, .1, .28, .12) }
  const tail = cube(dog, '#ad7d4f', 0, .55, -.48, .09, .5, .09); tail.rotation.x = -.9
  // Buildings, street furniture and distant scenery give the larger estate a lived-in scale.
  function sign(parent: THREE.Object3D, text: string, x: number, y: number, z: number, size = 1) {
    const c = document.createElement('canvas'); c.width = 256; c.height = 96
    const ctx = c.getContext('2d')!
    ctx.fillStyle = '#664f35'; ctx.fillRect(0, 0, 256, 96)
    ctx.fillStyle = '#f5e5bd'; ctx.fillRect(6, 6, 244, 84)
    ctx.fillStyle = '#665737'; ctx.textAlign = 'center'; ctx.font = 'bold 28px sans-serif'; ctx.fillText(text, 128, 59)
    const texture = new THREE.CanvasTexture(c); texture.colorSpace = THREE.SRGBColorSpace; textures.push(texture)
    const mat = new THREE.MeshStandardMaterial({ map: texture, roughness: .9 }); materials.set(`sign:${text}`, mat)
    const geometry = new THREE.BoxGeometry(1.6 * size, .6 * size, .06); geoms.push(geometry)
    const m = new THREE.Mesh(geometry, mat); m.position.set(x, y, z); parent.add(m)
    return (label: string) => {
      ctx.fillStyle = '#f5e5bd'; ctx.fillRect(6, 6, 244, 84)
      ctx.fillStyle = '#665737'; ctx.fillText(label, 128, 59); texture.needsUpdate = true
    }
  }
  const bakery = new THREE.Group(); bakery.position.set(-1, .25, -10); world.add(bakery)
  cube(bakery, '#efd9ac', 0, .8, 0, 2.5, 1.6, 1.8)
  for (const side of [-1, 1]) { const roof = cube(bakery, '#b57d5c', side * .66, 1.95, 0, 1.52, .13, 2.1); roof.rotation.z = -side * .4 }
  cube(bakery, '#775e42', 0, .55, .94, 1.65, 1, .08)
  const awning = workshopAwning(); geoms.push(awning)
  const awningCloth = material('#698d81'); awningCloth.side = THREE.DoubleSide
  mesh(bakery, awning, '#698d81', 0, 0, 0, 1, 1, 1)
  for (const side of [-1, 1]) {
    cube(bakery, '#805d40', side * 1.33, .68, 1.82, .082, 1.36, .082)
    const brace = cube(bakery, '#805d40', side * 1.33, 1.15, 1.61, .064, .55, .064); brace.rotation.x = .87
  }
  cube(bakery, '#79583e', 0, 1.34, 1.82, 2.78, .068, .07)
  cube(bakery, '#a98759', 0, .52, 1.50, 2.58, .17, .69)
  cube(bakery, '#527571', 0, .26, 1.65, 2.5, .44, .16)
  sign(bakery, '晨光工坊', 0, 1.89, 1.04, .78)
  for (let k = 0; k < 3; k++) { const crate = cube(bakery, '#b58a55', -1.5, .25 + k * .32, .4, .5, .3, .65); crate.rotation.y = k * .1 }
  // A fine line of roof ridge, shutters, porch beams, flower boxes and a rain barrel.
  cube(house, '#a75f44', 0, 3.02, 0, .16, .18, 2.82)
  for (const x of [-1, 1]) {
    for (const side of [-1, 1]) cube(house, '#82916b', x + side * .42, 1.33, 1.2, .17, .78, .07)
    cube(house, '#a68154', x, .84, 1.3, .83, .18, .28)
    for (let k = 0; k < 5; k++) { stem(house, x + (k - 2) * .14, .9, 1.34, .13); ball(house, k % 2 ? '#ddae8e' : '#f4db9d', x + (k - 2) * .14, 1.08, 1.34, .065) }
  }
  mesh(house, cylinder, '#8eaa9b', 1.95, .42, .5, .34, .84, .34)
  mesh(house, cylinder, '#6c8171', 1.95, .86, .5, .36, .08, .36)
  // Generated material maps provide brushwork and surface detail on real geometry.
  let disposed = false
  const loader = new THREE.TextureLoader()
  // Keep a colored canvas surface available while the optional printed textile loads.
  loader.load(textileUrl('teal-ticking'), texture => {
    if (disposed) { texture.dispose(); return }
    textures.push(texture); texture.colorSpace = THREE.SRGBColorSpace
    texture.anisotropy = Math.min(4, renderer.capabilities.getMaxAnisotropy())
    awningCloth.map = texture; awningCloth.color.set('#ffffff'); awningCloth.needsUpdate = true
  })
  const maps: [string, string[], number, number][] = [
    ['meadow', ['#c3d58a', '#91b75f'], 5, 4.5],
    ['garden-soil', ['#866249', '#97724e', '#785744', '#a06a4d', '#66564a'], 1.5, 1.3],
    ['painted-wood', ['#a9855b', '#a98759', '#b58a55', '#b48c5e', '#96714b', '#a68154'], 2, 2],
    ['sandstone', ['#d8c7a2', '#e3d4b2'], 1, 1],
    ['painted-roof', ['#bc6048', '#cc7554', '#d57c59', '#b57d5c', '#a66b50'], 2, 2],
    ['stone', ['#b7b5a0'], 1, 1],
    ['plaster', ['#ece4c8', '#efd9ac', '#f6dfac'], 1, 1],
  ]
  for (const [name, colors, rx, ry] of maps) {
    const texture = loader.load(`/games/token-farm/materials/${name}.webp`, () => { if (disposed) texture.dispose() })
    texture.colorSpace = THREE.SRGBColorSpace; texture.wrapS = texture.wrapT = THREE.RepeatWrapping; texture.repeat.set(rx, ry)
    texture.anisotropy = Math.min(4, renderer.capabilities.getMaxAnisotropy()); textures.push(texture)
    colors.forEach(color => { const m = material(color); m.map = texture; m.color.set(name === 'garden-soil' ? color === '#785744' ? '#887767' : color === '#66564a' ? '#9690a2' : color === '#a06a4d' ? '#ffc1a0' : '#ffffff' : '#ffffff'); m.needsUpdate = true })
  }
  // Warm glass marks the village lane at dusk without expensive extra point lights.
  const lanternGlass = material('#ffe5a9')
  for (const x of [-6.2, -.2, 3.6]) {
    cube(world, '#805d40', x, .96, -5.6, .11, 1.45, .11)
    cube(world, '#554f40', x, 1.67, -5.6, .37, .10, .37)
    cube(world, '#ffe5a9', x, 1.91, -5.6, .24, .39, .24)
    mesh(world, cone, '#557268', x, 2.2, -5.6, .30, .26, .30)
  }
  // Batch static decoration by material: hundreds of pieces become a few dozen draw calls.
  world.updateMatrixWorld(true)
  const dynamicRoots: THREE.Object3D[] = [house, mill, bakery, dog, gardener.root, villagers.root, ...chickens.map(chicken => chicken.root)]
  const batches = new Map<THREE.Material, THREE.BufferGeometry[]>(), originals: THREE.Mesh[] = []
  world.traverse(obj => {
    if (!(obj instanceof THREE.Mesh)) return
    let ancestor: THREE.Object3D | null = obj
    while (ancestor) { if (dynamicRoots.includes(ancestor)) return; ancestor = ancestor.parent }
    const mat = obj.material as THREE.Material, geometry = (obj.geometry.index ? obj.geometry.toNonIndexed() : obj.geometry.clone()).applyMatrix4(obj.matrixWorld)
    if (!batches.has(mat)) batches.set(mat, [])
    batches.get(mat)!.push(geometry); originals.push(obj)
  })
  for (const [mat, pieces] of batches) {
    const geometry = mergeGeometries(pieces, false)
    pieces.forEach(p => p.dispose())
    if (geometry) { geoms.push(geometry); const combined = new THREE.Mesh(geometry, mat); combined.castShadow = true; combined.receiveShadow = true; world.add(combined) }
  }
  originals.forEach(m => m.removeFromParent())
  const canopyTint = createCanopyTint()
  const snowCover = createSnowCover()
  const outerMeadow = createOuterMeadow(scene, material('#c3d58a'), canopyTint, snowCover)
  snowCover.attach(awningCloth, 'roof')
  for (const color of ['#c3d58a', '#91b75f', '#9a9b70', '#7e9d4f', '#8cac57']) snowCover.attach(material(color), 'meadow')
  for (const color of ['#9b7750', '#866249', '#866044', '#97724e', '#785744', '#a06a4d', '#66564a', '#b2b59b', '#6b4c3c', '#989e82']) snowCover.attach(material(color), 'soil')
  for (const color of ['#a9855b', '#a98759', '#b58a55', '#b48c5e', '#96714b', '#a68154', '#f2e5c6', '#eee2c5', '#d0a85b', '#c1c5a6']) snowCover.attach(material(color), 'timber')
  for (const color of ['#e3d4b2', '#d8c7a2', '#b7b5a0']) snowCover.attach(material(color), 'path')
  for (const color of ['#bc6048', '#cc7554', '#d57c59', '#b57d5c', '#a66b50', '#a75f44', '#427b75', '#7d9a86']) snowCover.attach(material(color), 'roof')
  const creek = createFarmCreek(world, snowCover)
  const trees = createFarmTrees(world, canopyTint, snowCover)
  const importedAssets = createSceneryAssets(world, () => { house.visible = false }, canopyTint, snowCover)
  const upgrades = createEstateUpgrades(world, {cube,ball,mesh,cone,cylinder,stem,leaf}, importedAssets)
  const hive = createFarmBeehive(snowCover)
  hive.root.position.x = HIVE_SITE.x; hive.root.position.z = HIVE_SITE.z
  world.add(hive.root); scene.add(hive.swarm)
  let hiveLayout: VillageLayout | undefined, defaultHiveVisible: boolean | undefined
  function syncHives(items: VillageLayout | undefined, unlocked: boolean) {
    if (items === hiveLayout && unlocked === defaultHiveVisible) return
    hiveLayout = items; defaultHiveVisible = unlocked; hive.root.visible = unlocked
    hive.setSites(items ? items.filter(i => i.kind === 'hive').map(i => ({ ...center(i), r: i.r })) : unlocked ? [HIVE_SITE] : [])
  }
  const gazebo = new THREE.Group(); gazebo.position.set(BUILDING_SITES.gazebo.x, .25, BUILDING_SITES.gazebo.z); world.add(gazebo)
  cube(gazebo, '#c2a67b', 0, .1, 0, 2.4, .22, 2.1)
  for (const x of [-1, 1]) for (const z of [-.85, .85]) cube(gazebo, '#d9c19a', x, 1.1, z, .12, 2, .12)
  mesh(gazebo, cone, '#7d9a86', 0, 2.5, 0, 1.9, 1.2, 1.6)
  const architecture = furnishVillage(bakery, mill, gazebo, snowCover)
  cube(gazebo, '#967550', 0, .6, .6, 1.65, .15, .5)
  const headModel = new THREE.Group()
  // A squat bound straw pad sets the brass riser into the grass and is itself pickable.
  const bale = cube(headModel, '#bf9851', 0,.37,0,1.16,.32,.86)
  bale.rotation.y = .06
  for (const x of [-.34,.34]) cube(headModel,'#907641',x,.39,0,.048,.34,.88).rotation.y=.06
  for (const [x,z] of [[-.4,.16],[.38,-.14],[-.16,-.19]] as const)
    cube(headModel,'#e1c378',x,.535,z,.25,.013,.022).rotation.y=.12
  const pipe = (x:number,y:number,z:number,r:number,h:number,color:string) => mesh(headModel,cylinder,color,x,y,z,r,h,r)
  pipe(0,.57,0,.21,.15,'#316d67'); pipe(0,.89,0,.077,.65,'#496d68')
  pipe(0,.70,0,.103,.09,'#dfa762'); pipe(0,1.22,0,.15,.13,'#c28e52')
  pipe(0,1.32,0,.095,.11,'#427e78'); ball(headModel,'#e2b770',0,1.40,0,.1,.07,.1)
  const rotor = new THREE.Group(); rotor.name = 'sprinkler-rotor'; headModel.add(rotor)
  for (const side of [-1,1]) {
    cube(rotor,'#377975',side*.23,1.30,0,.42,.09,.12)
    mesh(rotor,cylinder,'#ddb26a',side*.43,1.35,0,.082,.17,.082).rotation.z = -side*.72
    mesh(rotor,cylinder,'#354f4a',side*.47,1.40,0,.057,.035,.057).rotation.z = -side*.72
  }
  const coverage = createIrrigationOverlay(scene)
  let inspectedHead: string | null = null, beds: VillageItem[] = [], heads: VillageItem[] = []
  let smartPreview = false
  function refreshCoverage() {
    if (smartPreview) { coverage.showPlan(heads,beds); return }
    const target = editing ? (!ghost?.hidden && ghost?.item.kind === 'sprinkler' ? ghost.item : undefined) : heads.find(h => h.id === inspectedHead)
    coverage.show(target,beds,editing && !!ghost?.error)
  }
  // Permanent souvenirs from the rotating weekly goals.
  const keepsakes = [new THREE.Group(), new THREE.Group(), new THREE.Group()]
  keepsakes.forEach(g => world.add(g))
  for (let i = 0; i < 9; i++) {
    const a = i * Math.PI * 2 / 9
    ball(keepsakes[0]!, i % 2 ? '#c4a567' : '#91a65d', -6.8 + Math.sin(a) * .32, 1.54 + Math.cos(a) * .32, -8.65, .09, .1, .055)
  }
  for (let i = 0; i < 10; i++) {
    const flag = mesh(keepsakes[1]!, cone, ['#e0b479', '#c58b79', '#90ad98'][i % 3]!, -4.6 + i * .48, 2.1 - Math.sin(i / 9 * Math.PI) * .25, -8.2, .14, .28, .03)
    flag.rotation.z = Math.PI
  }
  for (let i = 0; i < 4; i++) {
    stem(keepsakes[2]!, -15.1, .25, -4 + i * 1.7, 1.25, '#9c8463')
    ball(keepsakes[2]!, '#e5c68d', -15.1, 1.75, -4 + i * 1.7, .14, .21, .14)
  }
  // Each raised bed is an actual mesh, with raycast targets and dynamic crops.
  const bedGroups: THREE.Group[] = [], cropGroups: THREE.Group[] = [], hits: THREE.Object3D[] = []
  const signatures: string[] = []
  for (let i = 0; i < SCENE_PLOTS; i++) {
    const g = new THREE.Group(); g.position.copy(POSITIONS[i]!); scene.add(g); bedGroups.push(g)
    const target = cube(g, '#866249', 0, -.1, 0, 2.03, .25, 1.76); target.userData.plot = i; hits.push(target)
    const c = new THREE.Group(); g.add(c); cropGroups.push(c)
  }
  const cropLeafGeometry = createCropLeafGeometry(); geoms.push(cropLeafGeometry)
  function cropLeaf(parent: THREE.Object3D, x: number, y: number, z: number, angle: number, size = .35, color = '#609b49') {
    const m = mesh(parent, cropLeafGeometry, color, x + Math.sin(angle) * size * .5, y, z + Math.cos(angle) * size * .5, size * .95, size * 1.6, size)
    m.rotation.set(-.25, angle, .12); return m
  }
  // A painted surface follows the fruit, keeping melon stripes flush with its skin.
  const skin = document.createElement('canvas'); skin.width = 256; skin.height = 128
  const ctx = skin.getContext('2d')!
  ctx.fillStyle = '#83a84c'; ctx.fillRect(0, 0, 256, 128)
  for (let i = -1; i < 10; i++) {
    ctx.beginPath()
    for (let y = 0; y <= 128; y += 2) { const x = i * 32 + Math.sin(y * .095 + i * 1.5) * 3; if (!y) ctx.moveTo(x, y); else ctx.lineTo(x, y) }
    for (let y = 128; y >= 0; y -= 2) ctx.lineTo(i * 32 + 9 + Math.sin(y * .095 + i * 1.5) * 3, y)
    ctx.closePath(); ctx.fillStyle = i % 2 ? '#3d7438' : '#4d8039'; ctx.fill()
  }
  const skinTexture = new THREE.CanvasTexture(skin); skinTexture.colorSpace = THREE.SRGBColorSpace; textures.push(skinTexture)
  const watermelonSkin = material('#fefefe', .86); watermelonSkin.map = skinTexture
  const crop = createCropModels({ ball, leaf: cropLeaf, cube, mesh, cone, cylinder, watermelonSkin })
  const plotVisuals = createPlotVisualCache()
  const weatherEffects = createFarmWeatherScene(scene)
  const splashHolder = new THREE.Group(); scene.add(splashHolder); splashHolder.add(weatherEffects.splashRoot)
  blades.name = 'moving-sails'
  const village = createVillageScene(scene, makeVillageItem)
  const spray = createSprinklerSpray(scene, (id,angle) => {
    const rotor = village.nodes.get(id)?.getObjectByName('sprinkler-rotor')
    if (rotor) rotor.rotation.y = angle
  })
  let lastReceipt = 0, sprayTime = 0
  const clearHiddenSpray = () => { if (document.hidden) spray.reset() }
  document.addEventListener('visibilitychange',clearHiddenSpray)
  let held: THREE.Object3D | undefined, heldId = ''
  function clearHeld() {
    held?.traverse(o => {
      if (o instanceof THREE.InstancedMesh) o.dispose()
      if (o instanceof THREE.SkinnedMesh) o.skeleton.dispose()
    })
    held?.removeFromParent(); held = undefined; heldId = ''
  }
  function previewBuild() {
    refreshCoverage()
    village.preview(editing, ghost)
    if (!editing || !ghost || ghost.hidden || ghost.selected) { clearHeld(); return }
    const i = ghost.item
    if (heldId !== i.id) {
      clearHeld()
      const actor = villagers.actors.find(a => a.id === i.kind)?.root ?? (i.kind==='gardener' ? gardener.root : undefined)
      const bed = i.kind==='plot' ? bedGroups[Number(i.id.slice(5))] : undefined
      const source = actor ?? (bed?.visible ? bed : undefined) ?? village.nodes.get(i.id)
      if (source) held = cloneRig(source)
      else if (bed) {
        held = new THREE.Group(); cube(held,'#97724e',0,0,0,2.03,.22,1.76)
        for (const x of [-.96,.96]) cube(held,'#b58a55',x,.10,0,.08,.18,1.76)
      } else held = makeVillageItem(i)
      held.visible=true; scene.add(held); heldId=i.id
    }
    const p=center(i)
    held!.position.set(p.x, i.kind==='plot' ? .68 : i.kind==='sprinkler' ? 0 : .20, p.z)
    held!.rotation.y = -i.r*Math.PI/2
  }
  function makeVillageItem(item: VillageItem) {
    const root = new THREE.Group(), k=item.kind
    function copy(source:THREE.Object3D | undefined,x=0,z=0,scale=1){
      if(!source)return
      const node=source.clone(true);node.visible=true;node.position.x-=x;node.position.z-=z;node.scale.multiplyScalar(scale);root.add(node);return node
    }
    if(k==='house'||k==='workshop'||k==='windmill'||k==='pond'||k==='garden'){
      const site=BUILDING_SITES[k]
      const x=k==='pond'?12:site.x,z=k==='pond'?-7.3:site.z
      const base=k==='house'?(importedAssets.samples.get('cottage')??house):k==='workshop'?bakery:k==='windmill'?mill:k==='pond'?creek.root:trees.samples.apple
      if(k==='garden'){
        if(currentLevels && currentLevels.garden>1 && importedAssets.gardenTrees.length){for(const s of importedAssets.gardenTrees.slice(0,currentLevels.garden===2?2:4))copy(s,x,z,.76)}
        else for(const side of [-1,1]) {const a=copy(base,base.position.x,base.position.z,.8)!;a.position.set(side*1.3,.23,-.2)}
      } else copy(base,x,z)
      copy(upgrades.roots.get(k),x,z)
      if(k==='workshop')for(const prop of importedAssets.counters)copy(prop,x,z)
      if(k==='windmill')copy(importedAssets.samples.get('village-megakit/Window_Wide_Round1.gltf'),x,z)
    } else if (k === 'gazebo') {
      copy(gazebo, gazebo.position.x, gazebo.position.z)
      copy(upgrades.roots.get(k), gazebo.position.x, gazebo.position.z)
    } else if(k==='oak'||k==='apple'||k==='birch'){const s=trees.samples[k];copy(s,s.position.x,s.position.z,.84)}
    else if(k==='dog')copy(dog,dog.position.x,dog.position.z)
    else if(k==='creek')copy(creek.root,12,-7.3)
    else if(k==='sprinkler')copy(headModel)
    else if(k==='fence'){
      for(const x of [-.92,.92])cube(root,'#f2e5c6',x,.72,0,.16,1.03,.16)
      for(const y of [.53,.93])cube(root,'#e5d6b5',0,y,0,2,.12,.12)
    } else if(k==='path'){
      for(const x of [-.49,.49])for(const z of [-.47,.47])cube(root,z<0?'#e3d4b2':'#d8c7a2',x,.245,z,.93,.09,.86).rotation.y=x*z*.3
    } else if(k==='lamp'){
      cube(root,'#805d40',0,.98,0,.13,1.5,.13);cube(root,'#554f40',0,1.68,0,.39,.1,.39);cube(root,'#ffe5a9',0,1.92,0,.27,.4,.27);mesh(root,cone,'#557268',0,2.22,0,.35,.26,.35)
    } else if(k==='hive')copy(hive.root,HIVE_SITE.x,HIVE_SITE.z)
    else if(k==='wreath'||k==='flags'||k==='lanterns'){
      const ix=['wreath','flags','lanterns'].indexOf(k),s=keepsakes[ix]!
      copy(s,[-6.8,-2.44,-15.1][ix]!+s.position.x,[-8.65,-8.2,-1.45][ix]!)
      if(k==='wreath')cube(root,'#a98759',0,.93,0,.1,1.45,.12)
      if(k==='flags')for(const x of [-2.2,2.2])cube(root,'#a98759',x,1.1,0,.1,2,.12)
    } else if(k==='tools'){
      for(const [path,dx,dz] of [['avramania/mdvl_props_shovel_01.glb',-.42,0],['creative-trio/watering-can.glb',.35,.26],['jarlan-perez/hand-rake.glb',0,.05],['avramania/mdvl_props_basket_01.glb',-.34,.45]] as const){const s=importedAssets.samples.get(path);if(s)copy(s,s.position.x-dx,s.position.z-dz)}
    } else if(k==='hen'){
      const hen=cloneRig(chickens[0]!.root);hen.position.set(0,.25,0);root.add(hen)
    } else {
      const path={flowers:'nature-megakit/Flower_3_Group.gltf',fern:'nature-megakit/Fern_1.gltf',bush:'nature-megakit/Bush_Common_Flowers.gltf',rock:'nature-megakit/Rock_Medium_1.gltf',cart:'avramania/mdvl_props_wheelbarrow_01.glb',wagon:'village-megakit/Prop_Wagon.gltf'}[k as 'flowers'|'fern'|'bush'|'rock'|'cart'|'wagon']
      const s=importedAssets.samples.get(path);if(s)copy(s,s.position.x,s.position.z);else ball(root,'#92a36a',0,.4,0,.35,.28,.36)
    }
    return root
  }
  let currentLevels:BuildingLevels | undefined
  let movedBlades:THREE.Object3D | undefined
  function syncVillage(state: FarmSceneState) {
    currentLevels=state.buildings
    const art = layout ? `${importedAssets.revision}:${Object.values(state.buildings).join()}:${chickens[0]!.root.children.length}` : ''
    const changed=village.sync(layout,art)
    if(!changed && initialized && layoutStamp===art) return
    layoutStamp=art; projectionDirty=true; buildingSignature=''; world.visible=!layout
    const byId=new Map(layout?.map(i=>[i.id,i]))
    for(let s=0;s<SCENE_PLOTS;s++){
      const it=byId.get(`plot:${s}`), p=it?center(it):plotPosition(s)
      POSITIONS[s]!.set(p.x,.48,p.z);bedGroups[s]!.position.x=p.x;bedGroups[s]!.position.z=p.z;bedGroups[s]!.rotation.y=it?-it.r*Math.PI/2:0
    }
    for(const actor of villagers.actors){const it=byId.get(actor.id), site=VILLAGER_SITES.find(s=>s.id===actor.id)!,p=it?center(it):site
      actor.root.visible=!layout||!!it;actor.root.position.set(p.x,.27,p.z);actor.root.rotation.y=site.rotation-(it?.r??0)*Math.PI/2}
    const worker=byId.get('gardener');workerVisible=!layout||!!worker;workerHome=worker?center(worker):HELPER_HOME
    workerHomeTurn = -(worker?.r ?? 0) * Math.PI / 2
    const pond=village.nodes.get('pond');splashHolder.visible=!layout||!!pond
    splashHolder.rotation.y=pond?.rotation.y??0;splashHolder.position.set(0,0,0)
    if(pond){splashHolder.position.set(-12,0,7.3).applyAxisAngle(new THREE.Vector3(0,1,0),pond.rotation.y).add(pond.position)}
    movedBlades=village.nodes.get('windmill')?.getObjectByName('moving-sails')
  }
  scene.add(camera)
  let weatherId: WeatherId | undefined
  let weatherProfile: FarmWeather = FARM_WEATHER[0]!
  const weatherSky = new THREE.Color(weatherProfile.sky)
  const dusk = new THREE.Color('#eab98c'), night = new THREE.Color('#465775')
  const stormNight = new THREE.Color('#354757'), nightTarget = new THREE.Color()
  const daytimeAmbient = ambient.color.clone(), overcastAmbient = new THREE.Color('#d1dde0'), nighttimeAmbient = new THREE.Color('#c4d3e6')
  const ambientTarget = new THREE.Color()
  const moonlight = new THREE.Color('#b3cef5'), daylight = new THREE.Color('#fff0d4')
  const glass = material('#a5d7cd'), glow = new THREE.Color('#ffbd64')
  let light: FarmCalendar['light'] = { daylight: 1, east: 0, twilight: 0 }, richWeather = true
  const meadows = ['#c3d58a', '#91b75f'].map(color => material(color))
  const dampSurfaces = ['#866249', '#97724e', '#785744', '#a06a4d', '#66564a', '#d8c7a2', '#e3d4b2'].map(color => {
    const surface = material(color)
    return { surface, dryColor: surface.color.clone(), roughness: surface.roughness }
  })
  let seasonId = '', previousRain = -1
  function wetGround(rain: number) {
    if (rain === previousRain) return
    previousRain = rain
    for (const { surface, dryColor, roughness } of dampSurfaces) {
      surface.color.copy(dryColor).multiplyScalar(1 - .25 * rain)
      surface.roughness = roughness - .28 * rain
    }
  }
  function blendWeather(amount: number) {
    const fog = scene.fog as THREE.Fog
    ;(scene.background as THREE.Color).lerp(weatherSky, amount); fog.color.lerp(weatherSky, amount)
    sun.intensity = THREE.MathUtils.lerp(sun.intensity, weatherProfile.sunlight * (.42 + .58 * light.daylight), amount)
    ambient.intensity = THREE.MathUtils.lerp(ambient.intensity, 1.05 + light.daylight * (weatherProfile.rain ? .60 : .75), amount)
    ambient.color.lerp(ambientTarget, amount)
    renderer.toneMappingExposure = THREE.MathUtils.lerp(renderer.toneMappingExposure, weatherProfile.exposure, amount)
    fog.near = THREE.MathUtils.lerp(fog.near, sceneryDepth + 80 - weatherProfile.fog * 80 - weatherProfile.rainfall * 10, amount)
    fog.far = THREE.MathUtils.lerp(fog.far, sceneryDepth + 140 - weatherProfile.fog * 70 - weatherProfile.rainfall * 20, amount)
  }
  function batchPlot(g: THREE.Group): PlotMeshPart[] {
    const groups = new Map<THREE.Material, THREE.BufferGeometry[]>(), parts: PlotMeshPart[] = []
    g.updateMatrixWorld(true)
    const inverse = new THREE.Matrix4().copy(g.matrixWorld).invert()
    g.traverse(obj => {
      if (!(obj instanceof THREE.Mesh)) return
      const transform = new THREE.Matrix4().multiplyMatrices(inverse, obj.matrixWorld)
      const clone = (obj.geometry.index ? obj.geometry.toNonIndexed() : obj.geometry.clone()).applyMatrix4(transform), mat = obj.material as THREE.Material
      if (!groups.has(mat)) groups.set(mat, [])
      groups.get(mat)!.push(clone)
    })
    g.clear()
    for (const [mat, pieces] of groups) {
      const geometry = mergeGeometries(pieces, false); pieces.forEach(p => p.dispose())
      if (!geometry) continue
      parts.push({ geometry, material: mat })
    }
    return parts
  }
  let statePlots: ScenePlot[] = [], lastVisibility = 0
  let projectionDirty = true, projectedWidth = 0, projectedHeight = 0, previousHelper: HelperAnchor | null = null
  const projectedView = new THREE.Matrix4(), projectedLens = new THREE.Matrix4()
  const plotGrowths = new Map<number, { age: number }>()
  let pickable = new Set<number>()
  // Calendar ticks only update light and seasonal materials, independently of plot updates.
  function setCalendar(calendar: FarmCalendar) {
    const { season } = calendar
    light = calendar.light
    if (seasonId !== season.id) {
      seasonId = season.id
      outerMeadow.season(season.meadow, seasonId === 'winter')
      meadows.forEach(surface => surface.color.set(season.meadow))
      canopyTint.set(season.foliage, season.tint)
    }
    updateLighting()
  }
  function updateLighting() {
    snowCover.amount.value = seasonId === 'winter' ? .65 + .35 * snowfall(weatherProfile) : 0
    nightTarget.copy(night).lerp(stormNight, weatherProfile.rainfall)
    weatherSky.set(weatherProfile.sky).lerp(dusk, light.twilight * .40).lerp(nightTarget, 1 - light.daylight)
    ambientTarget.copy(daytimeAmbient).lerp(overcastAmbient, weatherProfile.rainfall).lerp(nighttimeAmbient, 1 - light.daylight)
    sun.color.copy(moonlight).lerp(daylight, light.daylight).lerp(dusk, light.twilight * .65)
    glass.emissive.copy(glow).multiplyScalar(.75 * (1 - light.daylight))
    lanternGlass.emissive.copy(glow).multiplyScalar(1.8 * (1 - light.daylight))
    sun.position.set(bounds.centerX - 12 - light.east * 12, 18 + light.daylight * 12, bounds.centerZ + 13);sun.target.position.set(bounds.centerX,0,bounds.centerZ)
  }
  scene.add(sun.target)
  function update(state: FarmSceneState) {
    const wasEditing=editing, oldLayout=layout; editing=!!state.editing; layout=state.layout
    smartPreview = editing && !!state.smartPreview
    gardener.setJob(state.visiting ? null : state.helper)
    pickable = new Set(state.plots.flatMap((p, i) => !p.locked || p.expandable ? [i] : []))
    land = state.landSlots ?? state.unlocked
    const slots = typeof land === 'number' ? initialLandSlots(land) : land
    beds = fieldBeds(slots,layout); heads = fieldHeads(layout)
    const silent = !initialized || state.loading || wasLoading || state.visiting || visiting || state.farmId !== farmId || reduced.matches || document.hidden
    if (silent || smartPreview || oldLayout !== layout) spray.reset()
    if (silent || !smartPreview) {
      let newest = lastReceipt
      for (const b of beds) {
        const plot = state.plots[Number(b.id.slice(5))], stamp = plot?.spray ?? 0
        if (stamp <= lastReceipt) continue
        newest = Math.max(newest,stamp)
        if (!silent && plot?.crop && plot.wet && !plot.locked && !['ready','dead','spent'].includes(plot.phase)) {
          const h = nearestSprinkler(b,heads)
          if (h) spray.enqueue(h,b,sprayTime)
        }
      }
      lastReceipt = newest
    }
    bounds = terrain.update(land,!!layout)
    outerMeadow.update(bounds)
    richWeather = state.richWeather !== false
    const nextWeather = state.weather ?? 'sunny'
    const immediate = weatherId === undefined || farmId !== state.farmId || (wasLoading && !state.loading)
    weatherEffects.setWeather(nextWeather, bounds, immediate)
    if (weatherId !== nextWeather || immediate) {
      weatherId = nextWeather
      weatherProfile = FARM_WEATHER.find(item => item.id === nextWeather)!
      renderer.shadowMap.needsUpdate = true
    }
    updateLighting()
    if (immediate) blendWeather(1)
    const extent=Math.max(bounds.width,bounds.depth)*.65;sun.shadow.camera.left=-extent;sun.shadow.camera.right=extent;sun.shadow.camera.top=extent;sun.shadow.camera.bottom=-extent;sun.shadow.camera.updateProjectionMatrix()
    const oldBounds=layout?estateBounds(land):bounds
    trees.setBounds(oldBounds.maxZ,oldBounds.minX,oldBounds.maxX); importedAssets.setBounds(oldBounds.maxZ,oldBounds.minX,oldBounds.maxX);upgrades.update(state.buildings,oldBounds.maxZ,oldBounds.minX,oldBounds.maxX,!!layout)
    syncVillage(state)
    previewBuild()
    if (buildingEnabled !== !state.visiting) projectionDirty = true
    buildingEnabled = !state.visiting
    const signature = `${JSON.stringify(state.buildings)}:${state.decorations.gazebo}`
    if (signature !== buildingSignature) {
      buildingSignature = signature
      buildingBounds.clear()
      if (layout) {
        // A legacy layout can own multiple pavilions; never span the space between them.
        for (const item of layout) {
          if (!buildingKinds.has(item.kind) || (item.kind === 'gazebo' && !state.decorations.gazebo)) continue
          const box = village.bounds.get(item.id)
          if (box) buildingBounds.set(item.id, { id: item.kind as BuildingId, box })
        }
      } else for (const { id } of BUILDINGS) {
        if (id !== 'gazebo' || state.decorations.gazebo) buildingBounds.set(id, { id, box: buildingPickBounds(id, upgrades.bounds(id)) })
      }
      projectionDirty = true
    }
    dog.visible = state.dog
    keepsakes[2]!.position.x = bounds.minX + 16.3
    keepsakes.forEach((g, i) => { g.visible = (state.badges & (1 << i)) !== 0 })
    if (!initialized || wasEditing!==editing || focus !== state.focus || visiting !== state.visiting || farmId !== state.farmId || (wasLoading && !state.loading)) {
      initialized = true; focus = state.focus; visiting = state.visiting; reset(); setFrustum()
    }
    farmId = state.farmId; wasLoading = !!state.loading
    syncHives(layout, state.decorations.flowerbeds); importedAssets.setFlowerbeds(state.decorations.flowerbeds); gazebo.visible = state.decorations.gazebo
    const previousPlots = statePlots
    statePlots = state.plots
    refreshPlots()
    if (!reduced.matches) for (let i = 0; i < statePlots.length; i++) {
      if (!previousPlots[i]?.locked || statePlots[i]?.locked || statePlots[i]?.planned) continue
      const bed = bedGroups[i]!
      bed.scale.set(.12, .3, .12); bed.position.y = .255 + .225 * .3
      plotGrowths.set(i, { age: 0 })
    }
  }
  function refreshPlots() {
    for (let i = 0; i < SCENE_PLOTS; i++) {
      const p = statePlots[i] ?? { crop: null, phase: 'empty', wet: false, care: null, locked: true, level: 1, label: '' }
      const present = !p.locked || p.frontier || p.expandable
      const variation = i % 3
      // Only actual appearance changes invalidate a model; zoom, labels and selection never do.
      const signature = present ? JSON.stringify([p.crop, p.phase, p.wet, p.care, p.locked, !!p.frontier, !!p.expandable, !!p.planned, p.level, variation]) : ''
      if (signature === signatures[i]) continue
      const previous = signatures[i]
      signatures[i] = signature
      const g = cropGroups[i]!; g.clear()
      if (previous) plotVisuals.release(previous)
      const bed = bedGroups[i]!.children[0] as THREE.Mesh
      bed.visible = !p.locked
      if (!present) continue
      bed.material = material(p.planned ? '#b2b59b' : p.wet ? '#785744' : p.level === 3 ? '#66564a' : p.level === 2 ? '#a06a4d' : '#97724e')
      for (const part of plotVisuals.acquire(signature, () => buildPlotVisual(p, variation))) {
        const mesh = new THREE.Mesh(part.geometry, part.material); mesh.castShadow = true; mesh.receiveShadow = true; g.add(mesh)
      }
    }
    refreshVisibility()
  }
  function refreshVisibility() {
    camera.updateMatrixWorld()
    const projected = new THREE.Vector3()
    for (let i = 0; i < SCENE_PLOTS; i++) {
      projected.copy(POSITIONS[i]!).project(camera)
      const p = statePlots[i]
      const visible = !!p && (!p.locked || !!p.frontier || !!p.expandable) && Math.abs(projected.x) < 1.25 && Math.abs(projected.y) < 1.25
      if (bedGroups[i]!.visible !== visible) { bedGroups[i]!.visible = visible; projectionDirty = true }
    }
  }
  function buildPlotVisual(p: ScenePlot, i: number): PlotMeshPart[] {
    const g = new THREE.Group()
    if (p.locked) {
      // Rough ground, short grass and a dashed edge distinguish the next ring of land.
      cube(g, '#9a9b70', 0, -.2, 0, 1.96, .035, 1.66)
      for(let k=0;k<6;k++) for(const side of [-1,1]) cube(g, '#d2cea0', (k-2.5)*.32, -.16, side*.82, .17, .025, .025)
      for(let k=0;k<4;k++) for(const side of [-1,1]) cube(g, '#d2cea0', side*.97, -.16, (k-1.5)*.4, .025, .025, .19)
      ball(g, '#7e9d4f', -.2, -.13, 0, .77, .035, .55); ball(g, '#8cac57', .26, -.14, .1, .68, .03, .47)
      for (let k = 0; k < 5; k++) {
        const x = Math.sin(i * 3.1 + k * 2.7) * .72, z = Math.cos(i * 1.9 + k * 3.3) * .52
        const tuft = leaf(g, x, -.06 + k % 2 * .025, z, k * 2.4 + i, .18 + k % 3 * .035, k % 2 ? '#688d43' : '#94aa58')
        tuft.scale.x *= .7
      }
      for (let k = 0; k < 2; k++) {
        const x = (k ? 1 : -1) * (.42 + (i % 2) * .12), z = Math.sin(i + k) * .3
        ball(g, k ? '#b1ad91' : '#c0b79c', x, -.12, z, .18, .11, .14)
      }
      if (i % 3 === 0) { stem(g, -.48, .04, .12, .19, '#718d45'); ball(g, '#e6c982', -.48, .27, .12, .065, .045, .065) }
      return batchPlot(g)
    }
    // Soil furrows and wooden edging add depth even to empty plots.
    for (let k = 0; k < 4; k++) cube(g, p.planned ? '#989e82' : p.wet ? '#6b4c3c' : '#866044', (k - 1.5) * .43, .05, 0, .035, .025, 1.52)
    for (const side of [-1, 1]) cube(g, p.planned ? '#c1c5a6' : p.level === 3 ? '#d0a85b' : '#b48c5e', side * .98, .08, 0, .06, .15, 1.76)
    for (const side of [-1, 1]) cube(g, p.planned ? '#c1c5a6' : '#b48c5e', 0, .08, side * .85, 1.94, .15, .06)
    if (p.crop || p.phase === 'spent' || p.phase === 'dead') for (let k = 0; k < 4; k++) {
      const c = new THREE.Group(); c.position.set((k % 2 - .5) * .8, .08, (Math.floor(k / 2) - .5) * .65); g.add(c); crop(c, p.crop ?? 'wheat', p.phase, i + k)
    }
    if (p.care === 'weed') for (let k = 0; k < 3; k++) { const a = k * 2.4; leaf(g, Math.sin(a) * .65, .18, Math.cos(a) * .5, a, .35, '#7d9952') }
    if (p.care === 'tend') for (let k = 0; k < 2; k++) { ball(g, '#6a4850', (k - .5) * .6, .48, .1, .1, .07, .13); ball(g, '#f5c9a1', (k - .5) * .6, .5, .19, .055) }
    if (p.care === 'water') for (let k = 0; k < 3; k++) { const crack = cube(g, '#674b37', .6 - k * .18, .04, -.4 + k * .2, .3, .025, .025); crack.rotation.y = k * .8 }
    return batchPlot(g)
  }
  const raycaster = new THREE.Raycaster(), pointer = new THREE.Vector2()
  let visible = true, frame = 0, lastFrame = 0, elapsed = 0, lastShadow = 0
  const bursts: { group: THREE.Group; age: number; kind: string; index: number }[] = []
  function burst(index: number, kind: string) {
    const pos = POSITIONS[index]; if (!pos || disposed || reduced.matches) return
    // Keep repeated clicks bounded, with shared scene geometries and materials.
    if (bursts.length >= 12) {
      const oldest = bursts.shift()!; oldest.group.removeFromParent(); cropGroups[oldest.index]!.rotation.z = 0
    }
    const group = new THREE.Group(); group.position.copy(pos); scene.add(group)
    const color = kind === 'water' ? '#a2e3f0' : kind === 'tend' ? '#d9eee0' : kind === 'clear' || kind === 'expand' ? '#8f6646' : kind === 'plant' ? '#c8a66b' : kind === 'weed' ? '#8eb45f' : kind === 'fertilize' ? '#e5c780' : '#f2d17d'
    for (let i = 0; i < (kind === 'water' ? 24 : 16); i++) {
      const p = kind === 'clear' || kind === 'weed' || kind === 'expand' ? cube(group, color, 0, 0, 0, .07, kind === 'weed' ? .15 : .06, .06) : ball(group, color, 0, 0, 0, .04)
      p.castShadow = false; p.userData.angle = i * 2.399; p.userData.order = i
    }
    bursts.push({ group, age: 0, kind, index })
  }
  function hitPlot(event: Pick<PointerEvent, 'clientX' | 'clientY'>) {
    const rect = canvas.getBoundingClientRect(); pointer.set((event.clientX - rect.left) / rect.width * 2 - 1, -(event.clientY - rect.top) / rect.height * 2 + 1)
    raycaster.setFromCamera(pointer, camera)
    const hit = raycaster.intersectObjects(hits).find(hit => pickable.has(hit.object.userData.plot as number) && hit.object.parent?.visible)
    return hit ? hit.object.userData.plot as number : null
  }
  function hitBuilding(event: Pick<PointerEvent, 'clientX' | 'clientY'>): string | null {
    if (!buildingEnabled) return null
    const rect = canvas.getBoundingClientRect()
    pointer.set((event.clientX - rect.left) / rect.width * 2 - 1, -(event.clientY - rect.top) / rect.height * 2 + 1)
    raycaster.setFromCamera(pointer, camera)
    let closest: string | null = null, distance = Infinity
    const point = new THREE.Vector3()
    for (const [id, { box }] of buildingBounds) {
      if (!raycaster.ray.intersectBox(box, point)) continue
      const d = point.distanceToSquared(raycaster.ray.origin)
      if (d < distance) { closest = id; distance = d }
    }
    // The old orchard's entrance box includes the pavilion. Use the actual pavilion mesh there.
    if (!layout && (closest === 'garden' || closest === 'gazebo') && buildingBounds.has('gazebo')) {
      const pavilion = raycaster.intersectObjects([gazebo, upgrades.roots.get('gazebo')!], true)[0]
      if (pavilion) return 'gazebo'
      if (closest === 'gazebo') return raycaster.ray.intersectsBox(buildingBounds.get('garden')!.box) ? 'garden' : null
    }
    return closest
  }
  let pressed: { x: number; y: number; id: number } | null = null
  const touches = new Map<number, THREE.Vector2>()
  let pinchStart = 0, pinchZoom = 1
  function span() {
    const [a, b] = touches.values()
    return a && b ? a.distanceTo(b) : 0
  }
  function down(event: PointerEvent) {
    pressed = event.isPrimary && event.button === 0 ? { x: event.clientX, y: event.clientY, id: event.pointerId } : null
    if (event.pointerType !== 'touch') return
    touches.set(event.pointerId, new THREE.Vector2(event.clientX, event.clientY))
    if (touches.size === 2) { pinchStart = span(); pinchZoom = zoomTarget; pressed = null }
  }
  function pinch(event: PointerEvent) {
    if(editing && ghost && !ghost.selected && !ghost.pinned && !event.buttons && event.pointerType==='mouse') buildPoint(event,false)
    touches.get(event.pointerId)?.set(event.clientX, event.clientY)
    if (touches.size === 2 && pinchStart > 0) zoomTarget = THREE.MathUtils.clamp(pinchZoom * span() / pinchStart, .6, 4)
  }
  function hitTest(clientX: number, clientY: number) {
    const rect = canvas.getBoundingClientRect()
    pointer.set((clientX - rect.left) / rect.width * 2 - 1, -(clientY - rect.top) / rect.height * 2 + 1)
    raycaster.setFromCamera(pointer, camera)
    const event = { clientX, clientY }, building = hitBuilding(event)
    const obstruction = building ? raycaster.ray.intersectBox(buildingBounds.get(building)!.box, new THREE.Vector3()) : null
    const activity = visiting ? null : villagers.hitTest(raycaster, obstruction ? obstruction.distanceTo(raycaster.ray.origin) : Infinity)
    let head: string | null = null
    let nearest = obstruction ? obstruction.distanceTo(raycaster.ray.origin) : Infinity
    if (!activity && !visiting) for (const h of heads) {
      const box = village.bounds.get(h.id), node = village.nodes.get(h.id)
      if (!box || !node || !raycaster.ray.intersectsBox(box)) continue
      const hit = raycaster.intersectObject(node,true)[0]
      if (hit && hit.distance < nearest) { nearest = hit.distance; head = h.id }
    }
    return { head, activity, building: !head && !activity && building ? buildingBounds.get(building)!.id : null, buildingKey: head ? null : building, plot: activity || building || head ? null : hitPlot(event) }
  }
  function cancel(event: PointerEvent) { touches.delete(event.pointerId); pinchStart = 0; pressed = null }
  const ground=new THREE.Plane(new THREE.Vector3(0,1,0),-.3)
  function buildPoint(event:PointerEvent, click:boolean){
    const rect=canvas.getBoundingClientRect();pointer.set((event.clientX-rect.left)/rect.width*2-1,1-(event.clientY-rect.top)/rect.height*2);raycaster.setFromCamera(pointer,camera)
    const p=raycaster.ray.intersectPlane(ground,new THREE.Vector3());if(!p)return
    if(click&&(!ghost||ghost.selected)&&layout){
      let closest:VillageItem|undefined, distance=Infinity
      const hitPoint = new THREE.Vector3(), dynamicBounds = new THREE.Box3()
      for (const i of layout) {
        let root: THREE.Object3D | undefined = village.nodes.get(i.id), box = village.bounds.get(i.id)
        if (!root) {
          if (i.kind==='plot') {
            root=bedGroups[Number(i.id.slice(5))]
            // Constant-time broad phase, even for 400 planted beds.
            const p=center(i); dynamicBounds.min.set(p.x-1.1,.22,p.z-1.1); dynamicBounds.max.set(p.x+1.1,3,p.z+1.1)
          } else {
            root = i.kind==='gardener' ? gardener.root : villagers.actors.find(a=>a.id===i.id)?.root
            if (root) dynamicBounds.setFromObject(root)
          }
          box = dynamicBounds
        }
        if (!root?.visible || !box || !raycaster.ray.intersectBox(box,hitPoint) || hitPoint.distanceTo(raycaster.ray.origin)>distance) continue
        const first=raycaster.intersectObject(root,true)[0]
        if(first && first.distance<distance){closest=i;distance=first.distance}
      }
      if(closest){onBuildPoint?.(closest.x,closest.z,true,closest.id);return}
    }
    onBuildPoint?.(Math.round((p.x-GRID.x)/GRID.size),Math.round((p.z-GRID.z)/GRID.size),click)
  }
  function up(event: PointerEvent) {
    touches.delete(event.pointerId); pinchStart = 0
    const start = pressed; pressed = null
    if (!event.isPrimary || !start || start.id !== event.pointerId || Math.hypot(event.clientX - start.x, event.clientY - start.y) > 7) return
    if(editing){buildPoint(event,true);return}
    const hit = hitTest(event.clientX, event.clientY)
    if (hit.head) { onHeadPick?.(hit.head); return }
    if (inspectedHead) onHeadPick?.(null)
    if (hit.activity) { onActivityPick?.(hit.activity); return }
    if (hit.building) { buildings?.onPick(hit.building, hit.buildingKey!); return }
    if (hit.plot !== null) onPick(hit.plot)
  }
  canvas.addEventListener('pointerdown', down); canvas.addEventListener('pointerup', up)
  canvas.addEventListener('pointercancel', cancel)
  canvas.addEventListener('pointermove', pinch)
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  void villagers.ready.then(() => { projectionDirty = true })
  const selectedPoint = new THREE.Vector3()
  let lastBuildAnchor: BuildAnchor | null = null
  function projectSelection() {
    const item = editing && ghost && !ghost.hidden && (ghost.selected || ghost.pinned) ? ghost.item : null
    if (item) {
      // A move keeps the same ID: project the new footprint, not the saved mesh back at its old address.
      const box = ghost?.selected ? village.bounds.get(item.id) : undefined
      const actor = ghost?.selected && (item.kind === 'gardener' ? gardener.root : villagers.actors.find(a => a.id === item.id)?.root)
      if (box && !box.isEmpty()) box.getCenter(selectedPoint)
      else if (actor) { selectedPoint.copy(actor.position); selectedPoint.y += 1 }
      else { const p = center(item); selectedPoint.set(p.x, .52, p.z) }
      selectedPoint.project(camera)
      if (Math.abs(selectedPoint.x) <= 1 && Math.abs(selectedPoint.y) <= 1 && Math.abs(selectedPoint.z) <= 1) {
        const x = Math.round((selectedPoint.x + 1) * canvas.clientWidth / 2)
        const y = Math.round((1 - selectedPoint.y) * canvas.clientHeight / 2)
        if (lastBuildAnchor?.id !== item.id || lastBuildAnchor.x !== x || lastBuildAnchor.y !== y) {
          lastBuildAnchor = { id: item.id, x, y }; onBuildAnchor?.(lastBuildAnchor)
        }
        return
      }
    }
    if (lastBuildAnchor) { lastBuildAnchor = null; onBuildAnchor?.(null) }
  }
  function project() {
    camera.updateMatrixWorld()
    projectSelection()
    const worker = gardener.root.position.clone(); worker.y += 2.3; worker.project(camera)
    const workerFeet = gardener.root.position.clone().project(camera)
    const helper: HelperAnchor = { x: (worker.x + 1) * 50, y: (1 - worker.y) * 50, visible: workerVisible && !visiting && gardener.root.userData.assetStatus === 'ready' && Math.abs(worker.x) < .96 && Math.abs(worker.y) < .94 && Math.abs(worker.y - workerFeet.y) * canvas.clientHeight / 2 >= 33, phase: gardener.root.userData.phase ?? 'idle', slot: gardener.root.userData.slot ?? null, assetStatus: gardener.root.userData.assetStatus as string }
    if (!previousHelper || helper.x !== previousHelper.x || helper.y !== previousHelper.y || helper.visible !== previousHelper.visible || helper.phase !== previousHelper.phase || helper.slot !== previousHelper.slot || helper.assetStatus !== previousHelper.assetStatus) { previousHelper = helper; onHelperProject?.(helper) }
    // Stationary cameras keep the same DOM hit targets; animation does not republish plot anchors.
    if (!projectionDirty && projectedWidth === canvas.clientWidth && projectedHeight === canvas.clientHeight && projectedView.equals(camera.matrixWorld) && projectedLens.equals(camera.projectionMatrix)) return
    projectionDirty = false; projectedWidth = canvas.clientWidth; projectedHeight = canvas.clientHeight
    projectedView.copy(camera.matrixWorld); projectedLens.copy(camera.projectionMatrix)
    onActivityProject?.(villagers.actors.map(actor => {
      const point = actor.root.position.clone(); point.y += 2.2; point.project(camera)
      const feet = actor.root.position.clone().project(camera)
      return { id: actor.id, x: (point.x + 1) * 50, y: (1 - point.y) * 50, compact: Math.abs(point.y - feet.y) * canvas.clientHeight / 2 < 33, assetStatus: actor.root.userData.assetStatus as string, visible: actor.root.visible && !visiting && point.z > -1 && point.z < 1 && Math.abs(point.x) < .93 && Math.abs(point.y) < .88 }
    }))
    const v = new THREE.Vector3(), origin = new THREE.Vector3(0, .505, 0).project(camera)
    const xStep = new THREE.Vector3(PLOT_SPACING.x, .505, 0).project(camera)
    const zStep = new THREE.Vector3(0, .505, PLOT_SPACING.z).project(camera)
    const distance = (p: THREE.Vector3) => Math.hypot((p.x - origin.x) * canvas.clientWidth / 2, (p.y - origin.y) * canvas.clientHeight / 2)
    // Dense overview targets must never cover the center of an adjacent bed.
    const hitSize = Math.max(8, Math.min(44, Math.min(distance(xStep), distance(zStep)) * .72))
    onProject(POSITIONS.map((p, i) => {
      // Follow the soil surface at the actual bed center as the camera moves or rotates.
      v.set(p.x, p.y + .025, p.z).project(camera)
      return { x: (v.x + 1) * 50, y: (1 - v.y) * 50, hitSize, visible: bedGroups[i]!.visible && Math.abs(v.x) < .97 && Math.abs(v.y) < .94 }
    }))
    buildings?.onProject(Array.from(buildingBounds, ([key, { id, box }]) => {
      if (!buildingEnabled) return { id, key, x: 0, y: 0, visible: false }
      const center = box.getCenter(new THREE.Vector3()).project(camera)
      const corners = [box.min.x, box.max.x].flatMap(x => [box.min.y, box.max.y].flatMap(y => [box.min.z, box.max.z].map(z => new THREE.Vector3(x, y, z).project(camera))))
      const visible = Math.min(...corners.map(p => p.x)) < 1 && Math.max(...corners.map(p => p.x)) > -1 && Math.min(...corners.map(p => p.y)) < 1 && Math.max(...corners.map(p => p.y)) > -1
      return { id, key, x: THREE.MathUtils.clamp((center.x + 1) * 50, 5, 95), y: THREE.MathUtils.clamp((1 - center.y) * 50, 6, 82), visible }
    }))
  }
  function render(time: number) {
    if (disposed) return
    frame = requestAnimationFrame(render)
    if (!visible || document.hidden || time - lastFrame < 32) return
    const frameSeconds = (time - lastFrame) / 1000
    const dt = Math.min(.05, frameSeconds); lastFrame = time; elapsed += dt
    if (camera.zoom !== zoomTarget) {
      camera.zoom = Math.abs(camera.zoom - zoomTarget) < .001 || reduced.matches ? zoomTarget : THREE.MathUtils.lerp(camera.zoom, zoomTarget, 1 - Math.exp(-14 * dt))
      camera.updateProjectionMatrix()
    }
    // On slow GPUs let droplets actually traverse the arc rather than expiring between two frames.
    sprayTime += Math.min(frameSeconds,.14)
    if (reduced.matches) spray.reset(); else spray.update(sprayTime)
    controls.update()
    const offset=camera.position.clone().sub(controls.target)
    controls.target.x=THREE.MathUtils.clamp(controls.target.x,bounds.minX,bounds.maxX);controls.target.z=THREE.MathUtils.clamp(controls.target.z,bounds.minZ,bounds.maxZ)
    camera.position.copy(controls.target).add(offset)
    if(time-lastVisibility>100){lastVisibility=time;refreshVisibility()}
    for (const [index, growth] of plotGrowths) {
      growth.age += dt
      const progress = Math.min(1, growth.age / .62), eased = 1 - Math.pow(1 - progress, 3)
      const pop = progress === 1 ? 1 : eased + Math.sin(progress * Math.PI) * .07
      const vertical = .3 + eased * .7, bed = bedGroups[index]!
      bed.scale.set(pop, vertical, pop); bed.position.y = .255 + .225 * vertical
      if (progress === 1) { bed.scale.set(1, 1, 1); bed.position.y = .48; plotGrowths.delete(index) }
    }
    blendWeather(1 - Math.exp(-frameSeconds / 10))
    hive.update(elapsed, !editing && !visiting && !reduced.matches && seasonId !== 'winter' && light.daylight > .35 && !weatherProfile.rain && !snowfall(weatherProfile))
    creek.update(elapsed, reduced.matches)
    trees.update(elapsed, reduced.matches, weatherProfile.wind)
    chickens.forEach(chicken => chicken.update(elapsed, reduced.matches))
    gardener.update(Date.now(), dt, reduced.matches, !visiting && workerVisible, layout ? slot=>({x:POSITIONS[slot]!.x-1.1,z:POSITIONS[slot]!.z+.98}) : undefined, workerHome)
    if (gardener.root.userData.phase === 'idle') gardener.root.rotation.y += workerHomeTurn
    villagers.update(dt, reduced.matches, !visiting)
    wetGround(weatherEffects.update(elapsed, reduced.matches || !richWeather))
    if (!reduced.matches) {
      blades.rotation.z -= dt * .22
      if(movedBlades)movedBlades.rotation.z=blades.rotation.z
      tail.rotation.z = Math.sin(elapsed * 5) * .3
    }
    for (let j = bursts.length - 1; j >= 0; j--) {
      const b = bursts[j]!; b.age += dt
      b.group.children.forEach(p => {
        const a = p.userData.angle as number, order = p.userData.order as number
        const age = Math.max(0, b.age - order % 6 * .035), spread = .3 + order % 4 * .13
        if (b.kind === 'water' || b.kind === 'tend') {
          p.position.set(.45 - age * 1.3 + Math.sin(a) * spread * age, 1.2 - age * age * 2.3, -.1 + Math.cos(a) * spread * age)
          p.scale.set(b.kind === 'water' ? .035 : .045, b.kind === 'water' ? .095 : .045, .035)
        } else if (b.kind === 'plant' || b.kind === 'fertilize') {
          p.position.set(Math.sin(a) * spread, 1 - age * 1.5, Math.cos(a) * spread)
          p.scale.setScalar(.045)
        } else if (b.kind === 'clear' || b.kind === 'weed' || b.kind === 'expand') {
          p.position.set(Math.sin(a) * age * 1.2, .12 + age * 2 - age * age * 3, Math.cos(a) * age * .9)
          p.rotation.set(age * 5 + a, a, age * 4); p.scale.set(.08, b.kind === 'weed' ? .18 : .07, .07)
        } else {
          p.position.set(Math.sin(a) * age * .8, .3 + age * 1.5, Math.cos(a) * age * .8)
          p.scale.setScalar(.055)
        }
        p.visible = age > 0 && p.position.y >= .02
        p.scale.multiplyScalar(Math.max(0, 1 - b.age))
      })
      const crop = cropGroups[b.index]!
      crop.rotation.z = Math.sin(b.age * 22) * .025 * Math.max(0, 1 - b.age)
      if (b.age >= .95) { crop.rotation.z = 0; b.group.removeFromParent(); bursts.splice(j, 1) }
    }
    if(time-lastShadow>400){renderer.shadowMap.needsUpdate=true;lastShadow=time}
    project(); renderer.render(scene, camera)
  }
  let compact = canvas.clientWidth < 560
  const resize = new ResizeObserver(() => {
    const width = canvas.clientWidth, height = canvas.clientHeight; if (!width || !height) return
    if ((width < 560) !== compact) { compact = width < 560; reset() }
    renderer.setSize(width, height, false)
    setFrustum()
  })
  resize.observe(canvas)
  const intersection = new IntersectionObserver(entries => { visible = entries[0]?.isIntersecting ?? true; if (!visible) spray.reset() }); intersection.observe(canvas)
  frame = requestAnimationFrame(render)
  return {
    inspectSprinkler(id: string | null){ inspectedHead = id; refreshCoverage() },
    buildPreview(value: BuildGhost | null) {
      ghost = value
      previewBuild()
      // Re-anchor a tapped tile before publishing its controls, even between render frames.
      if (value?.pinned || value?.selected || lastBuildAnchor) projectSelection()
    },
    update, setCalendar, hitTest, reset(){reset();setFrustum()}, burst, setNavigation,
    pan(dx:number,dz:number){ const delta=new THREE.Vector3(dx,0,dz);controls.target.add(delta);camera.position.add(delta);controls.update() },
    locatePlot(slot: number) {
      const at = POSITIONS[slot]
      if (!at || statePlots[slot]?.locked) return
      inspecting = true; setFrustum()
      const offset = camera.position.clone().sub(controls.target)
      controls.target.copy(at); camera.position.copy(at).add(offset)
      camera.zoom = zoomTarget = 1.55; camera.updateProjectionMatrix(); controls.update()
    },
    locateGardener() {
      const offset = camera.position.clone().sub(controls.target)
      inspecting = true; setFrustum(); controls.target.copy(gardener.root.position)
      camera.position.copy(controls.target).add(offset); camera.zoom = zoomTarget = 1.2; camera.updateProjectionMatrix(); controls.update()
    },
    greetVillager: villagers.greet,
    locateBuilding(id: BuildingId, key?: string) {
      const item = key ? buildingBounds.get(key) : [...buildingBounds.values()].find(b => b.id === id)
      if (!item || item.id !== id) return
      inspecting = true; setFrustum()
      const center = item.box.getCenter(new THREE.Vector3()), offset = camera.position.clone().sub(controls.target)
      controls.target.set(center.x, 0, center.z); camera.position.copy(controls.target).add(offset)
      camera.zoom = zoomTarget = id === 'gazebo' ? 1.6 : 1; camera.updateProjectionMatrix(); controls.update()
    },
    zoom(delta: number) { zoomTarget = THREE.MathUtils.clamp(zoomTarget + delta, .6, 4) },
    dispose() {
      disposed = true; cancelAnimationFrame(frame); resize.disconnect(); intersection.disconnect(); controls.dispose()
      canvas.removeEventListener('pointerdown', down); canvas.removeEventListener('pointerup', up)
      canvas.removeEventListener('pointercancel', cancel)
      canvas.removeEventListener('pointermove', pinch)
      document.removeEventListener('visibilitychange',clearHiddenSpray); spray.dispose(); coverage.dispose(); clearHeld(); village.dispose(); hive.dispose(); architecture.dispose(); creek.dispose(); outerMeadow.dispose(); terrain.dispose(); upgrades.dispose(); trees.dispose(); importedAssets.dispose(); chickens.forEach(chicken => chicken.dispose()); gardener.dispose(); villagers.dispose()
      weatherEffects.dispose(); plotVisuals.dispose(); textures.forEach(t => t.dispose()); geoms.forEach(g => g.dispose()); materials.forEach(m => m.dispose()); renderer.dispose(); renderer.forceContextLoss()
      scene.clear()
    },
  }
}
