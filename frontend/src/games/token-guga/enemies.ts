import * as T from 'three'
import { PaintedMesh } from './mesh-kit'
import type { EnemyState } from './rules/types'

export const SPECIES = ['grunt','tank','sprinter','flyer'] as const
export type Species = typeof SPECIES[number]
const iron='#233141', joints='#384555', bone='#fff0c8', brass='#e7ad62', black='#162434'
const front: [number,number,number] = [Math.PI/2,0,0]
/** All opponents face +Z, toward the player. Each species has a chassis, two animated rigs and optics. */
function sculpt(kind:Species) {
  const body=new PaintedMesh(), left=new PaintedMesh(), right=new PaintedMesh(), lights=new PaintedMesh()
  if(kind==='grunt') { // Salvage crab: domed shell, bolted faceguard, two opening pincers.
    body.orb('#b74735',[0,.68,0],[.40,.37,.35]); body.armor(iron,[0,.55,.22],[.58,.26,.25]);
    body.plate('#e77747',[[-.32,.10],[-.23,.28],[.23,.28],[.32,.10],[.22,-.06],[-.22,-.06]],.12,[0,.74,.2]);
    body.armor(black,[0,.78,.355],[.46,.13,.1]);lights.box('#fff19e',[0,.79,.415],[.29,.044,.03]);
    for(const s of [-1,1]) {
      const limb=s<0?left:right
      body.beam('#773c35',[s*.22,.91,.24],[s*.33,.78,.26],.045);body.box('#eab883',[s*.26,.94,.19],[.095,.032,.12],[0,0,-s*.43]);
      for(let n=0;n<3;n++)body.box('#8b7566',[s*(.06+n*.05),.55,.354],[.022,.10,.023]);
      body.pipe(brass,[s*.24,.67,.355],[.043,.04,.043],front,6)
      for(let i=0;i<2;i++) {body.beam(iron,[s*.25,.48,-.19+i*.33],[s*.43,.18,-.24+i*.39],.1);body.armor('#a74633',[s*.43,.12,-.22+i*.39],[.14,.12,.18])}
      limb.beam(joints,[s*.26,.65,0],[s*.44,.56,.16],.13)
      limb.orb('#db6142',[s*.46,.59,.19],[.14,.18,.17]);limb.plate(brass,[[0,0],[s*.1,.18],[s*.08,.29],[-s*.035,.14]],.1,[s*.47,.61,.18]);
      limb.plate('#ff9b66',[[0,0],[-s*.09,.12],[-s*.07,.22],[s*.03,.12]],.09,[s*.44,.61,.25]);
    }
  } else if(kind==='tank') { // Riveted tracked tortoise, hot furnace recessed between its shoulders.
    body.armor('#31574d',[0,.65,0],[.99,.59,.75]);body.orb('#427666',[0,.94,-.05],[.49,.31,.43]);
    body.plate('#718d71',[[-.40,0],[-.27,.29],[.27,.29],[.4,0],[.25,-.12],[-.25,-.12]],.13,[0,.83,.25]);
    body.armor(iron,[0,.59,.42],[.48,.27,.09]);for(let i=-1;i<=1;i++) lights.box('#ffd67f',[i*.12,.59,.477],[.055,.16,.02]);
    for(const s of [-1,1]) {const tread=s<0?left:right;
      for(let n=0;n<3;n++) {body.box('#6d604b',[s*.45,.80+n*.07,.425],[.17,.028,.015],[0,0,s*.3]);body.pipe('#b5bd9a',[s*(.18+n*.055),.99,.385],[.018,.027,.018],front,6)}
      body.armor('#c8a061',[s*.45,.79,.02],[.25,.39,.8],[0,0,-s*.16]);body.box('#f8dab0',[s*.46,.99,.1],[.19,.035,.22]);
      tread.armor(black,[s*.43,.28,0],[.27,.38,.91]);for(let i=0;i<4;i++) {tread.pipe('#8e7755',[s*.567,.28,-.31+i*.205],[.09,.03,.09],[0,0,Math.PI/2]);tread.box(joints,[s*.43,.13,-.33+i*.21],[.29,.09,.11])}
      body.pipe(iron,[s*.23,1.18,-.23],[.08,.31,.08]);body.pipe(brass,[s*.23,1.34,-.23],[.09,.045,.09]);lights.box('#ffe6a4',[s*.33,.86,.42],[.09,.06,.02]);
    }
  } else if(kind==='sprinter') { // Lean jackal outrider, rear-swept blades and opposing articulated legs.
    body.orb('#37435b',[0,.72,-.06],[.21,.27,.33],[-.42,0,0]);body.armor('#cee0df',[0,.97,.12],[.38,.33,.38],[-.2,0,0]);
    body.plate(iron,[[-.19,.10],[0,.02],[.19,.10],[.11,-.12],[0,-.22],[-.11,-.12]],.09,[0,1,.27]);
    for(const s of [-1,1]) {const leg=s<0?left:right;
      body.armor('#325668',[s*.145,.81,.14],[.13,.13,.23]);leg.armor('#8dc7cd',[s*.23,.31,.12],[.15,.20,.12],[-.4,0,0]);
      body.beam('#e8e2c4',[s*.13,1.12,.18],[s*.24,1.31,.16],.038);leg.box('#648498',[s*.2,.1,.19],[.11,.055,.11]);
      body.plate('#35aaba',[[0,0],[s*.16,.37],[-s*.03,.27],[-s*.08,.04]],.1,[s*.13,1.04,.05]);lights.box('#9affff',[s*.105,1.01,.37],[.13,.046,.03],[0,0,s*.22]);
      body.beam('#52bcc7',[s*.17,.83,-.02],[s*.37,.66,-.39],.095);body.beam(bone,[s*.37,.66,-.39],[s*.39,.75,-.57],.045);
      leg.beam('#3b5061',[s*.11,.66,-.03],[s*.25,.40,.15],.145);leg.orb(brass,[s*.25,.4,.15],[.09,.09,.09]);leg.beam('#7fa2ae',[s*.25,.36,.14],[s*.2,.14,-.12],.085);leg.armor(iron,[s*.2,.09,.02],[.15,.12,.32]);
    }
  } else { // Violet manta: swept wings, turbine pods, a single suspended optic and tail.
    body.orb('#5b437d',[0,.28,0],[.226,.24,.39]);body.orb('#dac4df',[0,.35,.16],[.18,.19,.23]);body.orb(iron,[0,.25,.34],[.143,.14,.08]);lights.orb('#ff98d2',[0,.26,.407],[.089,.087,.044]);
    body.beam(brass,[0,.3,-.24],[0,.4,-.57],.065);
    for(const s of [-1,1]) {const wing=s<0?left:right;
      wing.plate('#8554a5',[[0,0],[s*.23,.14],[s*.51,.26],[s*.39,-.01],[s*.20,-.13]],.23,[s*.10,.30,-.15]);
      wing.plate('#ac86bd',[[0,0],[s*.17,.13],[s*.35,.17],[s*.18,.025]],.042,[s*.15,.34,.104]);
      wing.plate('#433659',[[0,0],[s*.17,.105],[s*.15,.05],[-s*.01,-.04]],.028,[s*.22,.30,.107]);
      wing.pipe('#8f79a6',[s*.295,.26,.10],[.113,.15,.113],front);wing.pipe(black,[s*.295,.26,.185],[.083,.024,.083],front);wing.pipe('#e5afda',[s*.295,.26,.204],[.04,.022,.04],front);
      wing.beam('#dfb1d7',[s*.18,.42,.07],[s*.55,.54,-.12],.045);wing.pipe(iron,[s*.32,.26,-.10],[.095,.34,.095],front);wing.pipe('#d88fc2',[s*.32,.26,-.28],[.076,.035,.076],front)
    }
  }
  return [body.bake(),left.bake(),right.bake(),lights.bake()]
}
// One rigid low-poly silhouette per distant opponent. Close contacts keep all moving parts.
function distant(kind: Species) {
  const p=new PaintedMesh()
  if(kind==='grunt'){p.orb('#c95b3f',[0,.66,0],[.4,.36,.36]);for(const s of [-1,1])p.armor('#dc8958',[s*.43,.61,.15],[.22,.35,.25]);p.box(iron,[0,.79,.33],[.49,.14,.11]);p.box('#ffd493',[0,.80,.395],[.33,.047,.04])}
  if(kind==='tank'){p.armor('#4d7565',[0,.73,0],[.98,.77,.80]);for(const s of [-1,1]){p.box(black,[s*.43,.28,0],[.26,.41,.94]);p.box(brass,[s*.43,.8,.17],[.23,.36,.57]);p.pipe(iron,[s*.22,1.17,-.18],[.07,.34,.07])}p.box('#feb658',[0,.62,.415],[.37,.14,.04])}
  if(kind==='sprinter'){p.armor('#669fa7',[0,.78,.07],[.36,.48,.47]);for(const s of [-1,1]){p.beam('#41afbd',[s*.10,1,.1],[s*.25,1.38,-.04],.1);p.beam(joints,[s*.10,.64,0],[s*.23,.15,.05],.12)}p.box(bone,[0,1,.25],[.27,.055,.05])}
  if(kind==='flyer'){p.orb('#775887',[0,.31,.03],[.22,.22,.32]);for(const s of [-1,1])p.plate('#9866ad',[[0,0],[s*.49,.23],[s*.31,-.07]],.16,[s*.1,.3,-.1]);p.orb('#ffabdc',[0,.29,.34],[.093,.093,.04])}
  return p.bake()
}
const capacity=220, white=new T.Color(0xffffff), flash=new T.Color(2.8,2,1.4)
export class EnemyFleet {
  readonly root=new T.Group()
  private readonly rigs=new Map<Species,T.InstancedMesh[]>()
  private readonly distantRigs=new Map<Species,T.InstancedMesh>()
  private readonly pose=new T.Object3D()
  constructor() {
    const metal=new T.MeshStandardMaterial({vertexColors:true,metalness:.4,roughness:.42}), optics=new T.MeshBasicMaterial({vertexColors:true,toneMapped:false})
    for(const k of SPECIES) {const meshes=sculpt(k).map((g,i)=>{const m=new T.InstancedMesh(g,i===3?optics:metal,capacity);m.instanceMatrix.setUsage(T.DynamicDrawUsage);m.frustumCulled=false;m.count=0;this.root.add(m);return m});this.rigs.set(k,meshes)
      const proxy=new T.InstancedMesh(distant(k),metal,capacity);proxy.instanceMatrix.setUsage(T.DynamicDrawUsage);proxy.count=0;proxy.frustumCulled=false;this.root.add(proxy);this.distantRigs.set(k,proxy)
    }
  }
  update(enemies:readonly EnemyState[], playerZ:number, xScale:number,time:number) {
    const counts={grunt:0,tank:0,sprinter:0,flyer:0}, far={...counts};const d=this.pose
    for(const e of enemies) {
      if(e.archetype==='boss') continue
      const k=e.archetype
      if(e.z-playerZ>32){const i=far[k]++;if(i>=capacity)continue;d.position.set(e.x*xScale,e.altitude,playerZ-e.z);d.rotation.set(0,0,0);d.updateMatrix();this.distantRigs.get(k)!.setMatrixAt(i,d.matrix);continue}
      const i=counts[k]++;if(i>=capacity)continue
      const phase=time*({grunt:7,tank:4,sprinter:13,flyer:5}[k])+e.movementPhase, s=Math.sin(phase)
      const baseY=e.altitude+(k==='flyer'?s*.09:k==='sprinter'?Math.abs(s)*.085:.014*Math.abs(s));const rig=this.rigs.get(k)!
      for(let j=0;j<rig.length;j++) {
        const side=j===1?-1:j===2?1:0;d.position.set(e.x*xScale,baseY,playerZ-e.z)
        d.rotation.set(0,0,0); if(k==='sprinter'&&side){d.rotation.x=side*s*.32;d.position.z-=Math.sin(d.rotation.x)*.58}
        if(k==='grunt'&&side)d.rotation.z=side*(.06+s*.10)
        if(k==='flyer'){d.rotation.z=s*.065+side*s*.16;d.rotation.y=Math.cos(phase*.6)*.12}
        if(k==='tank'&&side)d.position.z+=side*s*.026
        d.updateMatrix();rig[j].setMatrixAt(i,d.matrix);if(j===0)rig[j].setColorAt(i,e.hitFlash>0?flash:white)
      }
    }
    for(const [k,m] of this.distantRigs){m.count=Math.min(capacity,far[k]);m.instanceMatrix.needsUpdate=true}
    for(const [k,rig] of this.rigs) for(const m of rig){m.count=Math.min(capacity,counts[k]);m.instanceMatrix.needsUpdate=true;if(m.instanceColor)m.instanceColor.needsUpdate=true}
  }
}

/** Single transparent batch, also on devices where shadow maps are disabled. */
export function contactShadows(cap:number) {
  const material=new T.ShaderMaterial({transparent:true,depthWrite:false,uniforms:{ink:{value:new T.Color('#173846')}},
    vertexShader:'varying vec2 v;void main(){v=uv*2.-1.;gl_Position=projectionMatrix*modelViewMatrix*instanceMatrix*vec4(position,1.);}',
    fragmentShader:'uniform vec3 ink;varying vec2 v;void main(){float a=1.-smoothstep(.13,1.,dot(v,v));gl_FragColor=vec4(ink,a*.38);\n#include <colorspace_fragment>\n}'})
  const geo=new T.PlaneGeometry(2,2);geo.rotateX(-Math.PI/2);const m=new T.InstancedMesh(geo,material,cap);m.instanceMatrix.setUsage(T.DynamicDrawUsage);m.count=0;m.frustumCulled=false;m.renderOrder=1;return m
}
