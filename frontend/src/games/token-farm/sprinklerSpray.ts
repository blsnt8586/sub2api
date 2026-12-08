import * as THREE from 'three'
import { reaches } from './irrigation'
import { center, type VillageItem } from './villageLayout'

export function nearestSprinkler(bed: VillageItem, heads: VillageItem[]) {
  let nearest: VillageItem | undefined, best = Infinity
  for (const h of heads) {
    const d = (bed.x-h.x)**2 + (bed.z-h.z)**2
    if (reaches(h,bed) && (d < best || (d === best && h.id < nearest!.id))) { nearest = h; best = d }
  }
  return nearest
}

type Job = { head: VillageItem; targets: VillageItem[]; start: number }
const STREAMS = 4, BEADS = 14, SPLASH = 9, PER_HEAD = STREAMS*BEADS+SPLASH, MAX_ACTIVE = 40
const TURN = .92, DURATION = 2.6
/** A short directed fan and impact beads. One pooled draw call for all active heads, none while idle. */
export function createSprinklerSpray(scene: THREE.Scene, aim: (id: string, localAngle: number) => void) {
  const jobs = new Map<string, Job>()
  const pose = new THREE.Object3D(), tangent = new THREE.Vector3(), up = new THREE.Vector3(0,1,0)
  let drops: THREE.InstancedMesh<THREE.SphereGeometry,THREE.MeshBasicMaterial> | undefined
  function pool() {
    if (drops) return drops
    drops = new THREE.InstancedMesh(new THREE.SphereGeometry(1,6,4), new THREE.MeshBasicMaterial({ color:'#b9eeff', transparent:true, opacity:.85, toneMapped:false, depthWrite:false }), MAX_ACTIVE*PER_HEAD)
    drops.name = 'active-sprinkler-water'; drops.frustumCulled = false; drops.renderOrder = 15
    drops.instanceMatrix.setUsage(THREE.DynamicDrawUsage); drops.count = 0; scene.add(drops); return drops
  }
  function reset() {
    for (const id of jobs.keys()) aim(id,0)
    jobs.clear(); if (drops) { drops.count = 0; drops.visible = false }
  }
  return {
    enqueue(head: VillageItem, bed: VillageItem, time: number) {
      const j = jobs.get(head.id)
      if (j && time-j.start < Math.max(DURATION,j.targets.length*TURN)) {
        if (!j.targets.some(b => b.id === bed.id)) j.targets.push(bed)
      } else if (j || jobs.size < MAX_ACTIVE) jobs.set(head.id,{ head,targets:[bed],start:time })
    },
    update(time: number) {
      if (!jobs.size) return
      const mesh = pool(); let count = 0
      for (const [id,j] of jobs) {
        const age = Math.max(0,time-j.start), duration = Math.max(DURATION,j.targets.length*TURN)
        if (age >= duration) { jobs.delete(id); aim(id,0); continue }
        const target = j.targets[Math.min(Math.floor(age/TURN),j.targets.length-1)]!
        const a = center(j.head), b = center(target), dx = b.x-a.x, dz = b.z-a.z, length = Math.hypot(dx,dz)
        const az = Math.atan2(dz,dx), sweep = .09*Math.sin(age*7), cos = Math.cos(az+sweep), sin = Math.sin(az+sweep)
        aim(id,-az-sweep+j.head.r*Math.PI/2)
        const sx = a.x+.48*cos, sz = a.z+.48*sin, height = .68+.13*length
        for (let lane = 0; lane < STREAMS; lane++) for (let n = 0; n < BEADS; n++) {
          const t = ((n+lane*.27)/BEADS+age*1.65)%1
          if (t > age*1.65 || t < 1-(duration-age)*1.65) continue // fill/drain the arc instead of popping it on/off
          const angle = az+sweep+(lane-1.5)*.052
          const ex = a.x+Math.cos(angle)*(length+.13*Math.sin(lane*7)), ez = a.z+Math.sin(angle)*(length+.13*Math.sin(lane*7))
          pose.position.set(sx+(ex-sx)*t,1.40-.76*t+4*height*t*(1-t),sz+(ez-sz)*t)
          tangent.set(ex-sx,-.76+4*height*(1-2*t),ez-sz).normalize(); pose.quaternion.setFromUnitVectors(up,tangent)
          const radius = .018+.013*t; pose.scale.set(radius,.11-.05*t,radius); pose.updateMatrix(); mesh.setMatrixAt(count++,pose.matrix)
        }
        if (age > .55) for (let n = 0; n < SPLASH; n++) {
          const t = (age*2.8+n*.618)%1, angle = n*2.4
          pose.position.set(a.x+cos*length+Math.cos(angle)*t*.32,.65+.33*4*t*(1-t),a.z+sin*length+Math.sin(angle)*t*.32)
          pose.scale.setScalar(.036*(1-.7*t)); pose.updateMatrix(); mesh.setMatrixAt(count++,pose.matrix)
        }
      }
      mesh.count=count; mesh.visible=!!count; mesh.instanceMatrix.needsUpdate=true
    }, reset,
    dispose() { reset(); if (drops) { drops.removeFromParent(); drops.geometry.dispose(); drops.material.dispose(); drops.dispose() } }
  }
}
