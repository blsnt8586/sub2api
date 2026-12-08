import * as THREE from 'three'
import { MAX_PLOTS } from './land'
import { reaches, SPRINKLER_RADIUS } from './irrigation'
import { center, GRID, MAX_ITEMS, type VillageItem } from './villageLayout'

/** Single-device range or the union of covered beds while previewing a field plan. */
export function createIrrigationOverlay(scene: THREE.Scene) {
  const root = new THREE.Group(); scene.add(root); root.visible = false
  const paint = (opacity: number) => new THREE.MeshBasicMaterial({ color: '#50e7cf', transparent: true, opacity, depthWrite: false, toneMapped: false })
  const rim = new THREE.Mesh(new THREE.RingGeometry(.977, 1, 96), paint(.97))
  const wash = new THREE.Mesh(new THREE.CircleGeometry(1, 96), paint(.13))
  const tiles = new THREE.InstancedMesh(new THREE.PlaneGeometry(1.84,1.55), paint(.46), MAX_PLOTS)
  const mounts = new THREE.InstancedMesh(new THREE.RingGeometry(.65,.84,24),paint(.94),MAX_ITEMS)
  const pose = new THREE.Object3D(); pose.rotation.x = -Math.PI/2
  for (const m of [wash, rim]) m.rotation.x = -Math.PI/2
  wash.renderOrder = 11; tiles.renderOrder = 12; rim.renderOrder = mounts.renderOrder = 13
  tiles.frustumCulled = mounts.frustumCulled = false; root.add(wash, rim, tiles, mounts)
  let stamp = ''
  function instances(mesh: THREE.InstancedMesh, items: VillageItem[]) {
    mesh.count = items.length
    items.forEach((item,i) => {
      const p = center(item); pose.position.set(p.x,.64,p.z); pose.rotation.z = -item.r*Math.PI/2
      pose.updateMatrix(); mesh.setMatrixAt(i,pose.matrix)
    }); mesh.instanceMatrix.needsUpdate = true
  }
  const signature = (items: VillageItem[]) => items.map(b => `${b.x}:${b.z}:${b.r}`).join(';')
  return {
    show(head: VillageItem | undefined, beds: VillageItem[], invalid = false) {
      if (!head) { root.visible = false; stamp = ''; return }
      const covered = invalid ? [] : beds.filter(b => reaches(head,b))
      const key = `${head.x}/${head.z}/${invalid}/${signature(covered)}`
      if (stamp === key) return
      stamp = key; root.visible = true; mounts.count = 0
      const { x, z } = center(head)
      for (const m of [wash,rim]) {
        m.visible = true; m.scale.set(SPRINKLER_RADIUS * GRID.size, SPRINKLER_RADIUS * GRID.size, 1)
        m.position.set(x, .63, z); m.material.color.set(invalid ? '#fb655b' : '#50e7cf')
      }
      instances(tiles,covered)
    },
    showPlan(heads: VillageItem[], beds: VillageItem[]) {
      const key = `plan/${signature(heads)}/${signature(beds)}`
      if (stamp === key) return
      stamp = key; root.visible = !!heads.length; wash.visible = rim.visible = false
      instances(mounts,heads); instances(tiles,beds.filter(b => heads.some(h => reaches(h,b))))
    },
    dispose() {
      for (const m of [wash,rim,tiles,mounts]) { m.geometry.dispose(); m.material.dispose() }
      mounts.dispose(); tiles.dispose(); root.removeFromParent()
    }
  }
}
