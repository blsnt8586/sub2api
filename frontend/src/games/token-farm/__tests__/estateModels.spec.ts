import { describe, expect, it } from 'vitest'
import * as THREE from 'three'
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js'
import { createEstateUpgrades } from '../estateModels'
import { BUILDINGS, initialBuildings, MAX_PLOTS, REGION_SIZE } from '../engine'
import { estateBounds, plotPosition } from '../worldLayout'

function estateFixture() {
  const root = new THREE.Group()
  const geometries = [new RoundedBoxGeometry(1, 1, 1, 2, .09), new THREE.SphereGeometry(1, 12, 8), new THREE.ConeGeometry(1, 1, 16), new THREE.CylinderGeometry(1, 1, 1, 16)]
  const materials = new Map<string, THREE.MeshStandardMaterial>()
  const mesh = (parent: THREE.Object3D, geometry: THREE.BufferGeometry, color: string, x: number, y: number, z: number, sx: number, sy: number, sz: number) => {
    if (!materials.has(color)) materials.set(color, new THREE.MeshStandardMaterial({ color }))
    const object = new THREE.Mesh(geometry, materials.get(color)!)
    object.position.set(x, y, z); object.scale.set(sx, sy, sz); parent.add(object)
    return object
  }
  const cube = (parent: THREE.Object3D, color: string, x: number, y: number, z: number, sx: number, sy: number, sz: number) => mesh(parent, geometries[0]!, color, x, y, z, sx, sy, sz)
  const ball = (parent: THREE.Object3D, color: string, x: number, y: number, z: number, sx: number, sy = sx, sz = sx) => mesh(parent, geometries[1]!, color, x, y, z, sx, sy, sz)
  const stem = (parent: THREE.Object3D, x: number, y: number, z: number, height: number, color = '#5d833a') => mesh(parent, geometries[3]!, color, x, y + height / 2, z, .035, height, .035)
  const leaf = (parent: THREE.Object3D, x: number, y: number, z: number, angle: number, size = .35, color = '#609b49') => {
    const object = ball(parent, color, x + Math.sin(angle) * size * .5, y, z + Math.cos(angle) * size * .5, .1, .055, size)
    object.rotation.set(-.25, angle, .3)
    return object
  }
  const upgrades = createEstateUpgrades(root, { cube, ball, mesh, stem, leaf, cone: geometries[2]!, cylinder: geometries[3]! }, { setGardenLevel() {} })
  return { root, upgrades, dispose() { upgrades.dispose(); geometries.forEach(g => g.dispose()); materials.forEach(m => m.dispose()) } }
}

describe('estate upgrade footprints', () => {
  it('adds flowers then a taller roof and night lanterns inside the same 2×2 pavilion', () => {
    const fixture = estateFixture(), levels = initialBuildings(), root = fixture.upgrades.roots.get('gazebo')!
    const hasLampGlass = () => root.children.some(child => (child as THREE.Mesh<THREE.BufferGeometry, THREE.MeshStandardMaterial>).material.color.getHexString() === 'ffe5a9')
    try {
      fixture.upgrades.update(levels, 20)
      expect(root.children).toHaveLength(0)
      levels.gazebo = 2; fixture.upgrades.update(levels, 20)
      const flowers = fixture.upgrades.bounds('gazebo')
      expect(flowers.isEmpty()).toBe(false); expect(hasLampGlass()).toBe(false)
      levels.gazebo = 3; fixture.upgrades.update(levels, 20)
      const lights = fixture.upgrades.bounds('gazebo'), size = lights.getSize(new THREE.Vector3())
      expect(lights.max.y).toBeGreaterThan(flowers.max.y + 1)
      expect(Math.max(size.x, size.z)).toBeLessThan(4.4); expect(hasLampGlass()).toBe(true)
      expect(fixture.upgrades.bounds('garden').isEmpty()).toBe(true)
      levels.gazebo = 1; fixture.upgrades.update(levels, 20)
      expect(root.children).toHaveLength(0)
    } finally { fixture.dispose() }
  })
  it.each([2, 3])('keeps level %i models inside the fence and buildings clear of every garden', stage => {
    const fixture = estateFixture(), levels = initialBuildings()
    for (const building of BUILDINGS) levels[building.id] = stage
    try {
      for (const unlocked of [6, 25, 49, 73, 97, 121, MAX_PLOTS]) {
        const land = estateBounds(unlocked)
        fixture.upgrades.update(levels, land.maxZ, land.minX, land.maxX)
        for (const building of BUILDINGS) {
          const footprint = new THREE.Box3().setFromObject(fixture.root.getObjectByName(`upgrade-${building.id}`)!)
          const context = `${building.id}, level ${stage}, ${unlocked} plots`
          expect(footprint.min.x, context).toBeGreaterThan(land.minX + .2)
          expect(footprint.max.x, context).toBeLessThan(land.maxX - .2)
          expect(footprint.min.z, context).toBeGreaterThan(land.minZ + 1.2)
          expect(footprint.max.z, context).toBeLessThan(land.maxZ - .8)
          if (building.id === 'garden') continue // Its two border hedges surround the crops.
          for (let index = 0; index < MAX_PLOTS; index++) {
            const plot = plotPosition(index)
            const overlaps = footprint.max.x > plot.x - 1.02 && footprint.min.x < plot.x + 1.02 && footprint.max.z > plot.z - .89 && footprint.min.z < plot.z + .89
            expect(overlaps, `${context}, plot ${index}`).toBe(false)
          }
          if (building.id === 'house') {
            const firstBedEdge = Math.min(...Array.from({ length: REGION_SIZE }, (_, index) => plotPosition(index).z - .89))
            expect(firstBedEdge - footprint.max.z, context).toBeGreaterThan(3)
          }
        }
      }
    } finally { fixture.dispose() }
  })
})
