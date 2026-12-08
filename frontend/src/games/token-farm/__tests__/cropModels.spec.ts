import { describe, expect, it } from 'vitest'
import * as THREE from 'three'
import { createCropModels, createCropLeafGeometry } from '../cropModels'
import { ADDED_CROP_IDS } from '../crops'

// Construct actual geometry to catch missing species, invalid transforms and crops taller than camera framing.
describe('new crop geometry', () => {
  it('renders all six growth stages with finite bounds and a visibly different mature form', () => {
    const geometry={ball:new THREE.SphereGeometry(1,10,8),box:new THREE.BoxGeometry(1,1,1),cone:new THREE.ConeGeometry(1,1,10),cylinder:new THREE.CylinderGeometry(1,1,1,10),leaf:createCropLeafGeometry()}
    const materials=new Map<string,THREE.MeshStandardMaterial>()
    const mesh=(p:THREE.Object3D,g:THREE.BufferGeometry,c:string,x:number,y:number,z:number,sx:number,sy:number,sz:number)=>{
      if(!materials.has(c))materials.set(c,new THREE.MeshStandardMaterial({color:c}))
      const m=new THREE.Mesh(g,materials.get(c)!);m.position.set(x,y,z);m.scale.set(sx,sy,sz);p.add(m);return m
    }
    const ball=(p:THREE.Object3D,c:string,x:number,y:number,z:number,sx:number,sy=sx,sz=sx)=>mesh(p,geometry.ball,c,x,y,z,sx,sy,sz)
    const cube=(p:THREE.Object3D,c:string,x:number,y:number,z:number,sx:number,sy:number,sz:number)=>mesh(p,geometry.box,c,x,y,z,sx,sy,sz)
    const leaf=(p:THREE.Object3D,x:number,y:number,z:number,a:number,size=.35,c='#609b49')=>{const m=mesh(p,geometry.leaf,c,x,y,z,size,size,size);m.rotation.set(-.3,a,.15);return m}
    const skin=new THREE.MeshStandardMaterial()
    const build=createCropModels({ball,cube,mesh,leaf,cone:geometry.cone,cylinder:geometry.cylinder,watermelonSkin:skin})
    try {
      for(const id of ADDED_CROP_IDS){
        const heights=[]
        for(const phase of ['seed','sprout','young','flower','grown','ready']){
          const root=new THREE.Group();build(root,id,phase,0)
          const box=new THREE.Box3().setFromObject(root),size=box.getSize(new THREE.Vector3())
          expect(root.children.length,id+':'+phase).toBeGreaterThan(0)
          expect([size.x,size.y,size.z,box.min.y,box.max.y].every(Number.isFinite)).toBe(true)
          expect(box.max.y,id+':'+phase).toBeLessThan(1.7)
          heights.push(size.y)
        }
        expect(heights[5],id).toBeGreaterThan(heights[0]! * 2)
        expect(heights[5],id).not.toBe(heights[2])
      }
    } finally {Object.values(geometry).forEach(g=>g.dispose());materials.forEach(m=>m.dispose());skin.dispose()}
  })
})
