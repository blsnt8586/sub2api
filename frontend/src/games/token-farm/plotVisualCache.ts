import type * as THREE from 'three'

export interface PlotMeshPart { geometry: THREE.BufferGeometry; material: THREE.Material }

/** Shared, reference-counted plot meshes. Camera movement never creates or disposes geometry. */
export function createPlotVisualCache(maxUnused = 24) {
  const entries = new Map<string, { parts: PlotMeshPart[]; users: number; used: number }>()
  let clock = 0
  function prune() {
    const unused = [...entries].filter(([, item]) => !item.users).sort((a, b) => a[1].used - b[1].used)
    for (const [key, item] of unused.slice(0, Math.max(0, unused.length - maxUnused))) {
      item.parts.forEach(part => part.geometry.dispose()); entries.delete(key)
    }
  }
  return {
    acquire(key: string, build: () => PlotMeshPart[]) {
      let item = entries.get(key)
      if (!item) { item = { parts: build(), users: 0, used: ++clock }; entries.set(key, item) }
      item.users++; item.used = ++clock
      return item.parts
    },
    release(key: string) { const item = entries.get(key); if (item) { item.users = Math.max(0, item.users - 1); item.used = ++clock; prune() } },
    dispose() { entries.forEach(item => item.parts.forEach(part => part.geometry.dispose())); entries.clear() },
  }
}
