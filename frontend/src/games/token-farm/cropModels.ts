import * as THREE from 'three'
import { CROP_UNLOCK_RULES, CROPS, EXPANDED_CROP_IDS, type CropId } from './crops'
import { createExtraCropModels } from './extraCropModels'
import { createExpandedCropModels, EXPANDED_SEEDS } from './expandedCropModels'

type Mesh = THREE.Mesh
type Parent = THREE.Object3D
export interface CropPrimitives {
  ball: (p: Parent, color: string, x: number, y: number, z: number, sx: number, sy?: number, sz?: number) => Mesh
  leaf: (p: Parent, x: number, y: number, z: number, angle: number, size?: number, color?: string) => Mesh
  cube: (p: Parent, color: string, x: number, y: number, z: number, sx: number, sy: number, sz: number) => Mesh
  mesh: (p: Parent, geometry: THREE.BufferGeometry, color: string, x: number, y: number, z: number, sx: number, sy: number, sz: number, shadow?: boolean) => Mesh
  cone: THREE.BufferGeometry
  cylinder: THREE.BufferGeometry
  watermelonSkin: THREE.Material
}

export function createCropLeafGeometry() {
  const vertices: number[] = [], indices: number[] = [], uvs: number[] = []
  for (let i = 0; i <= 8; i++) {
    const t = i / 8, width = Math.pow(Math.sin(t * Math.PI), .8) * .4
    for (let side = -1; side <= 1; side++) { vertices.push(side * width, Math.sin(t * Math.PI) * (.15 - Math.abs(side) * .11) - t * t * .12, t * 1.7 - .3); uvs.push((side + 1) / 2, t) }
  }
  for (let i = 0; i < 8; i++) for (let j = 0; j < 2; j++) {
    const a = i * 3 + j, b = a + 3
    // Include both faces so folded leaves remain visible while the camera rotates.
    indices.push(a, b, a + 1, a + 1, b, b + 1, a + 1, b, a, b + 1, b, a + 1)
  }
  const geometry = new THREE.BufferGeometry()
  geometry.setAttribute('position', new THREE.Float32BufferAttribute(vertices, 3)); geometry.setAttribute('uv', new THREE.Float32BufferAttribute(uvs, 2)); geometry.setIndex(indices)
  // Opposite face vertices must have independent normals; avoid cancellation at shared edges.
  const flat = geometry.toNonIndexed(); flat.computeVertexNormals(); geometry.dispose(); return flat
}

