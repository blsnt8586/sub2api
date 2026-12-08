import {describe,it,expect} from 'vitest'
import {boxContact,ovalContact} from '../rules/contact'
import {GameSimulation} from '../rules/simulation'

function encounter(range:number, crateZ:number, enemyZ:number, startX=0, vx=0){
  const game=new GameSimulation(),s=game.state, z=8
  s.enemies=[{...s.enemies[0],alive:true,x:0,z:z+enemyZ,speed:0,radius:.3,hp:30,maxHp:30}]
  s.obstacles=[{...s.obstacles[0],x:0,z:z+crateZ,radius:.3,hp:30}];s.gates=[];s.pickups=[]
  s.bullets=[{id:43,x:startX,z,vx,vz:32,damage:7,remainingRange:range,alive:true}];s.player.shotCooldown=1;game.start();game.update(.05);return s
}
describe('contact along the travelled path',()=>{
  it('intersects a diagonal that ends outside, but not an empty corner of a rounded hull',()=>{
    expect(ovalContact(-1,0,2,0,.3,.3)).toBeCloseTo(.35)
    expect(ovalContact(.45,.45,0,.1,.5,.5)).toBe(Infinity)
    expect(boxContact(.45,.45,0,.1,.5,.5)).toBe(0)
  })
  it('handles parallel edges, stationary overlapping points and moving away',()=>{
    expect(boxContact(.5,-2,0,2,.5,.5)).toBe(.75)
    expect(boxContact(.51,-2,0,2,.5,.5)).toBe(Infinity)
    expect(ovalContact(0,0,0,0,.3,.4)).toBe(0)
    expect(ovalContact(.6,0,.3,0,.5,.5)).toBe(Infinity)
  })
  it('stops at first impact on the actual angled shot, independent of endpoint or array order',()=>{
    const s=encounter(3,1.5,.65,-1,44)
    expect(s.enemies[0].hp).toBe(23);expect(s.obstacles[0].hp).toBe(30)
    expect(s.events.find(e=>e.type==='enemyHit')).toMatchObject({x:expect.any(Number)})
  })
  it('resolves cover and clips the last partial step at maximum range',()=>{
    expect(encounter(.53,1,1.2).obstacles[0].hp).toBe(23)
    const short=encounter(.48,1,1.2);expect(short.bullets).toHaveLength(0);expect(short.obstacles[0].hp).toBe(30);expect(short.enemies[0].hp).toBe(30)
  })
  it('charges the gate under an airborne bullet after the player has changed lanes',()=>{
    const game=new GameSimulation(),s=game.state;s.enemies=[];s.obstacles=[];s.pickups=[]
    const left=s.gates.find(g=>g.side===-1)!;s.player.x=1.5;s.player.shotCooldown=1;game.setMove(1)
    s.bullets=[{id:41,x:left.x,z:left.z-.6,vx:0,vz:32,damage:7,remainingRange:4,alive:true}]
    game.start();game.update(1/60);expect(left.shotCharge).toBe(1);expect(s.gates.find(g=>g.side===1)?.shotCharge).toBe(0)
  })
  it('hits a closing target along its path but not beyond a clipped final step',()=>{
    function crossing(range:number){const game=new GameSimulation(),s=game.state;s.obstacles=[];s.gates=[];s.pickups=[]
      const e={...s.enemies[0],x:0,z:8.8,radius:.3,speed:5,hp:30};s.enemies=[e];s.player.shotCooldown=1
      s.bullets=[{id:8,x:0,z:8,vx:0,vz:10,remainingRange:range,alive:true,damage:7}];game.start();game.update(.05);return e.hp}
    expect(crossing(.19)).toBe(30);expect(crossing(.21)).toBe(23)
  })
  it('does not collect an oval pickup through its empty corner, then collects once on entry',()=>{
    const game=new GameSimulation(),s=game.state;s.gates=[];s.enemies=[];s.obstacles=[]
    const item={...s.pickups[0],type:'bomb' as const,negative:false,x:1.12,z:s.player.z+1.4};s.pickups=[item]
    game.start();game.update(1/60);expect(item.collected).toBe(false)
    game.setMove(.56);for(let i=0;i<15;i++)game.update(1/60)
    expect(item.collected).toBe(true);expect(s.player.bombCharges).toBe(1)
  })
  it('consumes a shield exactly once on crate contact and retains the escape-line rule',()=>{
    const game=new GameSimulation(),s=game.state;s.gates=[];s.pickups=[];s.player.shield=1;s.player.shotCooldown=1
    const box={...s.obstacles[0],x:s.player.x,z:s.player.z+.5};s.obstacles=[box]
    const escape={...s.enemies[0],x:1.8,z:s.player.z-1,speed:0};s.enemies=[];game.start();game.update(1/60)
    expect(box.alive).toBe(false);expect(s.player.shield).toBe(0);expect(s.player.hp).toBe(4)
    s.enemies=[escape];game.update(1/60);game.update(1/60);expect(s.player.hp).toBe(3);expect(escape.alive).toBe(false)
  })
  it('emits a rate boost only when the purified faster-fire gate is collected',()=>{
    const game=new GameSimulation(),s=game.state,pair=s.gates.filter(g=>g.pairId===0);s.enemies=[];s.obstacles=[];s.pickups=[]
    const fast=pair.find(g=>g.side===-1)!;fast.type='fireRate';fast.amount=.8;fast.negative=false;fast.label='射速 +0.8'
    const slow=pair.find(g=>g.side===1)!;slow.type='fireRateDown';slow.negative=true
    s.player.z=fast.z-.02;game.setMove(-1);game.start();game.update(.05)
    expect(s.events.find(e=>e.type==='fireRateBoost')).toMatchObject({amount:.8})
    expect(s.player.shotsPerSecond).toBeCloseTo(5.6)
  })
  it('selects the gate at crossing time rather than the far end of a lateral step',()=>{
    const game=new GameSimulation(),s=game.state, gates=s.gates.slice(0,2);s.gates=gates;s.enemies=[];s.pickups=[];s.obstacles=[]
    s.player.z=gates[0].z-.02;s.player.x=-.6;game.setMove(1);game.start();game.update(.05)
    expect(s.player.x).toBeGreaterThan(.32);expect(s.events.find(e=>e.type==='gate')).toMatchObject({label:gates.find(g=>g.side===-1)!.label})
  })
})
