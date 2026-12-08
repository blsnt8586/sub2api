import { describe, expect, it } from 'vitest'
import * as THREE from 'three'
import { farmCameraLayout } from '../cameraLayout'
import { initialLandSlots, frontierPlots } from '../land'
import { plotPosition } from '../worldLayout'

function cameraFor(land: readonly number[], width: number, height: number, overview = false) {
  const frame = farmCameraLayout(land, width, height, overview)
  const camera = new THREE.OrthographicCamera(frame.left, frame.right, frame.top, frame.bottom, .1, 180)
  camera.position.copy(frame.position); camera.lookAt(frame.target); camera.updateMatrixWorld(true)
  return { frame, camera }
}

describe('farm default crop framing', () => {
  it('keeps all beds and full-height plants clear of the HUD and tools on desktop, phone and landscape', () => {
    for (const [width, height] of [[1318, 909], [1100, 680], [357, 729], [818, 299]]) for (const count of [6, 64, 144, 225, 400]) {
      const land = initialLandSlots(count), { frame, camera } = cameraFor(land, width!, height!)
      for (const slot of land) {
        const p = plotPosition(slot)
        for (const dx of [-1.02, 1.02]) for (const dz of [-.89, .89]) for (const y of [.48, 2.25]) {
          const v = new THREE.Vector3(p.x + dx, y, p.z + dz).project(camera)
          expect(v.z).toBeGreaterThan(-1); expect(v.z).toBeLessThan(1)
          const x = (v.x + 1) * width! / 2, sy = (1 - v.y) * height! / 2
          expect(x).toBeGreaterThanOrEqual(frame.padding.left - .01)
          expect(x).toBeLessThanOrEqual(width! - frame.padding.right + .01)
          expect(sy).toBeGreaterThanOrEqual(frame.padding.top - .01)
          expect(sy).toBeLessThanOrEqual(height! - frame.padding.bottom + .01)
        }
      }
    }
  })
  it('fits a farm extended in irregular directions and keeps the overview a separate wider view', () => {
    const land = initialLandSlots()
    while (land.length < 64) { const frontier = frontierPlots(land); land.push(frontier[(land.length * 17) % frontier.length]!) }
    const { camera, frame } = cameraFor(land, 1318, 909), overview = cameraFor(land, 1318, 909, true)
    expect(frame.right - frame.left).toBeLessThan(overview.frame.right - overview.frame.left)
    for (const slot of land) {
      const p = plotPosition(slot), point = new THREE.Vector3(p.x, 2, p.z).project(camera)
      expect(Math.abs(point.x)).toBeLessThan(1); expect(Math.abs(point.y)).toBeLessThan(1)
    }
    const small = cameraFor(initialLandSlots(), 1318, 909), smallOverview = cameraFor(initialLandSlots(), 1318, 909, true)
    expect(small.frame.right - small.frame.left).toBeLessThan((smallOverview.frame.right - smallOverview.frame.left) * .75)
  })
})