/** Species-specific silhouettes, with shared geometry/materials owned and disposed by the scene. */
export function createCropModels({ ball, leaf, cube, mesh, cone, cylinder, watermelonSkin }: CropPrimitives) {
  const extra = createExtraCropModels({ ball, leaf, cube, mesh, cone, cylinder, watermelonSkin })
  const expanded = createExpandedCropModels({ ball, leaf, cube, mesh, cone, cylinder, watermelonSkin })
  function branch(p: Parent, a: number[], b: number[], width = .018, color = '#57813d') {
    const from = new THREE.Vector3(a[0], a[1], a[2]), to = new THREE.Vector3(b[0], b[1], b[2])
    const direction = to.clone().sub(from), mid = from.clone().add(to).multiplyScalar(.5)
    const m = mesh(p, cylinder, color, mid.x, mid.y, mid.z, width, direction.length(), width)
    m.quaternion.setFromUnitVectors(new THREE.Vector3(0, 1, 0), direction.normalize()); return m
  }
  function bloom(p: Parent, x: number, y: number, z: number, color: string, size: number) {
    for (let i = 0; i < 5; i++) {
      const a = i * Math.PI * 2 / 5
      const petal = ball(p, color, x + Math.sin(a) * size * .65, y, z + Math.cos(a) * size * .65, size * .55, .025, size * .8)
      petal.rotation.y = a
    }
    ball(p, '#e5bc50', x, y + .025, z, size * .28, .035, size * .28)
  }
  function seed(p: Parent, id: CropId, sprouted: boolean) {
    // A shallow sowing depression and a partly visible husk make even freshly planted beds readable.
    ball(p, '#70523d', 0, .015, 0, .22, .025, .15)
    const shapes: Partial<Record<CropId, [string, number, number, number, number]>> = {
      carrot: ['#b28c53', .055, .035, .11, 3], cabbage: ['#654738', .052, .048, .052, 3],
      wheat: ['#d8b477', .055, .038, .12, 3], corn: ['#ebbf51', .09, .075, .09, 1],
      tomato: ['#dfcaa0', .065, .025, .08, 2], pumpkin: ['#efe0b5', .12, .035, .19, 1],
      strawberry: ['#9d7546', .033, .022, .045, 5], watermelon: ['#493c32', .075, .03, .14, 2],
      sunflower: ['#4f4536', .065, .03, .13, 2], tulip: ['#b39866', .1, .08, .1, 1],
      rose: ['#a57950', .045, .035, .065, 3], lavender: ['#594c3c', .025, .018, .045, 4],
      lettuce: ['#847250', .035, .02, .08, 3], radish: ['#a38365', .06, .045, .06, 2],
      potato: ['#b49a70', .14, .075, .11, 1], pea: ['#8ba267', .08, .07, .08, 2],
      cucumber: ['#ddd2a4', .055, .025, .12, 2], eggplant: ['#ba9f73', .045, .025, .07, 3],
      pepper: ['#e8d7a2', .06, .018, .07, 3], broccoli: ['#70614c', .035, .025, .035, 3],
      daisy: ['#9d8a61', .025, .018, .065, 4], marigold: ['#76583e', .025, .022, .12, 3],
      cosmos: ['#6f6047', .025, .025, .13, 3], hyacinth: ['#b69a79', .1, .085, .1, 1],
      lily: ['#dbca9a', .11, .085, .11, 1], hydrangea: ['#827154', .025, .018, .04, 4],
      peony: ['#754f3c', .08, .065, .07, 2], dahlia: ['#b09a76', .13, .045, .18, 1],
    }
    const [color, sx, sy, sz, count] = shapes[id] ?? EXPANDED_SEEDS[id as keyof typeof EXPANDED_SEEDS]
    for (let i = 0; i < count; i++) {
      const x = (i - (count - 1) / 2) * .105, z = Math.sin(i * 2.1) * .045
      const husk = ball(p, color, x, .045, z, sx, sy, sz); husk.rotation.y = .55 + i * .8
      if (id === 'wheat' || id === 'pumpkin' || id === 'watermelon') {
        branch(p, [x, .045 + sy, z - sz * .6], [x, .048 + sy, z + sz * .6], .006, id === 'watermelon' ? '#a88a59' : '#b49b6d')
      }
      if (sprouted) husk.rotation.z = .5
    }
  }
  function sprout(p: Parent, id: CropId) {
    const green = id === 'cabbage' || id === 'lettuce' ? '#9cbd6c' : '#7fa84f'
    if (id === 'wheat' || id === 'corn') {
      for (let k = 0; k < (id === 'wheat' ? 3 : 2); k++) {
        const blade = leaf(p, (k - 1) * .065, .14 + k * .035, 0, k * 2.5, id === 'corn' ? .24 : .19, green)
        blade.scale.x *= id === 'corn' ? .65 : .28; blade.rotation.x = -.95
      }
    } else {
      branch(p, [0, .04, 0], [0, .18, 0], .016, id === 'tomato' ? '#9b7957' : '#789149')
      const size = id === 'pumpkin' ? .24 : id === 'watermelon' ? .2 : id === 'carrot' ? .15 : .17
      for (const sign of [-1, 1]) {
        const l = leaf(p, 0, .18, 0, sign * Math.PI / 2, size, green)
        l.scale.x *= id === 'carrot' ? .25 : id === 'tomato' ? .55 : id === 'pumpkin' ? 1.4 : 1
      }
      if (id === 'strawberry') for (let j = 0; j < 3; j++) leaf(p, 0, .23, 0, j * 2.1, .1, '#548945')
      if (id === 'cabbage') ball(p, '#b2cb82', 0, .2, 0, .065, .09, .065)
    }
  }
  function carrot(p: Parent, stage: number) {
    const length = [.25, .36, .43, .49][stage]!, count = [3, 5, 6, 7][stage]!
    if (stage >= 1) {
      mesh(p, cone, stage === 3 ? '#eb8738' : stage === 2 ? '#dba05a' : '#c0a36b', 0, .035, 0, .08 + stage * .027, .32, .08 + stage * .027).rotation.z = Math.PI
      ball(p, stage === 3 ? '#eea14e' : '#bdad6d', 0, .13, 0, .085 + stage * .025, .07, .085 + stage * .025)
      if (stage === 3) for (let i = 0; i < 3; i++) branch(p, [-.065, .1 - i * .045, .095], [.065 - i * .02, .09 - i * .045, .095], .007, '#bc692f')
    }
    for (let i = 0; i < count; i++) {
      const a = i * 2.4, end = [Math.sin(a) * length * .6, .17 + length * (.65 + i % 2 * .2), Math.cos(a) * length * .6]
      branch(p, [0, .1, 0], end, .012)
      for (let j = 1; j <= 3; j++) for (const side of [-1, 1]) {
        const t = j / 4, l = leaf(p, end[0]! * t, .1 + (end[1]! - .1) * t, end[2]! * t, a + side * .9, .09 + stage * .012, i % 2 ? '#4f823c' : '#729e43')
        l.scale.x *= .4
      }
    }
  }
  function cabbage(p: Parent, stage: number) {
    for (let ring = 0; ring < (stage ? 3 : 1); ring++) {
      const size = [.25, .32, .37, .4][stage]! - ring * .075
      for (let i = 0; i < 5; i++) {
        const a = i * Math.PI * 2 / 5 + ring * .7, x = Math.sin(a) * (.06 + size * .25), z = Math.cos(a) * (.06 + size * .25)
        const l = leaf(p, x, .12 + ring * .09, z, a, size, ['#638e52', '#87b46e', '#abc984'][ring]!)
        l.scale.x *= 1.5; l.rotation.x = -.35 - ring * .28
        branch(p, [x, .135 + ring * .09, z], [x + Math.sin(a) * size, .15 + ring * .1, z + Math.cos(a) * size], .009, '#c0d49a')
      }
    }
    if (stage) {
      ball(p, stage === 3 ? '#bbd997' : '#9dc47b', 0, .2 + stage * .035, 0, .1 + stage * .055, .11 + stage * .05, .1 + stage * .055)
      for (let i = 0; i < 3; i++) {
        const l = leaf(p, 0, .3 + stage * .045, 0, i * 2.1, .1 + stage * .04, '#d0e4a9'); l.rotation.x = -.7
      }
    }
  }
  function wheat(p: Parent, stage: number, variation: number) {
    for (let i = 0; i < (stage ? 4 : 3); i++) {
      const x = (i - 1.5) * .11, z = Math.sin(i * 2.4) * .09, h = [.32, .61, .84, .96][stage]! + Math.sin(variation + i) * .065
      const gold = stage === 3
      branch(p, [x, 0, z], [x + .025, h, z], .014, gold ? '#bb9c4d' : '#6e9545')
      for (let k = 0; k < 2; k++) {
        const l = leaf(p, x, h * (.3 + k * .25), z, i * 2.4 + k * 2, .22 + stage * .025, gold ? '#c3ad5a' : '#7ea34d'); l.scale.x *= .32; l.rotation.x = -.65
      }
      if (stage) for (let k = 0; k < 5; k++) {
        const side = k % 2 ? -1 : 1, y = h - .14 + k * .05
        const grain = ball(p, gold ? k % 2 ? '#e6be60' : '#f2d282' : '#9db165', x + side * .045, y, z, .042, .07, .035); grain.rotation.z = side * -.45
        branch(p, [x + side * .05, y + .035, z], [x + side * .085, y + .13, z], .004, gold ? '#d8bd74' : '#b0bf7d')
      }
    }
  }
  function corn(p: Parent, stage: number) {
    const h = [.43, .81, 1.08, 1.2][stage]!
    branch(p, [0, 0, 0], [0, h, 0], .035, '#649144')
    for (let i = 0; i < 3 + stage; i++) {
      const a = i * 2.7, y = .14 + i * h / 7
      const l = leaf(p, 0, y, 0, a, .29 + stage * .055, i % 2 ? '#699f45' : '#8cb452'); l.scale.x *= .8; l.rotation.x = -.55
      branch(p, [0, y + .018, 0], [Math.sin(a) * .38, y + .08, Math.cos(a) * .38], .008, '#bad17c')
    }
    if (stage >= 1) for (let i = -1; i <= 1; i++) branch(p, [0, h - .02, 0], [i * .11, h + .17 - Math.abs(i) * .06, 0], .008, stage === 3 ? '#c3a465' : '#a5b270')
    if (stage >= 2) for (const side of [-1, 1]) {
      const g = new THREE.Group(); g.position.set(side * .14, h * .6, .03); g.rotation.z = -side * .3; p.add(g)
      ball(g, '#83a74a', 0, 0, 0, .1, .24, .1)
      ball(g, stage === 3 ? '#f0c451' : '#bed179', 0, .035, .052, .085, .18, .075)
      if (stage === 3) for (let row = 0; row < 5; row++) for (let col = -1; col <= 1; col++) ball(g, row % 2 ? '#f4d36c' : '#dbab3b', col * .043, -.08 + row * .055, .11 - Math.abs(col) * .013, .024, .029, .019)
      const husk = leaf(g, 0, -.16, 0, side * 1.5, .22, '#78a247'); husk.rotation.x = -.7
    }
  }
  function tomato(p: Parent, stage: number) {
    const h = [.35, .65, .82, .88][stage]!
    branch(p, [0, 0, 0], [0, h, 0], .024)
    if (stage) { cube(p, '#bfa47a', .1, .47, -.04, .035, .95, .035); branch(p, [-.04, .49, .02], [.14, .49, -.04], .009, '#d2c699') }
    for (let i = 0; i < 3 + stage; i++) {
      const a = i * 2.4, y = .18 + i * h / 8, x = Math.sin(a) * .22, z = Math.cos(a) * .22
      branch(p, [0, y - .06, 0], [x, y, z])
      for (let j = 0; j < 3; j++) leaf(p, x * (.4 + j * .3), y + j * .025, z * (.4 + j * .3), a + (j % 2 ? .8 : -.6), .13 + stage * .015, '#568d44')
      if (stage === 1 && i < 3) bloom(p, x * 1.5, y + .03, z * 1.5, '#f5d35b', .08)
      if (stage >= 2 && i < 4) {
        const size = stage === 3 ? .135 : .085
        ball(p, stage === 3 ? i % 2 ? '#df6843' : '#d94d3b' : '#9bb359', x, y - .04, z, size, size * .9, size)
        for (let j = 0; j < 4; j++) { const l = leaf(p, x, y + size * .5, z, j * Math.PI / 2, size * .65, '#4c7d3d'); l.scale.x *= .4 }
      }
    }
  }
  function vineLeaf(p: Parent, x: number, y: number, z: number, a: number, size: number, melon: boolean) {
    // Pumpkins have broad five-lobed leaves; watermelon foliage is narrower and deeply divided.
    for (let k = -2; k <= 2; k++) {
      const l = leaf(p, x, y, z, a + k * .42, size * (1 - Math.abs(k) * .16), melon ? '#5f9450' : '#6a994b')
      l.scale.x *= melon ? .55 : 1.05
    }
    branch(p, [x, y + .02, z], [x + Math.sin(a) * size, y + .025, z + Math.cos(a) * size], .009, '#a7be79')
  }
  function vine(p: Parent, id: 'pumpkin' | 'watermelon', stage: number) {
    const melon = id === 'watermelon', spread = [.24, .38, .43, .48][stage]!
    for (let i = 0; i < 3; i++) {
      const a = i * 2.3 + .4, x = Math.sin(a) * spread, z = Math.cos(a) * spread
      branch(p, [0, .06, 0], [x, .07, z], .016, '#6f8f40')
      vineLeaf(p, x * .6, .14 + i % 2 * .035, z * .6, a, .17 + stage * .035, melon)
      if (stage === 1 || (stage >= 2 && i === 2)) bloom(p, x, .15, z, melon ? '#f3dc7a' : '#f3be54', melon ? .065 : .105)
    }
    if (stage >= 2) {
      const size = stage === 3 ? 1 : .55
      const g = new THREE.Group(); g.position.set(.12, .03, .12); g.scale.setScalar(size); p.add(g)
      if (melon) {
        const fruit = ball(g, '#a8bd70', 0, .23, 0, .36, .26, .29)
        if (stage === 3) fruit.material = watermelonSkin
      } else {
        ball(g, stage === 3 ? '#df9540' : '#a9b96b', 0, .24, 0, .3, .25, .29)
        for (let i = 0; i < 8; i++) { const a = i * Math.PI / 4; ball(g, stage === 3 ? i % 2 ? '#e8a64c' : '#d88a38' : '#8fa65e', Math.sin(a) * .18, .24, Math.cos(a) * .18, .14, .23, .14) }
      }
      branch(g, [0, .45, 0], [.04, .58, -.02], .03, '#7f8746')
    }
  }
  function strawberry(p: Parent, stage: number) {
    for (let i = 0; i < 3 + stage; i++) {
      const a = i * 2.4, x = Math.sin(a) * .2, z = Math.cos(a) * .2, y = .19 + i % 2 * .06
      branch(p, [0, .03, 0], [x, y, z], .012, '#6d9a48')
      for (let k = -1; k <= 1; k++) { const l = leaf(p, x, y, z, a + k * .85, .15 + stage * .015, i % 2 ? '#528a43' : '#719e4e'); l.scale.x *= .95 }
      if (stage === 1 && i < 3) bloom(p, x * 1.6, y + .035, z * 1.6 + .09, '#fff2d8', .085)
      if (stage >= 2 && i < 3) {
        const g = new THREE.Group(); g.position.set(x * 1.7, .18, z * 1.7 + .16); p.add(g)
        mesh(g, cone, stage === 3 ? '#dc5652' : '#dfc995', 0, .005, 0, stage === 3 ? .115 : .075, .2, stage === 3 ? .115 : .075).rotation.z = Math.PI
        ball(g, stage === 3 ? '#e86a5a' : '#ded5a5', 0, .06, 0, stage === 3 ? .11 : .073, .055, stage === 3 ? .11 : .073)
        for (let k = 0; k < 4; k++) leaf(g, 0, .09, 0, k * Math.PI / 2, .09, '#528346')
        if (stage === 3) for (let k = 0; k < 7; k++) { const a = k * 2.4; ball(g, '#f6d891', Math.sin(a) * .084, .015 + k % 3 * .027, Math.cos(a) * .084, .011, .016, .01) }
      }
    }
  }
  function flower(p: Parent, id: 'sunflower' | 'tulip' | 'rose' | 'lavender', stage: number) {
    const h = (id === 'sunflower' ? 1.12 : id === 'lavender' ? .74 : .83) * [.35, .66, .88, 1][stage]!
    const green = id === 'lavender' ? '#849987' : '#63944e'
    branch(p, [0, .03, 0], [.035, h, 0], id === 'sunflower' ? .026 : .018, green)
    for (let k = 0; k < 2 + stage; k++) {
      const a = k * 2.4, y = h * (.24 + k * .12)
      const l = leaf(p, 0, y, 0, a, id === 'lavender' ? .16 : .2 + stage * .025, green)
      l.scale.x *= id === 'lavender' ? .32 : id === 'tulip' ? .6 : 1
      l.rotation.x = -.45
    }
    if (!stage) return
    if (stage === 1) { ball(p, '#93ac63', .035, h, 0, .07, .12, .07); return }
    const opening = stage === 2 ? .6 : 1
    const head = new THREE.Group(); head.position.set(.035, h, 0); head.scale.setScalar(opening); p.add(head)
    if (id === 'sunflower') {
      head.rotation.x = .32
      for (let k = 0; k < 16; k++) {
        const a = k * Math.PI / 8
        const petal = ball(head, k % 2 ? '#efc84e' : '#e8af3c', Math.sin(a) * .2, .03, Math.cos(a) * .2, .07, .035, .18)
        petal.rotation.y = a
      }
      ball(head, '#80603f', 0, .045, 0, .145, .06, .145)
      for (let k = 0; k < 18; k++) { const a = k * 2.4, r = Math.sqrt(k / 18) * .12; ball(head, '#ba9854', Math.sin(a) * r, .1, Math.cos(a) * r, .014, .011, .014) }
    } else if (id === 'tulip') {
      for (let k = 0; k < 6; k++) {
        const a = k * Math.PI / 3, petal = ball(head, k % 2 ? '#e8a5b2' : '#d77c97', Math.sin(a) * .07, .045, Math.cos(a) * .07, .08, .17, .06)
        petal.rotation.set(Math.cos(a) * .22, a, -Math.sin(a) * .22)
      }
    } else if (id === 'rose') {
      for (let ring = 0; ring < 3; ring++) for (let k = 0; k < 6; k++) {
        const a = k * Math.PI / 3 + ring * .6, r = .115 - ring * .035
        const petal = ball(head, ['#bf5877', '#dc7893', '#eca2b3'][ring]!, Math.sin(a) * r, ring * .035, Math.cos(a) * r, .1 - ring * .02, .055, .065)
        petal.rotation.set(.25, a, .2)
      }
    } else {
      for (let stemIndex = -1; stemIndex <= 1; stemIndex++) {
        const x = stemIndex * .12, height = stemIndex ? .1 : .2
        branch(head, [0, -.16, 0], [x, height, .02], .012, '#899e7d')
        for (let k = 0; k < 12; k++) {
          const a = k * 2.4, r = .04 * (1 - k / 18)
          ball(head, k % 2 ? '#b19ad0' : '#8f75b4', x + Math.sin(a) * r, height - .18 + k * .026, Math.cos(a) * r, .035, .028, .035)
        }
      }
    }
  }
  return function crop(parent: Parent, id: CropId, phase: string, variation: number) {
    parent.rotation.y = Math.sin(variation * 4.13) * .25
    parent.scale.setScalar(.94 + Math.sin(variation * 2.7) * .045)
    if (phase === 'spent' || phase === 'dead') {
      if (id === 'pumpkin' || id === 'watermelon' || id === 'strawberry') for (let i = 0; i < 3; i++) leaf(parent, 0, .035, 0, i * 2.4, .22, '#a18b59')
      else for (let i = 0; i < (id === 'wheat' ? 5 : 3); i++) branch(parent, [(i - 1) * .08, 0, 0], [(i - 1) * .1, id === 'corn' || id === 'tomato' ? .38 : .17, .08], .018, '#9f8c61')
      return
    }
    if (phase === 'seed' || phase === 'sprout') { seed(parent, id, phase === 'sprout'); if (phase === 'sprout') sprout(parent, id); return }
    const stage = phase === 'ready' ? 3 : phase === 'grown' ? 2 : phase === 'flower' ? 1 : 0
    if (EXPANDED_CROP_IDS.includes(id)) expanded(parent, id, stage, CROPS.find(c => c.id === id)!.category)
    else if (CROP_UNLOCK_RULES[id]) extra(parent, id, stage, CROPS.find(c => c.id === id)!.category)
    else if (id === 'carrot') carrot(parent, stage)
    else if (id === 'cabbage') cabbage(parent, stage)
    else if (id === 'wheat') wheat(parent, stage, variation)
    else if (id === 'corn') corn(parent, stage)
    else if (id === 'tomato') tomato(parent, stage)
    else if (id === 'strawberry') strawberry(parent, stage)
    else if (id === 'pumpkin' || id === 'watermelon') vine(parent, id, stage)
    else flower(parent, id as 'sunflower' | 'tulip' | 'rose' | 'lavender', stage)
  }
}
