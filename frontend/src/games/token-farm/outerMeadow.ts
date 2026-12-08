import * as THREE from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import type { SnowCover } from './snowCover'
import type { CanopyTint } from './canopyTint'
import { MEADOW_GRADE } from './worldLayout'

type Parcel = { minX: number; maxX: number; minZ: number; maxZ: number }
const REACH = 72
function random(x: number, z: number) {
  let s = (Math.imul(x, 73856093) ^ Math.imul(z, 19349663) ^ 0x3ce271) >>> 0
  return () => (s = (Math.imul(s, 1664525) + 1013904223) >>> 0) / 4294967296
}

// Each motif is one batch, not a group of draw calls per tree/flower. Vertex paint on
// the crowns keeps the little sunlit tips and dark undersides visible at farm scale.
function meadowMotif(kind: 'branches' | 'leaves' | 'herbs' | 'flowers') {
  const parts: THREE.BufferGeometry[] = [],
    pose = new THREE.Object3D(),
    color = new THREE.Color()
  const ball = new THREE.IcosahedronGeometry(1, 0),
    crown = new THREE.IcosahedronGeometry(1, 1)
  const stick = new THREE.CylinderGeometry(0.68, 1, 1, 6)
  function add(
    source: THREE.BufferGeometry,
    paint: string,
    x: number,
    y: number,
    z: number,
    w: number,
    h: number,
    d: number,
    lean = 0
  ) {
    const g = source.index ? source.toNonIndexed() : source.clone()
    const p = g.getAttribute('position'),
      rgb = new Float32Array(p.count * 3)
    color.set(paint)
    for (let i = 0; i < p.count; i++) {
      const value = 0.84 + 0.2 * p.getY(i)
      if (source === crown) {
        const radius = 1 + 0.13 * Math.sin(3.2 * p.getX(i) + p.getY(i)) * Math.cos(p.getZ(i) * 4.1)
        p.setXYZ(i, p.getX(i) * radius, p.getY(i) * radius, p.getZ(i) * radius)
      }
      rgb.set([color.r * value, color.g * value, color.b * value], i * 3)
    }
    g.setAttribute('color', new THREE.BufferAttribute(rgb, 3))
    pose.position.set(x, y, z)
    pose.scale.set(w, h, d)
    pose.rotation.set(0, x * 2, lean)
    pose.updateMatrix()
    g.applyMatrix4(pose.matrix)
    parts.push(g)
  }
  if (kind === 'branches') {
    add(stick, '#856b4f', 0, 0.84, 0, 0.16, 1.68, 0.16, 0.06)
    add(stick, '#927955', -0.27, 1.45, 0.03, 0.085, 0.94, 0.085, 0.56)
    add(stick, '#8e7657', 0.26, 1.56, 0.03, 0.09, 0.94, 0.09, -0.52)
  } else if (kind === 'leaves') {
    add(crown, '#647f48', -0.51, 1.91, 0.09, 0.84, 0.78, 0.75)
    add(crown, '#7e9957', 0.5, 2.17, 0.07, 0.86, 0.81, 0.85)
    add(crown, '#91a966', -0.12, 2.59, -0.12, 0.94, 0.91, 0.83)
    add(crown, '#8da55d', -0.38, 2.33, 0.5, 0.57, 0.54, 0.57)
  } else {
    const rng = random(71, 19),
      pos: number[] = [],
      rgb: number[] = []
    const triangle = (p: number[], hex: string) => {
      pos.push(...p)
      color.set(hex)
      for (let k = 0; k < 3; k++) rgb.push(color.r, color.g, color.b)
    }
    for (let i = 0; i < 16; i++) {
      const a = rng() * Math.PI * 2,
        r = Math.sqrt(rng()) * 0.86,
        x = Math.cos(a) * r,
        z = Math.sin(a) * r,
        h = 0.14 + rng() * 0.26
      if (kind === 'herbs') {
        const dx = 0.055 * Math.cos(a),
          dz = 0.055 * Math.sin(a)
        triangle(
          [x - dx, 0, z - dz, x + dx, 0, z + dz, x - dz * 2, h, z + dx * 2],
          i % 3 ? '#819853' : '#9aab66'
        )
      } else if (i % 2 === 0) {
        for (let k = 0; k < 5; k++) {
          const u = Math.cos(k * 1.257 + a),
            v = Math.sin(k * 1.257 + a),
            tipX = x + 0.092 * u,
            tipZ = z + 0.092 * v
          triangle(
            [
              x,
              h,
              z,
              tipX - 0.035 * v,
              h + 0.021,
              tipZ + 0.035 * u,
              tipX + 0.035 * v,
              h + 0.021,
              tipZ - 0.035 * u
            ],
            i % 4 ? '#faf2cb' : '#eed28b'
          )
        }
        triangle(
          [x - 0.027, h + 0.013, z + 0.02, x + 0.028, h + 0.013, z + 0.019, x, h + 0.017, z - 0.035],
          '#daac55'
        )
      }
    }
    const shape = new THREE.BufferGeometry()
    shape.setAttribute('position', new THREE.Float32BufferAttribute(pos, 3))
    shape.setAttribute('color', new THREE.Float32BufferAttribute(rgb, 3))
    shape.computeVertexNormals()
    parts.push(shape)
  }
  const merged = mergeGeometries(parts, false)!
  for (const g of [...parts, ball, crown, stick]) g.dispose()
  return merged
}

