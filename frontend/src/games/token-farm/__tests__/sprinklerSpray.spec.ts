import { describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { applyIrrigation, createFarm, harvest, plant, restoreFarm, water } from '../engine'
import { wateringReceipt } from '../irrigation'
import { createSprinklerSpray, nearestSprinkler } from '../sprinklerSpray'
import type { VillageItem } from '../villageLayout'
const now = Date.now(), bed: VillageItem = { id:'plot:0',kind:'plot',x:0,z:0,r:0 }
const head: VillageItem = { id:'sprinkler:1',kind:'sprinkler',x:1,z:0,r:0 }
describe('live sprinkler watering', () => {
  it('issues one visual cue only for a real spray, including planting and regrowth; never replays saves', () => {
    const f=createFarm(now); f.version=12; f.layout=[bed,head]; f.irrigation[0]=true; f.xp=10000; f.seeds.strawberry=2; f.weatherSince=now+1000
    expect(plant(f,0,'strawberry',now)).toBeNull(); const stamp=wateringReceipt(f.plots[0]!); expect(stamp).toBeTruthy()
    applyIrrigation(f,now); expect(wateringReceipt(f.plots[0]!)).toBe(stamp)
    expect(wateringReceipt(restoreFarm(JSON.stringify(f),now)!.plots[0]!)).toBeUndefined()
    harvest(f,0,f.plots[0]!.readyAt); expect(wateringReceipt(f.plots[0]!)).toBeGreaterThan(stamp!)
  })
  it('does not spray for empty beds, dry beds out of range, or manually watered beds', () => {
    const f=createFarm(now); f.layout=[bed,{...head,x:4}]; f.weatherSince=now+1e8
    applyIrrigation(f,now); expect(wateringReceipt(f.plots[0]!)).toBeUndefined()
    plant(f,0,'carrot',now); applyIrrigation(f,now); expect(f.plots[0]!.watered).toBe(false)
    water(f,0,now); f.layout=[bed,head]; applyIrrigation(f,now); expect(wateringReceipt(f.plots[0]!)).toBeUndefined()
  })
  it('drives one visible moving jet from the nearest covering nozzle, then stops and frees resources', () => {
    expect(nearestSprinkler(bed,[{...head,x:3}])).toBeUndefined()
    expect(nearestSprinkler(bed,[{...head,x:2},head])).toBe(head)
    const scene=new THREE.Scene(), aim=vi.fn(), spray=createSprinklerSpray(scene,aim)
    spray.update(0); expect(scene.children).toHaveLength(0)
    spray.enqueue(head,bed,10); spray.update(10.65)
    const stream=scene.getObjectByName('active-sprinkler-water') as THREE.InstancedMesh
    expect(stream.count).toBeGreaterThan(20); const matrix=stream.instanceMatrix.array.slice(0,16)
    spray.update(10.82); expect(stream.instanceMatrix.array.slice(0,16)).not.toEqual(matrix)
    spray.update(14); expect(stream.visible).toBe(false); expect(stream.count).toBe(0); expect(aim).toHaveBeenLastCalledWith(head.id,0)
    spray.dispose(); expect(scene.children).toHaveLength(0)
  })
})
