import * as THREE from 'three'
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js'
import { RoomEnvironment } from 'three/examples/jsm/environments/RoomEnvironment.js'
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js'
import { animatePenguin, createBoss, createPenguin, createPickup, material, part, sharedModelGeometries, type Penguin } from './models'
import { EnemyFleet, contactShadows } from './enemies'
import { batchFittings } from './mesh-kit'
import { harbor, bridgeFittings, coastalIslands, pilotBoat } from './harbor'
import { SQUAD_OFFSETS } from './rules/squad'
import { techBeam } from './rules/weapons'
import type { GugaEngine } from './engine'
import type { GameEvent } from './rules/types'

const WIDTH = 4.55, X = 1.72
const THEMES = [
  { sky: '#92d3df', fog: '#a5d7d8', water: '#168c98', sun: '#ffe1ac', bridge: '#bd6349', energy: '#83fff1' },
  { sky: '#ae8498', fog: '#b6a4b1', water: '#485b78', sun: '#ffba88', bridge: '#b7655b', energy: '#ffd6a1' },
  { sky: '#182c54', fog: '#213c61', water: '#143d58', sun: '#b4d6ff', bridge: '#83548b', energy: '#79f6eb' },
  { sky: '#385b77', fog: '#547c94', water: '#22596a', sun: '#a4ffe1', bridge: '#537781', energy: '#9bffd7' },
  { sky: '#dcc19e', fog: '#d4c5af', water: '#388e99', sun: '#ffdd8c', bridge: '#bd8251', energy: '#ffe09a' },
]

export interface GateLabel { id: number; x: number; y: number; text: string; detail: string; positive: boolean; charge: number; visible: boolean }
type VfxName='muzzle'|'tracer'|'impact'|'rate-pulse'
interface Effect { position: THREE.Vector3; velocity: THREE.Vector3; life: number; duration:number; size:number; rotation:number; spin:number; color:THREE.Color; type:VfxName }
export class GugaScene {
  readonly renderer: THREE.WebGLRenderer
  private readonly world = new THREE.Scene()
  private readonly camera = new THREE.PerspectiveCamera(48, 1, 0.1, 850)
  private readonly penguins: Penguin[] = []
  private readonly clock = { value: 0 }
  private readonly road = new THREE.Group()
  private readonly towers = new THREE.Group()
  private readonly sun: THREE.DirectionalLight
  private readonly water: THREE.Mesh
  private readonly footprints = contactShadows(225)
  private readonly fleet = new EnemyFleet()
  private readonly boat=pilotBoat()
  private readonly port = harbor()
  private readonly fittings = bridgeFittings(WIDTH)
  private readonly gates = new Map<number, THREE.Group>()
  private readonly crates = new Map<number, THREE.Group>()
  private readonly pickups = new Map<number, THREE.Group>()
  private readonly effects: Effect[] = []
  private readonly particles: THREE.Points
  private readonly spriteEffects: THREE.InstancedMesh[]=[]
  private readonly vfxTextures = new Map<VfxName,THREE.Texture>()
  private ratePulse=0
  private readonly bulletMesh: THREE.InstancedMesh
  private readonly shields: THREE.Mesh[] = []
  private readonly beam: THREE.Mesh
  private readonly line = new THREE.Group()
  private readonly dangerLanes: THREE.Mesh[] = []
  private readonly backdrop: THREE.Mesh
  private readonly wake: THREE.Mesh
  private readonly dummy = new THREE.Object3D()
  private readonly tracer = { pistol:new THREE.Color('#ffdfa2'),rifle:new THREE.Color('#affaf0'),gatling:new THREE.Color('#ffb264'),shotgun:new THREE.Color('#ff996f'),tech:new THREE.Color('#8aeafa') }
  private readonly imported = new Set<THREE.Object3D>()
  private readonly loader = new GLTFLoader()
  private environment: THREE.WebGLRenderTarget | undefined
  private boss: THREE.Group | null = null
  private disposed = false
  private width = 1
  private height = 1
  private chapter = -1
  private hurt = 0
  private muzzleTime = 0
  private shownStage = 0
  private stageMode = 1
  private readonly reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
  readonly mobile: boolean

