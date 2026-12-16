// Offline Three.js scene, rendered by render-shrine-censer.py. No renderer ships to the dashboard.
import * as T from 'three'

const role = location.hash.slice(1)
const art = new Image()
art.src = 'art.webp'
await art.decode()
const tau = 2 * Math.PI
const width = 1024,
  height = 896
const { sin, cos, min, max, pow } = Math
let seed = 13522
function rand() {
  seed = (1664525 * seed + 1013904223) >>> 0
  return seed / 4294967296
}
const smooth = (a, b, t) => {
  const s = min(1, max(0, (t - a) / (b - a)))
  return s * s * (3 - 2 * s)
}
const renderer = new T.WebGLRenderer({ antialias: true, alpha: true })
renderer.setSize(width, height)
const scene = new T.Scene()
const camera = new T.PerspectiveCamera(35, width / height, 0.01, 40)
const output = document.createElement('canvas')
output.width = width
output.height = height
const ctx = output.getContext('2d')
// Light cards in the reflection probe give polished edges a moving highlight as the camera orbits.
renderer.toneMapping = T.ACESFilmicToneMapping
renderer.toneMappingExposure = 1.03
renderer.shadowMap.enabled = true
renderer.shadowMap.type = T.PCFShadowMap
const accent = { gpt: 0x75ffe0, claude: 0xff7648, gemini: 0x898bff, deepseek: 0x3cdfff }[role]
const studio = new T.Scene()
studio.background = new T.Color(0x232031)
for (const [x, y, z, w, h, tint, power] of [
  [-4, 2, 2, 2, 5, 0xffe5b9, 5],
  [1, 4, 0, 4, 2, 0xfff6dc, 3.5],
  [4, 0.6, 1, 0.65, 5, 0xffd895, 5],
  [2, 2, -3, 3.2, 3, accent, 6],
  [-4, 1, -2, 1, 4, accent, 3],
  [-1, -2, 4, 3, 0.45, 0xffcb8c, 2.7],
  [0, -2, 0, 4, 3, 0xffb271, 0.18],
  [1, 0, 4, 0.55, 2, 0xfff2db, 1.5],
]) {
  const panel = new T.Mesh(
    new T.PlaneGeometry(w, h),
    new T.MeshBasicMaterial({ color: new T.Color(tint).multiplyScalar(power) }),
  )
  panel.position.set(x, y, z)
  panel.lookAt(0, 0, 0)
  studio.add(panel)
}
const probe = new T.PMREMGenerator(renderer)
scene.environment = probe.fromScene(studio, 0.015).texture
scene.environmentIntensity = 0.67
probe.dispose()
function canvas(w, h) {
  const sheet = document.createElement('canvas')
  sheet.width = w
  sheet.height = h
  return sheet.getContext('2d')
}
function texture(paint, w = 512, h = 512) {
  const brush = canvas(w, h)
  paint(brush, w, h)
  const map = new T.CanvasTexture(brush.canvas)
  map.wrapS = map.wrapT = T.RepeatWrapping
  map.colorSpace = T.SRGBColorSpace
  return map
}
// Layered mineral veins and fine pores for stone, lacquer and incense powder.
const grain = texture((p, w, h) => {
  const pixels = p.createImageData(w, h)
  for (let j = 0; j < w * h; j++) {
    const x = ((j % w) / w) * tau,
      y = (Math.floor(j / w) / h) * tau
    const vein = cos(6 * x + sin(y * 5) + 1.5 * cos(2 * y - 3 * x) + 0.4 * sin(8 * x + 13 * y))
    const v = 195 + rand() * 56 + vein * 11 + cos(3 * x + 4 * y) * 10
    pixels.data.set([v, v, v, 255], 4 * j)
  }
  p.putImageData(pixels, 0, 0)
})
const finish = (color, metalness, roughness, options = {}) =>
  new T.MeshStandardMaterial({ color, metalness, roughness, ...options })
