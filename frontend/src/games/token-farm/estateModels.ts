import * as THREE from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'
import { BUILDINGS, type BuildingId, type BuildingLevels } from './engine'
import { POND_CENTER } from './worldLayout'
import { BUILDING_SITES } from './buildingLayout'

type Mesh = THREE.Mesh
type Parent = THREE.Object3D
interface Primitives {
  cube: (p: Parent, color: string, x: number, y: number, z: number, w: number, h: number, d: number) => Mesh
  ball: (p: Parent, color: string, x: number, y: number, z: number, sx: number, sy?: number, sz?: number) => Mesh
  mesh: (p: Parent, geometry: THREE.BufferGeometry, color: string, x: number, y: number, z: number, sx: number, sy: number, sz: number, shadow?: boolean) => Mesh
  cone: THREE.BufferGeometry
  cylinder: THREE.BufferGeometry
  stem: (p: Parent, x: number, y: number, z: number, h: number, color?: string) => Mesh
  leaf: (p: Parent, x: number, y: number, z: number, angle: number, size?: number, color?: string) => Mesh
}

/** Additions are real geometry, sharing the established farm material and model library. */
export function createEstateUpgrades(parent: Parent, {cube,ball,mesh,cone,cylinder,stem,leaf}: Primitives, scenery: { setGardenLevel(level:number):void }) {
  const roots = new Map<BuildingId, THREE.Group>()
  for(const item of BUILDINGS){const root=new THREE.Group();root.name=`upgrade-${item.id}`;parent.add(root);roots.set(item.id,root)}
  const signatures = new Map<BuildingId,number>()
  const batches=new Map<BuildingId,THREE.BufferGeometry[]>()
  const timber='#a98759',cream='#f6dfac',green='#82916b'
  function bench(root:Parent,x:number,z:number,rotation=0){const g=new THREE.Group();g.position.set(x,.25,z);g.rotation.y=rotation;root.add(g);cube(g,timber,0,.45,0,1.35,.12,.46);cube(g,timber,0,.8,-.2,1.35,.5,.09);for(const side of [-1,1])cube(g,'#6c8171',side*.5,.23,0,.09,.46,.3)}
  function trellis(root:Parent,x:number,z:number,width:number){for(const side of [-1,1])cube(root,timber,x+side*width/2,1.1,z,.11,1.7,.11);cube(root,timber,x,1.99,z,width+.35,.12,.2);for(let j=0;j<7;j++){const xx=x-width/2+j*width/6;cube(root,timber,xx,1.99,z,.06,.06,.8);for(let k=0;k<3;k++){stem(root,xx,.25,z,.5+k*.4);ball(root,k%2?'#dda3b1':'#eedab2',xx+Math.sin(j+k)*.15,1.5+k*.17,z,.09,.055,.09)}}}
  function house(root:THREE.Group,stage:number){
    root.position.set(-6.8,.25,-10)
    // A covered porch, balustrade and flower boxes enlarge the home's silhouette.
    cube(root,timber,0,.07,2,4,.15,1.25)
    for(const x of [-1.8,1.8]){cube(root,timber,x,1,2.45,.11,2,.11);cube(root,cream,x*.55,.7,2.5,1.4,.08,.08);for(let j=0;j<6;j++)cube(root,cream,x*.55+(j-2.5)*.22,.45,2.5,.045,.5,.045)}
    const awning=cube(root,'#bc6048',0,2.1,2,4.3,.13,1.5);awning.rotation.x=.12
    for(const x of [-1.5,1.5]){cube(root,timber,x,.3,2.65,.75,.26,.32);for(let j=0;j<5;j++){leaf(root,x+(j-2)*.12,.47,2.65,j,.14);ball(root,j%2?'#d77c97':'#f0ce76',x+(j-2)*.12,.62,2.65,.085)}}
    if(stage<3)return
    // Transparent glazed conservatory beside the house, with a pitched timber frame.
    const glass = new THREE.MeshStandardMaterial({color:'#b8e0d4',transparent:true,opacity:.5,roughness:.25,depthWrite:false})
    ownedMaterials.push(glass)
    const geometry=new THREE.BoxGeometry(2.2,1.75,2.7);ownedGeometry.push(geometry)
    const room=new THREE.Mesh(geometry,glass);room.position.set(-3,1.05,.1);root.add(room)
    const paneGeometry=new THREE.BoxGeometry(1.35,.025,2.75);ownedGeometry.push(paneGeometry)
    for(const side of [-1,1]){const pane=new THREE.Mesh(paneGeometry,glass);pane.position.set(-3+side*.6,2.2,.1);pane.rotation.z=-side*.4;root.add(pane)}
    cube(root,timber,-3,.15,.1,2.4,.3,2.9)
    for(const x of [-4.15,-1.85])for(const z of [-1.3,1.5])cube(root,cream,x,1.1,z,.08,2,.08)
    for(let j=0;j<5;j++){const z=-1.3+j*.7;for(const side of [-1,1]){const beam=cube(root,cream,-3+side*.6,2.2,z,1.4,.08,.08);beam.rotation.z=-side*.4}}
    cube(root,cream,-3,2.45,.1,.09,.09,3)
    for(let j=0;j<3;j++){mesh(root,cylinder,'#b57d5c',-3.5+j*.5,.45,.1,.15,.32,.15);leaf(root,-3.5+j*.5,.75,.1,j*2,.25)}
    bench(root,1.9,3.15);trellis(root,-3,3.2,2)
  }
  function workshop(root:THREE.Group,stage:number){
    root.position.set(-1,.25,-10)
    cube(root,timber,2.05,.65,0,1.5,1.3,1.8);const roof=cube(root,'#b57d5c',2.05,1.4,0,1.8,.13,2.1);roof.rotation.z=-.1
    for(let y=.25;y<1.25;y+=.35)cube(root,'#bd8d57',2.05,y,1,1.5,.08,.35)
    for(let j=0;j<6;j++){const x=1.5+j%3*.5,y=.45+Math.floor(j/3)*.36;cube(root,'#b58a55',x,y,1,.35,.28,.35)}
    if(stage<3)return
    cube(root,cream,-.15,1.05,-.6,2.7,2.1,1.5)
    for(const side of [-1,1]){const roof=cube(root,'#b57d5c',-.15+side*.7,2.25,-.6,1.65,.14,1.9);roof.rotation.z=-side*.35}
    cube(root,timber,-1.9,.7,.9,1.2,.12,.65);for(const x of [-2.35,-1.45])cube(root,timber,x,.35,.9,.08,.7,.5)
    for(let j=0;j<4;j++)ball(root,['#d39555','#c96d78','#e8bb56'][j%3]!, -2.3+j*.23,.85,.9,.09,.12,.09)
  }
  function windmill(root:THREE.Group,stage:number){
    root.position.set(6.8,.25,-9.8)
    for(let i=0;i<12;i++){const a=i*Math.PI/6;cube(root,timber,Math.sin(a)*1.25,1.1,Math.cos(a)*1.25,.55,.12,.5).rotation.y=a;cube(root,timber,Math.sin(a)*1.6,1.45,Math.cos(a)*1.6,.06,.7,.06);cube(root,cream,Math.sin(a)*1.6,1.82,Math.cos(a)*1.6,.78,.06,.06).rotation.y=a}
    for(const side of [-1,1])cube(root,timber,side*.23,.58,1.67,.055,1.15,.07)
    for(let j=0;j<6;j++)cube(root,timber,0,.15+j*.18,1.67,.5,.055,.1)
    if(stage<3)return
    cube(root,cream,1.8,.8,-.65,1.6,1.6,1.6)
    mesh(root,cone,'#b57d5c',1.8,1.8,-.65,1.2,.7,1.2)
    for(let j=0;j<5;j++)ball(root,'#cdb68a',1.4+j*.3,.35,.55,.18,.3,.18)
    const flag=cube(root,'#c4cfa0',-1.2,2.5,.3,.65,.5,.035);flag.rotation.y=.3
  }
  function pond(root:THREE.Group,stage:number){
    root.position.set(POND_CENTER.x,.25,POND_CENTER.z)
    for(let i=0;i<24;i++){const a=i*2.4;ball(root,i%3?'#b7b5a0':'#b5b098',Math.sin(a)*1.45,.12,Math.cos(a)*2.04,.2,.15,.23)}
    for(let j=0;j<7;j++){const x=Math.sin(j*2.4)*.9,z=Math.cos(j*2.4)*1.4;ball(root,'#779c65',x,.13,z,.24,.025,.18);if(j%2){for(let k=0;k<6;k++)ball(root,k%2?'#edb7c7':'#f6d6d9',x+Math.sin(k)*.07,.22,z+Math.cos(k)*.07,.055,.07,.09)}}
    for(let j=0;j<9;j++){stem(root,-1.35+j*.1,.1,-1.6,.6+j%3*.12,'#83956d');ball(root,'#ae9064',-1.35+j*.1,.85+j%3*.1,-1.6,.035,.16,.035)}
    if(stage<3)return
    for(let j=0;j<13;j++){const x=-1.7+j*.28,y=.25+Math.sin(j/12*Math.PI)*.3;cube(root,timber,x,y,0,.29,.12,.85);if(j%3===0)for(const z of [-.48,.48])cube(root,cream,x,y+.35,z,.055,.75,.055)}
    for(const z of [-.48,.48])cube(root,timber,0,.95,z,3.6,.07,.07)
    for(const x of [-1.8,1.8]){stem(root,x,.1,.65,1.3,timber);ball(root,'#f0d587',x,1.4,.65,.14,.2,.14)}
  }
  function garden(root:THREE.Group,stage:number,maxZ:number,minX:number,maxX:number,compact:boolean){
    if(compact){
      bench(root,-10.6,-6.2,Math.PI/2)
      for(let j=0;j<6;j++){const x=-14.8+j*.63;ball(root,green,x,.48,-5.4,.36,.34,.29);ball(root,j%2?'#d7a4b4':'#f0d38c',x,.78,-5.4,.1,.06,.1)}
      if(stage>=3)trellis(root,-12.8,-5.4,1.6)
      scenery.setGardenLevel(stage);return
    }
    for(let z=-6;z<maxZ-2.2;z+=3.8)for(const x of [minX+.95,maxX-.95]){
      if(x>0&&Math.abs(z)<3)continue
      for(let k=0;k<4;k++){ball(root,green,x,.5,z+k*.35,.32,.32,.3);ball(root,k%2?'#d7a4b4':'#f0d38c',x-.08,.81,z+k*.35,.095,.05,.095)}
    }
    bench(root,-10.5,-5,Math.PI/2)
    if(stage>=3){trellis(root,-11.3,-6.6,1.4);for(let z=-3;z<maxZ-1;z+=4.1)for(const x of [minX+1.2,maxX-1.2]){stem(root,x,.25,z,1.1,timber);ball(root,'#edc989',x,1.45,z,.09,.15,.09)}}
    scenery.setGardenLevel(stage)
  }
  function pavilion(root: THREE.Group, stage: number) {
    const site = BUILDING_SITES.gazebo
    root.position.set(site.x, .25, site.z)
    for (const side of [-1, 1]) {
      const x = side * 1.18
      cube(root, '#a16d49', x, .3, .18, .42, .43, 1.72)
      for (let n = 0; n < 7; n++) {
        const z = -.5 + n * .22
        ball(root, '#5b864f', x, .55, z, .24, .17, .20)
        ball(root, n % 2 ? '#dc8079' : '#f5c987', x + side * .11, .68, z, .12, .095, .10)
      }
    }
    // An open doorway: grow the vines up the side posts and across the lintel, not through the path.
    const blossom = (x: number, y: number, z: number, pink: boolean) => {
      for (let k = 0; k < 4; k++) {
        const a = k * Math.PI / 2
        ball(root, pink ? '#d78399' : '#f5c5ac', x + .065 * Math.cos(a), y + .058 * Math.sin(a), z, .075, .064, .052)
      }
      ball(root, '#efc26c', x, y, z + .048, .046)
    }
    for (const side of [-1, 1]) {
      const x = side * 1.05
      cube(root, timber, x, 1.0, 1.30, .13, 1.9, .13)
      for (let i = 0; i < 9; i++) {
        const y = .48 + i * .17, vx = x + Math.sin(i * 1.2) * .10
        leaf(root, vx, y, 1.35, side * (i % 2 ? .8 : -.8), .22, '#58805a')
        if (i % 3 === 1) blossom(vx, y, 1.50, side > 0)
      }
    }
    cube(root, timber, 0, 2.0, 1.30, 2.52, .13, .17)
    for (let i = -4; i <= 4; i++) {
      const x = i * .26, y = 1.95 - .08 * Math.cos(i * .9)
      leaf(root, x, y, 1.36, i % 2 ? 1 : -1, .25, '#68945d')
      if (i % 2 === 0) blossom(x, y, 1.47, i % 4 === 0)
    }
    if (stage < 3) return
    mesh(root, cylinder, '#ac9268', 0, 2.98, 0, .61, .4, .52)
    mesh(root, cylinder, '#ddbf82', 0, 3.10, 0, 1.04, .07, .88)
    mesh(root, cone, '#427b75', 0, 3.41, 0, 1.08, .63, .92)
    ball(root, '#dab879', 0, 3.78, 0, .10, .13, .10)
    for (const x of [-1.32, 1.32]) for (const z of [-.90, .90]) {
      stem(root, x, 1.64, z, .32, timber)
      ball(root, '#ffe5a9', x, 1.43, z, .21, .24, .21)
      for (const y of [1.21, 1.65]) cube(root, '#996741', x, y, z, .25, .07, .25)
      stem(root, x, 1.00, z, .20, '#a7563c')
    }
  }
  const ownedMaterials:THREE.Material[]=[],ownedGeometry:THREE.BufferGeometry[]=[]
  let lastBounds=''
  return {
    roots,
    update(levels:BuildingLevels,maxZ:number,minX=-16.3,maxX=16.3,compact=false){
      const boundsSignature=`${minX}:${maxX}:${maxZ}:${compact}`
      for(const item of BUILDINGS){
        if(signatures.get(item.id)===levels[item.id]&&(item.id!=='garden'||boundsSignature===lastBounds))continue
        const root=roots.get(item.id)!;batches.get(item.id)?.forEach(g=>g.dispose());batches.set(item.id,[]);root.clear();signatures.set(item.id,levels[item.id])
        if(item.id==='house'){ownedMaterials.forEach(m=>m.dispose());ownedMaterials.length=0;ownedGeometry.forEach(g=>g.dispose());ownedGeometry.length=0}
        if(levels[item.id]<2){if(item.id==='garden')scenery.setGardenLevel(1);continue}
        if(item.id==='house')house(root,levels.house)
        if(item.id==='workshop')workshop(root,levels.workshop)
        if(item.id==='windmill')windmill(root,levels.windmill)
        if(item.id==='pond')pond(root,levels.pond)
        if(item.id==='garden')garden(root,levels.garden,maxZ,minX,maxX,compact)
        if(item.id==='gazebo')pavilion(root, levels.gazebo)
        root.updateMatrixWorld(true)
        const inverse=root.matrixWorld.clone().invert(),parts=new Map<THREE.Material,THREE.BufferGeometry[]>()
        root.traverse(object=>{if(!(object instanceof THREE.Mesh))return;const mat=object.material as THREE.Material,transform=new THREE.Matrix4().multiplyMatrices(inverse,object.matrixWorld),geometry=(object.geometry.index?object.geometry.toNonIndexed():object.geometry.clone()).applyMatrix4(transform);if(!parts.has(mat))parts.set(mat,[]);parts.get(mat)!.push(geometry)})
        root.clear()
        for(const [mat,geometries] of parts){const geometry=mergeGeometries(geometries,false);geometries.forEach(g=>g.dispose());if(!geometry)continue;batches.get(item.id)!.push(geometry);const mesh=new THREE.Mesh(geometry,mat);mesh.castShadow=mesh.receiveShadow=true;root.add(mesh)}
      }
      lastBounds=boundsSignature
    },
    bounds(id:BuildingId){return new THREE.Box3().setFromObject(roots.get(id)!)},
    dispose(){batches.forEach(group=>group.forEach(g=>g.dispose()));roots.forEach(root=>root.removeFromParent());ownedMaterials.forEach(m=>m.dispose());ownedGeometry.forEach(g=>g.dispose())},
  }
}
