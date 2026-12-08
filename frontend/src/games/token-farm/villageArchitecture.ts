import * as THREE from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import type { SnowCover } from './snowCover'

/** Permanent fittings are batched locally, so the mill sails and estate upgrades can move independently. */
export function furnishVillage(workshop: THREE.Group, mill: THREE.Group, gazebo: THREE.Group, snow: SnowCover) {
  const timber = new THREE.MeshStandardMaterial({ roughness: 0.9 })
  const tile = new THREE.MeshStandardMaterial({ roughness: 0.88 })
  const stone = new THREE.MeshStandardMaterial({ roughness: 0.97 })
  const glass = new THREE.MeshStandardMaterial({ roughness: 0.33, emissive: '#785236', emissiveIntensity: 0.15 })
  snow.attach(timber, 'timber')
  snow.attach(tile, 'roof')
  snow.attach(stone, 'path')
  const block = new RoundedBoxGeometry(1, 1, 1, 1, 0.05)
  const trim = new THREE.BoxGeometry(1, 1, 1)
  const unit = new THREE.Object3D()
  const draws = new Map<
    THREE.Group,
    Map<THREE.BufferGeometry, Map<THREE.Material, { matrix: THREE.Matrix4; color: THREE.Color }[]>>
  >()
  const batches: THREE.InstancedMesh[] = []
  function add(
    parent: THREE.Group,
    g: THREE.BufferGeometry,
    m: THREE.Material,
    color: string,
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
    if (!draws.has(parent)) draws.set(parent, new Map())
    const shapes = draws.get(parent)!
    if (!shapes.has(g)) shapes.set(g, new Map())
    const surfaces = shapes.get(g)!
    if (!surfaces.has(m)) surfaces.set(m, [])
    unit.position.set(x, y, z)
    unit.rotation.set(rx, ry, rz, 'YXZ')
    unit.scale.set(w, h, d)
    unit.updateMatrix()
    surfaces.get(m)!.push({ matrix: unit.matrix.clone(), color: new THREE.Color(color) })
  }
  const beams = ['#78513c', '#936747', '#a87d52'],
    tiles = ['#657e81', '#718987', '#85958f', '#62777b', '#788e8c'],
    bricks = ['#a88b72', '#b79d82', '#aa947e', '#c0ac8e']
  // Overlapping courses of sage slate, with staggered joints and a continuous ridge.
  for (const side of [-1, 1])
    for (let row = 0; row < 5; row++) {
      const x = 0.12 + row * 0.3,
        pitch = 0.41
      for (let k = 0; k < (row % 2 ? 8 : 7); k++) {
        const start = Math.max(-1.12, -1.12 + (k - (row % 2) * 0.5) * 0.32),
          end = Math.min(1.12, -1.12 + (k + 1 - (row % 2) * 0.5) * 0.32)
        add(
          workshop,
          block,
          tile,
          tiles[(k * 3 + row) % 5]!,
          side * x,
          2.318 - x * Math.tan(pitch) + row * 0.006,
          (start + end) / 2,
          0.39,
          0.075,
          end - start - 0.007,
          0,
          0,
          -side * pitch,
        )
      }
    }
  add(workshop, block, tile, '#51696e', 0, 2.33, 0, 0.19, 0.15, 2.35)
  // Cut a gable from planks to close the view through the front and back eaves.
  for (const side of [-1, 1])
    for (let n = -7; n <= 7; n++) {
      const x = n * 0.171,
        h = 0.61 - Math.abs(x) * 0.43
      add(workshop, trim, timber, n % 2 ? '#c8b28c' : '#dbc59f', x, 1.595 + h / 2, side * 0.94, 0.17, h, 0.09)
    }
  for (const z of [-0.98, 0.98]) {
    add(workshop, block, timber, beams[0]!, 0, 1.6, z, 2.69, 0.105, 0.11)
    for (const side of [-1, 1]) {
      add(workshop, block, timber, beams[1]!, side * 1.22, 0.85, z, 0.115, 1.7, 0.12)
      add(workshop, block, timber, beams[1]!, side * 0.64, 1.93, z, 1.46, 0.11, 0.12, 0, 0, -side * 0.41)
    }
  }
  // A side casement with deep sill, slim muntins and an open slatted shutter.
  add(workshop, block, timber, beams[0]!, 1.27, 0.99, -0.08, 0.09, 0.81, 0.91)
  add(workshop, trim, glass, '#72938e', 1.324, 1, -0.08, 0.025, 0.63, 0.73)
  add(workshop, trim, timber, '#d4b48a', 1.345, 0.99, -0.08, 0.04, 0.65, 0.046)
  add(workshop, trim, timber, '#d4b48a', 1.345, 0.99, -0.08, 0.04, 0.048, 0.73)
  add(workshop, block, timber, beams[1]!, 1.34, 0.57, -0.08, 0.29, 0.09, 1.04)
  for (const side of [-1, 1])
    for (let k = 0; k < 6; k++)
      add(
        workshop,
        trim,
        timber,
        k % 2 ? '#65837a' : '#78938a',
        1.313,
        0.7 + k * 0.109,
        -0.08 + side * 0.61,
        0.07,
        0.096,
        0.27,
      )
  for (let i = 0; i < 13; i++)
    add(workshop, block, timber, i % 3 ? '#68897d' : '#789387', (i - 6) * 0.19, 0.265, 1.756, 0.18, 0.41, 0.046)
  for (let row = 0; row < 6; row++)
    for (let k = 0; k < 2; k++)
      add(
        workshop,
        block,
        stone,
        bricks[(k + row) % 4]!,
        -0.8 + (k - 0.5) * 0.19,
        2.07 + row * 0.13,
        -0.48,
        0.187,
        0.125,
        0.345,
      )
  add(workshop, block, stone, '#886e5d', -0.8, 2.82, -0.48, 0.48, 0.13, 0.45)
  add(workshop, trim, timber, '#4e4940', -0.8, 2.894, -0.48, 0.27, 0.014, 0.24)

  // Radial masonry fits the existing tapered mill wall. Each course breaks the joints below.
  for (let row = 0; row < 5; row++)
    for (let i = 0; i < 20; i++) {
      const a = ((i + (row % 2) * 0.5) * Math.PI) / 10,
        y = 0.083 + row * 0.158,
        r = 0.958 - y * 0.12
      if (Math.abs(Math.atan2(Math.sin(a), Math.cos(a))) < 0.34) continue
      add(
        mill,
        block,
        stone,
        bricks[(i + row * 3) % 4]!,
        Math.sin(a) * r,
        y,
        Math.cos(a) * r,
        0.295,
        0.151,
        0.092,
        0,
        a,
      )
    }
  // Bell-shaped cap with individual chestnut shakes beneath a copper finial.
  const roofProfile = [
    [2.86, 1.09],
    [2.96, 1.13],
    [3.07, 1.01],
    [3.24, 0.87],
    [3.42, 0.78],
    [3.59, 0.64],
    [3.74, 0.47],
    [3.86, 0.29],
    [3.93, 0.09],
  ]
  const hood = new THREE.LatheGeometry(
    roofProfile.map(([y, r]) => new THREE.Vector2(r, y)),
    40,
  )
  add(mill, hood, tile, '#975c43', 0, 0, 0, 1, 1, 1)
  for (let j = 1; j < roofProfile.length - 1; j++) {
    const [y, r] = roofProfile[j]!,
      [top, rt] = roofProfile[j + 1]!,
      n = Math.ceil(r * 26),
      dy = top - y,
      dr = r - rt
    for (let k = 0; k < n; k++) {
      const a = ((k + j * 0.45) * Math.PI * 2) / n,
        radius = (r + rt) * 0.5 + 0.014
      add(
        mill,
        block,
        tile,
        ['#a96447', '#ad7251', '#a56a4e', '#bd8059'][(k + 2 * j) % 4]!,
        Math.sin(a) * radius,
        (y + top) * 0.5,
        Math.cos(a) * radius,
        (2.03 * Math.PI * r) / n,
        Math.hypot(dy, dr) * 1.11,
        0.055,
        -Math.atan2(dr, dy),
        a,
      )
    }
  }
  add(mill, trim, timber, '#615b47', 0, 4.04, 0, 0.042, 0.37, 0.042)
  add(mill, block, timber, '#759187', 0.027, 4.15, 0, 0.52, 0.046, 0.05)
  add(mill, block, timber, '#8eab98', -0.162, 4.2, 0, 0.15, 0.12, 0.045, 0, 0, -0.21)
  for (let i = -2; i <= 2; i++)
    add(mill, block, timber, beams[Math.abs(i) % 3]!, i * 0.087, 0.5, 0.966, 0.085, 0.98, 0.055)
  for (const y of [0.19, 0.8]) add(mill, block, timber, '#514e44', 0, y, 1.006, 0.45, 0.05, 0.035)
  for (const side of [-1, 1])
    for (let k = 0; k < 5; k++)
      add(mill, block, stone, bricks[k % 4]!, side * 0.306, 0.11 + k * 0.174, 0.94, 0.135, 0.17, 0.16)
  for (let k = 0; k < 9; k++) {
    const a = (Math.PI * (k + 0.5)) / 9
    add(
      mill,
      block,
      stone,
      bricks[k % 4]!,
      Math.cos(a) * 0.31,
      0.88 + Math.sin(a) * 0.25,
      0.935,
      0.14,
      0.115,
      0.17,
      0,
      0,
      a - Math.PI / 2,
    )
  }
  // Timber pavilion: open entry faces the path, with a slatted floor and a shaded bench.
  for (let i = 0; i < 12; i++)
    add(gazebo, block, timber, beams[i % 3]!, (i - 5.5) * 0.19, 0.222, 0, 0.184, 0.048, 1.99)
  for (const side of [-1, 1]) {
    for (const z of [-0.85, 0.85]) {
      add(gazebo, block, stone, bricks[1]!, side, 0.31, z, 0.245, 0.22, 0.24)
      add(gazebo, block, timber, beams[1]!, side, 1.93, z, 0.23, 0.15, 0.22)
      add(gazebo, block, timber, beams[2]!, side * 0.85, 1.77, z, 0.08, 0.53, 0.085, 0, 0, -side * 0.64)
    }
    add(gazebo, block, timber, beams[0]!, side, 1.0, 0, 0.115, 0.1, 1.76)
    add(gazebo, block, timber, beams[1]!, side, 0.43, 0, 0.074, 0.075, 1.76)
    for (let i = -3; i <= 3; i++) add(gazebo, trim, timber, '#d5be94', side, 0.71, i * 0.205, 0.055, 0.5, 0.052)
    add(gazebo, block, timber, beams[1]!, side * 0.62, 0.43, 0.6, 0.09, 0.38, 0.3)
  }
  add(gazebo, block, timber, beams[1]!, 0, 1.985, 0.87, 2.24, 0.13, 0.13)
  for (let i = 0; i < 16; i++) {
    const a = (i * Math.PI) / 8
    // Slender standing seams trace the existing conical roof down to its eaves.
    const base = new THREE.Vector3(Math.sin(a) * 1.89, 1.905, Math.cos(a) * 1.59)
    const top = new THREE.Vector3(0, 3.113, 0),
      d = top.clone().sub(base),
      mid = base.clone().lerp(top, 0.5)
    add(
      gazebo,
      trim,
      tile,
      '#8eaa96',
      mid.x,
      mid.y,
      mid.z,
      0.034,
      d.length(),
      0.033,
      -Math.atan2(Math.hypot(d.x, d.z), d.y),
      Math.atan2(base.x, base.z),
    )
  }
  for (const [parent, shapes] of draws)
    for (const [g, surfaces] of shapes)
      for (const [m, items] of surfaces) {
        const batch = new THREE.InstancedMesh(g, m, items.length)
        items.forEach((item, i) => {
          batch.setMatrixAt(i, item.matrix)
          batch.setColorAt(i, item.color)
        })
        batch.castShadow = batch.receiveShadow = true
        parent.add(batch)
        batches.push(batch)
      }
  return {
    dispose() {
      batches.forEach((b) => {
        b.removeFromParent()
        b.dispose()
      })
      ;[block, trim, hood].forEach((g) => g.dispose())
      ;[timber, tile, stone, glass].forEach((m) => m.dispose())
    },
  }
}
