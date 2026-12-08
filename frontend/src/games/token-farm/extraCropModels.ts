import * as THREE from 'three'
import type { CropPrimitives } from './cropModels'
import type { CropId } from './engine'

/** New species share the farm's geometry and material cache, with their own leaves and harvest silhouettes. */
export function createExtraCropModels({ ball, leaf, mesh, cylinder }: CropPrimitives) {
  function stem(p: THREE.Object3D, x: number, y: number, z: number, height: number, radius = .018, color = '#66874a') {
    return mesh(p, cylinder, color, x, y + height / 2, z, radius, height, radius)
  }
  function foliage(p: THREE.Object3D, stage: number, broad = false, color = '#729b54') {
    const height = .16 + stage * .045
    for (let k = 0; k < 4 + stage; k++) {
      const a = k * 2.4, l = leaf(p, Math.sin(a) * .045, height + k % 2 * .035, Math.cos(a) * .045, a, .18 + stage * .045, k % 2 ? color : '#8bae63')
      l.scale.x *= broad ? 1.3 : .7; l.rotation.x = -.2 - stage * .1
    }
  }
  function petals(p: THREE.Object3D, color: string, radius: number, count: number, layers = 1, pointed = false) {
    for (let ring = 0; ring < layers; ring++) for (let k = 0; k < count; k++) {
      const a = k * Math.PI * 2 / count + ring * .38, r = radius * (1 - ring / (layers + 1) * .65)
      const petal = ball(p, ring % 2 ? new THREE.Color(color).lerp(new THREE.Color('#fff0dc'), .18).getStyle() : color, Math.sin(a) * r * .6, ring * .03, Math.cos(a) * r * .6, r * (pointed ? .2 : .36), .025 + ring * .004, r * .68)
      petal.rotation.set(pointed ? -.25 : -.08, a, 0)
    }
    ball(p, '#d6b65a', 0, layers * .032, 0, radius * .21, .035, radius * .21)
  }
  function vegetable(p: THREE.Object3D, id: CropId, stage: number) {
    if (id === 'lettuce') {
      for (let ring = 0; ring < 2 + Number(stage > 1); ring++) for (let k = 0; k < 5; k++) {
        const a = k * 1.256 + ring * .6, size = (.24 + stage * .06) * (1 - ring * .17)
        const l = leaf(p, Math.sin(a) * .06, .12 + ring * .09, Math.cos(a) * .06, a, size, ['#76a854', '#9ac370', '#bedb8d'][ring]!)
        l.scale.x *= 1.65; l.rotation.x = -.1 - ring * .4
        for (let j = 0; j < 3; j++) ball(p, '#a9ce7f', Math.sin(a + j * .2) * size * .8, .18 + ring * .09, Math.cos(a + j * .2) * size * .8, .065, .027, .055)
      }
      return
    }
    if (id === 'radish') {
      if (stage) {
        ball(p, stage === 3 ? '#f1e8d2' : '#c6d4aa', 0, .07, 0, .11 + stage * .025, .13, .11 + stage * .025)
        const root = stem(p, 0, -.16, 0, .2, .035, '#d9cead'); root.rotation.z = .15
      }
      foliage(p, stage, false, '#739a4f'); return
    }
    if (id === 'potato' || id === 'broccoli') {
      const height = .2 + stage * .085
      stem(p, 0, .03, 0, height, .035)
      foliage(p, stage, true, id === 'broccoli' ? '#678c69' : '#7b9e55')
      if (id === 'potato') {
        if (stage === 1) { const bloom = new THREE.Group(); bloom.position.set(.08,height+.08,0); p.add(bloom); petals(bloom,'#d8c4df',.09,5) }
        if (stage >= 2) for (let k = 0; k < 3; k++) {
          const x = (k - 1) * .16, z = .12 + k % 2 * .08
          ball(p, stage === 3 ? '#c7a575' : '#b7ac79', x, .055, z, .12, .075, .09)
          if (stage === 3) for (let j = 0; j < 3; j++) ball(p, '#9f7d55', x + (j - 1) * .035, .12, z + .02, .009, .005, .012)
        }
      } else if (stage >= 1) {
        const size = .11 + stage * .055
        ball(p, '#508553', 0, height + .07, 0, size, .12, size)
        for (let k = 0; k < 10 + stage * 3; k++) {
          const a = k * 2.4, r = Math.sqrt(k / (10 + stage * 3)) * size
          ball(p, k % 2 ? '#719c60' : '#4e7f4d', Math.sin(a) * r, height + .12 + Math.sqrt(Math.max(0, size * size - r * r)) * .25, Math.cos(a) * r, .065, .06, .065)
        }
      }
      return
    }
    // Trellised peas and cucumbers, and branching pepper/eggplant bushes.
    const climbing = id === 'pea' || id === 'cucumber', height = (.4 + stage * .19) * (id === 'pepper' ? .82 : 1)
    stem(p, 0, .02, 0, height, .024)
    if (climbing) {
      for (const side of [-1,1]) stem(p, side * .26, .02, -.07, height + .12, .018, '#b9a47a')
      for (let k = 0; k < 2 + stage; k++) { const rail = stem(p, -.28, .2 + k * .18, -.07, .56, .012, '#c6b388'); rail.rotation.z = -Math.PI / 2 }
    }
    for (let k = 0; k < 3 + stage; k++) {
      const a = k * 2.4, y = height * (.24 + k * .1), x = Math.sin(a) * .2, z = Math.cos(a) * .2
      const l = leaf(p, x, y, z, a, .15 + stage * .018, id === 'eggplant' ? '#82935d' : '#709c55'); l.scale.x *= id === 'cucumber' ? 1.2 : .8
      if (stage === 1 && k < 2) { const b = new THREE.Group(); b.position.set(x,y+.04,z); p.add(b); petals(b,id==='eggplant'?'#c0a2cf':'#f3df91',.07,5) }
      if (stage < 2 || k > 2) continue
      const size = stage === 3 ? 1 : .58, fruit = new THREE.Group(); fruit.position.set(x,y-.1,z+.08); fruit.scale.setScalar(size); p.add(fruit)
      if (id === 'pea') {
        const pod = ball(fruit, '#88ae58', 0, .01, 0, .06, .18, .045); pod.rotation.z = .25
        for (let pea = 0; pea < 4; pea++) ball(fruit,'#a5c778',.013,-.1+pea*.06,.04,.034,.034,.02)
      } else if (id === 'cucumber') {
        ball(fruit, '#608e43', 0, 0, 0, .065, .22, .06)
        for (let j = 0; j < 7; j++) ball(fruit,'#a4b56a',Math.sin(j*2.4)*.045,-.14+j*.045,.05,.008,.009,.005)
      } else if (id === 'eggplant') {
        const fruitBody = ball(fruit, '#79548c', 0, -.02, 0, .105, .2, .09); fruitBody.rotation.z = .16
        ball(fruit, '#9e78ad', -.025, 0, .075, .025, .095, .009)
        for (let j = 0; j < 4; j++) leaf(fruit,0,.14,0,j*1.57,.07,'#678447')
      } else {
        for (let j = 0; j < 3; j++) { const a = j * 2.09; ball(fruit, stage===3 ? ['#dc7952','#e1b15c','#c8634c'][k%3]! : '#8daa59', Math.sin(a)*.045, 0, Math.cos(a)*.045, .075,.12,.075) }
        stem(fruit,0,.1,0,.075,.015)
      }
    }
  }
  function flower(p: THREE.Object3D, id: CropId, stage: number) {
    const colors: Partial<Record<CropId,string>> = { daisy:'#fff0d1', marigold:'#edb34c', cosmos:'#dda0ba', hyacinth:'#a18cc9', lily:'#fff0d2', hydrangea:'#9caedb', peony:'#db8eae', dahlia:'#cd7c88' }
    const color = colors[id]!, shrubby = id === 'hydrangea' || id === 'peony', height = (id === 'lily' ? .95 : shrubby ? .55 : .74) * (.4 + stage * .2)
    const count = id === 'daisy' || id === 'cosmos' ? 3 : shrubby ? 3 : 1
    for (let j = 0; j < count; j++) {
      const x = count === 1 ? 0 : Math.sin(j * 2.4) * .18, z = count === 1 ? 0 : Math.cos(j * 2.4) * .18, h = height + j % 2 * .09
      stem(p,x,.02,z,h,.017)
      for (let k = 0; k < 2 + stage; k++) {
        const l = leaf(p,x,h*(.2+k*.12),z,k*2.4+j,.16+stage*.02,shrubby?'#738f66':'#759b58')
        l.scale.x *= id==='hyacinth'||id==='lily'?.5:shrubby?1.1:.7; l.rotation.x=-.3
      }
      if (!stage) continue
      if (stage === 1) { ball(p,'#9eae70',x,h,z,.05,.09,.05); continue }
      const head = new THREE.Group(); head.position.set(x,h,z); head.scale.setScalar(stage===2?.62:1); p.add(head)
      if (id === 'hyacinth') {
        stem(head,0,-.03,0,.3,.014)
        for (let k=0;k<16;k++){const a=k*2.4, ring=new THREE.Group();ring.position.set(Math.sin(a)*.055,k*.018,Math.cos(a)*.055);ring.scale.setScalar(.38);head.add(ring);petals(ring,k%2?'#b9a7dc':color,.11,5)}
      } else if (id === 'hydrangea') {
        for(let k=0;k<18;k++){const a=k*2.4, r=Math.sqrt(k/18)*.2, floret=new THREE.Group();floret.position.set(Math.sin(a)*r,Math.sqrt(Math.max(0,.04-r*r))*.55,Math.cos(a)*r);head.add(floret);petals(floret,k%3?'#a7b6df':'#c0b2da',.07,4)}
      } else if(id==='lily') {
        petals(head,color,.26,6,1,true)
        for(let k=0;k<4;k++){stem(head,(k-1.5)*.025,.01,0,.14,.006,'#a1a66b');ball(head,'#b58340',(k-1.5)*.025,.16,0,.018,.012,.018)}
      } else petals(head,color,id==='peony'?.24:id==='dahlia'?.27:id==='cosmos'?.2:.18,id==='daisy'?12:id==='cosmos'?8:12,id==='peony'?4:id==='dahlia'?4:id==='marigold'?3:1,id==='dahlia')
    }
  }
  return (parent: THREE.Object3D, id: CropId, stage: number, category: string) => category === 'flower' ? flower(parent,id,stage) : vegetable(parent,id,stage)
}