const brass = finish(0xf3b55e, 0.91, 0.235, { roughnessMap: grain })
const bronze = finish(0x97522b, 0.86, 0.36, { map: grain })
const jade = finish(0x087768, 0.46, 0.23, { map: grain, roughnessMap: grain })
const orb = new T.MeshPhysicalMaterial({
  color: 0x0ac99f,
  metalness: 0.22,
  roughness: 0.17,
  clearcoat: 1,
  emissive: 0x023027,
})
const bark = finish(0xb16c3e, 0, 0.94, { map: grain, bumpMap: grain, bumpScale: 0.015 })
const lacquer = finish(0x8e1008, 0.29, 0.24, { map: grain })
const coal = new T.MeshBasicMaterial({ color: 0xffdd94 })
const powder = texture((p, w, h) => {
  const pixels = p.createImageData(w, h)
  for (let j = 0; j < w * h; j++) {
    const v = (1 - 0.47 * Math.pow(1 - j / (w * h), 5)) * (93 + rand() * 162)
    pixels.data.set([v, v, v, 255], 4 * j)
  }
  p.putImageData(pixels, 0, 0)
})
const ash = finish(0x987261, 0, 1, { map: powder, bumpMap: powder, bumpScale: 0.02, side: T.DoubleSide })
const root = new T.Group()
scene.add(root)
function mesh(shape, material, parent = root) {
  const obj = new T.Mesh(shape, material)
  obj.castShadow = obj.receiveShadow = true
  parent.add(obj)
  return obj
}
function lathe(profile, mat, parent = root) {
  return mesh(
    new T.LatheGeometry(
      profile.map((p) => new T.Vector2(...p)),
      96,
    ),
    mat,
    parent,
  )
}
function ring(r, y, thickness, mat, parent = root) {
  const band = mesh(new T.TorusGeometry(r, thickness, 12, 128), mat, parent)
  band.rotation.x = Math.PI / 2
  band.position.y = y
  return band
}
function bead(x, y, z, r, mat, parent = root) {
  const pearl = mesh(new T.SphereGeometry(r, 32, 20), mat, parent)
  pearl.position.set(x, y, z)
  return pearl
}
function tube(points, r, mat, parent = root) {
  const path = new T.CatmullRomCurve3(points.map((v) => new T.Vector3(...v)))
  return mesh(new T.TubeGeometry(path, Math.max(32, points.length), r, 12, false), mat, parent)
}
const key = new T.DirectionalLight(0xffdeb3, 2.2)
key.position.set(-3, 5, 2)
key.castShadow = true
key.shadow.mapSize.set(1536, 1536)
Object.assign(key.shadow.camera, { left: -2, right: 2, bottom: -2, top: 2, near: 2, far: 10 })
key.shadow.normalBias = 0.003
key.shadow.bias = -0.00012
key.shadow.radius = 3
const rim = new T.DirectionalLight(accent, 3.5)
rim.position.set(2, 3, -3)
const ember = new T.PointLight(accent, 0, 2.4)
scene.add(key, rim, ember)
const floorY = { gpt: -0.578, claude: -1.062, gemini: -1.065, deepseek: -0.188 }[role]
const shadow = mesh(
  new T.PlaneGeometry(7, 7),
  new T.ShadowMaterial({ opacity: role === 'gpt' ? 0.48 : 0.19 }),
  scene,
)
shadow.position.y = floorY
shadow.rotation.x = -Math.PI / 2
shadow.castShadow = false
function glow(x, y, r, color) {
  const g = ctx.createRadialGradient(x, y, 0, x, y, r)
  g.addColorStop(0, color)
  g.addColorStop(1, 'transparent')
  ctx.fillStyle = g
  ctx.fillRect(x - r, y - r, 2 * r, 2 * r)
}
const dust = Array.from({ length: 130 }, () => [rand(), rand(), rand()])
function mandala(t, turn) {
  ctx.save()
  ctx.translate(width / 2, height * 0.49)
  ctx.rotate(t * 0.06 + (turn * tau) / 6)
  ctx.globalAlpha = 0.31 + 0.5 * turn
  for (const r of [254, 262, 326, 330, 351, 387]) {
    ctx.lineWidth = r === 326 ? 2 : 1
    ctx.strokeStyle = r === 262 ? '#bef4d2aa' : '#ddb57899'
    ctx.beginPath()
    ctx.arc(0, 0, r, 0, tau)
    ctx.stroke()
  }
  ctx.fillStyle = '#ebc280'
  for (let i = 0; i < 120; i++) {
    ctx.rotate(tau / 120)
    ctx.fillRect(-1, 336, 2, i % 5 === 0 ? 15 : 6)
    if (i % 15 !== 0) continue
    const trigram = [7, 3, 5, 1, 0, 4, 2, 6][i / 15]
    for (let j = 0; j < 3; j++) {
      const y = 274 + 14 * j
      if (trigram & (1 << j)) ctx.fillRect(-29, y, 58, 6)
      else {
        ctx.fillRect(-29, y, 24, 6)
        ctx.fillRect(5, y, 24, 6)
      }
    }
    ctx.save()
    ctx.rotate(tau / 16)
    ctx.fillRect(-1, 264, 2, 63)
    glow(0, 326, 28, '#ffdc91')
    ctx.fillRect(-3, 323, 6, 6)
    ctx.restore()
  }
  ctx.restore()
}
// Translucent smoke sheets fade at the leading edge and fold as they rise.
const smoke = canvas(width, height)
function incenseSmoke(x, y, t, i = 0) {
  if (t < 0) return
  ctx.save()
  ctx.globalCompositeOperation = 'lighter'
  glow(x, y, 37 + sin(t * 21) * 4, '#ff5724b0')
  glow(x, y, 17, '#ff912cee')
  glow(x, y, 5, '#fff4c9')
  const length = smooth(0, 1.58, t)
  smoke.clearRect(0, 0, width, height)
  const ink = smoke.createLinearGradient(x, y, x, y - 315 * length)
  ink.addColorStop(0, '#ffddae20')
  ink.addColorStop(0.32, '#eef6ff10')
  ink.addColorStop(1, '#ddffff00')
  smoke.strokeStyle = ink
  smoke.lineWidth = 2
  for (let strand = 0; strand < 50; strand++) {
    const phase = (strand / 50) * tau
    smoke.beginPath()
    for (let k = 0; k <= 84 * length; k++) {
      const u = k / 84
      const a = 3 * t - 11 * u + i * 0.53
      const curl = sin(a) * 27 + cos(1.82 * a) * 18 + sin(phase + a) * 29 + sin(phase) * 19
      smoke.lineTo(x + curl * pow(u, 0.87) + u * 43, y - u * 315 + cos(phase + a) * u * 27)
    }
    smoke.stroke()
  }
  ctx.filter = 'blur(2px)'
  ctx.drawImage(smoke.canvas, 0, 0)
  ctx.restore()
}
function group(parent = root) {
  const g = new T.Group()
  parent.add(g)
  return g
}
function project(object, x = 0, y = 0, z = 0) {
  const v = object.localToWorld(new T.Vector3(x, y, z)).project(camera)
  return [((v.x + 1) * width) / 2, ((1 - v.y) * height) / 2]
}
function stroke(points, color, w) {
  ctx.strokeStyle = color
  ctx.lineWidth = w
  ctx.beginPath()
  for (const [x, y] of points) ctx.lineTo(x, y)
  ctx.stroke()
}
function star(x, y, size, tint = '#ffe0a2') {
  ctx.save()
  ctx.translate(x, y)
  glow(0, 0, size * 2, tint + '70')
  ctx.fillStyle = tint
  ctx.beginPath()
  for (let i = 0; i < 4; i++) {
    ctx.lineTo(0, -size)
    ctx.quadraticCurveTo(0, 0, size, 0)
    ctx.rotate(tau / 4)
  }
  ctx.fill()
  ctx.restore()
}
function flare(x, y, t, tint = '#ffcd75') {
  if (t < 0 || t > 1.4) return
  ctx.save()
  ctx.globalCompositeOperation = 'lighter'
  ctx.globalAlpha *= 1 - smooth(0, 1.4, t)
  glow(x, y, 104, tint + '98')
  star(x, y, 23 * (1 - t / 1.4), '#ffefba')
  for (const [a, b, c] of dust.slice(0, 60)) {
    const r = (40 + b * 175) * (1 - Math.exp(-t * 2.2))
    const dx = x + sin(a * tau) * r,
      dy = y + cos(a * tau) * r + 88 * t * t
    glow(dx, dy, 8, tint)
    ctx.fillStyle = '#fff9d1'
    ctx.fillRect(dx, dy, c * 2.6, c * 2.6)
  }
  ctx.restore()
}
// Only scenery from the corresponding painting is used behind the miniature.
function scenery(crop, shade, t) {
  ctx.save()
  ctx.filter = 'blur(10px)'
  ctx.drawImage(art, ...crop, -30 - t * 18, -30, width + 140, height + 80)
  ctx.restore()
  ctx.fillStyle = shade
  ctx.fillRect(0, 0, width, height)
}
function motes(t, tint) {
  for (const [a, b, c] of dust) {
    const x = width * a + 20 * sin(t * 1.6 + b * 40),
      y = (height * (1 + b) - t * (25 + c * 53)) % height
    const bokeh = c > 0.84
    glow(x, y, bokeh ? 45 : 6, tint + (bokeh ? '50' : '83'))
    if (bokeh) {
      ctx.fillStyle = tint + '20'
      ctx.beginPath()
      ctx.arc(x, y, c ** 7 * 22, 0, tau)
      ctx.fill()
      continue
    }
    ctx.fillStyle = tint + 'bd'
    ctx.fillRect(x, y, 1 + c * 2, 1 + c * 2)
  }
}
// The reflection is rendered from below the surface. A half-resolution pass and
// a roughness blur keep the reflection softer than the object casting it.
const mirror = camera.clone()
const reflection = canvas(width / 2, height / 2)
function drawModel(t) {
  const water = role === 'deepseek'
  camera.updateMatrixWorld()
  const foot = project(scene, 0, floorY, 0)[1]
  const edge = foot - (water ? 220 : 110)
  const table = ctx.createLinearGradient(0, edge - 90, 0, edge + 270)
  const base = { gpt: '#0c3934', claude: '#49150c', gemini: '#1f1039', deepseek: '#076497' }[role]
  table.addColorStop(0, base + '00')
  table.addColorStop(0.38, base + 'eb')
  table.addColorStop(1, '#020611')
  ctx.fillStyle = table
  ctx.fillRect(0, edge - 90, width, height + 90 - edge)
  ctx.save()
  ctx.translate(512, foot)
  ctx.scale(1, water ? 0.25 : 0.19)
  glow(0, 0, 900, `#${new T.Color(accent).getHexString()}45`)
  glow(0, 0, 360, '#01000bf2')
  ctx.restore()
  const aim = camera.getWorldDirection(new T.Vector3())
  mirror.position.copy(camera.position)
  mirror.position.y = 2 * floorY - camera.position.y
  aim.y *= -1
  mirror.up.set(0, -1, 0)
  mirror.lookAt(aim.add(mirror.position))
  shadow.visible = false
  renderer.setViewport(0, 0, width / 2, height / 2)
  renderer.render(scene, mirror)
  reflection.clearRect(0, 0, width / 2, height / 2)
  reflection.filter = water ? 'blur(1px)' : 'blur(2.5px)'
  reflection.drawImage(renderer.domElement, 0, -height / 2)
  ctx.save()
  ctx.translate(width, 0)
  ctx.scale(-1, 1)
  ctx.globalAlpha = water ? 0.62 : 0.32
  if (water) {
    for (let y = 0; y < height / 2; y++) {
      const drift = sin(y * 1.724 + t * 2) * 4 + sin(y * 0.41 - t * 4) * 7 + sin(y * 0.932 - t * 3) * 6
      ctx.drawImage(reflection.canvas, 0, y, width / 2, 1, drift, y * 2, width, 2)
    }
  } else ctx.drawImage(reflection.canvas, 0, 0, width, height)
  ctx.restore()
  if (water) {
    for (let i = 0; i < 6; i++) {
      const u = (0.26 * t + i / 6) % 1
      ctx.beginPath()
      ctx.ellipse(512, foot, 748 * u, 165 * u, 0, 0, tau)
      ctx.strokeStyle = `rgba(130,243,255,${0.74 * (1 - u)})`
      ctx.lineWidth = 1.5
      ctx.stroke()
    }
  }
  shadow.visible = true
  renderer.setViewport(0, 0, width, height)
  renderer.render(scene, camera)
  ctx.drawImage(renderer.domElement, 0, 0)
}
function tripod() {
  // Tripod with rolled rim, relief petals, cloud-scroll handles and enamel inlay.
  lathe(
    [
      [0, -0.38],
      [0.32, -0.37],
      [0.51, -0.29],
      [0.65, -0.18],
      [0.71, -0.06],
      [0.71, 0.02],
      [0.69, 0.09],
      [0.61, 0.17],
      [0.59, 0.22],
      [0.6, 0.27],
      [0.66, 0.31],
      [0.66, 0.35],
      [0.57, 0.35],
      [0.55, 0.24],
      [0, 0.19],
    ],
    jade,
  )
  for (const [r, y, w] of [
    [0.37, -0.35, 0.035],
    [0.49, -0.29, 0.014],
    [0.7, -0.09, 0.013],
    [0.71, 0.005, 0.018],
    [0.67, 0.113, 0.014],
    [0.61, 0.165, 0.021],
    [0.6, 0.235, 0.016],
    [0.638, 0.309, 0.035],
    [0.654, 0.349, 0.018],
  ])
    ring(r, y, w, brass)
  lathe(
    [
      [0, 0.218],
      [0.42, 0.236],
      [0.56, 0.26],
    ],
    ash,
  )
  for (let i = 0; i < 3; i++) {
    const a = (tau * (i + 0.5)) / 3
    const leg = tube(
      [
        [0.43 * sin(a), -0.2, 0.43 * cos(a)],
        [0.54 * sin(a), -0.32, 0.54 * cos(a)],
        [0.53 * sin(a), -0.48, 0.53 * cos(a)],
        [0.56 * sin(a), -0.53, 0.56 * cos(a)],
      ],
      0.071,
      bronze,
    )
    bead(leg.position.x + 0.56 * sin(a), -0.53, 0.56 * cos(a), 0.087, brass).scale.y = 0.53
    bead(0.53 * sin(a), -0.3, 0.53 * cos(a), 0.085, brass)
  }
  for (let i = 0; i < 32; i++) {
    const a = (tau * i) / 32
    const p = bead(0.586 * sin(a), -0.216, 0.586 * cos(a), 0.065, brass)
    p.scale.set(0.64, 2.26, 0.42)
    p.rotation.order = 'YXZ'
    p.rotation.y = a
    p.rotation.x = 0.92
    bead(0.69 * sin(a), 0.063, 0.69 * cos(a), 0.025, brass)
    const x = 0.712 * sin(a),
      z = 0.712 * cos(a)
    const inlay = mesh(new T.BoxGeometry(0.048, 0.048, 0.014), i % 2 ? brass : orb)
    inlay.position.set(x, -0.045, z)
    inlay.rotation.order = 'YXZ'
    inlay.rotation.y = a
    inlay.rotation.z = Math.PI / 4
  }
  for (const side of [-1, 1]) {
    const scroll = [
      [0.59, 0.14],
      [0.78, 0.16],
      [0.98, 0.26],
      [1.06, 0.43],
      [1.01, 0.54],
      [0.91, 0.54],
      [0.86, 0.47],
      [0.91, 0.4],
      [0.97, 0.43],
    ]
    tube(
      scroll.map(([x, y]) => [x * side, y, 0]),
      0.045,
      brass,
    )
    tube(
      [
        [0.66 * side, 0.01, 0],
        [0.89 * side, 0.05, 0],
        [0.99 * side, 0.14, 0],
        [1.055 * side, 0.4, 0],
      ],
      0.034,
      bronze,
    )
    bead(0.955 * side, 0.449, 0, 0.052, orb)
    const handle = mesh(new T.TorusGeometry(0.15, 0.021, 8, 48), brass)
    handle.position.set(0.88 * side, -0.003, 0.02)
    bead(0.88 * side, -0.16, 0.02, 0.041, brass)
    bead(0.88 * side, -0.25, 0.02, 0.066, orb).scale.y = 1.45
  }
  const seal = mesh(new T.TorusGeometry(0.132, 0.014, 8, 48), brass)
  seal.position.set(0, -0.018, 0.72)
  bead(0, -0.018, 0.715, 0.124, bronze).scale.z = 0.4
  bead(0, -0.018, 0.748, 0.087, orb).scale.z = 0.45
  // Twisted gold wires trace paired ruyi scrolls around the bowl.
  for (let i = 0; i < 16; i++) {
    const cell = group()
    cell.rotation.y = (tau * i) / 16
    for (const sign of [-1, 1]) {
      tube(
        [
          [0, 0.13, 0.67],
          [sign * 0.083, 0.103, 0.688],
          [sign * 0.114, 0.047, 0.69],
          [sign * 0.072, 0.026, 0.706],
          [sign * 0.054, 0.055, 0.713],
          [sign * 0.073, 0.072, 0.706],
        ],
        0.006,
        brass,
        cell,
      )
      tube(
        [
          [0, -0.31, 0.47],
          [sign * 0.061, -0.236, 0.593],
          [sign * 0.096, -0.178, 0.652],
          [0, -0.105, 0.707],
        ],
        0.007,
        brass,
        cell,
      )
    }
    bead(0, 0.076, 0.694, 0.028, orb, cell)
  }
  for (let i = 0; i < 128; i++) {
    const a = (tau * i) / 128
    bead(0.611 * sin(a), 0.202, 0.611 * cos(a), 0.013, brass)
  }
  for (const radius of [0.97, 1.015, 1.16]) ring(radius, -0.574, 0.004, brass)
  const sticks = []
  for (const i of [-1, 0, 1]) {
    const stick = new T.Group()
    root.add(stick)
    for (const [y, len, r, mat] of [
      [0.165, 0.33, 0.018, lacquer],
      [0.95, 1.24, 0.017, bark],
      [0.33, 0.06, 0.021, brass],
      [1.57, 0.024, 0.018, bronze],
    ]) {
      mesh(new T.CylinderGeometry(r, r, len, 12), mat, stick).position.y = y
    }
    stick.rotation.z = -i * 0.065
    sticks.push(stick)
  }
  return (t) => {
    const turn = smooth(-0.4, 2.45, t)
    const settle = smooth(2.38, 4.94, t)
    const distance = 2.63 + 2.38 * turn - 0.34 * settle
    const angle = 1.32 - 1.36 * turn - 0.045 * t
    camera.position.set(
      distance * sin(angle),
      1.26 + 1.23 * sin(turn * Math.PI) + 0.45 * turn,
      distance * cos(angle),
    )
    camera.lookAt(0, 0.03 + 0.61 * turn + 0.085 * settle, 0)
    sticks.forEach((stick, j) => {
      const drop = 1 - smooth(0.32 + 0.12 * j, 1.68 + 0.12 * j, t)
      stick.position.set((j - 1) * 0.12, 0.18 + drop * 2.3 + (j === 1 ? 0.08 : 0), 0)
      stick.rotation.z = (1 - j) * (0.068 + drop * 0.34)
    })
    ember.position.set(0.31 * sin(4 * t), 0.8 + turn, 0.3 * cos(4 * t))
    ember.intensity = 0.22 + turn * 0.12
    scenery([991, 0, 470, 500], '#001b18a3', t)
    glow(512, 420, 640, '#026d55ab')
    mandala(t, turn)
    motes(t, '#ffe289')
    drawModel(t)
    sticks.forEach((stick, j) => {
      const [x, y] = project(stick, 0, 1.59)
      const burn = 2.67 + j * 0.19
      for (let i = 0; i < 34; i++) {
        const h = t - i * 0.008
        if (h < 0.5 || h > burn) continue
        const u = smooth(0.5, burn, h),
          a = tau * (1.5 * u + j / 3)
        glow(
          512 + (x - 512) * u + 320 * sin(a) * (1 - u),
          420 + (y - 420) * u + 320 * cos(a) * (1 - u),
          16 - i * 0.42,
          '#cbffe490',
        )
      }
      ctx.save()
      ctx.globalAlpha = 0.73
      flare(x, y, t - burn, '#83ffd6')
      ctx.restore()
      incenseSmoke(x, y, t - burn, j)
    })
  }
}