/** Decorative world, separate from both the saved village and the list of pickable objects. */
export function createOuterMeadow(
  parent: THREE.Object3D,
  turf: THREE.MeshStandardMaterial,
  tint: CanopyTint,
  snow: SnowCover
) {
  const root = new THREE.Group()
  root.name = 'outer-meadow'
  parent.add(root)
  // Painted grass at a fixed world scale, even when the estate grows. Broad changes
  // in tone break up the repeat without another texture fetch or per-pixel noise.
  const axes = [
    -1200,
    -650,
    -360,
    -220,
    ...Array.from({ length: 81 }, (_, i) => (i - 40) * 4),
    220,
    360,
    650,
    1200
  ]
  const positions: number[] = [],
    uvs: number[] = [],
    colors: number[] = [],
    indices: number[] = []
  for (const [j, z] of axes.entries())
    for (const [i, x] of axes.entries()) {
      const warm =
        0.5 + 0.5 * Math.sin(x * 0.135 + Math.sin(z * 0.102) * 2.3) * Math.cos(z * 0.087 + x * 0.051)
      positions.push(x, MEADOW_GRADE, z)
      uvs.push((x + 0.7 * Math.sin(z * 0.13)) / 54, (z + 0.9 * Math.cos(x * 0.14)) / 52)
      colors.push(0.76 + 0.2 * warm, 0.87 + 0.075 * warm, 0.82 + 0.045 * warm)
      if (i && j) {
        const n = j * axes.length + i
        indices.push(n - axes.length - 1, n - 1, n, n - axes.length - 1, n, n - axes.length)
      }
    }
  const groundGeometry = new THREE.BufferGeometry()
  groundGeometry.setAttribute('position', new THREE.Float32BufferAttribute(positions, 3))
  groundGeometry.setAttribute('uv', new THREE.Float32BufferAttribute(uvs, 2))
  groundGeometry.setAttribute('color', new THREE.Float32BufferAttribute(colors, 3))
  groundGeometry.setIndex(indices)
  groundGeometry.computeVertexNormals()
  const groundMat = new THREE.MeshStandardMaterial({ map: turf.map, vertexColors: true, roughness: 1 })
  snow.attach(groundMat, 'meadow')
  const ground = new THREE.Mesh(groundGeometry, groundMat)
  ground.name = 'surrounding-grass'
  ground.receiveShadow = true
  root.add(ground)
  const foliage = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 1 })
  foliage.onBeforeCompile = (s) => tint.apply(s)
  foliage.customProgramCacheKey = () => 'outer-foliage-v1'
  const bark = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 1 })
  const herb = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 1, side: THREE.DoubleSide })
  const flower = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 1, side: THREE.DoubleSide })
  snow.attach(foliage, 'canopy')
  snow.attach(bark, 'timber')
  snow.attach(herb, 'meadow')
  // Ambient shade anchors distant trees beyond the farm's directional shadow map.
  const shadeGeometry = new THREE.CircleGeometry(1.45, 14).rotateX(-Math.PI / 2)
  const shadeColors = new Float32Array(shadeGeometry.getAttribute('position').count * 4).fill(1)
  for (let i = 3; i < shadeColors.length; i += 4) shadeColors[i] = i === 3 ? 0.38 : 0
  shadeGeometry.setAttribute('color', new THREE.BufferAttribute(shadeColors, 4))
  const shade = new THREE.MeshBasicMaterial({
    color: '#465337',
    transparent: true,
    depthWrite: false,
    vertexColors: true
  })
  const motifs = {
    shade: shadeGeometry,
    branches: meadowMotif('branches'),
    leaves: meadowMotif('leaves'),
    herbs: meadowMotif('herbs'),
    flowers: meadowMotif('flowers')
  }
  let batches: THREE.InstancedMesh[] = []
  let flowers: THREE.InstancedMesh | undefined,
    winter = false,
    signature = ''
  const pose = new THREE.Object3D()
  function matrix(x: number, z: number, s: number, angle: number, squash = 1) {
    pose.position.set(x, MEADOW_GRADE, z)
    pose.rotation.y = angle
    pose.scale.set(s, s * squash, s)
    pose.updateMatrix()
    return pose.matrix.clone()
  }
  function clear() {
    for (const b of batches) {
      b.removeFromParent()
      b.dispose()
    }
    batches = []
    flowers = undefined
  }
  function batch(name: keyof typeof motifs, material: THREE.Material, sites: THREE.Matrix4[]) {
    const mesh = new THREE.InstancedMesh(motifs[name], material, sites.length)
    mesh.name = `meadow-${name}`
    sites.forEach((m, i) => mesh.setMatrixAt(i, m))
    mesh.instanceMatrix.needsUpdate = true
    mesh.receiveShadow = true
    mesh.castShadow = name === 'leaves'
    root.add(mesh)
    batches.push(mesh)
    return mesh
  }
  function update(b: Parcel) {
    const key = `${b.minX}:${b.minZ}:${b.maxX}:${b.maxZ}`
    if (key === signature) return
    clear()
    signature = key
    const trees: THREE.Matrix4[] = [],
      bushes: THREE.Matrix4[] = [],
      herbs: THREE.Matrix4[] = [],
      blossoms: THREE.Matrix4[] = []
    for (let j = Math.floor((b.minZ - REACH) / 11); j <= Math.ceil((b.maxZ + REACH) / 11); j++)
      for (let i = Math.floor((b.minX - REACH) / 11); i <= Math.ceil((b.maxX + REACH) / 11); i++) {
        const rng = random(i, j),
          x = (i + rng()) * 11,
          z = (j + rng()) * 11
        const margin = Math.hypot(Math.max(0, b.minX - x, x - b.maxX), Math.max(0, b.minZ - z, z - b.maxZ))
        if (margin < 3 || margin > REACH) continue
        if (margin > 7 && rng() < 0.39) {
          const s = 0.77 + rng() * 0.64
          trees.push(matrix(x, z, s, rng() * 6, 0.82 + rng() * 0.35))
        }
        if (rng() < 0.52) {
          const m = matrix(x + 1.25, z - 0.7, 0.43 + rng() * 0.22, rng() * 6, 0.52)
          m.elements[13] -= 0.27
          bushes.push(m)
        }
        for (let k = 0; k < 4; k++) {
          const m = matrix(x + (rng() - 0.5) * 3.2, z + (rng() - 0.5) * 3.2, 0.75 + rng() * 0.59, rng() * 6)
          herbs.push(m)
          if (rng() < 0.4) blossoms.push(m)
        }
      }
    const shadeSites = [...trees, ...bushes].map((site) => {
      const m = site.clone()
      m.elements[13] = MEADOW_GRADE + 0.009
      return m
    })
    batch('shade', shade, shadeSites)
    batch('branches', bark, trees)
    batch('leaves', foliage, [...trees, ...bushes])
    batch('herbs', herb, herbs)
    flowers = batch('flowers', flower, blossoms)
    flowers.visible = !winter
  }
  function season(color: string, isWinter: boolean) {
    groundMat.color.set(color)
    winter = isWinter
    if (flowers) flowers.visible = !winter
  }
  function dispose() {
    clear()
    root.removeFromParent()
    groundGeometry.dispose()
    Object.values(motifs).forEach((g) => g.dispose())
    ;[groundMat, foliage, bark, herb, flower, shade].forEach((m) => m.dispose())
  }
  return { update, season, dispose }
}
