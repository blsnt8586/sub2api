import { describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { createPlotVisualCache } from '../plotVisualCache'

function part() {
  const geometry = new THREE.BoxGeometry(1, 1, 1), material = new THREE.MeshStandardMaterial()
  const dispose = vi.spyOn(geometry, 'dispose')
  return { geometry, material, dispose }
}
describe('farm plot geometry cache', () => {
  it('shares unchanged appearances between plots and preserves geometry while any plot uses it', () => {
    const cache = createPlotVisualCache(0), p = part(), build = vi.fn(() => [p])
    const a = cache.acquire('carrot:grown', build), b = cache.acquire('carrot:grown', build)
    expect(a[0]!.geometry).toBe(b[0]!.geometry); expect(build).toHaveBeenCalledOnce()
    cache.release('carrot:grown'); expect(p.dispose).not.toHaveBeenCalled()
    cache.release('carrot:grown'); expect(p.dispose).toHaveBeenCalledOnce()
    cache.dispose(); expect(p.dispose).toHaveBeenCalledOnce(); p.material.dispose()
  })
  it('reuses recently changed stages, bounds unused memory and releases active and cached meshes on exit', () => {
    const cache = createPlotVisualCache(1), seed = part(), young = part(), grown = part(), ready = part()
    cache.acquire('seed', () => [seed]); cache.release('seed')
    cache.acquire('young', () => [young]); cache.release('young')
    expect(seed.dispose).toHaveBeenCalledOnce(); expect(young.dispose).not.toHaveBeenCalled()
    const rebuild = vi.fn(() => [young]); cache.acquire('young', rebuild); expect(rebuild).not.toHaveBeenCalled()
    cache.acquire('grown', () => [grown]); cache.release('grown')
    cache.acquire('ready', () => [ready]); cache.release('ready')
    expect(grown.dispose).toHaveBeenCalledOnce(); expect(young.dispose).not.toHaveBeenCalled()
    cache.dispose()
    for (const p of [seed, young, grown, ready]) { expect(p.dispose).toHaveBeenCalledOnce(); p.material.dispose() }
  })
})
