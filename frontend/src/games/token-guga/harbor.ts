import * as T from 'three'
import { PaintedMesh } from './mesh-kit'

const concrete='#a1aca3', black='#2c4147', rust='#aa5136', ochre='#dfaa59', cream='#e5dec1'
/** Coastal landmarks are off the road. No decorative model participates in collision. */
export function harbor() {
  const h=new PaintedMesh(), optics=new PaintedMesh()
  // Working quay: stacked corrugated freight boxes and two lattice gantry cranes.
  h.box('#556768',[-24,-.48,-47],[18,.7,34]);
  for(let k=0;k<11;k++){const z=-62+k*3;h.pipe('#504c43',[-15.6,-1.8,z],[.33,2.6,.33]);h.pipe('#504c43',[-23,-1.8,z],[.3,2.6,.3]);h.armor(black,[-14.96,-.81,z],[.29,.93,.66]);h.box('#c19f68',[-14.80,-.57,z],[.04,.22,.53]);if(k%2===0){h.pipe(black,[-15.75,.13,z],[.18,.4,.18]);h.pipe(ochre,[-15.75,.33,z],[.24,.12,.24])}}
  for(let k=0;k<6;k++){const x=-31+k*2.8;h.pipe('#5a5953',[x,-1.7,-30.4],[.42,2.5,.42]);h.beam('#67706b',[x,-.65,-30.5],[x+1.9,-2.65,-30.5],.16)}
   h.box(black,[-15.1,-.65,-47],[.4,.4,34]);
  for(let i=0;i<11;i++) {const x=-26+(i%3)*3.0,z=-55+Math.floor(i/3)*6.1, ht=i%3===1?2:1
    for(let j=0;j<ht;j++) {const c=['#73948d','#ae6553','#c69c62','#607c8b'][(i+j)%4],y=.8+j*2.05
      h.box(c,[x,y,z],[2.8,2,5.5]); for(let k=0;k<8;k++)h.box(c,[x+1.41,y,z-2.4+k*.68],[.09,1.7,.12]);h.box(black,[x,y+1,z],[2.84,.08,5.53]);for(const s of [-1,1])h.box(cream,[x+s*.61,y,z+2.77],[.055,1.76,.035]);
    }
  }
  for(const z of [-49,-67]) {for(const dz of [-2.3,2.3]) {for(const x of [-28,-18]) {h.beam(rust,[x,0,z+dz],[x,10,z+dz],.48);h.box(black,[x,.3,z+dz],[1,.65,1])}
    h.beam(ochre,[-29,10,z+dz],[-12,10,z+dz],.35);h.beam(ochre,[-29,12,z+dz],[-12,12,z+dz],.23);
    for(let i=0;i<8;i++)h.beam(ochre,[-29+i*2.1,10+(i%2)*2,z+dz],[-26.9+i*2.1,12-(i%2)*2,z+dz],.16)
  } h.box('#556c70',[-17,9.4,z],[1.7,1.3,4.8]);h.box('#afd3c9',[-16.1,9.5,z],[.12,.54,3]);for(const dz of [-1,1])h.beam(black,[-13,10,z+dz],[-13,5.7,z+dz],.06);h.box(ochre,[-13,5.7,z],[.6,.23,2.5])}
  // Breakwater and a striped Fresnel lighthouse, with a glazed lantern gallery.
  const x=20,z=-57
  h.add(new T.IcosahedronGeometry(1,1),'#758780',[x,-2,z],[8,3.2,9]);h.pipe(concrete,[x,1.2,z],[2.3,.65,2.3]);
  for(let i=0;i<5;i++)h.add(new T.CylinderGeometry(1.6-(i+1)*.13,1.6-i*.13,1.65,16),i%2?rust:cream,[x,2.3+i*1.65,z]);
  h.pipe(black,[x,9.82,z],[1.55,.24,1.55]);h.pipe('#467276',[x,10.6,z],[.9,1.5,.9]);optics.pipe('#ffe291',[x,10.65,z],[.94,.43,.94]);
  for(let i=0;i<8;i++){const a=i*Math.PI/4;h.pipe(black,[x+Math.cos(a),10.6,z+Math.sin(a)],[.065,1.55,.065]);h.pipe(cream,[x+Math.cos(a)*1.43,10.16,z+Math.sin(a)*1.43],[.04,.63,.04])}
  h.add(new T.ConeGeometry(1.45,1,12),rust,[x,11.85,z]);h.pipe(black,[x,12.7,z],[.065,1.2,.065]);
  for(let k=0;k<32;k++){const a=k*2.39996,r=3+(k%6)*.78;h.add(new T.IcosahedronGeometry(1,0),['#536c69','#78837b','#647874','#8b8d7a'][k%4],[x+Math.cos(a)*r,-1.8+1.2*(1-r/8),z+Math.sin(a)*r],[1.3+k%3*.32,.9+k%4*.23,1.4], [0,a,0]);}
  h.box(cream,[x+2,1.9,z+1],[2.6,1.7,3]);h.box(rust,[x+2,2.86,z+1],[2.9,.3,3.4]);
  const root=new T.Group();root.add(new T.Mesh(h.bake(),new T.MeshStandardMaterial({vertexColors:true,metalness:.22,roughness:.65})),new T.Mesh(optics.bake(),new T.MeshBasicMaterial({vertexColors:true})));return root
}
/** Continuous 12 m shoulder modules: expansion joints, reflectors and riveted outriggers. */
export function bridgeFittings(width:number) {
  const b=new PaintedMesh()
  for(const side of [-1,1]) {const x=side*(width+.3);b.box(black,[x,.08,0],[.52,.13,12]);
    b.beam('#aa9382',[x,.23,0],[x,1.22,-2.95],.068);b.beam('#aa9382',[x,1.22,-2.95],[x,.23,-5.9],.068);
    b.beam('#aa9382',[x,.23,0],[x,1.22,2.95],.068);b.beam('#aa9382',[x,1.22,2.95],[x,.23,5.9],.068);
    b.armor(black,[x,1.41,0],[.34,.28,.52]);b.box('#ffd381',[x,1.45,.27],[.24,.10,.035]);b.box('#ffe3ac',[x-side*.175,1.45,0],[.02,.09,.31]);
    for(let j=0;j<6;j++)b.box(j%2?black:ochre,[x-side*.31,.05,j*.22-1],[.35,.08,.19],[0,side*.36,0]);
    b.box('#455456',[side*3.8,.009,0],[.75,.018,.46]);for(let k=0;k<5;k++)b.box('#88918b',[side*3.8,.021,k*.08-.16],[.71,.015,.025]);
  }
  const g=b.bake(), mesh=new T.InstancedMesh(g,new T.MeshStandardMaterial({vertexColors:true,metalness:.4,roughness:.55}),22),m=new T.Matrix4()
  for(let i=0;i<22;i++)mesh.setMatrixAt(i,m.makeTranslation(0,0,12-i*12));return mesh
}

