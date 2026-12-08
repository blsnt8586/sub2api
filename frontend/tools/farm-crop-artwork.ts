import * as THREE from 'three'
import { createCropLeafGeometry, createCropModels } from '../src/games/token-farm/cropModels'
import type { CropId } from '../src/games/token-farm/crops'

/** Offline artwork renderer: the store illustration is the same species as the live crop. */
export function cropArtwork(canvas: HTMLCanvasElement) {
  const renderer = new THREE.WebGLRenderer({ canvas, alpha: true, antialias: true, preserveDrawingBuffer: true })
  renderer.setSize(320, 320); renderer.setPixelRatio(1); renderer.outputColorSpace = THREE.SRGBColorSpace
  renderer.toneMapping = THREE.ACESFilmicToneMapping; renderer.toneMappingExposure = 1.3
  const scene = new THREE.Scene(), content = new THREE.Group(); scene.add(content)
  scene.add(new THREE.HemisphereLight('#fff8dd', '#6c8266', 2.7))
  const sun = new THREE.DirectionalLight('#fff0cf', 3.3); sun.position.set(-3,6,4); scene.add(sun)
  const shapes = { ball: new THREE.SphereGeometry(1,12,8), box:new THREE.BoxGeometry(1,1,1), cone:new THREE.ConeGeometry(1,1,12), cylinder:new THREE.CylinderGeometry(1,1,1,10), leaf:createCropLeafGeometry() }
  const materials = new Map<string,THREE.MeshStandardMaterial>()
  function mesh(parent:THREE.Object3D,geometry:THREE.BufferGeometry,color:string,x:number,y:number,z:number,sx:number,sy:number,sz:number) {
    if(!materials.has(color)) materials.set(color,new THREE.MeshStandardMaterial({color,roughness:.85}))
    const item=new THREE.Mesh(geometry,materials.get(color)!); item.position.set(x,y,z); item.scale.set(sx,sy,sz);parent.add(item);return item
  }
  const ball=(p:THREE.Object3D,c:string,x:number,y:number,z:number,sx:number,sy=sx,sz=sx)=>mesh(p,shapes.ball,c,x,y,z,sx,sy,sz)
  const cube=(p:THREE.Object3D,c:string,x:number,y:number,z:number,sx:number,sy:number,sz:number)=>mesh(p,shapes.box,c,x,y,z,sx,sy,sz)
  const leaf=(p:THREE.Object3D,x:number,y:number,z:number,angle:number,size=.35,color='#609b49')=>{const m=mesh(p,shapes.leaf,color,x,y,z,size,size,size);m.rotation.set(-.3,angle,.15);return m}
  const skin=new THREE.MeshStandardMaterial({color:'#86a45b',roughness:.8})
  const crop=createCropModels({ball,cube,mesh,leaf,cone:shapes.cone,cylinder:shapes.cylinder,watermelonSkin:skin})
  const camera=new THREE.OrthographicCamera(-.75,.75,.9,-.6,.1,20)
  return {
    render(id:CropId,phase='ready'){
      content.clear();const root=new THREE.Group();content.add(root);crop(root,id,phase,0)
      const bounds=new THREE.Box3().setFromObject(content), center=bounds.getCenter(new THREE.Vector3())
      // Fixed species-scale camera across every stage preserves visible growth in the contact sheet.
      camera.position.copy(new THREE.Vector3(1.8,2.2,3.5).add(new THREE.Vector3(0,.35,0)));camera.lookAt(0,.35,0)
      if(phase==='ready') {const h=bounds.max.y-bounds.min.y;const extent=Math.max(.7,h*.62);camera.left=-extent;camera.right=extent;camera.top=extent;camera.bottom=-extent;camera.lookAt(center)}
      camera.updateProjectionMatrix();renderer.render(scene,camera);return canvas.toDataURL('image/png')
    },
    dispose(){Object.values(shapes).forEach(shape=>shape.dispose());materials.forEach(m=>m.dispose());skin.dispose();renderer.dispose();renderer.forceContextLoss()},
  }
}
