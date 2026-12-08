import * as THREE from 'three'
import { PaintedMesh, batchFittings } from './mesh-kit'
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js'

export function material(color: THREE.ColorRepresentation, metalness = 0, roughness = 0.5) {
  return new THREE.MeshStandardMaterial({ color, metalness, roughness })
}
export function part(parent: THREE.Object3D, geometry: THREE.BufferGeometry, mat: THREE.Material,
  position: [number, number, number], scale: [number, number, number] = [1, 1, 1]) {
  const mesh = new THREE.Mesh(geometry, mat)
  mesh.position.set(...position); mesh.scale.set(...scale)
  mesh.castShadow = true; mesh.receiveShadow = true; parent.add(mesh)
  return mesh
}
const sphere = new THREE.SphereGeometry(1, 20, 14)
const rounded = new RoundedBoxGeometry(1, 1, 1, 2, 0.12)
const cylinder = new THREE.CylinderGeometry(1, 1, 1, 14)
const torus = new THREE.TorusGeometry(1, 0.13, 8, 24)
export const sharedModelGeometries = new Set<THREE.BufferGeometry>([sphere, rounded, cylinder, torus])

export interface Penguin {
  root: THREE.Group
  leftFoot: THREE.Mesh
  rightFoot: THREE.Mesh
  leftArm: THREE.Group
  rightArm: THREE.Group
  gun: THREE.Group
  pennant: THREE.Mesh
  muzzle: THREE.Mesh
}

