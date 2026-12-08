import * as T from 'three'
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'

type XYZ = [number, number, number]
/** Bake small painted parts into one draw, retaining bevels and hard surface normals. */
export class PaintedMesh {
  private pieces: T.BufferGeometry[] = []
  add(source: T.BufferGeometry, paint: string, at: XYZ, size: XYZ = [1,1,1], rot: XYZ = [0,0,0]) {
    const g = source.index ? source.toNonIndexed() : source
    if (g !== source) source.dispose()
    g.deleteAttribute('uv'); g.clearGroups()
    g.scale(...size); g.rotateX(rot[0]); g.rotateY(rot[1]); g.rotateZ(rot[2]); g.translate(...at)
    const c = new T.Color(paint), colors = new Float32Array(g.getAttribute('position').count * 3)
    for (let i=0; i<colors.length; i+=3) { colors[i]=c.r; colors[i+1]=c.g; colors[i+2]=c.b }
    g.setAttribute('color',new T.BufferAttribute(colors,3)); this.pieces.push(g)
  }
  box(c:string,p:XYZ,s:XYZ,r:XYZ=[0,0,0]) {this.add(new T.BoxGeometry(1,1,1),c,p,s,r)}
  armor(c:string,p:XYZ,s:XYZ,r:XYZ=[0,0,0]) {this.add(new RoundedBoxGeometry(1,1,1,1,.14),c,p,s,r)}
  orb(c:string,p:XYZ,s:XYZ,r:XYZ=[0,0,0]) {this.add(new T.SphereGeometry(1,12,8),c,p,s,r)}
  pipe(c:string,p:XYZ,s:XYZ,r:XYZ=[0,0,0],n=10) {this.add(new T.CylinderGeometry(1,1,1,n),c,p,s,r)}
  // Forged faceplate, drawn in front elevation. Bevels catch light even at game scale.
  plate(c:string, points:number[][], depth:number, p:XYZ) {
    const shape=new T.Shape(); points.forEach(([x,y],i)=> i ? shape.lineTo(x,y) : shape.moveTo(x,y));shape.closePath()
    this.add(new T.ExtrudeGeometry(shape,{depth,bevelEnabled:true,bevelSize:.015,bevelThickness:.015,bevelSegments:1,steps:1}),c,p)
  }
  beam(c:string, from:XYZ, to:XYZ, width:number, depth=width) {
    const a=new T.Vector3(...from), b=new T.Vector3(...to), v=b.clone().sub(a), p=a.lerp(b,.5)
    const g=new T.BoxGeometry(width,v.length(),depth); g.applyQuaternion(new T.Quaternion().setFromUnitVectors(new T.Vector3(0,1,0),v.normalize())); this.add(g,c,[p.x,p.y,p.z])
  }
  bake() {const result=mergeGeometries(this.pieces)!;this.pieces.forEach(g=>g.dispose());this.pieces=[];result.computeBoundingSphere();return result}
}

/** Collapse stationary fittings that share a material; movable parent retains ownership. */
export function batchFittings(root:T.Group, releaseSource:boolean, keep:ReadonlySet<T.Object3D>=new Set()) {
  root.updateWorldMatrix(true,true)
  const inverse=root.matrixWorld.clone().invert(),groups=new Map<T.Material,{meshes:T.Mesh[]; geometry:T.BufferGeometry[]}>()
  root.traverse(node=>{
    if(!(node instanceof T.Mesh)||node instanceof T.InstancedMesh||Array.isArray(node.material)||keep.has(node))return
    let parent=node.parent;while(parent&&parent!==root){if(keep.has(parent))return;parent=parent.parent}
    const batch=groups.get(node.material)??{meshes:[],geometry:[]};groups.set(node.material,batch);batch.meshes.push(node)
  })
  for(const [mat,b] of groups){
    if(b.meshes.length<2)continue
    for(const m of b.meshes){const geom=m.geometry.index?m.geometry.toNonIndexed():m.geometry.clone();geom.clearGroups();geom.applyMatrix4(new T.Matrix4().multiplyMatrices(inverse,m.matrixWorld));b.geometry.push(geom)}
    const g=mergeGeometries(b.geometry);b.geometry.forEach(geo=>geo.dispose());if(!g)continue
    const combined=new T.Mesh(g,mat);combined.castShadow=b.meshes.some(m=>m.castShadow);combined.receiveShadow=b.meshes.some(m=>m.receiveShadow);root.add(combined)
    for(const m of b.meshes){m.removeFromParent();if(releaseSource)m.geometry.dispose()}
  }
}