// Paint the plum branches directly on the silk. Both the colour and the
// transmitted light use this map, so the design remains visible when lit.
function paintedSilk() {
  return texture(
    (p, w, h) => {
      const dye = p.createLinearGradient(0, 0, 0, h)
      for (const [u, c] of [
        [0, '#6f0a02'],
        [0.22, '#fb4b0d'],
        [0.51, '#ffbb4b'],
        [0.8, '#fc530a'],
        [1, '#720802'],
      ])
        dye.addColorStop(u, c)
      p.fillStyle = dye
      p.fillRect(0, 0, w, h)
      for (let i = 0; i < 21000; i++) {
        p.fillStyle = i % 2 ? '#fff9ab22' : '#83190a22'
        p.fillRect(rand() * w, rand() * h, rand() * 9, 1)
      }
      for (let i = 0; i < 62; i++) {
        p.fillStyle = '#68120345'
        p.fillRect(0, (h * (i + 0.5)) / 62, w, 1.7)
      }
      function blossom(x, y, r) {
        p.save()
        p.translate(x, y)
        p.fillStyle = rand() < 0.35 ? '#b3070b' : '#fff3b9'
        p.rotate(rand() * tau)
        for (let k = 0; k < 5; k++) {
          p.rotate(tau / 5)
          p.beginPath()
          p.ellipse(0, r * 0.69, r * 0.43, r * 0.56, 0, 0, tau)
          p.fill()
        }
        p.beginPath()
        p.arc(0, 0, r * 0.39, 0, tau)
        p.fillStyle = '#983111'
        p.fill()
        p.restore()
      }
      for (let j = -1; j < 6; j++) {
        let x = (j * w) / 5,
          y = h
        for (let i = 0; i < 13; i++) {
          const nx = x + rand() * 52,
            ny = y - 20 - rand() * 42
          p.strokeStyle = '#520e08'
          p.lineWidth = 16 - i * 1.1
          p.beginPath()
          p.moveTo(x, y)
          p.lineTo(nx, ny)
          p.stroke()
          x = nx
          y = ny
          if (i < 3) continue
          const dx = (i % 2 ? 1 : -1) * (40 + rand() * 58),
            dy = -rand() * 76
          p.beginPath()
          p.moveTo(x, y)
          p.quadraticCurveTo(x + dx * 0.75, y + dy * 0.26, x + dx, y + dy)
          p.lineWidth = 3
          p.stroke()
          blossom(x + dx, y + dy, 6 + rand() * 12)
          if (i % 3) blossom(x + dx * 0.7, y + dy * 0.48, 5 + rand() * 11)
        }
      }
    },
    2048,
    640,
  )
}
function lantern() {
  const lamp = group()
  const painting = paintedSilk()
  const silk = finish(0xffe7c5, 0, 0.86, {
    map: painting,
    bumpMap: grain,
    bumpScale: 0.002,
    emissive: 0xffcd95,
    emissiveMap: painting,
  })
  const form = Array.from({ length: 97 }, (_, j) => {
    const y = (j / 96 - 0.5) * 0.98
    return [0.53 * Math.sqrt(1 - 2.8 * y * y) + 0.003 * cos(j * Math.PI), y]
  })
  lathe(form, silk, lamp)
  for (let i = 0; i < 16; i++) {
    const a = (i * tau) / 16
    tube(
      form.filter((_, j) => j % 4 === 0).map(([r, y]) => [r * sin(a), y, r * cos(a)]),
      0.005,
      bronze,
      lamp,
    )
    for (const side of [-1, 1]) {
      const scroll = group(lamp)
      scroll.rotation.y = a
      scroll.scale.y = side
      tube(
        [
          [0, 0.448, 0.36],
          [0.035, 0.392, 0.404],
          [0, 0.333, 0.444],
          [-0.035, 0.392, 0.404],
          [0, 0.448, 0.36],
        ],
        0.007,
        brass,
        scroll,
      )
      bead(0, 0.335, 0.445, 0.013, brass, scroll)
      bead(0, 0.538, 0.252, 0.021, brass, scroll)
    }
  }
  for (const side of [1, -1]) {
    for (const [r, y, w] of [
      [0.305, 0.49, 0.025],
      [0.34, 0.47, 0.012],
      [0.415, 0.4, 0.009],
      [0.253, 0.59, 0.025],
    ])
      ring(r, y * side, w, brass, lamp)
    mesh(new T.CylinderGeometry(0.25, 0.25, 0.1, 32), bronze, lamp).position.y = 0.54 * side
  }
  tube(
    [
      [0, 0.6, 0],
      [0, 1, 0],
      [0, 2.5, 0],
    ],
    0.012,
    brass,
    lamp,
  )
  const fringe = group(lamp)
  fringe.position.y = -0.6
  for (let i = 0; i < 59; i++) {
    const a = (tau * i) / 59
    tube(
      [
        [0, -0.04, 0],
        [0.05 * cos(a), -0.2, 0.05 * sin(a)],
        [0.09 * cos(a), -0.48 - rand() * 0.07, 0.09 * sin(a)],
      ],
      0.004,
      i % 6 ? lacquer : brass,
      fringe,
    )
  }
  bead(0, -0.09, 0, 0.071, brass, fringe)
  bead(0, -0.18, 0, 0.055, orb, fringe)
  // A slanted joss stick in a carved red and gold incense boat.
  const tray = group()
  tray.position.set(0, -0.94, 0.4)
  for (const side of [1, -1]) {
    tube(
      [
        [-1, 0.18, 0],
        [-0.8, 0.014, 0.13 * side],
        [0, 0, 0.2 * side],
        [0.8, 0.014, 0.13 * side],
        [1, 0.18, 0],
      ],
      0.024,
      brass,
      tray,
    )
    bead(0.71 * side, -0.05, 0, 0.12, brass, tray).scale.set(0.7, 0.6, 1)
  }
  bead(0, -0.026, 0, 0.97, lacquer, tray).scale.set(1, 0.066, 0.203)
  bead(0.74, 0.06, 0, 0.111, brass, tray)
  for (let i = 0; i < 64; i++) {
    const a = (tau * i) / 64
    bead(0.931 * cos(a), -0.008, 0.192 * sin(a), 0.009, brass, tray)
  }
  for (let i = 0; i < 8; i++) {
    const a = (tau * i) / 8
    const leaf = bead(0.74 + 0.094 * cos(a), 0.045, 0.094 * sin(a), 0.047, brass, tray)
    leaf.scale.set(1.36, 0.62, 0.76)
    leaf.rotation.y = -a
  }
  const tip = [-0.55, 0.55, 0]
  tube([[0.74, 0.06, 0], [0.4, 0.19, 0], tip], 0.022, bark, tray)
  // Folded paper facets with independent wing hinges.
  const bird = group()
  function fold(parent, points, color) {
    const geom = new T.BufferGeometry()
    geom.setAttribute('position', new T.Float32BufferAttribute(points.flat(), 3))
    geom.computeVertexNormals()
    const paper = finish(color, 0.13, 0.67, { emissive: 0x3c1907 })
    paper.side = T.DoubleSide
    mesh(geom, paper, parent)
  }
  const wings = []
  for (const side of [-1, 1]) {
    const wing = group(bird)
    wings.push(wing)
    const ridge = [0.08, 0.063, 0.18 * side],
      leading = [-0.142, 0.015, 0],
      edge = [0.19, 0.24, side * 0.59]
    fold(wing, [leading, edge, ridge], 0xffedc6)
    fold(wing, [leading, ridge, [0.196, 0, 0]], 0xf4be76)
    fold(wing, [[0.196, 0, 0], ridge, edge], 0xffe4b3)
    tube([leading, ridge, edge], 0.003, brass, wing)
    fold(
      bird,
      [
        [0.45, 0.16, 0.155 * side],
        [-0.19, 0.026, 0],
        [0.09, -0.04, 0.07 * side],
      ],
      0xffdf99,
    )
    fold(
      bird,
      [
        [0.45, 0.16, 0.155 * side],
        [0.2, 0.069, 0],
        [0.09, -0.04, 0.07 * side],
      ],
      0xe9a54a,
    )
    fold(
      bird,
      [
        [0.13, 0.064, 0],
        [-0.27, 0.042, 0],
        [-0.05, -0.087, 0.07 * side],
      ],
      0xffe9b5,
    )
    fold(
      bird,
      [
        [-0.36, 0.078, 0],
        [-0.23, 0.12, side * 0.02],
        [-0.14, -0.047, 0],
      ],
      0xffcc7b,
    )
    bead(-0.24, 0.072, 0.019 * side, 0.01, bronze, bird)
  }
  return (t) => {
    const light = smooth(0.15, 1.18, t),
      glide = smooth(1.1, 2.91, t),
      lift = smooth(2.91, 4.36, t)
    const widen = smooth(-0.28, 1.86, t),
      dive = smooth(1.65, 3.25, t),
      pan = smooth(3.05, 4.9, t)
    camera.position.set(
      1.48 - 1.29 * widen - 0.68 * dive - 0.32 * pan,
      0.37 + 0.77 * dive - 0.19 * pan,
      2.24 + 2.18 * widen - 0.58 * dive + 0.4 * pan,
    )
    camera.lookAt(
      0.56 * (1 - widen) - 0.14 * dive + 0.14 * pan,
      0.5 - 0.46 * widen - 0.31 * dive + 0.27 * pan,
      0.2,
    )
    lamp.rotation.z = sin(2.3 * t) * 0.07
    lamp.rotation.y = 0.32 * t + 0.22 * widen
    lamp.position.set(0.58 + 0.095 * sin(t * 2.3), 0.48 + 0.053 * cos(2.3 * t), 0)
    silk.emissiveIntensity = (0.19 + 2.18 * light) * (0.98 + 0.05 * sin(t * 11) + 0.033 * cos(7 * t))
    fringe.rotation.z = 0.23 * sin(2.3 * t - 0.6)
    bird.position.set(
      0.65 - 0.97 * glide - 1.82 * lift,
      0.38 - 0.79 * glide + 0.38 * sin(Math.PI * glide) + 1.4 * lift,
      0.47 + 0.19 * sin(Math.PI * glide),
    )
    bird.scale.setScalar(0.94 * smooth(0.94, 1.49, t))
    bird.rotation.set(0.53, 0.58 - 0.69 * glide, -0.16 + 0.7 * sin(Math.PI * glide) - 0.93 * lift)
    wings.forEach((wing, i) => {
      wing.rotation.x = (i ? 1 : -1) * (0.67 * sin(t * 13) + 0.14)
    })
    ember.position.copy(bird.position)
    ember.position.x -= 0.32
    ember.position.y += 0.08
    ember.intensity = 0.16 * light * (1 - lift)
    scenery([0, 84, 396, 480], '#240503ae', t)
    glow(732, 286, 596, '#d45023b5')
    motes(t, '#ffb557')
    drawModel(t)
    const [lx, ly] = project(lamp)
    glow(lx, ly, 339, '#ffa22c33')
    flare(lx, ly, t - 0.94)
    const [x, y] = project(tray, ...tip)
    const [bx, by] = project(bird, -0.36, 0.078)
    if (t > 0.94 && t < 2.99) {
      const u = smooth(2.56, 2.99, t)
      const fx = bx + (x - bx) * u,
        fy = by + (y - by) * u
      glow(fx, fy, 63, '#ff9822')
      glow(fx, fy, 18, '#ffeb9a')
      star(fx, fy, 17)
    }
    incenseSmoke(x, y, t - 2.99)
    flare(x, y, t - 2.99)
  }
}
// Twisted rows of facets scatter different colours across the prism as it turns.
function prism() {
  const positions = [],
    colors = []
  const rows = [
    [0, -0.415],
    [0.21, -0.105],
    [0.248, 0],
    [0.2, 0.13],
    [0, 0.416],
  ]
  const hues = [0x8356ff, 0xaccfff, 0xe09dff, 0x834abb, 0x76e0ff, 0x4435bb]
  function vertex(j, i) {
    const a = ((i + (j % 2) * 0.5) * tau) / 10
    const [r, y] = rows[j]
    return [r * sin(a), y, r * cos(a)]
  }
  for (let j = 1; j < rows.length; j++) {
    for (let i = 0; i < 10; i++) {
      const a = vertex(j - 1, i),
        b = vertex(j - 1, i + 1),
        c = vertex(j, i),
        d = vertex(j, i + 1)
      for (const tri of [
        [a, b, c],
        [c, b, d],
      ]) {
        positions.push(...tri.flat())
        const color = new T.Color(hues[Math.floor(rand() * hues.length)])
        for (let k = 0; k < 3; k++) colors.push(...color.toArray())
      }
    }
  }
  const cut = new T.BufferGeometry()
  cut.setAttribute('position', new T.Float32BufferAttribute(positions, 3))
  cut.setAttribute('color', new T.Float32BufferAttribute(colors, 3))
  cut.computeVertexNormals()
  const gem = mesh(
    cut,
    new T.MeshPhysicalMaterial({
      vertexColors: true,
      metalness: 0.54,
      roughness: 0.075,
      clearcoat: 1,
      iridescence: 0.76,
      emissive: 0x270759,
    }),
  )
  const lines = new T.LineSegments(
    new T.EdgesGeometry(cut),
    new T.LineBasicMaterial({ color: 0xf7edff, transparent: true, opacity: 0.26 }),
  )
  gem.add(lines)
  return gem
}
function orrery() {
  const velvet = finish(0x2c1b62, 0.46, 0.32, { map: grain })
  const silver = finish(0xbcb1df, 0.88, 0.18)
  const amethyst = finish(0xab62e4, 0.36, 0.12)
  const crystal = prism()
  const orbits = []
  for (let i = 0; i < 3; i++) {
    const orbit = group()
    orbit.position.y = 0.45
    const r = 0.47 + i * 0.198
    orbits.push(orbit)
    ring(r, 0, 0.012, brass, orbit)
    ring(r + 0.057, 0, 0.005, silver, orbit)
    for (let j = 0; j < 72; j++) {
      const a = (j * tau) / 72
      const tick = mesh(new T.BoxGeometry(0.005, 0.009, j % 3 ? 0.029 : 0.054), j % 3 ? silver : brass, orbit)
      tick.position.set((r + 0.029) * sin(a), 0, (r + 0.029) * cos(a))
      tick.rotation.y = a
      if (j % 12 !== 0) continue
      const setting = group(orbit)
      setting.position.copy(tick.position)
      setting.rotation.y = a
      const stone = mesh(new T.OctahedronGeometry(0.052), amethyst, setting)
      stone.scale.y = 1.58
      const fillet = mesh(new T.TorusGeometry(0.056, 0.006, 8, 4), brass, setting)
      fillet.scale.y = 1.6
    }
  }
  // The spiral rests on the grooved tray under the armillary sphere.
  const tray = group()
  tray.position.y = -0.72
  lathe(
    [
      [0, -0.33],
      [0.68, -0.33],
      [0.55, -0.28],
      [0.49, -0.23],
      [0.77, -0.14],
      [0.89, 0],
      [0.86, 0.01],
      [0.75, -0.04],
      [0, -0.04],
    ],
    velvet,
    tray,
  )
  for (const [r, y] of [
    [0.68, -0.33],
    [0.52, -0.254],
    [0.78, -0.14],
    [0.84, -0.08],
    [0.879, 0],
    [0.754, -0.042],
  ])
    ring(r, y, 0.015, brass, tray)
  for (let i = 0; i < 16; i++) {
    const a = (i * tau) / 16
    bead(0.79 * cos(a), -0.118, 0.79 * sin(a), 0.029, silver, tray)
  }
  for (let i = 0; i < 72; i++) {
    const a = (i * tau) / 72
    const notch = mesh(new T.BoxGeometry(0.009, 0.009, 0.103), brass, tray)
    notch.position.set(0.807 * sin(a), -0.014, 0.807 * cos(a))
    notch.rotation.order = 'YXZ'
    notch.rotation.y = a
    notch.rotation.x = -0.39
  }
  const spiral = Array.from({ length: 450 }, (_, i) => {
    const radius = 0.045 + 0.0015 * i,
      a = (tau * 6 * i) / 449
    return [radius * sin(a), -0.016, radius * cos(a)]
  })
  tube(spiral, 0.023, bark, tray)
  const nebula = canvas(1460, 640)
  for (let i = 0; i < 3600; i++) {
    const x = 1460 * rand(),
      y = 300 + (rand() + rand() + rand() - 1.5) * 246 + 42 * sin(x / 130)
    const r = i < 340 ? 14 + rand() * 76 : rand() * 1.6
    nebula.fillStyle = i < 340 ? (i % 2 ? '#8e59f806' : '#e675ac05') : '#f0cdff6c'
    nebula.beginPath()
    nebula.arc(x, y, r, 0, tau)
    nebula.fill()
  }
  const stars = [
    [207, 444],
    [512, 103],
    [817, 444],
  ]
  return (t) => {
    const align = smooth(0.12, 2.49, t)
    const fire = smooth(2.4, 3.04, t)
    const pull = smooth(-0.4, 2.02, t),
      tilt = smooth(1.75, 3.56, t)
    camera.position.set(-1.7 + 0.63 * t, 0.83 + 0.79 * pull + 1.38 * tilt, 2.35 + 2.16 * pull - 0.83 * tilt)
    camera.lookAt(0, 0.42 - 0.34 * pull - 0.175 * tilt, 0)
    tray.rotation.y = -1.44 + 1.12 * align + 0.14 * t
    crystal.rotation.y = t * 1.38 + align * 2
    crystal.position.y = 0.45 + 0.054 * cos(4 * t)
    ember.position.set(0, 0.28 - 0.8 * fire, 0.1)
    ember.intensity = 0.26 + 0.22 * align
    amethyst.emissive.setRGB(0.18, 0.06, 0.38).multiplyScalar(0.22 + align * 0.9 + 0.14 * sin(t * 7))
    orbits.forEach((orbit, i) => {
      orbit.rotation.set(
        (1 - align) * (t * 0.63 + i * 1.27) + align * (i - 0.88) * 0.26,
        t * (i * 0.5 - 1.12),
        (1 - align) * (t + i * 1.24),
      )
    })
    scenery([960, 0, 380, 362], '#130d32b2', t)
    ctx.save()
    ctx.translate(520, 334)
    ctx.rotate(-0.59 + 0.033 * t)
    ctx.globalCompositeOperation = 'screen'
    ctx.drawImage(nebula.canvas, -650 - 20 * t, -320)
    ctx.restore()
    glow(520, 380, 500, '#a577ff78')
    for (const [x, y, z] of dust) {
      star(x * width, y * height, (3 + sin(t * 3 + y * 60)) * z * 2.8, '#fff2ec')
    }
    drawModel(t)
    const c = project(crystal),
      tip = project(tray, ...spiral.at(-1))
    for (let i = 0; i < 3; i++) {
      const [x, y] = stars[i]
      const u = smooth(0.64 + i * 0.37, 1.28 + i * 0.37, t)
      ctx.save()
      ctx.globalAlpha = 1 - smooth(2.12, 2.67, t)
      ctx.shadowColor = ['#ff99c8', '#ffe9a7', '#86efff'][i]
      ctx.shadowBlur = 13
      stroke(
        [
          [x, y],
          [x + u * (c[0] - x), y + u * (c[1] - y)],
        ],
        ['#ff99c8', '#ffe9a7', '#86efff'][i],
        3,
      )
      star(x, y, 16 + 6 * cos(t * 5 + i * 2))
      ctx.restore()
    }
    ctx.save()
    ctx.globalCompositeOperation = 'lighter'
    glow(...c, 150, '#ae73ff27')
    star(...c, 9 + 17 * align, '#ffe9c2')
    if (fire > 0) {
      ctx.globalAlpha = 1 - smooth(3.04, 3.48, t)
      for (let i = -4; i <= 4; i++) {
        stroke(
          [c, [c[0] + (tip[0] - c[0]) * fire + sin(Math.PI * fire) * i * 16, c[1] + (tip[1] - c[1]) * fire]],
          `hsla(${244 + i * 32},95%,70%,.62)`,
          5,
        )
      }
    }
    ctx.restore()
    flare(...tip, t - 3.04, '#e7aeff')
    incenseSmoke(...tip, t - 3.04)
  }
}

