import * as THREE from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import type { SnowCover } from './snowCover'

export const HIVE_SITE = { x: -10.6, z: -5.6, r: 0 }
type Site = typeof HIVE_SITE // rotation in quarter turns, like a placed village item
const ground = 0.215

// Quiet horizontal growth rings and an occasional knot, tinted by each board's vertex colour.
function cedarGrain() {
  const w = 128,
    h = 64,
    pixels = new Uint8Array(w * h * 4),
    tau = Math.PI * 2
  for (let y = 0; y < h; y++)
    for (let x = 0; x < w; x++) {
      const u = (x / w) * tau,
        v = (y / h) * tau
      const knot = Math.exp(-6 * (1 - Math.cos(u - 3.4)) - 11 * (1 - Math.cos(v - 2.2)))
      const ring = Math.sin(12 * v + 0.62 * Math.sin(u + v) + knot * 5 + 0.24 * Math.sin(3 * u))
      const n = Math.round(245 - 23 * Math.max(0, ring) ** 4 - 12 * knot + 3 * Math.sin(26 * v + Math.cos(u)))
      pixels.set([n, n, n, 255], (y * w + x) * 4)
    }
  const t = new THREE.DataTexture(pixels, w, h)
  t.wrapS = t.wrapT = THREE.RepeatWrapping
  t.generateMipmaps = true
  t.minFilter = THREE.LinearMipmapLinearFilter
  t.magFilter = THREE.LinearFilter
  t.colorSpace = THREE.SRGBColorSpace
  t.needsUpdate = true
  return t
}

