import * as THREE from 'three'

export type VillageTextile = 'straw-coil' | 'russet-tweed' | 'indigo-daisy' | 'teal-ticking'
export const textileUrl = (name: VillageTextile) => `/games/token-farm/materials/village-lane/${name}.webp`

// A continuous tailored surface: adjacent rows share normals, including at the UV seam.
// The radial projection keeps the spiral centered on the hat instead of stretching the straw around it.
export function millinery(rows: readonly (readonly [number, number])[], profile: 'straw' | 'tweed' | 'kerchief') {
  const geometry = new THREE.BufferGeometry(), xyz: number[] = [], uv: number[] = [], indices: number[] = []
  const segments = 40, max = Math.max(...rows.map(([r]) => r))
  rows.forEach(([radius, level], j) => {
    for (let i = 0; i < segments; i++) {
      const a = i * Math.PI * 2 / segments, s = Math.sin(a), c = Math.cos(a), t = radius / max
      let x = s * radius, y = level, z = c * radius * .88
      if (profile === 'straw') y += t ** 4 * (.045 * Math.cos(2 * a + .35) + .025 * s)
      if (profile === 'tweed') { y -= c * .064 * t; z += .07 * t; x += .035 * (1 - t) }
      if (profile === 'kerchief') { y += c * .195 * t; z -= .055 * (1 - t) }
      xyz.push(x, y, z); uv.push(.5 + s * t * .495, .5 + c * t * .495)
      if (j === 0) continue
      const a0 = (j - 1) * segments + i, a1 = (j - 1) * segments + (i + 1) % segments
      indices.push(a0, a1, a0 + segments, a1, a1 + segments, a0 + segments)
    }
  })
  geometry.setAttribute('position', new THREE.Float32BufferAttribute(xyz, 3)); geometry.setAttribute('uv', new THREE.Float32BufferAttribute(uv, 2))
  geometry.setIndex(indices); geometry.computeVertexNormals(); return geometry
}

/** Cloth slopes out over the counter, folds at the front rail, then hangs in a scalloped valance. */
export function workshopAwning() {
  const fabric = new THREE.PlaneGeometry(1, 1, 48, 12), p = fabric.getAttribute('position')
  for (let i = 0; i < p.count; i++) {
    const u = p.getX(i) + .5, t = .5 - p.getY(i), roll = Math.min(t / .75, 1)
    const scallop = .5 - .5 * Math.cos(2 * Math.PI * 6 * u)
    const y = 1.58 - roll * .24 - .057 * Math.sin(Math.PI * roll) - Math.max(0, t - .75) * (.39 + .38 * scallop)
    p.setXYZ(i, (u - .5) * 2.88, y, .95 + roll * .94 + .018 * scallop)
  }
  fabric.computeVertexNormals(); return fabric
}