/** Sparse, deliberately irregular silhouettes at the horizon. Baked into one draw. */
export function coastalIslands(){
  const coast=new PaintedMesh()
  for(let i=0;i<6;i++){
    const x=(i%2?1:-1)*(65+i*14),z=-109-i*27
    for(let j=0;j<6;j++){const a=j*2.399+i,cx=x+Math.cos(a)*j*2.8,cz=z+Math.sin(a)*j*2.4,peak=3+((i+j*3)%7)
      coast.add(new T.IcosahedronGeometry(1,1),'#637674',[cx,-3.5,cz],[8+j*.75,peak+2,9+j],[0,a,0]);
      coast.add(new T.IcosahedronGeometry(1,0),['#3c6351','#486c55','#5e7759'][j%3],[cx,peak*.45-1.3,cz],[6.8+j*.42,peak*.65,7.4+j],[.1,a,0]);
      if(j%2===0){const y=peak*.91-1;coast.beam('#6d7054',[cx,y,cz],[cx+.45,y+3.1,cz],.18)
        for(let f=0;f<6;f++){const theta=a+f*Math.PI/3;coast.orb('#386449',[cx+.45+Math.sin(theta)*.74,y+3.1,cz+Math.cos(theta)*.74],[.24,.15,1.16],[-.25,theta,.02])}}
    }
  }
  return new T.Mesh(coast.bake(),new T.MeshStandardMaterial({vertexColors:true,roughness:.92,flatShading:true}))
}
export function pilotBoat(){
  const b=new PaintedMesh(),root=new T.Group();b.orb('#344d57',[0,0,0],[1.28,.54,3.7]);b.orb('#bc5a39',[0,.20,0],[1.31,.36,3.63]);
  b.armor('#bcae88',[0,.45,.2],[2.05,.18,5.7]);b.armor('#d5cbb0',[0,1.07,.05],[1.65,1.13,2.32]);b.armor('#466a74',[0,1.48,.05],[1.70,.45,2.36]);b.box('#e4d9bd',[0,1.78,.05],[1.93,.15,2.57]);
  for(const s of [-1,1]){for(let i=-1;i<=1;i++)b.box(cream,[s*.86,1.47,i*.65],[.04,.46,.085]);for(let i=0;i<4;i++){b.pipe(black,[s*1.25,.23,-1.6+i*1.05],[.22,.13,.22],[0,0,Math.PI/2]);b.pipe('#d3ba90',[s*1.03,.76,-1.8+i*1.23],[.027,.5,.027])}b.beam(cream,[s*1.03,1,-1.8],[s*1.03,1,1.89],.046)}
  b.pipe(black,[0,2.32,.1],[.045,1.18,.045]);b.box(cream,[0,2.69,.1],[.84,.07,.07]);b.pipe(ochre,[0,2.99,.1],[.08,.14,.08]);b.pipe('#6d5847',[.43,1.56,1.46],[.14,.82,.14]);
  root.add(new T.Mesh(b.bake(),new T.MeshStandardMaterial({vertexColors:true,metalness:.25,roughness:.49})));root.position.set(-14,-2.28,-29);root.rotation.y=-.66;return root
}
