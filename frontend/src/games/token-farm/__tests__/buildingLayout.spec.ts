import { describe, expect, it } from 'vitest'
import * as THREE from 'three'
import { BUILDINGS } from '../engine'
import { BUILDING_SITES, buildingPickBounds } from '../buildingLayout'
import { MAX_PLOTS } from '../land'
import { plotPosition } from '../worldLayout'

describe('in-world building picking', () => {
  it('keeps every base building target clear of all 400 farm beds', () => {
    for (const item of BUILDINGS) {
      const bounds = buildingPickBounds(item.id), site = BUILDING_SITES[item.id]
      expect(bounds.containsPoint(new THREE.Vector3(site.x, .5, site.z))).toBe(true)
      for (let i = 0; i < MAX_PLOTS; i++) {
        const p = plotPosition(i)
        const overlaps = bounds.max.x > p.x - 1.02 && bounds.min.x < p.x + 1.02 && bounds.max.z > p.z - .89 && bounds.min.z < p.z + .89
        expect(overlaps, item.id + ' vs plot ' + i).toBe(false)
      }
    }
  })
  it('includes new building additions in the target while garden perimeter hedges do not capture field clicks', () => {
    const glasshouse = new THREE.Box3(new THREE.Vector3(-11.1, .2, -11.4), new THREE.Vector3(-8.6, 2.8, -8.2))
    expect(buildingPickBounds('house', glasshouse).containsBox(glasshouse)).toBe(true)
    const hedges = new THREE.Box3(new THREE.Vector3(-15.3, .2, -10), new THREE.Vector3(15.3, 2, 20))
    expect(buildingPickBounds('garden', hedges)).toEqual(buildingPickBounds('garden'))
    const p = plotPosition(0)
    expect(buildingPickBounds('garden', hedges).containsPoint(new THREE.Vector3(p.x, .5, p.z))).toBe(false)
  })
})
