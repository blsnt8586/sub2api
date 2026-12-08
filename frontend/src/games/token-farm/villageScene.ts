import * as THREE from 'three'
import { center, footprint, GRID, villageBounds, type BuildGhost, type VillageItem, type VillageLayout } from './villageLayout'

/** Keep player-owned scene instances separate from the legacy village and its asset library. */
export function createVillageScene(parent: THREE.Object3D, make: (item: VillageItem) => THREE.Group) {
  const stage = new THREE.Group(), gridRoot = new THREE.Group(); parent.add(stage,gridRoot)
  const nodes = new Map<string, THREE.Group>()
  const bounds = new Map<string, THREE.Box3>()
  const gridGeometry = new THREE.BufferGeometry(), points: number[] = [], b = villageBounds()
  for(let x=GRID.left;x<=GRID.right+1;x++){const at=GRID.x+(x-.5)*GRID.size;points.push(at,.235,b.minZ,at,.235,b.maxZ)}
  for(let z=GRID.top;z<=GRID.bottom+1;z++){const at=GRID.z+(z-.5)*GRID.size;points.push(b.minX,.235,at,b.maxX,.235,at)}
  gridGeometry.setAttribute('position',new THREE.Float32BufferAttribute(points,3))
  const gridMat = new THREE.LineBasicMaterial({color:'#41675c',transparent:true,opacity:.42})
  gridRoot.add(new THREE.LineSegments(gridGeometry,gridMat)); gridRoot.visible=false
  const ghostMat = new THREE.MeshBasicMaterial({color:0x45ae83,transparent:true,opacity:.48,depthTest:false,depthWrite:false})
  const ghostGeo = new THREE.BoxGeometry(1,.10,1), ghost = new THREE.Mesh(ghostGeo,ghostMat)
  const edgeGeo = new THREE.EdgesGeometry(ghostGeo), edgeMat = new THREE.LineBasicMaterial({color:0xffffff,depthTest:false})
  const outline = new THREE.LineSegments(edgeGeo,edgeMat); ghost.add(outline); ghost.renderOrder=40; outline.renderOrder=41
  gridRoot.add(ghost); ghost.visible=false
  const discard = (g: THREE.Group) => {g.traverse(o=>{if(o instanceof THREE.InstancedMesh)o.dispose();if(o instanceof THREE.SkinnedMesh)o.skeleton.dispose()});g.removeFromParent()}
  let stamp = '', oldItems: VillageLayout | undefined
  return {
    nodes, bounds,
    sync(items: VillageLayout | undefined, art: string) {
      if (oldItems === items && stamp === art) return false
      const rebuild = stamp !== art; stamp=art; oldItems=items
      const remaining = new Set(items?.map(i=>i.id))
      for(const [id,g] of nodes) if(rebuild || !remaining.has(id)){discard(g);nodes.delete(id);bounds.delete(id)}
      for(const item of items ?? []) {
        if (['plot','market','rewards','gardener'].includes(item.kind)) continue
        let node=nodes.get(item.id)
        if(!node){node=make(item);nodes.set(item.id,node);stage.add(node)}
        const p=center(item), rotation=-item.r*Math.PI/2
        if (!bounds.has(item.id) || node.position.x!==p.x || node.position.z!==p.z || node.rotation.y!==rotation) {
          node.position.set(p.x,0,p.z);node.rotation.y=rotation
          bounds.set(item.id,new THREE.Box3().setFromObject(node))
        }
      }
      return true
    },
    preview(editing:boolean, candidate?: BuildGhost | null) {
      gridRoot.visible=editing;ghost.visible=!!candidate && !candidate.hidden
      if(!candidate)return
      const p=center(candidate.item), f=footprint(candidate.item)
      ghost.position.set(p.x,.51,p.z);ghost.scale.set(f.w*GRID.size-.05,1,f.d*GRID.size-.05)
      ghostMat.color.set(candidate.error?'#e02e3c':candidate.selected?'#e7b84e':'#2bab76'); edgeMat.color.set(candidate.error?'#ffb8a8':'#d9ffce')
    },
    dispose(){nodes.forEach(discard);stage.removeFromParent();gridRoot.removeFromParent();gridGeometry.dispose();gridMat.dispose();ghostMat.dispose();ghostGeo.dispose();edgeGeo.dispose();edgeMat.dispose()},
  }
}