/** Articulated 3D penguin: shaped body, face patches, goggles, stitched vest and a modeled blaster. */
export function createPenguin(accent = '#4cd7cf', role = 0): Penguin {
  const root = new THREE.Group()
  const black = material('#142631', 0.12, 0.36), ivory = material('#fff2d9', 0, 0.68)
  const orange = material('#f9af44', 0.05, 0.36), teal = material('#245b61', 0.28, 0.48)
  const brass = material('#ca9d5d', 0.75, 0.29), dark = material('#152c36', 0.5, 0.3)
  const glow = new THREE.MeshStandardMaterial({ color: accent, emissive: accent, emissiveIntensity: 1.5, roughness: 0.2 })
  part(root, sphere, black, [0, 0.92, 0], [0.55, 0.7, 0.46])
  part(root, sphere, ivory, [0, 0.8, -0.32], [0.43, 0.49, 0.18])
  part(root, sphere, black, [0, 1.63, -0.04], [0.54, 0.5, 0.46])
  for (const sign of [-1, 1]) {
    part(root, sphere, ivory, [sign * 0.2, 1.62, -0.408], [0.255, 0.28, 0.1])
    part(root, sphere, dark, [sign * 0.205, 1.7, -0.493], [0.078, 0.105, 0.045])
    part(root, sphere, material('#ffffff'), [sign * 0.205 - 0.018, 1.733, -0.53], [0.022, 0.029, 0.012])
    const rim = part(root, torus, brass, [sign * 0.23, 2.02, -0.255], [0.23, 0.18, 0.22]); rim.rotation.x = -0.55
    const glass = part(root, sphere, material('#214853', 0.65, 0.14), [sign * 0.23, 2.025, -0.25], [0.205, 0.14, 0.11]); glass.rotation.x = -0.55
    part(root, rounded, teal, [sign * 0.34, 1.1, -0.37], [0.18, 0.37, 0.15])
    part(root, rounded, brass, [sign * 0.34, 0.99, -0.465], [0.12, 0.07, 0.04])
  }
  const beak = part(root, new THREE.ConeGeometry(0.17, 0.3, 4), orange, [0, 1.49, -0.53], [1, 1, 0.6]); beak.rotation.x = -Math.PI / 2
  part(root, rounded, teal, [0, 1.02, 0.34], [0.6, 0.67, 0.3])
  part(root, rounded, brass, [0, 1.28, 0.52], [0.39, 0.045, 0.03])
  part(root, rounded, glow, [0, 1.05, 0.51], [0.3, 0.1, 0.035])
  part(root, torus, dark, [0, 1.96, 0.02], [0.51, 0.5, 0.46]).rotation.x = Math.PI / 2
  const leftFoot = part(root, sphere, orange, [-0.26, 0.18, -0.12], [0.23, 0.13, 0.36])
  const rightFoot = part(root, sphere, orange, [0.26, 0.18, -0.12], [0.23, 0.13, 0.36])
  const leftArm = new THREE.Group(), rightArm = new THREE.Group()
  root.add(leftArm, rightArm); leftArm.position.set(-0.48, 1.15, 0); rightArm.position.set(0.48, 1.15, 0)
  part(leftArm, sphere, black, [-0.05, -0.15, -0.13], [0.16, 0.39, 0.19]).rotation.x = -0.4
  part(rightArm, sphere, black, [0.06, -0.12, -0.2], [0.16, 0.36, 0.19]).rotation.x = -0.65
  const gun = new THREE.Group(); root.add(gun); gun.position.set(0.46, 0.99, -0.6)
  part(gun, rounded, teal, [0, 0, -0.15], [0.32, 0.3, 0.65])
  part(gun, rounded, dark, [0, -0.2, 0.04], [0.16, 0.3, 0.17]).rotation.x = 0.25
  part(gun, rounded, brass, [0, 0.05, -0.43], [0.34, 0.12, 0.12])
  const barrel = part(gun, cylinder, dark, [0, 0, -0.64], [0.105, 0.49, 0.105]); barrel.rotation.x = Math.PI / 2
  const ring = part(gun, torus, brass, [0, 0, -0.87], [0.13, 0.13, 0.13]); ring.rotation.z = Math.PI / 2
  part(gun, rounded, glow, [0.17, 0.02, -0.15], [0.03, 0.105, 0.3])
  for(const kind of ['shotgun','tech']) {
    const custom=new PaintedMesh();custom.armor('#264b59',[0,0,-.19],[.34,.27,.66]);
    if(kind==='shotgun')for(const side of [-1,1]){custom.pipe('#313f47',[side*.105,0,-.56],[.10,.59,.10],[Math.PI/2,0,0]);custom.pipe('#d9a86c',[side*.105,0,-.83],[.11,.08,.11],[Math.PI/2,0,0])}
    else {custom.pipe('#75e5ef',[0,0,-.54],[.09,.54,.09],[Math.PI/2,0,0]);for(let j=0;j<4;j++)custom.pipe('#42647b',[0,0,-.4-j*.12],[.155,.052,.155],[Math.PI/2,0,0],6)}
    const m=new THREE.Mesh(custom.bake(),new THREE.MeshStandardMaterial({vertexColors:true,metalness:.65,roughness:.31}));m.name=kind;m.visible=false;gun.add(m)
  }
  const muzzle = part(gun, sphere, glow, [0, 0, -0.99], [0.13, 0.13, 0.33]); muzzle.visible = false
  // These are the parts facing the camera while running: field packs, shoulder straps,
  // rank stripes and the squad scarf. Keep the smaller fittings in one painted mesh.
  const kit=new PaintedMesh(), canvas='#526760', seam='#ccb48c', leather='#705642'
  kit.orb(accent,[0,1.33,.02],[.49,.115,.43]);kit.armor(canvas,[0,1.04,.48],[.51,.55,.24]);kit.armor(leather,[0,1.27,.605],[.54,.17,.1]);
  for(const sign of [-1,1]) {
    kit.beam(leather,[sign*.31,1.34,.32],[sign*.24,.77,.39],.09,.08);kit.armor(seam,[sign*.18,.99,.62],[.075,.14,.04]);
    kit.orb('#334954',[sign*.49,1.84,0],[.092,.17,.18]);kit.pipe(seam,[sign*.55,1.84,0],[.09,.04,.09],[0,0,Math.PI/2]);
  }
  for(let i=0;i<=role;i++)kit.box('#fff1c7',[(i-role/2)*.057,1.18,.671],[.027,.062,.024],[0,0,-.32]);
  if(role===0){ // Captain: survey radio and a low patrol cap.
    kit.orb('#345764',[0,1.99,.02],[.52,.22,.44]);kit.armor('#213947',[0,1.99,-.32],[.8,.075,.48],[-.12,0,0]);
    kit.beam('#324755',[.21,1.25,.48],[.3,1.93,.53],.034);kit.orb(accent,[.3,1.94,.53],[.051,.052,.051]);
  } else if(role===1){ kit.pipe('#c39558',[0,1.31,.55],[.13,.62,.13],[0,0,Math.PI/2]);kit.armor('#ae7140',[0,2.05,.05],[.53,.17,.57]); }
  else if(role===2){for(const sign of [-1,1])kit.pipe('#a9ced5',[sign*.19,1,.56],[.12,.56,.12]);kit.orb('#466d87',[0,2.02,.06],[.50,.21,.44]);}
  else if(role===3){kit.armor('#f0dbc2',[0,1.05,.61],[.47,.34,.11]);kit.box('#b44f52',[0,1.05,.675],[.24,.06,.023]);kit.box('#b44f52',[0,1.05,.676],[.06,.23,.024]);}
  else {kit.orb('#71865e',[0,2.04,.05],[.50,.23,.45]);kit.pipe('#44563f',[0,1.28,.57],[.13,.68,.13],[0,0,Math.PI/2]);}
  const gear=new THREE.Mesh(kit.bake(),new THREE.MeshStandardMaterial({vertexColors:true,metalness:.22,roughness:.52}));gear.castShadow=true;root.add(gear)
  const scarf=new PaintedMesh();scarf.plate(accent,[[-.08,0],[.09,.02],[.12,-.22],[.06,-.18],[.02,-.37],[-.08,-.29]],.03,[0,0,0]);
  const pennant=new THREE.Mesh(scarf.bake(),new THREE.MeshStandardMaterial({vertexColors:true,roughness:.84}));pennant.position.set(-.32,1.34,.42);root.add(pennant)
  batchFittings(root,false,new Set([leftArm,rightArm,leftFoot,rightFoot,gun,pennant]))
  root.userData.penguin = true
  return { root, leftFoot, rightFoot, leftArm, rightArm, gun, muzzle, pennant }
}

