import * as THREE from 'three'
import { FIRST_PLOT_Z, PLOT_SPACING } from './worldLayout'
import type { SnowCover } from './snowCover'
import type { CanopyTint } from './canopyTint'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'

// Original botanical geometry: curved tapered branches support irregular clusters
// of individual folded leaves. Shared instance geometry keeps the grove inexpensive.
export function createFarmTrees(parent: THREE.Object3D, tint: CanopyTint, snowCover: SnowCover) {
  const geometries: THREE.BufferGeometry[] = [], textures: THREE.Texture[] = []
  const materials: THREE.Material[] = [], groups: THREE.Group[] = []
  const time = { value: 0 }, windStrength = { value: .2 }
  function random(seed: number) {
    let n = seed >>> 0
    return () => { n = (Math.imul(n, 1664525) + 1013904223) >>> 0; return n / 4294967296 }
  }
  const rng = random(8173)
  const barkCanvas = document.createElement('canvas'); barkCanvas.width = 128; barkCanvas.height = 256
  const ctx = barkCanvas.getContext('2d')!
  ctx.fillStyle = '#8b765b'; ctx.fillRect(0, 0, 128, 256)
  for (let i = 0; i < 155; i++) {
    const x = rng() * 128, y = rng() * 256
    ctx.strokeStyle = i % 3 ? '#4b493a66' : '#d6bc8a77'; ctx.lineWidth = .4 + rng() * 1.8
    ctx.beginPath(); ctx.moveTo(x, y); ctx.bezierCurveTo(x + 3, y + 10, x - 4, y + 23, x + rng() * 5, y + 18 + rng() * 58); ctx.stroke()
  }
  const barkMap = new THREE.CanvasTexture(barkCanvas); barkMap.colorSpace = THREE.SRGBColorSpace
  barkMap.wrapS = barkMap.wrapT = THREE.RepeatWrapping; barkMap.repeat.set(3, 2); textures.push(barkMap)
  const bark = new THREE.MeshStandardMaterial({ color: '#c6b18c', map: barkMap, roughness: 1, bumpMap: barkMap, bumpScale: .045 })
  const birchCanvas = document.createElement('canvas'); birchCanvas.width = 128; birchCanvas.height = 256
  const bc = birchCanvas.getContext('2d')!
  bc.fillStyle = '#dcd6bf'; bc.fillRect(0, 0, 128, 256)
  for (let i = 0; i < 78; i++) {
    const y = rng() * 256, x = rng() * 128, width = 3 + rng() * 22
    bc.fillStyle = i % 3 ? '#817c6666' : '#494b3bcc'
    bc.fillRect(x, y, width, .8 + rng() * 2.8)
    bc.fillStyle = '#fbf6dc88'; bc.fillRect(x, y + 3, width * .7, 1)
  }
  const birchMap = new THREE.CanvasTexture(birchCanvas); birchMap.colorSpace = THREE.SRGBColorSpace
  birchMap.wrapS = birchMap.wrapT = THREE.RepeatWrapping; birchMap.repeat.set(2, 2); textures.push(birchMap)
  const paleBark = new THREE.MeshStandardMaterial({ color: '#ffffff', map: birchMap, roughness: .95, bumpMap: birchMap, bumpScale: .015 })
  materials.push(bark, paleBark)
  // A raised midrib and six bent sides produce real variation in leaf normals.
  const leaf = new THREE.BufferGeometry()
  leaf.setAttribute('position', new THREE.Float32BufferAttribute([
    0, 0, 0, -.22, .25, -.025, -.31, .53, -.065, -.17, .81, -.09,
    0, 1, -.13, .17, .81, -.09, .31, .53, -.065, .22, .25, -.025,
    0, .3, .07, 0, .65, .055,
  ], 3))
  leaf.setIndex([0, 1, 8, 1, 2, 8, 2, 9, 8, 2, 3, 9, 3, 4, 9, 4, 5, 9, 5, 6, 9, 6, 8, 9, 6, 7, 8, 7, 0, 8])
  leaf.setAttribute('uv', new THREE.Float32BufferAttribute([.5, 0, .14, .25, 0, .53, .23, .81, .5, 1, .77, .81, 1, .53, .86, .25, .5, .3, .5, .65], 2))
  leaf.computeVertexNormals(); geometries.push(leaf)
  const leafCanvas = document.createElement('canvas'); leafCanvas.width = 64; leafCanvas.height = 128
  const lc = leafCanvas.getContext('2d')!
  const gradient = lc.createLinearGradient(0, 0, 64, 100); gradient.addColorStop(0, '#a2b482'); gradient.addColorStop(.5, '#e2e4b0'); gradient.addColorStop(1, '#b1c482')
  lc.fillStyle = gradient; lc.fillRect(0, 0, 64, 128)
  lc.strokeStyle = '#f3edc4aa'; lc.lineWidth = 1.7; lc.beginPath(); lc.moveTo(32, 0); lc.lineTo(32, 128); lc.stroke()
  lc.lineWidth = .8; lc.strokeStyle = '#8c9e6980'
  for (let i = 0; i < 7; i++) for (const side of [-1, 1]) { lc.beginPath(); lc.moveTo(32, 15 + i * 15); lc.quadraticCurveTo(32 + side * 10, 24 + i * 15, 32 + side * 29, 32 + i * 15); lc.stroke() }
  const leafMap = new THREE.CanvasTexture(leafCanvas); leafMap.colorSpace = THREE.SRGBColorSpace; textures.push(leafMap)
  const leaves = new THREE.MeshStandardMaterial({ map: leafMap, color: '#ffffff', roughness: .86, side: THREE.DoubleSide, metalness: 0 })
  // The same displacement runs in the sunlight shadow pass, keeping shadows attached.
  function wind(material: THREE.Material) {
    material.onBeforeCompile = shader => {
      if (material === leaves) tint.apply(shader)
      shader.uniforms.farmTreeTime = time
      shader.uniforms.farmWindStrength = windStrength
      shader.vertexShader = `uniform float farmTreeTime; uniform float farmWindStrength;\n${shader.vertexShader}`.replace('#include <begin_vertex>', `
        #include <begin_vertex>
        float phase = instanceMatrix[3].x * 1.7 + instanceMatrix[3].z * 1.3;
        float tip = position.y * position.y;
        transformed.x += sin(farmTreeTime * 1.25 + phase) * (.025 + farmWindStrength * .2) * tip;
        transformed.z += cos(farmTreeTime * 1.8 + phase * 1.3) * (.012 + farmWindStrength * .08) * tip;
      `)
    }
    material.customProgramCacheKey = () => 'token-farm-leaf-wind-v2'
  }
  wind(leaves); snowCover.attach(leaves, 'canopy'); materials.push(leaves)
  const depth = new THREE.MeshDepthMaterial({ depthPacking: THREE.RGBADepthPacking, side: THREE.DoubleSide }); wind(depth); materials.push(depth)
  const fruitGeometry = new THREE.SphereGeometry(.125, 12, 10); geometries.push(fruitGeometry)
  const fruitMaterial = new THREE.MeshStandardMaterial({ color: '#df704e', roughness: .68 }); materials.push(fruitMaterial)
  const dummy = new THREE.Object3D(), color = new THREE.Color(), birchTint = new THREE.Color('#a0b96e')
  const palette = ['#4b7038', '#65833e', '#769647', '#87a554', '#9bad64', '#53753a']

  function tree(x: number, z: number, scale: number, seed: number, kind: 'oak' | 'apple' | 'birch') {
    const rand = random(seed), group = new THREE.Group(); parent.add(group); groups.push(group)
    group.name = `farm-tree-${kind}`; group.position.set(x, .22, z); group.scale.setScalar(scale)
    const height = kind === 'birch' ? 4.8 : kind === 'oak' ? 4.3 : 3.4
    const width = kind === 'birch' ? 1.15 : kind === 'oak' ? 1.85 : 1.4
    const woody: THREE.BufferGeometry[] = [], tips: THREE.Vector3[] = []
    function branch(from: THREE.Vector3, to: THREE.Vector3, radius: number, endRadius: number, bend: number) {
      const direction = to.clone().sub(from), side = new THREE.Vector3(-direction.z, .2, direction.x).normalize()
      const curve = new THREE.CatmullRomCurve3([from, from.clone().lerp(to, .3).addScaledVector(side, bend), from.clone().lerp(to, .7).addScaledVector(side, bend * .6), to])
      const geometry = new THREE.TubeGeometry(curve, 6, 1, radius > .1 ? 8 : 5, false)
      // TubeGeometry has constant radius; taper its ring vertices around the curve.
      const positions = geometry.getAttribute('position'), radial = radius > .1 ? 8 : 5
      for (let ring = 0; ring <= 6; ring++) {
        const center = curve.getPointAt(ring / 6), r = THREE.MathUtils.lerp(radius, endRadius, ring / 6)
        for (let k = 0; k <= radial; k++) {
          const index = ring * (radial + 1) + k
          positions.setXYZ(index, center.x + (positions.getX(index) - center.x) * r, center.y + (positions.getY(index) - center.y) * r, center.z + (positions.getZ(index) - center.z) * r)
        }
      }
      geometry.computeVertexNormals(); woody.push(geometry)
    }
    const trunkTop = new THREE.Vector3(.18 * (rand() - .5), height * .75, .18)
    branch(new THREE.Vector3(0, 0, 0), trunkTop, .22, .055, .12)
    if (kind === 'birch') {
      const fork = new THREE.Vector3(-.52, height * .90, .31)
      branch(new THREE.Vector3(.04, .63, .02), fork, .124, .027, .19)
      for (let i = 0; i < 6; i++) {
        const t = i / 6, end = fork.clone().add(new THREE.Vector3(-.85 + t*.7, -.65 + t*1.12, Math.sin(i*2.4)*.58))
        branch(fork.clone().multiplyScalar(.63+t*.29), end, .042, .007, .09); tips.push(end)
      }
    }
    // Broad root flares bind the tree to the ground instead of ending in a cylinder.
    for (let i = 0; i < 5; i++) { const a = i * 2.4; branch(new THREE.Vector3(0, .38, 0), new THREE.Vector3(Math.sin(a) * .52, .025, Math.cos(a) * .52), .1, .015, .03) }
    for (let i = 0; i < 13; i++) {
      const a = i * 2.399 + rand() * .35, t = i / 13
      const from = new THREE.Vector3(trunkTop.x * (.45 + t * .45), height * (.32 + t * .34), trunkTop.z * t)
      const reach = width * (.65 + rand() * .35) * (1 - t * .42)
      const to = new THREE.Vector3(Math.sin(a) * reach, height * (.57 + t * .35) + (rand() - .5) * .2, Math.cos(a) * reach)
      branch(from, to, .075 - t * .032, .016, .1)
      for (let j = 0; j < 3; j++) {
        const az = a + (j - 1) * .7, origin = from.clone().lerp(to, .5 + j * .17)
        const end = to.clone().add(new THREE.Vector3(Math.sin(az) * .42, .15 + rand() * .35, Math.cos(az) * .42))
        branch(origin, end, .025, .004, .035); tips.push(end)
      }
    }
    tips.push(new THREE.Vector3(trunkTop.x, height, trunkTop.z))
    const perTip = kind === 'birch' ? 27 : 34
    const foliage = new THREE.InstancedMesh(leaf, leaves, tips.length * perTip)
    foliage.castShadow = true; foliage.receiveShadow = true; foliage.customDepthMaterial = depth
    let index = 0
    for (const tip of tips) for (let i = 0; i < perTip; i++) {
      const azimuth = rand() * Math.PI * 2, cos = rand() * 2 - 1, sin = Math.sqrt(1 - cos * cos)
      const spread = .28 + Math.pow(rand(), .45) * .36
      dummy.position.copy(tip).add(new THREE.Vector3(Math.cos(azimuth) * sin * spread, cos * spread * .78, Math.sin(azimuth) * sin * spread))
      dummy.rotation.set((rand() - .5) * 1.7, rand() * Math.PI * 2, (rand() - .5) * 2.2)
      const size = (kind === 'oak' ? .35 : .27) + rand() * .17
      dummy.scale.set(size * (kind === 'birch' ? .85 : 1), size, size)
      dummy.updateMatrix(); foliage.setMatrixAt(index, dummy.matrix)
      color.set(palette[Math.floor(rand() * palette.length)]!); if (kind === 'birch') color.lerp(birchTint, .3); color.multiplyScalar(.84 + rand() * .15 + .21 * (tip.y / height) + .08 * cos); foliage.setColorAt(index++, color)
    }
    foliage.instanceMatrix.needsUpdate = true; foliage.computeBoundingSphere(); group.add(foliage)
    const merged = mergeGeometries(woody, false); woody.forEach(g => g.dispose())
    if (merged) { geometries.push(merged); const trunk = new THREE.Mesh(merged, kind === 'birch' ? paleBark : bark); trunk.castShadow = true; trunk.receiveShadow = true; group.add(trunk) }
    if (kind === 'apple') {
      const apples = new THREE.InstancedMesh(fruitGeometry, fruitMaterial, 17)
      for (let i = 0; i < 17; i++) { dummy.position.copy(tips[i * 2]!).add(new THREE.Vector3(0, -.22, .1)); dummy.rotation.set(0, 0, 0); dummy.scale.setScalar(.8 + rand() * .3); dummy.updateMatrix(); apples.setMatrixAt(i, dummy.matrix) }
      apples.castShadow = true; apples.computeBoundingSphere(); group.add(apples)
    }
  }
  tree(-12, -9.8, 1.05, 312, 'oak'); tree(12.2, -9.8, 1.06, 926, 'birch')
  tree(15.2, 4.7, .78, 227, 'apple'); tree(-15.2, 4.7, .82, 191, 'oak')
  tree(-15.2, 12.7, .78, 467, 'apple'); tree(15.2, 12.7, .8, 834, 'birch')
  const border = groups.slice(2)
  const rows = new Set<number>()
  return {
    samples: {oak: groups[0]!, birch: groups[1]!, apple: groups[2]!},
    setBounds(maxZ:number,minX=-16.3,maxX=16.3) {
      for (let row=2; row<20; row+=2) {
        const z=FIRST_PLOT_Z+row*PLOT_SPACING.z
        if (z >= maxZ-1 || Math.abs(z-4.7)<2.5 || Math.abs(z-12.7)<2.5 || rows.has(row)) continue
        rows.add(row)
        for (const side of [-1,1]) {
          const copy=groups[side < 0 ? 3 : 2]!.clone(true)
          copy.rotation.y=row*.73; copy.position.set(side*15.2,.22,z)
          parent.add(copy); groups.push(copy); border.push(copy)
        }
      }
      for(const group of border){group.position.x=group.position.x<0?minX+1.1:maxX-1.1; group.visible=group.position.z<maxZ-.3}
    },
    update(elapsed: number, reducedMotion: boolean, wind = .2) { time.value = reducedMotion ? 0 : elapsed; windStrength.value = reducedMotion ? 0 : wind },
    dispose() {
      groups.forEach(g => { g.traverse(o => { if (o instanceof THREE.InstancedMesh) o.dispose() }); g.removeFromParent() })
      geometries.forEach(g => g.dispose()); materials.forEach(m => m.dispose()); textures.forEach(t => t.dispose())
    },
  }
}
