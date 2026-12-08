import { describe, expect, it, vi, afterEach } from 'vitest'
import { createFarm, plant, restoreFarm, buyIrrigation, harvest, type Farm } from '../engine'
import { fieldHeads, irrigates, reaches } from '../irrigation'
import { initialVillage, placementError, validLayout, type VillageItem } from '../villageLayout'
import { initialLandSlots } from '../land'
import { hireHelper } from '../farmHelper'
import { editVillage } from '../villageActions'
import { applyFieldPlan, planField } from '../smartField'
import { villageStock } from '../villageStock'

const now = 1794630000000
const head = (x:number,z:number,id='sprinkler:test'): VillageItem => ({ kind:'sprinkler',id,x,z,r:0 })
const bed = (n:number,x:number,z:number): VillageItem => ({ kind:'plot',id:`plot:${n}`,x,z,r:0 })
function farm(): Farm {
  vi.useFakeTimers(); vi.setSystemTime(now)
  const f = createFarm(now); f.xp=10000; f.coins=10000; f.id='test-farm'; return f
}
afterEach(() => vi.useRealTimers())

describe('grass-mounted irrigation', () => {
  it('uses a circular two-cell reach including the axis boundary, not a 5×5 square', () => {
    let count=0
    for (let z=-2;z<=2;z++) for (let x=-2;x<=2;x++) if ((x || z) && reaches(head(0,0),{x,z})) count++
    expect(count).toBe(12); expect(reaches(head(0,0),{x:0,z:2})).toBe(true)
    expect(reaches(head(0,0),{x:1,z:2})).toBe(false)
  })
  it('requires an empty grass cell: buy, store a bed, install, reload, return the device', () => {
    const f=farm(); expect(buyIrrigation(f,0,now)).toBeNull()
    const saved=restoreFarm(JSON.stringify(f),now)!; expect(fieldHeads(saved.layout)).toEqual([])
    expect(villageStock(saved,'sprinkler',0).available).toBe(1)
    expect(editVillage(f,head(1,0))).toMatch(/先移走或收起/)
    expect(editVillage(f,bed(1,1,0),true)).toBeNull(); expect(editVillage(f,head(1,0))).toBeNull()
    expect(plant(f,1,'carrot',now)).toMatch(/摆放/); expect(editVillage(f,bed(1,1,0))).toMatch(/喷灌器/)
    expect(plant(f,0,'carrot',now)).toBeNull(); expect(f.plots[0]!.watered).toBe(true)
    expect(editVillage(f,bed(1,9,4))).toBeNull(); expect(irrigates(f,1)).toBe(false)
    const loaded=restoreFarm(JSON.stringify(f),now)!; expect(loaded.layout).toEqual(f.layout)
    expect(editVillage(loaded,head(1,0),true)).toBeNull(); expect(irrigates(loaded,0)).toBe(false)
    expect(loaded.plots[0]!.watered).toBe(true); expect(loaded.coins).toBe(9700)
  })
  it('rejects every overlap, including the far corner of a rotated building', () => {
    const f=farm(); const cottage:VillageItem={kind:'house',id:'house',x:0,z:0,r:1}
    expect(placementError([cottage],head(2,3))).toMatch(/农舍/)
    expect(placementError([head(2,3)],head(2,3,'sprinkler:b'))).toMatch(/喷灌器/)
    const invalid=[bed(0,2,3),head(2,3)]; expect(validLayout(invalid,f.landSlots)).toBe(false)
    expect(restoreFarm(JSON.stringify({...f,version:12,layout:invalid}),now)).toBeNull()
  })
  it('converts an empty v11 host to grass without losing its deed, level, coins or extra devices', () => {
    const f=farm(); f.version=11; f.layout=[bed(0,0,4),bed(1,1,4),head(0,4)]; f.plots[0]!.landLevel=3
    const loaded=restoreFarm(JSON.stringify(f),now)!
    expect(loaded.version).toBe(12); expect(loaded.layout).toEqual([bed(1,1,4),head(0,4)])
    expect(loaded.landSlots).toEqual(f.landSlots); expect(loaded.plots).toEqual(f.plots); expect(loaded.coins).toBe(f.coins)
    expect(restoreFarm(JSON.stringify(loaded),now)).toEqual(loaded)
    expect(editVillage(loaded,head(0,4),true)).toBeNull(); expect(villageStock(loaded,'sprinkler',0).available).toBe(1)
  })
  it('reclaims only the empty host beds on a legacy 400-plot farm with 34 devices', () => {
    const f=farm(); f.version=11; f.unlocked=400; f.landSlots=initialLandSlots(400); f.irrigation.fill(true)
    const items=initialVillage(f), beds=items.filter(i=>i.kind==='plot')
    f.layout=[...items,...f.irrigation.map((_,n) => { const b=beds[n ? n*12 : 1]!; return head(b.x,b.z,`sprinkler:${n}`) })]
    const loaded=restoreFarm(JSON.stringify(f),now)!
    expect(loaded.landSlots).toEqual(f.landSlots); expect(loaded.unlocked).toBe(400)
    expect(loaded.layout!.filter(i=>i.kind==='plot')).toHaveLength(366)
    expect(fieldHeads(loaded.layout)).toHaveLength(34); expect(validLayout(loaded.layout,loaded.landSlots)).toBe(true)
    expect(restoreFarm(JSON.stringify(loaded),now)).toEqual(loaded)
  })
  it('does not take an empty bed promised to a prepaid worker', () => {
    const f=farm(); expect(hireHelper(f,'plant','carrot',now)).toBeNull(); const slot=f.helper!.steps[0]!.slot
    f.version=11; f.irrigation[0]=true; f.layout=initialVillage(f)
    const reserved=f.layout.find(i=>i.id===`plot:${slot}`)!; f.layout.push(head(reserved.x,reserved.z))
    const loaded=restoreFarm(JSON.stringify(f),now)!; expect(loaded.layout).toContainEqual(reserved)
    expect(loaded.helper).toEqual(f.helper); expect(validLayout(loaded.layout,loaded.landSlots)).toBe(true)
  })
  it('keeps occupied beds and relocates their old sprinkler to nearby grass or inventory', () => {
    const f=farm(); plant(f,0,'carrot',now,'quick'); f.version=11; f.irrigation[0]=true
    f.layout=[bed(0,0,4),bed(1,1,4),head(0,4)]
    const loaded=restoreFarm(JSON.stringify(f),now)!; const unit=fieldHeads(loaded.layout)[0]!
    expect(loaded.plots[0]!.crop).toBe('carrot'); expect(loaded.layout).toContainEqual(bed(0,0,4))
    expect(unit).not.toEqual(head(0,4)); expect(irrigates(loaded,0)).toBe(true)
    for(let x=-2;x<=2;x++) for(let z=2;z<=6;z++) if(reaches(head(0,4),{x,z}) && !(z===4 && (x===0||x===1)))
      f.layout.push({kind:'rock',id:`rock:${x+2}-${z}`,x,z,r:0})
    const blocked=restoreFarm(JSON.stringify(f),now)!; expect(fieldHeads(blocked.layout)).toEqual([])
    expect(villageStock(blocked,'sprinkler',0).available).toBe(1); expect(blocked.plots[0]!.crop).toBe('carrot')
  })
  it('preserves freestanding devices on migration, then co-arranges them and recalculates coverage each crop season', () => {
    const f=farm(); f.version=11; f.irrigation[0]=true; f.layout=[bed(0,0,4),bed(1,8,4),bed(2,10,4),head(1,4)]
    const loaded=restoreFarm(JSON.stringify(f),now)!; expect(loaded.layout).toEqual(f.layout)
    const plan=planField(loaded.layout!,'wide'); expect(applyFieldPlan(loaded,'wide',plan)).toBeNull()
    expect(fieldHeads(loaded.layout).map(h => h.id)).toEqual([head(1,4).id]); expect(plan.coveredAfter).toBe(3); expect(validLayout(loaded.layout,loaded.landSlots)).toBe(true)
    f.seeds.strawberry=1; expect(plant(f,0,'strawberry',now)).toBeNull(); expect(f.plots[0]!.watered).toBe(true)
    expect(editVillage(f,head(1,4),true)).toBeNull(); const at=f.plots[0]!.readyAt; f.weatherSince=at+1
    expect(harvest(f,0,at)).toMatchObject({crop:'strawberry'}); expect(f.plots[0]).toMatchObject({season:2,watered:false})
  })
})
