import * as THREE from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'

interface Opening {
  x: number
  floor: number
  spring: number
  radius: number
  rise: number
}

// All openings have real stone reveals. Local Z=0 is the inner wall, Z=.23 is plaster outside.
const door: Opening = { x: -.72, floor: .19, spring: 1.40, radius: .40, rise: .38 }
const frontWindow: Opening = { x: .91, floor: .81, spring: 1.54, radius: .405, rise: .30 }
const sideWindow: Opening = { x: -.05, floor: .84, spring: 1.50, radius: .35, rise: .30 }
const depth = .23

function cutArch(path: THREE.Path, h: Opening) {
  path.moveTo(h.x - h.radius, h.floor)
  path.lineTo(h.x - h.radius, h.spring)
  path.absellipse(h.x, h.spring, h.radius, h.rise, Math.PI, 0, true, 0)
  path.lineTo(h.x + h.radius, h.floor)
  path.closePath()
}

function wall(width: number, holes: Opening[]) {
  const shape = new THREE.Shape()
  shape.moveTo(-width / 2, .06); shape.lineTo(width / 2, .06)
  shape.lineTo(width / 2, 2.10); shape.lineTo(-width / 2, 2.10); shape.closePath()
  for (const h of holes) { const hole = new THREE.Path(); cutArch(hole, h); shape.holes.push(hole) }
  return new THREE.ExtrudeGeometry(shape, { depth, bevelEnabled: false, curveSegments: 16 })
}