  constructor(canvas: HTMLCanvasElement) {
    this.mobile = innerWidth < 700
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: !this.mobile, alpha: false, powerPreference: 'high-performance' })
    this.renderer.setPixelRatio(Math.min(devicePixelRatio || 1, this.mobile ? 1.25 : 1.6))
    this.renderer.outputColorSpace = THREE.SRGBColorSpace
    this.renderer.toneMapping = THREE.ACESFilmicToneMapping
    this.renderer.toneMappingExposure = 1.02
    this.renderer.shadowMap.enabled = !this.mobile
    this.renderer.shadowMap.type = THREE.PCFShadowMap
    this.world.fog = new THREE.FogExp2('#a5d7d8', 0.0055)
    this.world.background = new THREE.Color('#92d3df')
    const skyLight=new THREE.HemisphereLight('#d6f3ff','#364853',1.30);this.world.userData.skyLight=skyLight;this.world.add(skyLight)
    this.sun = new THREE.DirectionalLight('#ffe1ac', 3.5); this.sun.position.set(-26, 46, 15)
    this.sun.castShadow = !this.mobile; this.sun.shadow.mapSize.set(1024, 1024)
    Object.assign(this.sun.shadow.camera, { left: -17, right: 17, top: 28, bottom: -20, near: 1, far: 120 })
    this.sun.shadow.bias = -0.0004; this.sun.target.position.set(0, 0, -12); this.world.add(this.sun, this.sun.target)
    const pmrem = new THREE.PMREMGenerator(this.renderer), room = new RoomEnvironment()
    this.environment = pmrem.fromScene(room, 0.04); this.world.environment = this.environment.texture
    room.dispose(); pmrem.dispose()
    this.world.environmentIntensity = 0.65
    this.water = this.createWater(); this.world.add(this.water)
    this.backdrop = new THREE.Mesh(new THREE.PlaneGeometry(660, 360), new THREE.MeshBasicMaterial({ color: '#ffffff', depthWrite: false, fog: false, toneMapped: false }))
    this.backdrop.position.set(0, 99, -330); this.world.add(this.backdrop)
    const textureLoader = new THREE.TextureLoader()
    textureLoader.load('/games/token-guga/horizon.webp', texture => {
      if (this.disposed) { texture.dispose(); return }
      texture.colorSpace = THREE.SRGBColorSpace
      const mat = this.backdrop.material as THREE.MeshBasicMaterial; mat.map = texture; mat.needsUpdate = true
    }, undefined, () => { /* The procedural sky remains available. */ })
    const lineMat=new THREE.MeshBasicMaterial({color:'#bcebdc',transparent:true,opacity:.48,depthWrite:false})
    const stripe=new THREE.InstancedMesh(new THREE.PlaneGeometry(.22,.052).rotateX(-Math.PI/2),lineMat,27)
    for(let i=0;i<27;i++)stripe.setMatrixAt(i,new THREE.Matrix4().makeTranslation((i-13)*.32,.036,.8));this.line.add(stripe);this.world.add(this.line)
    this.createBridge(); this.world.add(coastalIslands(),this.boat,this.port,this.fittings)
    for (let i = 0; i < 5; i++) {
      const penguin = createPenguin(['#62e4d5', '#ffca78', '#70bdf5', '#b3b4ff', '#abefa4'][i], i)
      this.penguins.push(penguin); this.world.add(penguin.root)
      const shield = new THREE.Mesh(new THREE.SphereGeometry(0.9, 16, 12), new THREE.MeshPhysicalMaterial({ color: '#83ffe7', emissive: '#238d91', emissiveIntensity: 0.8, transparent: true, opacity: 0.17, roughness: 0.12, side: THREE.DoubleSide, depthWrite: false }))
      shield.scale.y = 1.35; this.shields.push(shield); this.world.add(shield)
    }
    batchFittings(this.towers,true)
    this.world.add(this.fleet.root, this.footprints)
    const textureLoaderForVfx=new THREE.TextureLoader()
    const vfxNames:VfxName[]=['muzzle','tracer','impact','rate-pulse']
    for(const name of vfxNames){
      const texture=textureLoaderForVfx.load(`/games/token-guga/vfx/${name}.webp`);texture.colorSpace=THREE.SRGBColorSpace;texture.anisotropy=2;this.vfxTextures.set(name,texture)
      const mat=new THREE.MeshBasicMaterial({map:texture,transparent:true,alphaTest:.012,depthWrite:false,side:THREE.DoubleSide,toneMapped:false,blending:THREE.AdditiveBlending})
      const sprite=new THREE.InstancedMesh(new THREE.PlaneGeometry(1,1),mat,name==='tracer'?900:260);sprite.instanceMatrix.setUsage(THREE.DynamicDrawUsage);sprite.frustumCulled=false;sprite.count=0;this.spriteEffects.push(sprite);this.world.add(sprite)
    }
    this.bulletMesh = new THREE.InstancedMesh(new THREE.PlaneGeometry(1,1), new THREE.MeshBasicMaterial({ map:this.vfxTextures.get('tracer'),color:'#ffffff',transparent:true,alphaTest:.015,depthWrite:false,side:THREE.DoubleSide,toneMapped:false,blending:THREE.AdditiveBlending }), 900)
    this.bulletMesh.name='projectile-trails'; this.bulletMesh.instanceMatrix.setUsage(THREE.DynamicDrawUsage); this.bulletMesh.frustumCulled = false; this.world.add(this.bulletMesh)
    const positions = new Float32Array(420 * 3), colors = new Float32Array(420 * 3)
    const particleGeometry = new THREE.BufferGeometry(); particleGeometry.setAttribute('position', new THREE.BufferAttribute(positions, 3)); particleGeometry.setAttribute('color', new THREE.BufferAttribute(colors, 3))
    this.particles = new THREE.Points(particleGeometry, new THREE.PointsMaterial({ size: 0.16, vertexColors: true, transparent: true, opacity: 0.9, depthWrite: false, blending: THREE.AdditiveBlending }))
    this.particles.frustumCulled = false; this.world.add(this.particles)
    this.beam = new THREE.Mesh(new THREE.PlaneGeometry(1,1).rotateX(-Math.PI/2), new THREE.ShaderMaterial({
      uniforms:{time:this.clock},transparent:true,depthWrite:false,side:THREE.DoubleSide,
      vertexShader:'varying vec2 v;void main(){v=uv;gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);}',
      fragmentShader:`uniform float time;varying vec2 v;void main(){float u=abs(v.x*2.-1.);float edge=smoothstep(.90,.975,u)*(1.-smoothstep(.975,1.,u));float core=exp(-24.*u);float pulse=.5+.5*sin(v.y*98.-time*15.);float fade=smoothstep(0.,.025,v.y)*(1.-smoothstep(.94,1.,v.y));vec3 c=mix(vec3(.12,.65,.92),vec3(.65,1.,.96),core+edge*.4);gl_FragColor=vec4(c,(.105+edge*.6+core*.55+pulse*.045)*fade);
        #include <colorspace_fragment>
      }`
    })); this.world.add(this.beam)
    const caution=document.createElement('canvas');caution.width=64;caution.height=128
    const paint=caution.getContext('2d')!;paint.fillStyle='rgba(255,255,255,.53)';paint.fillRect(0,0,64,128);paint.fillStyle='white';paint.fillRect(0,0,3,128);paint.fillRect(61,0,3,128);paint.beginPath();paint.moveTo(0,55);paint.lineTo(32,77);paint.lineTo(64,55);paint.lineTo(64,60);paint.lineTo(32,82);paint.lineTo(0,60);paint.fill()
    const cautionTex=new THREE.CanvasTexture(caution);cautionTex.wrapT=THREE.RepeatWrapping;cautionTex.repeat.y=9
    for (const x of [-1.35, 0, 1.35]) {
      const lane = new THREE.Mesh(new THREE.PlaneGeometry(1.14 * X, 15), new THREE.MeshBasicMaterial({ map:cautionTex,color: '#ff443c', transparent: true, opacity: 0.46, depthWrite: false, toneMapped: false }))
      lane.rotation.x = -Math.PI / 2; lane.position.set(x * X, 0.04, -4.5); lane.visible = false
      this.dangerLanes.push(lane); this.world.add(lane)
    }
    this.wake = new THREE.Mesh(new THREE.RingGeometry(0.7, 1, 64), new THREE.MeshBasicMaterial({ color: '#fff4b0', transparent: true, opacity: 0, side: THREE.DoubleSide, depthWrite: false }))
    this.wake.rotation.x = -Math.PI / 2; this.wake.position.y = 0.18; this.world.add(this.wake)
    this.boss = createBoss(); this.world.add(this.boss); this.boss.visible = false
    this.loadModel('boss', gltf => {
      if (this.boss) { this.world.remove(this.boss); this.disposeObject(this.boss, new Set(), new Set(), new Set(), true) }
      gltf.traverse(object => {
        if (!(object instanceof THREE.Mesh) || !(object.material instanceof THREE.MeshStandardMaterial)) return
        object.material.onBeforeCompile = shader => {
          shader.vertexShader = shader.vertexShader.replace('#include <common>', '#include <common>\nvarying vec3 vGugaLocal;').replace('#include <begin_vertex>', '#include <begin_vertex>\nvGugaLocal=position;')
          shader.fragmentShader = shader.fragmentShader.replace('#include <common>', '#include <common>\nvarying vec3 vGugaLocal;').replace('#include <emissivemap_fragment>', `#include <emissivemap_fragment>
            float outerArmor=smoothstep(1.05,1.6,abs(vGugaLocal.x));
            diffuseColor.rgb=mix(diffuseColor.rgb,vec3(.30,.17,.065),outerArmor*.8);
            float energyCore=pow(max(0.,1.-length(vec2(vGugaLocal.x,vGugaLocal.y-2.65))/.45),2.)*step(.35,abs(vGugaLocal.z));
            float energyBands=pow(abs(sin(vGugaLocal.y*8.)),42.)*step(1.,vGugaLocal.y)*step(vGugaLocal.y,3.);
            totalEmissiveRadiance+=vec3(1.,.3,.055)*(energyCore*1.7+energyBands*.14);
          `)
        }
        object.material.customProgramCacheKey = () => 'guga-boss-metal-v1'
      })
      this.boss = new THREE.Group(); this.boss.add(gltf); this.world.add(this.boss); this.boss.visible = false
    })
    for (const weapon of ['rifle', 'gatling']) this.loadModel(weapon, model => {
      for (const penguin of this.penguins) {
        const gun = model.clone(true); gun.rotation.y = Math.PI; gun.scale.setScalar(0.68); gun.position.set(0.07, 0, -0.1)
        gun.name = weapon; gun.visible = false; penguin.gun.add(gun)
      }
    })
    canvas.dataset.renderer = 'three'; canvas.dataset.ready = 'true'
  }

  private loadModel(name: string, use: (model: THREE.Group) => void) {
    this.loader.load(`/games/token-guga/models/${name}.glb`, gltf => {
      this.imported.add(gltf.scene)
      if (this.disposed) { this.disposeObject(gltf.scene); return }
      gltf.scene.traverse(object => { if (object instanceof THREE.Mesh) { object.castShadow = true; object.receiveShadow = true } })
      use(gltf.scene)
    }, undefined, () => { /* Detailed procedural models remain the fallback. */ })
  }

  private createWater() {
    const mat = new THREE.ShaderMaterial({
      toneMapped: false,
      uniforms: { time: this.clock, deep: { value: new THREE.Color('#107a8c') }, shallow: { value: new THREE.Color('#53bebc') }, sunlight: { value: new THREE.Color('#fff0ca') }, haze: { value: new THREE.Color('#a5d7d8') } },
      vertexShader: `uniform float time; varying vec3 pos; varying vec3 normalW; void main(){ vec3 p=position; float wave=sin(p.x*.075+time*.65)*cos(p.y*.085+time*.38); p.z+=wave*.44+sin(p.x*.21-p.y*.17+time*1.2)*.13; vec4 w=modelMatrix*vec4(p,1.); pos=w.xyz; normalW=normalize(vec3(-cos(p.x*.075+time*.65)*.16,1.,-sin(p.y*.085+time*.38)*.2)); gl_Position=projectionMatrix*viewMatrix*w; }`,
      fragmentShader: `uniform float time; uniform vec3 deep; uniform vec3 shallow; uniform vec3 sunlight; uniform vec3 haze; varying vec3 pos; varying vec3 normalW; void main(){ vec3 eye=normalize(cameraPosition-pos); float fresnel=pow(1.-max(0.,dot(eye,normalW)),3.); float swell=sin(pos.x*.12+pos.z*.10+time*.45)+.5*sin(pos.x*.18-pos.z*.16+time*.7);float phase=pos.x*.40+pos.z*.66+2.8*swell+time*1.3;float ripples=sin(phase)*.65+.35*sin(pos.z*1.4+sin(pos.x*.45-time*.4)*2.);float glitter=smoothstep(.82,.98,ripples)*(.42+.32*swell); float light=pow(max(0.,dot(reflect(normalize(vec3(.4,-.8,-.2)),normalW),eye)),28.); vec3 c=mix(deep*.70,shallow,.13+fresnel*.48+swell*.09);c+=sunlight*(glitter*.19+light*.38); float distanceFog=1.-exp(-length(cameraPosition-pos)*.0018); c=mix(c,haze,distanceFog); gl_FragColor=vec4(c,1.);\n #include <tonemapping_fragment>\n #include <colorspace_fragment> }`,
    })
    const mesh = new THREE.Mesh(new THREE.PlaneGeometry(1500, 1500, this.mobile ? 50 : 95, this.mobile ? 50 : 95), mat)
    mesh.rotation.x = -Math.PI / 2; mesh.position.set(0, -2.6, -140); return mesh
  }

  private createBridge() {
    this.world.add(this.road, this.towers)
    const roadCanvas = document.createElement('canvas'); roadCanvas.width = 256; roadCanvas.height = 512
    const c = roadCanvas.getContext('2d')!
    c.fillStyle = '#667878'; c.fillRect(0, 0, 256, 512)
    let seed = 49
    for (let i = 0; i < 10000; i++) { seed = (seed * 1664525 + 1013904223) >>> 0; c.fillStyle = `rgba(220,235,223,${(seed % 30) / 100})`; c.fillRect(seed % 256, Math.floor(seed / 256) % 512, 1, 1) }
    c.fillStyle = '#ead9b0'; c.fillRect(9, 0, 3, 512); c.fillRect(244, 0, 3, 512)
    c.fillStyle = '#dbe5d6'; for (const lane of [86, 170]) { c.fillRect(lane, 48, 3, 120); c.fillRect(lane, 300, 3, 120) }
    // Embedded deck joints and weathered wheel paths stay below combat silhouettes.
    const tracks = c.createLinearGradient(0,0,256,0)
    for (const [at,alpha] of [[0,0],[.15,.12],[.27,0],[.40,.10],[.52,0],[.67,.11],[.82,0],[.94,.10],[1,0]]) tracks.addColorStop(at,`rgba(24,37,42,${alpha})`)
    c.fillStyle=tracks;c.fillRect(0,0,256,512);c.fillStyle='#445656';c.fillRect(0,2,256,2);c.fillStyle='#889694';c.fillRect(0,5,256,1)
    const tex = new THREE.CanvasTexture(roadCanvas); tex.colorSpace = THREE.SRGBColorSpace; tex.wrapT = THREE.RepeatWrapping; tex.repeat.set(1, 26); tex.anisotropy = Math.min(4, this.renderer.capabilities.getMaxAnisotropy())
    const deck = new THREE.Mesh(new THREE.BoxGeometry(WIDTH * 2, 0.5, 360), new THREE.MeshStandardMaterial({ map: tex, roughness: 0.53, metalness: 0.2 }))
    deck.position.set(0, -0.25, -150); deck.receiveShadow = true; this.road.add(deck)
    this.road.userData.texture = tex
    const steel = material('#bd6349', 0.5, 0.37), trim = material('#e4b794', 0.6, 0.4), dark = material('#3f555b', 0.55, 0.45)
    this.road.userData.steel = steel
    for (const side of [-1, 1]) {
      part(this.road, new THREE.BoxGeometry(0.6, 0.4, 360), material('#b5b9a7', 0, 0.7), [side * (WIDTH + 0.15), -0.02, -150])
      for (const y of [0.65, 1.35]) part(this.road, new THREE.BoxGeometry(0.12, 0.12, 360), steel, [side * (WIDTH + 0.28), y, -150])
      const posts = new THREE.InstancedMesh(new THREE.BoxGeometry(0.12, 1.48, 0.14), steel, 120)
      for (let i = 0; i < 120; i++) { this.dummy.position.set(side * (WIDTH + 0.28), 0.72, 24 - i * 3); this.dummy.updateMatrix(); posts.setMatrixAt(i, this.dummy.matrix) }
      this.road.add(posts)
      part(this.road, new THREE.BoxGeometry(0.12, 0.06, 360), new THREE.MeshStandardMaterial({ color: '#78dace', emissive: '#368b8d', emissiveIntensity: 0.8 }), [side * (WIDTH - 0.12), 0.09, -150])
    }
    for (let i = 0; i < 5; i++) {
      const tower = new THREE.Group(); tower.position.z = 12 - i * 76; this.towers.add(tower)
      for (const side of [-1, 1]) {
        part(tower, new RoundedBoxGeometry(0.8, 20, 1, 2, 0.12), steel, [side * 5.7, 9, 0])
        part(tower, new THREE.BoxGeometry(1.4, 2, 1.7), dark, [side * 5.7, -1.1, 0])
        part(tower, new THREE.BoxGeometry(0.12, 17, 0.12), trim, [side * 5.27, 10, 0.51])
        const curve = new THREE.CatmullRomCurve3(Array.from({ length: 25 }, (_, j) => new THREE.Vector3(side * 5.7, 4.2 + Math.pow((j - 12) / 12, 2) * 13.5, -j * 76 / 24)))
        part(tower, new THREE.TubeGeometry(curve, 36, 0.105, 5, false), steel, [0, 0, 0])
        for (let j = 1; j < 19; j++) {
          const z = -j * 4, top = 4.2 + Math.pow((z + 38) / 38, 2) * 13.5
          part(tower, new THREE.CylinderGeometry(0.025, 0.025, top - 1, 4), trim, [side * 5.7, (top + 1) / 2, z])
        }
      }
      for (const y of [14.2, 17.7]) part(tower, new THREE.BoxGeometry(12, 0.65, 0.8), steel, [0, y, 0])
      for (let j = 0; j < 5; j++) part(tower, new THREE.BoxGeometry(0.17, 3.1, 0.25), trim, [-4 + j * 2, 16, 0])
    }
  }

  resize(width: number, height: number) {
    this.width = Math.max(width, 1); this.height = Math.max(height, 1)
    this.renderer.setSize(this.width, this.height, false); this.camera.aspect = this.width / this.height; this.camera.updateProjectionMatrix()
  }

  consume(events: GameEvent[], engine: GugaEngine) {
    for (const e of events) {
      if (e.type === 'shot') {
        this.muzzleTime = 0.065
        const p=engine.state.player
        for(const member of SQUAD_OFFSETS.slice(0,p.crewCount)){const c=this.tracer[p.weapon]??this.tracer.pistol;this.emit((e.x+member.x+.29)*X,1.23,-(e.z+.85+member.z-p.z),`#${c.getHexString()}`,1,'muzzle',.63+Math.min(1,p.shotsPerSecond/8)*.31)}
      }
      if(e.type==='fireRateBoost'){this.ratePulse=1;this.emit(e.x*X,.1,-1,'#73fff0',22,'rate-pulse',1.1)}
      if (e.type === 'playerHit' || e.type === 'bossAttackHit') this.hurt = 0.3
      if (e.type === 'enemyDefeated' || e.type === 'enemyHit' || e.type === 'obstacleHit' || e.type === 'obstacleDestroyed') {
        this.emit(e.x * X, 0.86, -(e.z - engine.state.player.z), e.type === 'obstacleHit' ? '#ffb85c' : e.type === 'enemyHit' ? '#fff2a0' : '#7dffe2', e.type === 'enemyHit' || e.type === 'obstacleHit' ? 1 : 6, 'impact',e.type==='enemyHit'? .58:.78)
      }
      if (e.type === 'bombDetonated') {
        this.emit(engine.state.player.x * X, 1.3, -8, '#ffce7e', 65)
        this.wake.position.x = engine.state.player.x * X; this.wake.userData.life = 1
      }
    }
  }
  private emit(x: number, y: number, z: number, color: string, count: number, type:VfxName='impact',size=.55) {
    if (this.reduced) count = Math.ceil(count / 3)
    for (let i = 0; i < count && this.effects.length < 420; i++) {
      this.effects.push({type,position:new THREE.Vector3(x,y,z),velocity:new THREE.Vector3(type==='muzzle'?0:(Math.random()-.5)*6,type==='muzzle'?0:Math.random()*4.4,type==='muzzle'?0:(Math.random()-.5)*4),life:type==='muzzle'?.11:.18+Math.random()*.12,duration:type==='muzzle'?.11:.3,size:size*(type==='muzzle'?1:.78+Math.random()*.4),rotation:Math.random()*Math.PI*2,spin:type==='muzzle'?(Math.random()-.5)*4:(Math.random()-.5)*6,color:new THREE.Color(color)})
    }
  }

  render(engine: GugaEngine, time: number, delta: number): GateLabel[] {
    if (this.disposed) return []
    const state = engine.state, p = state.player, preview = engine.mode === 'ready' && engine.total === 0
    this.clock.value = this.reduced ? 0 : time
    this.hurt = Math.max(0, this.hurt - delta); this.muzzleTime = Math.max(0, this.muzzleTime - delta);this.ratePulse=Math.max(0,this.ratePulse-delta*1.8)
    const chapter = Math.floor((engine.stage - 1) / 10)
    if (this.chapter !== chapter) {
      this.chapter = chapter; const theme = THEMES[chapter]
      ;(this.world.background as THREE.Color).set(theme.sky); (this.world.fog as THREE.FogExp2).color.set(theme.fog)
      this.sun.color.set(theme.sun); this.sun.intensity = chapter === 2 ? 1.25 : 2.85
      ;(this.world.userData.skyLight as THREE.HemisphereLight).intensity=chapter===2?.7:1.30;this.world.environmentIntensity=chapter===2?.34:.56
      ;(this.water.material as THREE.ShaderMaterial).uniforms.deep.value.set(theme.water)
      const water = (this.water.material as THREE.ShaderMaterial).uniforms
      water.shallow.value.set(theme.water).lerp(new THREE.Color(chapter === 2 ? '#30718a' : '#53bebc'), 0.4)
      water.sunlight.value.set(chapter === 2 ? '#37667d' : theme.sun)
      water.haze.value.set(theme.fog)
      ;(this.road.userData.steel as THREE.MeshStandardMaterial).color.set(theme.bridge)
      ;(this.backdrop.material as THREE.MeshBasicMaterial).color.set(chapter === 2 ? '#264675' : chapter === 1 ? '#d1a1b3' : '#ffffff')
    }
    this.line.visible=!preview
    const edge=(this.line.children[0] as THREE.Mesh).material as THREE.MeshBasicMaterial
    edge.color.set(this.hurt>0?'#ff9179':'#bcebdc');edge.opacity=this.hurt>0?.9:.48
    const targetMode = preview ? 1 : 0
    this.stageMode = THREE.MathUtils.damp(this.stageMode, targetMode, 4, delta)
    const mobile = this.width / this.height < 0.9, m = this.stageMode
    this.camera.position.set((mobile ? 0 : 1.6) + m * (mobile ? 4 : 6), mobile ? 10.5 - m * 4.5 : 8 - m * 2.8, mobile ? 17 - m * 4 : 15 - m * 3)
    if (!this.reduced && this.hurt > 0) this.camera.position.x += Math.sin(time * 73) * this.hurt * 0.2
    this.camera.lookAt(mobile ? m * 0.3 : m * 1.1, 0.7 + m * 0.3, mobile ? -12 + m * 9 : -15 + m * 11)
    this.camera.updateMatrixWorld()
    this.port.position.z=p.z*.065
    this.fittings.position.z = p.z % 12
    this.towers.position.z = p.z % 76
    ;(this.road.userData.texture as THREE.Texture).offset.y = p.z / 360 * 26
    this.boat.position.y=-2.28+Math.sin(this.clock.value*.7)*.12;this.boat.rotation.z=Math.sin(this.clock.value*.55)*.045
    this.boat.position.z=-33+p.z*.045+Math.sin(this.clock.value*.085)*2
    for (let i = 0; i < this.penguins.length; i++) {
      const penguin = this.penguins[i], visible = preview || i < p.crewCount
      penguin.root.visible = visible; if (!visible) { this.shields[i].visible = false; continue }
      const offset = SQUAD_OFFSETS[i]
      penguin.root.position.set(preview ? (i - 2) * 1.5 + 1 : p.x * X + offset.x * X, 0.03, preview ? -Math.abs(i - 2) * 0.65 : -offset.z)
      penguin.root.rotation.y = m * (Math.PI - 0.35)
      animatePenguin(penguin, this.clock.value, engine.mode === 'playing', this.muzzleTime > 0 && engine.mode === 'playing', i * 1.4)
      for (const child of penguin.gun.children) if (['rifle', 'gatling', 'shotgun','tech'].includes(child.name)) child.visible = child.name === p.weapon
      const importedGun = penguin.gun.children.some(child => child.name === p.weapon && child.visible)
      for (const child of penguin.gun.children) if (!child.name && child !== penguin.muzzle) child.visible = !importedGun
      this.shields[i].visible = p.shield > 0; this.shields[i].position.copy(penguin.root.position).y = 1.1
    }
    const live = state.enemies.filter(e => e.alive && !e.boss && (e.spawnAt ?? 0) <= p.z && e.z - p.z < (this.mobile ? 72 : 94) && e.z - p.z > -4).sort((a, b) => a.z - b.z).slice(0, 220)
    this.fleet.update(live, p.z, X, this.clock.value)
    let n=0
    const shadow=(x:number,z:number,rx:number,rz:number)=>{this.dummy.position.set(x,.032,z);this.dummy.rotation.set(0,0,0);this.dummy.scale.set(rx,1,rz);this.dummy.updateMatrix();this.footprints.setMatrixAt(n++,this.dummy.matrix)}
    for(const e of live) shadow(e.x*X,p.z-e.z,e.archetype==='tank'?.68:.48,e.archetype==='flyer'?.34:.46)
    for(const penguin of this.penguins) if(penguin.root.visible) shadow(penguin.root.position.x,penguin.root.position.z,.58,.51)
    this.footprints.count=n;this.footprints.instanceMatrix.needsUpdate=true
    const boss = state.enemies.find(e => e.boss && e.alive && e.z - p.z < 100)
    if (this.boss) { this.boss.visible = !!boss; if (boss) { this.boss.position.set(boss.x * X, 0.05, -(boss.z - p.z)); this.boss.rotation.y = Math.PI + Math.sin(time * 1.8) * 0.06; const brace=boss.bossAttackCountdown?1-Math.min(1,boss.bossAttackCountdown):0;this.boss.rotation.x=this.reduced?0:brace*.065-Math.min(.09,boss.hitFlash*.5);this.boss.scale.setScalar(1.1) } }
    this.dangerLanes.forEach((lane, i) => {
      lane.visible = !!boss && engine.mode === 'playing' && ((boss.bossAttackCountdown ?? 0) > 0 || (boss.bossAttackFlash ?? 0) > 0) && !!boss.bossAttackLanes?.includes(i)
      ;(lane.material as THREE.MeshBasicMaterial).opacity = this.reduced ? 0.46 : 0.42 + Math.sin(time * 13) * 0.12
    })
    if (this.shownStage !== engine.stage) { this.clearStageObjects(); this.shownStage = engine.stage }
    const labels: GateLabel[] = []
    for (const gate of state.gates) {
      const distance = gate.z - p.z
      let object = this.gates.get(gate.id)
      if (!object) {
        object = this.createGate(); this.gates.set(gate.id, object); this.world.add(object)
      }
      object.visible = !gate.used && distance > -2 && distance < 72
      if (!object.visible) continue
      object.position.set(gate.x * X, 0, -distance)
      object.scale.x=1.08*X/1.28
      const positive = !gate.negative && gate.amount > 0, color = positive ? '#69efc1' : gate.negative ? '#f49a7e' : '#f6d47b'
      const screen = object.getObjectByName('screen') as THREE.Mesh
      ;(screen.material as THREE.MeshBasicMaterial).color.set(color); (screen.material as THREE.MeshBasicMaterial).opacity=.1+Math.min(1,gate.hitFlash*7)*.18
      const top = new THREE.Vector3(gate.x * X, 3.2, -distance).project(this.camera)
      labels.push({ id: gate.id, x: (top.x * 0.5 + 0.5) * this.width, y: (-top.y * 0.5 + 0.5) * this.height, text: gate.label, detail: gate.shotCharge < gate.shotChargeMax ? `${gate.shotChargeMax - gate.shotCharge}` : '', positive, charge: gate.shotCharge / gate.shotChargeMax, visible: top.z < 1 && distance < (mobile ? 24 : 42) && distance > 1 })
    }
    // Paired labels move apart when perspective projects both gates under the same text box.
    const visible=labels.filter(l=>l.visible).sort((a,b)=>a.x-b.x)
    if(visible.length===2){const half=mobile?47:63,mid=(visible[0].x+visible[1].x)/2
      visible[0].x=Math.max(half,Math.min(visible[0].x,mid-half));visible[1].x=Math.min(this.width-half,Math.max(visible[1].x,mid+half))}
    for (const obstacle of state.obstacles) {
      let object = this.crates.get(obstacle.id)
      if (!object) {
        object = new THREE.Group(); const body = part(object, new RoundedBoxGeometry(1.05, 0.95, 0.9, 2, 0.08), material('#42696c', 0.6, 0.5), [0, 0.5, 0]); body.rotation.y = 0.1
        for (const side of [-1, 1]) part(object, new THREE.BoxGeometry(0.1, 1, 0.96), material('#e7b977', 0.7), [side * 0.31, 0.5, 0])
        part(object, new THREE.BoxGeometry(0.4, 0.12, 0.03), new THREE.MeshBasicMaterial({ color: '#79f5dc' }), [0, 0.58, 0.47])
        const beacon=new THREE.MeshBasicMaterial({color:'#8bffe5'});object.userData.light=beacon
        for(const side of [-1,1])part(object,new THREE.BoxGeometry(.12,.10,.05),beacon,[side*.44,.84,.46]);
        object.scale.set(obstacle.radius*2*X/1.05,1,obstacle.radius*2/.96)
        this.crates.set(obstacle.id, object); this.world.add(object)
      }
      (object.userData.light as THREE.MeshBasicMaterial).color.set(obstacle.hitFlash>0?'#ffffff':obstacle.hp < obstacle.maxHp*.5?'#ffb35f':'#8bffe5')
      object.visible = obstacle.alive && obstacle.z - p.z < 85 && obstacle.z - p.z > -2
      object.position.set(obstacle.x * X, 0, -(obstacle.z - p.z))
    }
    for (const pickup of state.pickups) {
      let object = this.pickups.get(pickup.id)
      if (!object) { object = createPickup(pickup.type); this.pickups.set(pickup.id, object); this.world.add(object) }
      if (object.userData.negative !== pickup.negative) {
        object.userData.negative = pickup.negative
        object.traverse(child => {
          if (child instanceof THREE.Mesh && child.material instanceof THREE.MeshStandardMaterial && child.material.emissiveIntensity > 1) {
            child.material.color.set(pickup.negative ? '#ffa28b' : '#a3fff1')
            child.material.emissive.set(pickup.negative ? '#ec564c' : '#21bfae')
          }
        })
      }
      object.visible = !pickup.collected && pickup.z - p.z < 80 && pickup.z - p.z > -2
      object.position.set(pickup.x * X, 0.8 + Math.sin(time * 2.2 + pickup.id) * 0.12, -(pickup.z - p.z)); object.rotation.y = time * 0.7
    }
    const bullets = state.bullets.filter(b => b.alive && b.z - p.z < 105 && b.z - p.z > -4).slice(0, 1500)
    const trailLength=(w:string)=>w==='pistol'?.96:w==='shotgun'?1.3:w==='gatling'?1.52:w==='tech'?1.62:1.3
    bullets.forEach((b, i) => { this.dummy.position.set(b.x * X, 1.02, -(b.z - p.z)); this.dummy.scale.set(b.weapon==='pistol'?.40:.49,trailLength(b.weapon??'pistol'),1);this.dummy.rotation.set(0,0,Math.atan2(b.vx*X,b.vz));this.dummy.updateMatrix();this.bulletMesh.setMatrixAt(i,this.dummy.matrix);this.bulletMesh.setColorAt(i,this.tracer[b.weapon ?? 'pistol'] ?? this.tracer.pistol) })
    if(this.bulletMesh.instanceColor)this.bulletMesh.instanceColor.needsUpdate=true
    this.bulletMesh.count = bullets.length; this.bulletMesh.instanceMatrix.needsUpdate = true
    this.updateSpriteVfx(delta,p)
    this.beam.visible = p.weapon === 'tech' && engine.mode === 'playing'
    if (this.beam.visible) { const b = techBeam(p); this.beam.position.set(b.x * X, 1.05, -(b.z - p.z + b.range / 2)); this.beam.scale.set(b.halfWidth * 2 * X, 0.3, b.range) }
    this.updateEffects(delta)
    this.renderer.render(this.world, this.camera)
    this.renderer.domElement.dataset.drawCalls = String(this.renderer.info.render.calls)
    return labels
  }
  private createGate() {
    const gate = new THREE.Group(), steel = material('#1d5058', 0.65, 0.3), trim = material('#ddb87a', 0.7, 0.3)
    for (const side of [-1, 1]) {
      part(gate, new THREE.BoxGeometry(0.12, 2.8, 0.2), steel, [side * 1.28, 1.4, 0])
      part(gate, new THREE.BoxGeometry(0.32, 0.25, 0.5), trim, [side * 1.28, 0.12, 0])
    }
    part(gate, new RoundedBoxGeometry(2.78, 0.5, 0.26, 2, 0.08), steel, [0, 2.8, 0])
    const screen = part(gate, new THREE.PlaneGeometry(2.4, 2.5), new THREE.MeshBasicMaterial({ color: '#f49a7e', transparent: true, opacity: 0.11, side: THREE.DoubleSide, depthWrite: false }), [0, 1.4, 0]); screen.name = 'screen'
    part(gate, new THREE.BoxGeometry(2.4, 0.035, 0.03), new THREE.MeshBasicMaterial({ color: '#c0ffec' }), [0, 2.56, 0.16])
    return gate
  }
  private updateEffects(delta: number) {
    const positions=this.particles.geometry.getAttribute('position') as THREE.BufferAttribute,colors=this.particles.geometry.getAttribute('color') as THREE.BufferAttribute
    for(let i=this.effects.length-1;i>=0;i--){const e=this.effects[i]!;e.life-=delta;if(e.life<=0)this.effects.splice(i,1);else{e.position.addScaledVector(e.velocity,delta);e.velocity.y-=delta*8}}
    let spark=0
    this.effects.forEach(e=>{if(e.type!=='impact'||spark>=420)return;const i=spark++,f=e.life/e.duration;positions.setXYZ(i,e.position.x,e.position.y,e.position.z);colors.setXYZ(i,e.color.r*f,e.color.g*f,e.color.b*f)})
    positions.needsUpdate=true;colors.needsUpdate=true;this.particles.geometry.setDrawRange(0,spark)
    const life=Math.max(0,(this.wake.userData.life??0)-delta*1.4);this.wake.userData.life=life;this.wake.scale.setScalar(1+(1-life)*22);(this.wake.material as THREE.MeshBasicMaterial).opacity=life*.8
  }
  private updateSpriteVfx(delta:number,p:GugaEngine['state']['player']) {
    const lists:Effect[][]=[[],[],[],[]],index:Record<VfxName,number>={muzzle:0,tracer:1,impact:2,'rate-pulse':3}
    for(const e of this.effects)lists[index[e.type]].push(e)
    for(const group of [0,2,3]){
      const mesh=this.spriteEffects[group]!,items=lists[group]!,cap=260;let i=0
      for(const e of items){if(i>=cap)break;const age=1-e.life/e.duration,fade=e.type==='muzzle'?Math.max(.025,1-age)**.75:Math.max(.035,Math.sin(Math.PI*Math.min(.99,age))**.6),scale=e.type==='muzzle'?e.size*(1+age*.18):group===3?e.size*(.42+age*1.4):e.size*(.58+age*.66)
        this.dummy.position.copy(e.position);this.dummy.rotation.set(0,0,e.rotation+e.spin*age);const squash=e.type==='muzzle'?1.22:e.type==='tracer'?2.8:1;this.dummy.scale.set(scale*fade*squash,scale*fade,1);this.dummy.updateMatrix();mesh.setMatrixAt(i,this.dummy.matrix);mesh.setColorAt(i,e.color);i++}
      mesh.count=i;mesh.instanceMatrix.needsUpdate=true;if(mesh.instanceColor)mesh.instanceColor.needsUpdate=true
    }
    this.effects.length=Math.min(this.effects.length,400)
    if(this.ratePulse>0){const mesh=this.spriteEffects[3]!;this.dummy.position.set(p.x*X,1.22,-1.05);this.dummy.rotation.set(0,0,0);this.dummy.scale.set((3.8+p.crewCount*.29)*(1.12-this.ratePulse*.14),(2.65+p.crewCount*.13)*(1.12-this.ratePulse*.14),1);this.dummy.updateMatrix();const at=mesh.count;mesh.setMatrixAt(at,this.dummy.matrix);mesh.setColorAt(at,new THREE.Color('#8bfff0'));mesh.count=at+1;mesh.instanceMatrix.needsUpdate=true;if(mesh.instanceColor)mesh.instanceColor.needsUpdate=true}
  }
  private clearStageObjects() {
    for (const objects of [this.gates, this.crates, this.pickups]) {
      for (const object of objects.values()) { this.world.remove(object); this.disposeObject(object, new Set(), new Set(), new Set(), true) }
      objects.clear()
    }
  }
  private disposeObject(object: THREE.Object3D, geometries = new Set<THREE.BufferGeometry>(), materials = new Set<THREE.Material>(), textures = new Set<THREE.Texture>(), keepShared = false) {
    object.traverse(child => {
      if (child instanceof THREE.Mesh || child instanceof THREE.Points) {
        if(child instanceof THREE.InstancedMesh)child.dispose()
        if (!keepShared || !sharedModelGeometries.has(child.geometry)) geometries.add(child.geometry)
        for (const mat of Array.isArray(child.material) ? child.material : [child.material]) {
          materials.add(mat)
          for (const value of Object.values(mat)) if (value instanceof THREE.Texture) textures.add(value)
        }
      }
    })
    geometries.forEach(g => g.dispose()); materials.forEach(m => m.dispose()); textures.forEach(t => t.dispose())
  }
  dispose() {
    if (this.disposed) return
    this.disposed = true
    const geometries = new Set<THREE.BufferGeometry>(), materials = new Set<THREE.Material>(), textures = new Set<THREE.Texture>()
    this.disposeObject(this.world, geometries, materials, textures)
    for(const texture of this.vfxTextures.values())texture.dispose()
    for (const object of this.imported) this.disposeObject(object, geometries, materials, textures)
    this.environment?.dispose(); this.renderer.renderLists.dispose(); this.renderer.dispose(); this.renderer.forceContextLoss()
    this.world.clear(); this.effects.length = 0
  }
}
