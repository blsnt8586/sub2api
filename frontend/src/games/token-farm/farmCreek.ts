import * as THREE from 'three'
import { POND_CENTER } from './worldLayout'
import type { SnowCover } from './snowCover'

// Surveyed cross sections run from the spring under the birch into the old pond.
// Keeping Z monotone also keeps the banks outside the cultivable plots to the south.
const course = new THREE.SplineCurve(
  [
    [2.57, -5.75],
    [2.3, -5.26],
    [1.58, -4.94],
    [1.27, -4.38],
    [1.43, -3.77],
    [1.25, -3.25],
    [0.64, -2.87],
    [0.17, -2.35],
    [-0.02, -1.55],
    [0, -0.72],
    [0.03, 0.1],
    [0.07, 0.93],
    [0.12, 1.62],
    [0.08, 2.02],
  ].map(([x, z]) => new THREE.Vector2(x, z)),
)
const widths = [0.015, 0.24, 0.23, 0.29, 0.34, 0.3, 0.39, 0.49, 0.81, 1.22, 1.34, 1.19, 0.84, 0.018]
function section(t: number, side: number, margin = 0) {
  const p = course.getPoint(t),
    dir = course.getTangent(t)
  const u = t * (widths.length - 1),
    i = Math.floor(u)
  const width = THREE.MathUtils.lerp(widths[i]!, widths[Math.min(i + 1, widths.length - 1)]!, u - i)
  const edge = width * (1 + 0.062 * Math.sin(t * 53 + side) + 0.035 * side * Math.cos(t * 34))
  return p.addScaledVector(new THREE.Vector2(dir.y, -dir.x), side * (edge + margin))
}
// The same shoreline controls the ground scatter, including the curved spring.
const shoreline = [1, -1].flatMap((side) =>
  Array.from({ length: 81 }, (_, i) => section((side > 0 ? i : 80 - i) / 80, side, 0.18)),
)
export function onCreekBank(worldX: number, worldZ: number) {
  const x = worldX - POND_CENTER.x,
    z = worldZ - POND_CENTER.z
  if (x < -2 || x > 3.2 || z < -6 || z > 2.4) return false
  let inside = false
  for (let i = 0, j = shoreline.length - 1; i < shoreline.length; j = i++) {
    const a = shoreline[i]!,
      b = shoreline[j]!
    if (a.y > z !== b.y > z && x < ((b.x - a.x) * (z - a.y)) / (b.y - a.y) + a.x) inside = !inside
  }
  return inside
}
export function createFarmCreek(parent: THREE.Object3D, snow: SnowCover) {
  const root = new THREE.Group()
  root.name = 'farm-creek'
  root.position.set(POND_CENTER.x, 0, POND_CENTER.z)
  parent.add(root)
  const geometries: THREE.BufferGeometry[] = [],
    materials: THREE.Material[] = [],
    batches: THREE.InstancedMesh[] = []
  const time = { value: 0 }
  const strips = [-1, -0.89, -0.61, -0.25, 0, 0.25, 0.61, 0.89, 1]
  function bed(water: boolean) {
    const vertices: number[] = [],
      colors: number[] = [],
      indices: number[] = []
    const rails = water ? strips : [-1.12, -1.02, -1, 0, 1, 1.02, 1.12]
    const tint = new THREE.Color(),
      deep = new THREE.Color('#3c9391'),
      shallow = new THREE.Color('#95cec0')
    for (let row = 0; row <= 100; row++) {
      const t = row / 100
      for (const [col, rail] of rails.entries()) {
        const point = section(t, rail, water ? 0 : 0.11)
        const bankHeight = Math.abs(rail) > 1.04 ? 0.232 : Math.abs(rail) > 1 ? 0.292 : 0.281
        vertices.push(point.x, water ? 0.348 : bankHeight, point.y)
        if (water) tint.copy(deep).lerp(shallow, 0.15 + 0.79 * Math.abs(rail) ** 1.9 + 0.04 * Math.sin(19 * t))
        else tint.set(Math.abs(rail) > 1.04 ? '#97aa70' : Math.abs(rail) > 1 ? '#b5ad83' : '#bbba96')
        colors.push(tint.r, tint.g, tint.b)
        const a = row * rails.length + col
        if (row && col) indices.push(a - rails.length - 1, a - 1, a, a - rails.length - 1, a, a - rails.length)
      }
    }
    const g = new THREE.BufferGeometry()
    g.setAttribute('position', new THREE.Float32BufferAttribute(vertices, 3))
    g.setAttribute('color', new THREE.Float32BufferAttribute(colors, 3))
    g.setIndex(indices)
    g.computeVertexNormals()
    const m = new THREE.MeshStandardMaterial({ vertexColors: true, roughness: water ? 0.39 : 0.96 })
    if (water) {
      m.onBeforeCompile = (shader) => {
        shader.uniforms.creekTime = time
        shader.vertexShader =
          'varying vec2 creekPosition;\n' +
          shader.vertexShader.replace(
            '#include <begin_vertex>',
            '#include <begin_vertex>\ncreekPosition=position.xz;',
          )
        shader.fragmentShader =
          'varying vec2 creekPosition; uniform float creekTime;\n' +
          shader.fragmentShader.replace(
            '#include <color_fragment>',
            `#include <color_fragment>
          vec2 q=creekPosition;
          float bend=sin(q.x*4.7+q.y*1.8)+.38*sin(q.x*8.1-q.y*3.3+creekTime*.29);
          float a=sin(q.y*18.0+q.x*2.8-creekTime*1.65+bend);
          float b=sin(q.x*7.0-q.y*2.7+creekTime*.76+sin(q.y*4.1));
          float sheen=smoothstep(.83,.99,a)*smoothstep(.16,.90,b);
          diffuseColor.rgb *= 1.+.046*a;
          diffuseColor.rgb=mix(diffuseColor.rgb,vec3(.68,.87,.77),.21*sheen);`,
          )
      }
    } else snow.attach(m, 'path')
    const mesh = new THREE.Mesh(g, m)
    mesh.name = water ? 'creek-water' : 'creek-bank'
    mesh.receiveShadow = true
    root.add(mesh)
    geometries.push(g)
    materials.push(m)
  }
  bed(false)
  bed(true)
  const dummy = new THREE.Object3D(),
    color = new THREE.Color()
  let seed = 742
  const rand = () => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0
    return seed / 4294967296
  }
  function batch(
    g: THREE.BufferGeometry,
    count: number,
    paint: (i: number) => string,
    surface: 'meadow' | 'path',
  ) {
    const m = new THREE.MeshStandardMaterial({ roughness: 0.91, side: THREE.DoubleSide })
    snow.attach(m, surface)
    const group = new THREE.InstancedMesh(g, m, count)
    for (let i = 0; i < count; i++) {
      dummy.rotation.set(0, 0, 0)
      dummy.scale.set(1, 1, 1)
      color.set(paint(i))
      dummy.updateMatrix()
      group.setMatrixAt(i, dummy.matrix)
      group.setColorAt(i, color)
    }
    group.castShadow = group.receiveShadow = true
    root.add(group)
    geometries.push(g)
    materials.push(m)
    batches.push(group)
  }
  const stone = ['#94988a', '#bbc0a8', '#a9a891', '#8b9283', '#c2ba9b']
  batch(
    new THREE.IcosahedronGeometry(1, 0),
    76,
    (i) => {
      const cluster = i % 13,
        t = THREE.MathUtils.clamp(0.034 + cluster * 0.074 + (rand() - 0.5) * 0.055, 0.01, 0.99),
        side = cluster % 2 ? 1 : -1
      const p = section(t, side * (0.9 + rand() * 0.12), rand() * 0.11),
        size = 0.055 + rand() ** 2 * 0.2
      dummy.position.set(p.x, 0.314 + size * 0.16, p.y)
      dummy.rotation.set(rand() * 0.33, rand() * 6, rand() * 0.28)
      dummy.scale.set(size * 1.5, size * 0.73, size)
      return stone[i % stone.length]!
    },
    'path',
  )
  const blade = new THREE.BufferGeometry()
  blade.setAttribute(
    'position',
    new THREE.Float32BufferAttribute(
      [-0.024, 0, 0, 0.024, 0, 0, -0.021, 0.49, 0.066, 0.02, 0.49, 0.066, 0, 0.83, 0.2],
      3,
    ),
  )
  blade.setIndex([0, 1, 2, 1, 3, 2, 2, 3, 4])
  blade.computeVertexNormals()
  batch(
    blade,
    104,
    (i) => {
      const cluster = Math.floor(i / 8),
        p = section(0.038 + cluster * 0.074, cluster % 2 ? 1 : -1, 0.1)
      dummy.position.set(p.x + (rand() - 0.5) * 0.28, 0.27, p.y + (rand() - 0.5) * 0.3)
      dummy.rotation.set(rand() * 0.18, rand() * 6.28, (rand() - 0.5) * 0.62)
      dummy.scale.setScalar(0.38 + rand() * 0.46)
      return ['#7f965e', '#9aa868', '#718a54', '#b4b875'][i % 4]!
    },
    'meadow',
  )
  return {
    root,
    update(elapsed: number, reduced: boolean) {
      time.value = reduced ? 0 : elapsed
    },
    dispose() {
      root.removeFromParent()
      batches.forEach((b) => b.dispose())
      materials.forEach((m) => m.dispose())
      geometries.forEach((g) => g.dispose())
    },
  }
}
