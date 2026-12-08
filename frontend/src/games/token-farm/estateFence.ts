import * as THREE from 'three'
import { MEADOW_GRADE } from './worldLayout'

type Parcel = { minX: number; maxX: number; minZ: number; maxZ: number; centerX: number }

/** One render batch for the landscape boundary, using the shared timber and a low-poly bevelled board. */
export function createEstateFence(bounds: Parcel, timber: THREE.Material, box: THREE.BufferGeometry) {
  const clearance = 0.24
  const left = bounds.minX - clearance,
    right = bounds.maxX + clearance
  const back = bounds.minZ - clearance,
    front = bounds.maxZ + clearance
  const entranceHalfWidth = 1.9
  const matrices: THREE.Matrix4[] = [],
    colors: string[] = []
  const pose = new THREE.Object3D()
  const posts = new Set<string>()

  function plank(
    x: number,
    y: number,
    z: number,
    width: number,
    height: number,
    depth: number,
    paint: string,
    heading = 0,
    tilt = 0
  ) {
    pose.position.set(x, MEADOW_GRADE + y, z)
    pose.rotation.set(0, heading, tilt, 'YXZ')
    pose.scale.set(width, height, depth)
    pose.updateMatrix()
    matrices.push(pose.matrix.clone())
    colors.push(paint)
  }
  function post(x: number, z: number) {
    const key = `${x.toFixed(4)},${z.toFixed(4)}`
    if (posts.has(key)) return
    posts.add(key)
    const gatepost = z === front && Math.abs(Math.abs(x - bounds.centerX) - entranceHalfWidth) < 0.001
    const height = gatepost ? 1.48 : 1.24,
      width = gatepost ? 0.24 : 0.2
    plank(x, height / 2, z, width, height, width, '#996b44')
    plank(x, height, z, width + 0.055, 0.1, width + 0.055, '#c39565')
  }
  function run(x: number, z: number, endX: number, endZ: number) {
    const dx = endX - x,
      dz = endZ - z
    const length = Math.hypot(dx, dz),
      bays = Math.ceil(length / 2.6),
      span = length / bays
    const heading = -Math.atan2(dz, dx)
    for (let i = 0; i <= bays; i++) {
      post(x + (dx * i) / bays, z + (dz * i) / bays)
      if (i === bays) break
      const midX = x + (dx * (i + 0.5)) / bays,
        midZ = z + (dz * (i + 0.5)) / bays
      plank(midX, 0.46, midZ, span, 0.14, 0.105, '#b48757', heading)
      plank(midX, 0.94, midZ, span, 0.16, 0.115, '#ca9d6b', heading)
      if (i === 0 || i === bays - 1) {
        plank(
          midX,
          0.7,
          midZ,
          Math.hypot(span, 0.48),
          0.11,
          0.09,
          '#ae8056',
          heading,
          Math.atan2(i === 0 ? 0.48 : -0.48, span)
        )
      }
    }
  }
  run(left, back, right, back)
  run(left, back, left, front)
  run(right, back, right, front)
  run(left, front, bounds.centerX - entranceHalfWidth, front)
  run(bounds.centerX + entranceHalfWidth, front, right, front)

  const fence = new THREE.InstancedMesh(box, timber, matrices.length)
  fence.name = 'estate-boundary-fence'
  const color = new THREE.Color()
  matrices.forEach((matrix, i) => {
    fence.setMatrixAt(i, matrix)
    fence.setColorAt(i, color.set(colors[i]!))
  })
  fence.castShadow = fence.receiveShadow = true
  return fence
}