/** Build and batch the fieldstone, arch voussoirs, threshold, and projecting rafter tails. */
export function buildCottageShell(root: THREE.Group, plaster: THREE.Material, timber: THREE.Material, limestone: THREE.MeshStandardMaterial, geometries: Set<THREE.BufferGeometry>, materials: Set<THREE.Material>, instances: THREE.InstancedMesh[]) {
  const front = new THREE.Group(); front.position.z = 1.35 - depth; root.add(front)
  const side = new THREE.Group(); side.position.x = 1.9 - depth; side.rotation.y = Math.PI / 2; root.add(side)
  function add(parent: THREE.Object3D, geometry: THREE.BufferGeometry, mat: THREE.Material) {
    geometries.add(geometry); const mesh = new THREE.Mesh(geometry, mat); parent.add(mesh)
    mesh.castShadow = mesh.receiveShadow = true
    return mesh
  }
  add(front, wall(3.8, [door, frontWindow]), plaster)
  add(side, wall(2.7, [sideWindow]), plaster)
  add(root, new THREE.BoxGeometry(3.8, 2.04, depth), plaster).position.set(0, 1.08, -1.35 + depth / 2)
  add(root, new THREE.BoxGeometry(depth, 2.04, 2.25), plaster).position.set(-1.9 + depth / 2, 1.08, 0)

  const rubble = ['#8d8473', '#aaa18a', '#a29785', '#b2a48e', '#918977', '#a89c87']
  const dressed = ['#c8b79b', '#c0af93', '#d2c0a4', '#baab94']
  const stoneParts: { matrix: THREE.Matrix4; color: THREE.Color }[] = [], rafterParts: THREE.Matrix4[] = []
  const proxy = new THREE.Object3D()
  function block(parent: THREE.Group, x: number, y: number, z: number, w: number, h: number, d: number, tint?: string, roll = 0) {
    proxy.position.set(x, y, z); proxy.scale.set(w, h, d); proxy.rotation.set(0, 0, roll); proxy.updateMatrix(); parent.updateMatrix()
    const matrix = parent === root ? proxy.matrix.clone() : parent.matrix.clone().multiply(proxy.matrix)
    if (tint) stoneParts.push({ matrix, color: new THREE.Color(tint) }); else rafterParts.push(matrix)
  }
  // Narrow joints and alternating lengths give each course a different silhouette.
  function course(parent: THREE.Group, start: number, end: number, row: number, seed: number) {
    let left = start, i = 0
    while (left < end - .02) {
      let w = .31 + .22 * (.5 + .5 * Math.sin(i * 4.5 + seed + row * 7))
      if (end - left - w < .20) w = end - left
      const index = i + seed + row * 5, d = .25 + .045 * Math.sin(index * 2.45)
      block(parent, left + w / 2, row * .154 + .078, .193, w - .009, .163, d, rubble[index % rubble.length], Math.sin(index * 3) * .025)
      left += w; i++
    }
  }
  const rear = new THREE.Group(); rear.position.z = -1.35 + depth; rear.rotation.y = Math.PI
  const left = new THREE.Group(); left.position.x = -1.9 + depth; left.rotation.y = -Math.PI / 2
  for (let row = 0; row < 3; row++) {
    course(front, -1.94, door.x - .48, row, 3); course(front, door.x + .48, 1.94, row, 5)
    course(side, -1.31, 1.31, row, 9); course(rear, -1.94, 1.94, row, 11); course(left, -1.31, 1.31, row, 17)
  }
  const archPositions: number[] = [], archColors: number[] = []
  function arch(parent: THREE.Group, h: Opening) {
    const trim = h === door ? .138 : .105, z = depth + .055
    for (let i = 0; i < 9; i++) {
      // The central keystone sits slightly proud of the neighboring wedge stones.
      const theta0 = i * Math.PI / 9 + .008, theta1 = (i + 1) * Math.PI / 9 - .008
      const outer = i === 4 ? trim * 1.27 : trim
      const points: THREE.Vector3[] = []
      for (const plane of [-.035, z + (i === 4 ? .022 : 0)]) for (const [theta, wallOffset] of [[theta0, 0], [theta1, 0], [theta1, outer], [theta0, outer]]) {
        points.push(new THREE.Vector3(h.x + (h.radius + wallOffset) * Math.cos(theta), h.spring + (h.rise + wallOffset) * Math.sin(theta), plane).applyMatrix4(parent.matrix))
      }
      const color = new THREE.Color(dressed[(i + 1) % dressed.length])
      for (const face of [[0,1,2,3],[7,6,5,4],[4,5,1,0],[3,2,6,7],[3,7,4,0],[1,5,6,2]]) {
        for (const k of [0,1,2,0,2,3]) { const v = points[face[k]!]!; archPositions.push(v.x,v.y,v.z); archColors.push(color.r,color.g,color.b) }
      }
    }
    const courses = h === door ? 5 : 3, height = (h.spring - h.floor) / courses
    for (const sign of [-1,1]) for (let i=0; i<courses; i++) {
      block(parent, h.x + sign * (h.radius + trim / 2), h.floor + height * (i + .5), z / 2, trim + .015 * (i % 2), height - .005, z, dressed[(i + 1) % dressed.length])
    }
    if (h !== door) block(parent, h.x, h.floor - .045, .18, h.radius * 2 + .29, .10, .44, dressed[0])
  }
  arch(front, door); arch(front, frontWindow); arch(side, sideWindow)
  const archGeom = new THREE.BufferGeometry(); archGeom.setAttribute('position', new THREE.Float32BufferAttribute(archPositions,3)); archGeom.setAttribute('color', new THREE.Float32BufferAttribute(archColors,3)); archGeom.computeVertexNormals()
  const archUv: number[] = []
  for (let i = 0; i < archPositions.length; i += 3) archUv.push((archPositions[i]! + archPositions[i + 2]!) * .74, archPositions[i + 1]! * .74)
  archGeom.setAttribute('uv', new THREE.Float32BufferAttribute(archUv,2))
  const archMat = limestone.clone(); archMat.vertexColors = true; materials.add(archMat); add(root, archGeom, archMat)
  // Two slab steps stay inside the existing porch footprint.
  block(front, door.x, .073, .59, 1.32, .15, .59, dressed[1]); block(front, door.x, .159, .40, 1.12, .13, .48, dressed[3])
  for (const sign of [-1, 1]) for (let j = 0; j < 8; j++) block(root, sign * 1.94, 2.025, -1.45+j*.417, .52,.108,.109, undefined,-sign*.63)
  const unit = new RoundedBoxGeometry(1,1,1,1,.085); geometries.add(unit)
  const stones = new THREE.InstancedMesh(unit, limestone, stoneParts.length), rafters = new THREE.InstancedMesh(unit, timber, rafterParts.length)
  stoneParts.forEach(({matrix,color},i) => { stones.setMatrixAt(i,matrix); stones.setColorAt(i,color) }); rafterParts.forEach((matrix,i) => rafters.setMatrixAt(i,matrix))
  for (const batch of [stones, rafters]) { batch.castShadow = batch.receiveShadow = true; root.add(batch); instances.push(batch) }
}
