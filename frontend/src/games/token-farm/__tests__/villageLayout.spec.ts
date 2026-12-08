import { describe, expect, it } from 'vitest'
import { createFarm, plant, restoreFarm, unlockCost } from '../engine'
import { hireHelper, settleHelper } from '../farmHelper'
import { editVillage } from '../villageActions'
import { GRID, footprint, initialVillage, nextPlotSlot, validLayout, type VillageItem } from '../villageLayout'
import { frontierPlots, initialLandSlots, plotCell } from '../land'

const now = Date.now()
const item = (kind:VillageItem['kind'],id:string,x:number,z:number,r=0) => ({kind,id,x,z,r})
describe('editable village',()=>{
  it.each([6,144,400])('templates keep all %i purchased beds independent of object placement',count=>{
    const f=createFarm(now);f.unlocked=count;f.landSlots=initialLandSlots(count);f.weeklyBadges=7;f.irrigation.fill(true,0,Math.ceil(count/12));f.decorations={gazebo:true,flowerbeds:true}
    const items=initialVillage(f);expect(validLayout(items,f.landSlots)).toBe(true)
    expect(items.filter(i=>i.kind==='plot')).toHaveLength(count)
    expect(items.filter(i=>i.kind==='sprinkler')).toHaveLength(0) // Owned devices stay in stock until placed.
    expect(restoreFarm(JSON.stringify({...f,version:11,layout:items}),now)?.landSlots).toEqual(f.landSlots)
    expect(new TextEncoder().encode(JSON.stringify({...f,version:11,layout:items})).length).toBeLessThan(384*1024)
  })
  it('moves a planted bed without restarting it; its original cell and expansion cells can then hold buildings',()=>{
    const f=createFarm(now);plant(f,0,'carrot',now);const before={...f.plots[0]},coins=f.coins
    for(let n=0;n<6;n++)expect(editVillage(f,item('plot',`plot:${n}`,10,n+5))).toBeNull()
    const home=item('house','house',0,0)
    expect(editVillage(f,home)).toBeNull();expect(footprint(home)).toEqual({w:4,d:3})
    const reload=restoreFarm(JSON.stringify(f),now)!
    expect(reload.plots[0]).toEqual(before);expect(reload.coins).toBe(coins)
    expect(reload.layout?.find(i=>i.id==='house')).toEqual(home)
    expect(footprint({...home,r:1})).toEqual({w:3,d:4})
    for(const i of [item('rock','rock:new',2,1),{...home,x:GRID.right,r:1}]){
      const raw=JSON.stringify(f);expect(editVillage(f,i)).toBeTruthy();expect(JSON.stringify(f)).toBe(raw)
    }
  })
  it('allows an empty estate including deletion of the last bed and the last core building',()=>{
    const f=createFarm(now);plant(f,0,'carrot',now);const original=initialVillage(f)
    expect(editVillage(f,original[0]!,true)).toMatch(/清除/);expect(f.version).toBe(10)
    for(const i of original)expect(editVillage(f,i,true,true)).toBeNull()
    expect(restoreFarm(JSON.stringify(f),now)?.layout).toEqual([]);expect(plant(f,0,'carrot',now)).toMatch(/摆放/)
    const slot=nextPlotSlot(f.landSlots,[])!;const coins=f.coins
    expect(editVillage(f,item('plot',`plot:${slot}`,8,12))).toBeNull();expect(f.coins).toBe(coins);expect(f.plots[0]!.crop).toBeNull()
  })
  it('does not charge for invalid or repeated placements; buys a new bed far from the frontier',()=>{
    const f=createFarm(now),s=frontierPlots(f.landSlots)[0]!,p=item('plot',`plot:${s}`,0,0),price=unlockCost(f),coins=f.coins
    expect(editVillage(f,p)).toBeTruthy();expect(f.version).toBe(10)
    p.x=12;p.z=18;expect(editVillage(f,p)).toBeNull();expect(editVillage(f,p)).toBeNull();expect(f.coins).toBe(coins-price);expect(f.unlocked).toBe(7)
    const c=plotCell(s);expect(editVillage(f,item('rock','rock:test',c.column,c.row))).toBeNull()
  })
  it('skips and refunds deleted helper targets even if immediately rebuilt; moving others keeps the contract readable',()=>{
    const f=createFarm(now);expect(hireHelper(f,'plant','carrot',now)).toBeNull();const job=f.helper!,coins=f.coins,seeds=f.seeds.carrot
    const [a,b]=initialVillage(f);expect(editVillage(f,a!,true)).toBeNull();expect(editVillage(f,a!)).toBeNull();expect(editVillage(f,{...b!,x:11,z:9})).toBeNull()
    const reload=restoreFarm(JSON.stringify(f),now)!;expect(reload.helper).toBeTruthy();settleHelper(reload,job.homeAt+1)
    expect(reload.coins).toBe(coins+2);expect(reload.seeds.carrot).toBe(seeds+1);expect(reload.plots[0]!.crop).toBeNull();expect(reload.plots[1]!.crop).toBe('carrot')
  })
  it('rejects corrupt or future layouts instead of resetting an estate',()=>{
    const f=createFarm(now),items=initialVillage(f),a=items[0]!
    for(const layout of [undefined,{},[a,a],[{...a,x:Infinity}],[{...a,kind:'constructor'}],[{...a,id:'plot:300'}],[a,{...items[1]!,x:a.x,z:a.z}]])expect(restoreFarm(JSON.stringify({...f,version:11,layout}),now)).toBeNull()
    expect(restoreFarm(JSON.stringify({...f,version:13,layout:[]}),now)).toBeNull()
  })
})