// Arched petal with a raised centre vein, tapered edge and gold filigree.
function petal(parent, mat) {
  const vertices = [],
    uvs = [],
    indices = []
  const point = (u, v) => {
    const w = 0.235 * pow(max(0, sin(u * Math.PI)), 0.77)
    return [w * v, 0.14 * u + 0.31 * u ** 3 + w * 0.38 * v * v, 0.08 + u * 0.74]
  }
  for (let i = 0; i <= 20; i++) {
    for (let j = 0; j <= 10; j++) {
      uvs.push(j / 10, i / 20)
      vertices.push(...point(i / 20, (j - 5) / 5))
      if (i * j === 0) continue
      const n = i * 11 + j
      indices.push(n, n - 1, n - 12, n, n - 12, n - 11)
    }
  }
  const surface = new T.BufferGeometry()
  surface.setAttribute('position', new T.Float32BufferAttribute(vertices, 3))
  surface.setAttribute('uv', new T.Float32BufferAttribute(uvs, 2))
  surface.setIndex(indices)
  surface.computeVertexNormals()
  const petal = group(parent)
  mesh(surface, mat, petal)
  for (const side of [-1, 0, 1]) {
    tube(
      Array.from({ length: 21 }, (_, i) => point(i / 20, side)),
      side ? 0.005 : 0.0025,
      brass,
      petal,
    )
  }
  bead(0, 0.44, 0.806, 0.014, coal, petal)
  return petal
}