/** A shared, locally authored one-cell prop. Moving bees are deliberately outside picking bounds. */
export function createFarmBeehive(snow: SnowCover) {
  const root = new THREE.Group(),
    swarm = new THREE.Group()
  root.name = 'flower-path-beehive'
  swarm.name = 'hive-foragers'
  const grain = cedarGrain()
  const wood = new THREE.MeshStandardMaterial({ vertexColors: true, map: grain, roughness: 0.83 })
  const roof = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.68 })
  const trim = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: 0.58 })
  snow.attach(wood, 'timber')
  snow.attach(roof, 'roof')
  const block = new THREE.BoxGeometry(),
    bevel = new RoundedBoxGeometry(1, 1, 1, 1, 0.06)
  const round = new THREE.SphereGeometry(1, 10, 6),
    hex = new THREE.CylinderGeometry(1, 1, 1, 6)
  const tile = new THREE.Shape()
    .moveTo(-0.5, -0.49)
    .lineTo(0.25, -0.49)
    .quadraticCurveTo(0.51, -0.48, 0.51, -0.24)
    .lineTo(0.51, 0.24)
    .quadraticCurveTo(0.51, 0.48, 0.25, 0.49)
    .lineTo(-0.5, 0.49)
    .closePath()
  const shingle = new THREE.ExtrudeGeometry(tile, {
    depth: 1,
    bevelEnabled: false,
    curveSegments: 2,
  }).rotateX(-Math.PI / 2)
  const triangle = new THREE.Shape().moveTo(-0.5, 0).lineTo(0, 1).lineTo(0.5, 0).closePath()
  const gable = new THREE.ExtrudeGeometry(triangle, { depth: 1, bevelEnabled: false }).translate(0, 0, -0.5)
  const dummy = new THREE.Object3D(),
    color = new THREE.Color(),
    baked: THREE.BufferGeometry[] = []
  type Batch = THREE.BufferGeometry[]
  const boards: Batch = [],
    shingles: Batch = [],
    details: Batch = [],
    insect: Batch = []
  function part(
    batch: Batch,
    shape: THREE.BufferGeometry,
    tint: string,
    x: number,
    y: number,
    z: number,
    w: number,
    h: number,
    d: number,
    rx = 0,
    ry = 0,
    rz = 0,
  ) {
    dummy.position.set(x, y, z)
    dummy.scale.set(w, h, d)
    dummy.rotation.set(rx, ry, rz, 'YXZ')
    dummy.updateMatrix()
    const g = (shape.index ? shape.toNonIndexed() : shape.clone()).applyMatrix4(dummy.matrix)
    const colours = new Float32Array(g.attributes.position!.count * 3)
    color.set(tint)
    for (let i = 0; i < colours.length; i += 3) color.toArray(colours, i)
    g.setAttribute('color', new THREE.BufferAttribute(colours, 3))
    batch.push(g)
  }
  function bake(batch: Batch) {
    const geometry = mergeGeometries(batch, false)!
    batch.forEach((g) => g.dispose())
    baked.push(geometry)
    return geometry
  }
  function finish(name: string, batch: Batch, material: THREE.Material) {
    const mesh = new THREE.Mesh(bake(batch), material)
    mesh.name = name
    mesh.castShadow = mesh.receiveShadow = true
    root.add(mesh)
  }
  // Feet, open entrance behind two reducers, and a slatted landing board projecting toward +Z.
  for (const x of [-0.41, 0.41])
    for (const z of [-0.31, 0.31]) part(boards, bevel, '#795442', x, 0.15, z, 0.15, 0.3, 0.15)
  part(boards, bevel, '#835a41', 0, 0.3, 0, 1.16, 0.13, 0.95)
  part(details, block, '#392c27', 0, 0.414, 0.28, 0.85, 0.15, 0.15)
  for (const side of [-1, 1]) part(boards, bevel, '#ca9258', side * 0.405, 0.416, 0, 0.22, 0.13, 0.86)
  for (let i = 0; i < 5; i++)
    part(boards, bevel, i % 2 ? '#ca945a' : '#d5a368', (i - 2) * 0.167, 0.355, 0.6, 0.166, 0.068, 0.46, 0.075)
  for (const x of [-0.29, 0.29]) part(boards, block, '#966844', x, 0.29, 0.55, 0.08, 0.1, 0.37, 0.14)
  // Stackable honey supers, alternating finger joints and shadowed lifting grips on both sides.
  const stains = ['#bf834a', '#db9e5b', '#e2b16c']
  for (let row = 0; row < 3; row++) {
    const y = 0.595 + row * 0.267
    if (row === 0) {
      // A recessed dark mouth between real side cheeks; do not hide it behind the first board.
      part(boards, bevel, stains[row]!, 0, y + 0.041, 0, 1.06, 0.176, 0.87)
      part(details, block, '#392d25', 0, y - 0.093, 0.281, 0.6, 0.096, 0.21)
      for (const side of [-1, 1])
        part(boards, bevel, stains[row]!, side * 0.405, y - 0.085, 0, 0.25, 0.104, 0.87)
    } else {
      part(boards, bevel, stains[row]!, 0, y, 0, 1.06, 0.258, 0.87)
      part(boards, bevel, '#95653e', 0, y - 0.127, 0, 1.077, 0.033, 0.888)
    }
    for (const side of [-1, 1]) {
      for (const end of [-1, 1])
        for (let j = 0; j < 2; j++)
          part(
            boards,
            block,
            '#b07947',
            side * 0.484,
            y - 0.073 + j * 0.115,
            end * 0.435,
            0.092,
            0.044,
            0.018,
          )
      part(details, bevel, '#865b3a', side * 0.532, y + 0.035, 0, 0.018, 0.065, 0.32)
      part(boards, bevel, '#efc48a', side * 0.55, y + 0.071, 0, 0.055, 0.043, 0.36)
    }
  }
  // A small enameled honeycomb seal, riveted to the upper super, readable from the game camera.
  const badgeY = 1.075
  part(details, hex, '#b78141', 0, badgeY, 0.454, 0.167, 0.04, 0.167, Math.PI / 2)
  part(details, hex, '#395e57', 0, badgeY, 0.48, 0.142, 0.018, 0.142, Math.PI / 2)
  for (const [x, y] of [
    [-0.049, 0],
    [0.05, 0],
    [0, 0.079],
  ] as const) {
    part(details, hex, '#f3c165', x, badgeY + y - 0.021, 0.493, 0.051, 0.014, 0.051, Math.PI / 2)
    part(details, hex, '#a76d36', x, badgeY + y - 0.021, 0.502, 0.031, 0.008, 0.031, Math.PI / 2)
  }
  // Gabled rain cap, individually overlapping, staggered glazed shingles and a capped ridge.
  const eave = 1.28,
    pitch = 0.49,
    ridge = eave + 0.34
  part(boards, bevel, '#956b48', 0, eave, 0, 1.3, 0.107, 1.04)
  part(boards, gable, '#dcac72', 0, eave + 0.036, 0, 1.24, 0.318, 1.01)
  const glazes = ['#51877d', '#44776f', '#588f83', '#487e76', '#669486']
  for (const side of [-1, 1]) {
    const yaw = side > 0 ? 0 : Math.PI
    part(boards, bevel, '#9b724c', side * 0.338, ridge - 0.173, 0, 0.79, 0.085, 1.15, 0, yaw, -pitch)
    for (let row = 0; row < 3; row++) {
      const run = 0.14 + row * 0.236,
        seams = row % 2 ? [-0.58, -0.42, -0.14, 0.14, 0.42, 0.58] : [-0.58, -0.29, 0, 0.29, 0.58]
      for (let j = 1; j < seams.length; j++) {
        const lo = seams[j - 1]!,
          hi = seams[j]!
        part(
          shingles,
          shingle,
          glazes[(j * 3 + row + (side + 1)) % glazes.length]!,
          side * run,
          ridge - run * Math.tan(pitch) + 0.055 - row * 0.012,
          (lo + hi) / 2,
          0.335,
          0.046,
          hi - lo - 0.009,
          0,
          yaw,
          -pitch,
        )
      }
    }
  }
  part(shingles, bevel, '#39746e', 0, ridge + 0.067, 0, 0.14, 0.123, 1.22)
  // Lavender at one foot of the hive. Keep the landing strip open and the whole silhouette in one cell.
  for (let i = 0; i < 5; i++) {
    const x = -0.65 + (i % 2) * 0.08,
      z = 0.1 + i * 0.09,
      h = 0.28 + 0.11 * Math.sin(i * 2)
    part(details, block, '#637e53', x, h / 2, z, 0.018, h, 0.018, 0, 0, (i - 2) * 0.063)
    part(details, round, '#799561', x + 0.042, 0.13, z, 0.097, 0.029, 0.04, 0, 0, 0.5)
    for (let j = 0; j < 3; j++)
      part(
        details,
        round,
        j % 2 ? '#937da9' : '#ad95bc',
        x - (i - 2) * 0.01,
        h + j * 0.045,
        z,
        0.042 - j * 0.006,
        0.053,
        0.041 - j * 0.006,
      )
  }
  finish('cedar-supers-and-landing', boards, wood)
  finish('glazed-shingles', shingles, roof)
  // One striped bee mesh is shared by all foragers (wings are opaque pearl to avoid sorting artifacts).
  part(insect, round, '#e7a533', 0, 0, -0.025, 0.048, 0.044, 0.085)
  for (const z of [-0.066, -0.013]) part(insect, round, '#513c30', 0, 0, z, 0.048, 0.043, 0.018)
  part(insect, round, '#705039', 0, 0.009, 0.044, 0.047, 0.044, 0.047)
  part(insect, round, '#45392e', 0, 0.012, 0.082, 0.034, 0.033, 0.03)
  for (const side of [-1, 1])
    part(
      insect,
      round,
      '#e2ece2',
      side * 0.048,
      0.051,
      0.012,
      0.03,
      0.013,
      0.066,
      0,
      side * 0.68,
      side * 0.42,
    )
  const bee = bake(insect)
  // A stationary guard on the lip still identifies the hive in the catalogue and with motion reduced.
  dummy.position.set(0.23, 0.431, 0.729)
  dummy.rotation.set(0, -0.62, 0)
  dummy.scale.setScalar(1.13)
  dummy.updateMatrix()
  details.push(bee.clone().applyMatrix4(dummy.matrix))
  finish('honey-seal-and-lavender', details, trim)
  ;[block, bevel, round, hex, shingle, gable].forEach((g) => g.dispose())
  // Model origin is ground level, including in custom layouts and the catalogue.
  root.position.y = ground
  let sites: Array<Site & { sin: number; cos: number; angle: number }> = []
  let flight: THREE.InstancedMesh | undefined
  function setSites(placed: readonly Site[]) {
    sites = placed.map((s) => {
      const angle = (-s.r * Math.PI) / 2
      return { ...s, angle, sin: Math.sin(angle), cos: Math.cos(angle) }
    })
    const count = placed.length * 3
    if (flight && (count === 0 || count > flight.instanceMatrix.count)) {
      flight.removeFromParent()
      flight.dispose()
      flight = undefined
    }
    if (!count) return
    if (!flight) {
      flight = new THREE.InstancedMesh(bee, trim, count)
      flight.instanceMatrix.setUsage(THREE.DynamicDrawUsage)
      swarm.add(flight)
    }
    flight.count = count
    flight.visible = false
    // Conservative fixed bounds for every flight path, independent of the matrix update rate.
    const bounds = new THREE.Box3()
    for (const s of sites) bounds.expandByPoint(new THREE.Vector3(s.x, ground + 0.8, s.z))
    flight.boundingSphere = bounds.expandByScalar(1.4).getBoundingSphere(new THREE.Sphere())
  }
  function update(time: number, active: boolean) {
    if (!flight) return
    flight.visible = active
    if (!active) return
    dummy.scale.setScalar(1)
    sites.forEach((s, i) => {
      for (let j = 0; j < 3; j++) {
        const t = time * (1.44 + j * 0.16) + j * 2.1 + i * 0.83,
          sin = Math.sin(t),
          cos = Math.cos(t)
        const x = 0.55 * sin + 0.07 * Math.sin(2 * t + j),
          z = 0.53 + (0.49 * (1 - cos)) / 2 + 0.064 * Math.sin(2 * t)
        const y = 0.438 + (0.49 * (1 - cos)) / 2 + 0.037 * Math.sin(3 * t + j)
        dummy.position.set(s.x + s.cos * x + s.sin * z, ground + y, s.z - s.sin * x + s.cos * z)
        dummy.rotation.set(
          -0.17 * sin,
          s.angle +
            Math.atan2(0.55 * cos + 0.14 * Math.cos(2 * t + j), 0.245 * sin + 0.128 * Math.cos(2 * t)),
          0.14 * sin,
          'YXZ',
        )
        dummy.updateMatrix()
        flight!.setMatrixAt(i * 3 + j, dummy.matrix)
      }
    })
    flight.instanceMatrix.needsUpdate = true
  }
  return {
    root,
    swarm,
    setSites,
    update,
    dispose() {
      setSites([])
      swarm.removeFromParent()
      root.removeFromParent()
      baked.forEach((g) => g.dispose())
      ;[wood, roof, trim].forEach((m) => m.dispose())
      grain.dispose()
    },
  }
}