export function animatePenguin(p: Penguin, time: number, running: boolean, shot: boolean, phase: number) {
  const stride = Math.sin(time * (running ? 15 : 2) + phase)
  p.leftFoot.position.y = 0.18 + Math.max(0, stride) * (running ? 0.2 : 0.015)
  p.rightFoot.position.y = 0.18 + Math.max(0, -stride) * (running ? 0.2 : 0.015)
  p.leftFoot.rotation.x = stride * (running ? 0.43 : 0.025)
  p.rightFoot.rotation.x = -p.leftFoot.rotation.x
  p.root.rotation.z = stride * (running ? 0.035 : 0.015)
  p.pennant.rotation.set(-.48 + stride*(running?.22:.045),.12,-.35+stride*.08)
  p.rightArm.rotation.x = shot ? -.15 : -.03
  p.leftFoot.position.z = -.12 + stride * (running ? .13 : .012)
  p.rightFoot.position.z = -.12 - stride * (running ? .13 : .012)
  p.gun.rotation.x = shot ? -.055 : 0
  p.leftArm.rotation.x = stride * (running ? 0.1 : 0.035)
  p.gun.position.z = -0.6 + (shot ? 0.045 : 0)
  p.muzzle.visible = shot
}

export function createPickup(kind: string): THREE.Group {
  const group = new THREE.Group(), body = material('#254c55', 0.65, 0.3), gold = material('#f6b968', 0.7, 0.27)
  const glow = new THREE.MeshStandardMaterial({ color: '#a3fff1', emissive: '#21bfae', emissiveIntensity: 1.6 })
  if (kind === 'bomb') {
    part(group, sphere, body, [0, 0.15, 0], [0.38, 0.38, 0.38])
    part(group, torus, gold, [0, 0.15, 0], [0.38, 0.38, 0.38]).rotation.x = Math.PI / 2
    part(group, torus, gold, [0, 0.57, 0], [0.18, 0.18, 0.18])
    part(group, sphere, glow, [0, 0.25, 0.34], [0.08, 0.08, 0.04])
  } else if (kind === 'magnet') {
    part(group,new THREE.TorusGeometry(.31,.11,9,20,Math.PI),body,[0,.19,0]).rotation.z=Math.PI
    for(const side of [-1,1]) {part(group,rounded,gold,[side*.31,.3,0],[.2,.31,.21]);part(group,rounded,glow,[side*.31,.51,0],[.19,.14,.20])}
  } else if (kind === 'shield') {
    const badge=new PaintedMesh(); badge.plate('#c1a16c',[[-.38,.30],[0,.42],[.38,.30],[.30,-.13],[0,-.44],[-.30,-.13]],.13,[0,.2,-.1]);badge.plate('#315b6a',[[-.30,.24],[0,.34],[.30,.24],[.23,-.10],[0,-.33],[-.23,-.10]],.06,[0,.2,.05]);
    group.add(new THREE.Mesh(badge.bake(),new THREE.MeshStandardMaterial({vertexColors:true,metalness:.54,roughness:.36})));part(group,rounded,glow,[0,.23,.14],[.11,.37,.045]);part(group,rounded,glow,[0,.29,.14],[.31,.065,.045]);
  } else {
    part(group, rounded, body, [0, 0.2, 0], [0.63, 0.65, 0.26])
    part(group, rounded, gold, [0, 0.2, -0.16], [0.5, 0.51, 0.05])
    part(group, rounded, glow, [0, 0.2, -0.2], [0.11, 0.36, 0.035])
    if (kind === 'heal') part(group, rounded, glow, [0, 0.2, -0.2], [0.36, 0.11, 0.035])
  }
  return group
}

export function createBoss(): THREE.Group {
  const root = new THREE.Group(), armor = material('#364f61', 0.72, 0.3), edge = material('#b49362', 0.8, 0.26)
  const energy = new THREE.MeshStandardMaterial({ color: '#ffca77', emissive: '#ff7f3d', emissiveIntensity: 2 })
  part(root, sphere, armor, [0, 2.4, 0], [1.65, 1.8, 1])
  part(root, rounded, armor, [0, 3.7, 0.35], [1.8, 1, 0.7])
  for (const side of [-1, 1]) {
    part(root, sphere, edge, [side * 1.6, 2.5, 0], [0.65, 1.1, 0.75])
    part(root, rounded, armor, [side * 1, 0.6, 0], [0.9, 1.2, 1.25])
    part(root, sphere, energy, [side * 0.5, 3.8, 0.72], [0.2, 0.17, 0.1])
    part(root, new THREE.ConeGeometry(0.22, 1.1, 8), edge, [side * 0.75, 4.65, 0.2]).rotation.z = -side * 0.4
  }
  for (let i = 0; i < 5; i++) part(root, rounded, energy, [(i - 2) * 0.23, 3.25, 0.77], [0.12, 0.17, 0.1])
  const core = part(root, torus, edge, [0, 2.25, 0.93], [0.65, 0.65, 0.5]); core.rotation.z = Math.PI / 4
  part(root, sphere, energy, [0, 2.25, 1], [0.48, 0.48, 0.12])
  return root
}