// A single loft from snout to flukes. The skin markings and fins bend with
// the same travelling wave as the spine, even during the turn away.
function starWhale() {
  const whale = group(scene)
  const profile = new T.CatmullRomCurve3(
    [
      [-0.94, 0, 0.024],
      [-0.86, 0.093, 0.052],
      [-0.62, 0.201, 0.045],
      [-0.38, 0.264, 0.02],
      [-0.15, 0.26, 0.005],
      [0.08, 0.215, 0.009],
      [0.33, 0.149, 0.028],
      [0.62, 0.079, 0.01],
      [0.8, 0.051, 0.004],
      [0.94, 0.004, 0.018],
    ].map((p) => new T.Vector3(...p)),
  )
  const skinMap = texture(
    (p, w, h) => {
      const g = p.createLinearGradient(0, 0, 0, h)
      for (const [f, c] of [
        [0, '#d7feff'],
        [0.18, '#74e7ff'],
        [0.2, '#21beee'],
        [0.21, '#0756a3'],
        [0.39, '#0f79bf'],
        [0.5, '#24caff'],
        [0.61, '#0f79bf'],
        [0.79, '#0756a3'],
        [0.8, '#21beee'],
        [0.82, '#74e7ff'],
        [1, '#d7feff'],
      ])
        g.addColorStop(f, c)
      p.fillStyle = g
      p.fillRect(0, 0, w, h)
      for (let j = 0; j < 38; j++) {
        p.fillStyle = '#12759960'
        p.fillRect(0, (h * (1 + (j % 19))) / 100 + (j > 18 ? 0.8 * h : 0), w * 0.61, 2)
      }
      for (let j = 0; j < 1100; j++) {
        const x = rand() * w,
          y = (0.22 + rand() * 0.56) * h,
          r = rand() ** 4 * 4 + 0.5
        p.fillStyle = j % 5 ? '#c1faffae' : '#ffffff'
        p.beginPath()
        p.arc(x, y, r, 0, tau)
        p.fill()
      }
    },
    1536,
    768,
  )
  const skin = finish(0x94e3ff, 0.18, 0.33, {
    map: skinMap,
    emissive: 0x66edff,
    emissiveMap: skinMap,
    emissiveIntensity: 0.52,
    side: T.DoubleSide,
  })
  const fin = finish(0x189fd9, 0.36, 0.31, { emissive: 0x03509d, side: T.DoubleSide })
  const luminous = finish(0x7cffff, 0.3, 0.27, { emissive: 0x1497c9, side: T.DoubleSide })
  const moving = []
  function surface(point, mat, steps = 48) {
    const geometry = new T.PlaneGeometry(1, 1, steps, 48)
    const { position, uv } = geometry.attributes
    for (let i = 0; i < position.count; i++) position.setXYZ(i, ...point(uv.getX(i), uv.getY(i)))
    geometry.computeVertexNormals()
    mesh(geometry, mat, whale)
    moving.push({ geometry, rest: position.clone() })
  }
  function body(u, v) {
    const { x, y: r, z: center } = profile.getPointAt(u)
    return [x, center - r * cos(v * tau), r * 0.91 * sin(v * tau)]
  }
  surface(body, skin, 96)
  for (const side of [1, -1]) {
    const [x, y, z] = body(0.239, 0.237)
    bead(x, y, z * side, 0.026, jade, whale)
    bead(x - 0.005, y + 0.007, (z + 0.019) * side, 0.011, coal, whale)
    tube(
      Array.from({ length: 23 }, (_, i) => body(i / 96, side * (0.248 - i * 0.0017))),
      0.004,
      luminous,
      whale,
    )
    // Long tapered pectorals and the two lobes of a swept crescent tail.
    for (const tail of [false, true]) {
      surface((u, v) => {
        const span = tail ? 0.44 : 0.52
        const chord = (tail ? 0.075 : 0.048) * (1 - u) + 0.093 * pow(sin(Math.PI * u), 0.7)
        const x = (tail ? 0.816 + 0.27 * u * u : -0.29 + 0.49 * u) + chord * cos(tau * v)
        const y =
          (tail ? 0.03 * u - 0.08 * sin(Math.PI * u) : -0.076 - 0.24 * u - 0.058 * sin(Math.PI * u)) +
          0.23 * chord * sin(tau * v)
        return [x, y, side * (span * u + (tail ? 0 : 0.175))]
      }, fin)
    }
  }
  surface(
    (u, v) => [
      0.18 + 0.29 * u + 0.08 * v,
      0.207 - 0.07 * u + 0.09 * v * pow(sin(Math.PI * u), 3),
      0.018 * (1 - v) * sin(u * Math.PI) * sin(tau * v),
    ],
    fin,
  )
  function swim(t) {
    for (const { geometry, rest } of moving) {
      const position = geometry.attributes.position
      for (let i = 0; i < position.count; i++) {
        const x = rest.getX(i),
          z = rest.getZ(i)
        const wave = smooth(-0.29, 1.32, x) * sin(4.5 * t - 2.81 * x)
        const roll = smooth(0.28, 0.91, x) * (0.42 + 0.21 * sin(t * 2.6 + 1.7))
        const y = rest.getY(i)
        position.setY(i, y * cos(roll) - z * sin(roll) + wave * 0.225)
        position.setZ(i, z * cos(roll) + y * sin(roll) + wave * 0.07)
      }
      position.needsUpdate = true
      geometry.computeVertexNormals()
    }
  }
  whale.traverse((part) => {
    part.castShadow = false
  })
  return { whale, swim }
}
function lotus() {
  const veins = texture((p, w, h) => {
    const g = p.createLinearGradient(0, 0, 0, h)
    g.addColorStop(0, '#e7ffff')
    g.addColorStop(0.42, '#4ef0ed')
    g.addColorStop(1, '#0e4387')
    p.fillStyle = g
    p.fillRect(0, 0, w, h)
    for (let i = 0; i < 92; i++) {
      p.fillStyle = i % 3 ? '#ddfffc45' : '#052e602b'
      p.fillRect(rand() * w, 0, rand() * 5, h)
    }
  })
  const blue = finish(0x46bcff, 0.42, 0.24, { map: veins, emissive: 0x003468, emissiveMap: veins })
  const celadon = finish(0xafedff, 0.27, 0.19, { map: veins, emissive: 0x048589, emissiveMap: veins })
  blue.side = celadon.side = T.DoubleSide
  const petals = []
  for (let i = 0; i < 24; i++) {
    const pivot = group()
    pivot.rotation.y = (tau * i) / 24
    pivot.position.y = i % 2 ? 0.04 : 0
    const blade = petal(pivot, i % 2 ? celadon : blue)
    if (i % 2) blade.scale.setScalar(0.77)
    petals.push(blade)
  }
  lathe(
    [
      [0, -0.18],
      [0.29, -0.155],
      [0.415, -0.064],
      [0.34, 0.01],
      [0.18, 0.16],
      [0, 0.16],
    ],
    blue,
  )
  ring(0.4, -0.05, 0.017, brass)
  ring(0.194, 0.16, 0.022, brass)
  const cone = mesh(new T.ConeGeometry(0.122, 0.4, 48), bark)
  cone.position.y = 0.39
  ring(0.134, 0.192, 0.018, brass)
  for (let i = 0; i < 27; i++) {
    const a = (i * tau) / 27
    const leaf = bead(0.15 * cos(a), 0.222, 0.15 * sin(a), 0.022, brass)
    leaf.scale.y = 1.86 + 0.42 * sin(i)
  }
  const { whale, swim } = starWhale()
  return (t) => {
    const bloom = smooth(0.46, 2.98, t),
      drift = smooth(-0.58, 4.84, t)
    camera.position.set(
      -0.62 + 0.24 * t,
      0.88 + 0.74 * bloom,
      2.81 + 0.81 * bloom - 0.37 * smooth(2.98, 4.9, t),
    )
    camera.lookAt(0, 0.67 - 0.15 * bloom, 0)
    root.position.y = 0.012 + 0.016 * sin(3 * t)
    root.rotation.y = 0.23 * t + bloom * 0.42
    petals.forEach((p, i) => {
      const delay = 0.37 * (i % 2) + 0.09 * sin(i * 2.7)
      p.rotation.x = -1.01 + smooth(0.46 + delay, 2.57 + delay, t) * (i % 2 ? 0.88 : 1.24)
    })
    whale.position.set(1.83 - 3.92 * drift, 0.78 + 0.26 * sin(drift * Math.PI), -0.72)
    whale.rotation.set(0.18 * cos(1.92 * t) + 0.34, -0.29 + 0.68 * drift, -0.42 + 0.81 * drift)
    swim(t)
    ember.position.set(0, 0.47, 0.1)
    ember.intensity = 0.012 + 0.044 * bloom
    scenery([888, 0, 470, 283], '#02174195', t)
    glow(483, 70, 630, '#1ac5fd88')
    glow(355, 162, 262, '#a3eeff96')
    ctx.save()
    ctx.globalCompositeOperation = 'screen'
    for (let i = 0; i < 12; i++) {
      const x = 175 + i * 67 + 17 * sin(t + i)
      const ray = ctx.createLinearGradient(x, -40, x - 190, 630)
      ray.addColorStop(0, '#7ce2ff1f')
      ray.addColorStop(1, '#3bb5ff00')
      ctx.fillStyle = ray
      ctx.beginPath()
      ctx.moveTo(x, -30)
      ctx.lineTo(x + (i % 3 ? 7 : 43), -30)
      ctx.lineTo(x - 94, 650)
      ctx.lineTo(x - 115 - 24 * (i % 4), 650)
      ctx.fill()
    }
    ctx.restore()
    ctx.save()
    ctx.globalAlpha = 1 - smooth(0.72, 1.62, t) + smooth(3.5, 4.5, t)
    ctx.beginPath()
    ctx.arc(355, 162, 95, 0, tau)
    ctx.clip()
    ctx.moveTo(495, 132)
    ctx.arc(393, 132, 102, 0, tau, true)
    ctx.fillStyle = '#faffdbd8'
    ctx.fill('evenodd')
    ctx.restore()
    for (const [a, b, c] of dust) {
      const x = a * width + 24 * sin(t + b * 12),
        y = (height * (b + 1) - t * 99 * c) % height
      ctx.beginPath()
      ctx.arc(x, y, c ** 3 * 8 + 1, 0, tau)
      ctx.strokeStyle = '#9eefff83'
      ctx.stroke()
      glow(x - 2, y - 1, 5, '#9eefff93')
    }
    drawModel(t)
    const tip = project(cone, 0, 0.2)
    const drop = smooth(1.92, 3.04, t)
    if (t >= 1.92 && drop < 1) {
      const [wx, wy] = project(whale, -0.17, -0.28)
      const x = wx * (1 - drop) + tip[0] * drop,
        y = wy + (tip[1] - wy) * drop
      glow(x, y, 60, '#33eeff')
      star(x, y, 31, '#d5ffff')
    }
    flare(...tip, t - 3.04, '#7bf8ff')
    incenseSmoke(...tip, t - 3.04)
  }
}
const draw = { gpt: tripod, claude: lantern, gemini: orrery, deepseek: lotus }[role]()
window.renderFrame = (t) => {
  ctx.save()
  draw(t)
  const shade = ctx.createRadialGradient(512, 440, 290, 512, 448, 695)
  shade.addColorStop(0, 'transparent')
  shade.addColorStop(1, '#030510b5')
  ctx.fillStyle = shade
  ctx.fillRect(0, 0, width, height)
  ctx.restore()
  return output.toDataURL('image/png').split(',')[1]
}
