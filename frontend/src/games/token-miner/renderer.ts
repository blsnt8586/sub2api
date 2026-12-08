import {
  hookPosition,
  LEVELS,
  predictHookTarget,
  WORLD,
  type GameState,
  type Ore,
} from './engine'

const { width: W, height: H, originX: OX, originY: OY } = WORLD
const sprites = new Map<string, HTMLImageElement>()
let pending: Promise<void> | undefined

const ARTWORK_NAMES = [
  'cavern',
  'cavern-ember',
  'cavern-core',
  'rig',
  'token',
  'large',
  'gem',
  'rock',
  'boulder',
  'bag',
  'barrel',
  'mole',
  'mole-gem',
  'claw',
  'dynamite',
  'tonic',
  'freeze',
  'clover',
  'laser',
  'polish',
  'rock-book',
] as const

export function loadMinerArtwork(): Promise<void> {
  if (!pending) {
    pending = Promise.all(
      ARTWORK_NAMES.map(
        (name) =>
          new Promise<void>((resolve, reject) => {
            const image = new Image()
            image.onload = () => {
              sprites.set(name, image)
              resolve()
            }
            image.onerror = () =>
              reject(new Error(`Unable to load mining artwork: ${name}`))
            image.src = `/games/token-miner/${name}.webp`
          }),
      ),
    )
      .then(() => {})
      .catch((error) => {
        pending = undefined
        throw error
      })
  }
  return pending
}

function spriteKey(kind: Ore['kind']): string {
  if (kind === 'moleGem') return 'mole-gem'
  if (kind === 'giant') return 'large'
  if (kind === 'smallRock') return 'rock'
  return kind
}

function sprite(
  c: CanvasRenderingContext2D,
  name: string,
  x: number,
  y: number,
  width: number,
  height?: number,
) {
  const image = sprites.get(name)
  if (!image) return
  const h = height ?? (width * image.naturalHeight) / image.naturalWidth
  c.drawImage(image, x - width / 2, y - h / 2, width, h)
}

function drawCaveAtmosphere(
  c: CanvasRenderingContext2D,
  state: GameState,
  biome: 'emerald' | 'ember' | 'core',
  time: number,
  reducedMotion: boolean,
) {
  // 1. Three-band geological depth strata
  const strata = c.createLinearGradient(0, 155, 0, H)
  strata.addColorStop(0, 'rgba(255, 224, 155, 0.04)')
  strata.addColorStop(0.35, 'rgba(0, 0, 0, 0.05)')
  strata.addColorStop(0.75, 'rgba(2, 10, 14, 0.24)')
  strata.addColorStop(
    1,
    biome === 'ember' ? 'rgba(62, 18, 6, 0.44)' : 'rgba(2, 8, 16, 0.46)',
  )
  c.fillStyle = strata
  c.fillRect(0, 155, W, H - 155)

  // Subtle horizontal rock-layer veins for vertical depth perception
  c.save()
  c.strokeStyle =
    biome === 'ember'
      ? 'rgba(255, 168, 96, 0.06)'
      : biome === 'core'
        ? 'rgba(120, 210, 255, 0.06)'
        : 'rgba(130, 220, 195, 0.05)'
  c.lineWidth = 1.5
  for (const yLine of [245, 345, 455]) {
    c.beginPath()
    c.moveTo(76, yLine)
    c.bezierCurveTo(280, yLine - 9, 640, yLine + 11, W - 76, yLine - 3)
    c.stroke()
  }
  c.restore()

  // 2. Sunken mole tunnels with wooden framing
  for (const laneY of state.moleLanes ?? []) {
    const isTop = laneY < 260
    const leftX = isTop ? 344 : 152
    const rightX = isTop ? 616 : 808
    const tunnelW = rightX - leftX
    const tunnelH = 42

    c.save()
    const tGrad = c.createLinearGradient(0, laneY - 22, 0, laneY + 22)
    tGrad.addColorStop(0, 'rgba(3, 10, 12, 0.56)')
    tGrad.addColorStop(0.5, 'rgba(10, 24, 28, 0.36)')
    tGrad.addColorStop(1, 'rgba(2, 8, 10, 0.62)')
    c.fillStyle = tGrad
    c.beginPath()
    c.roundRect(leftX, laneY - tunnelH / 2, tunnelW, tunnelH, 16)
    c.fill()

    c.strokeStyle = 'rgba(196, 154, 86, 0.22)'
    c.lineWidth = 1.5
    c.stroke()

    // Timber arch braces at tunnel ends
    c.fillStyle = 'rgba(92, 58, 28, 0.72)'
    c.fillRect(leftX + 4, laneY - 19, 8, 38)
    c.fillRect(rightX - 12, laneY - 19, 8, 38)
    c.restore()
  }

  // 3. Warm hanging lantern light cones on left & right pillars
  c.save()
  const flicker = reducedMotion ? 1 : 0.92 + 0.08 * Math.sin(time * 3.8)
  for (const lx of [96, 864]) {
    const cone = c.createRadialGradient(lx, 224, 4, lx, 260, 185)
    cone.addColorStop(0, `rgba(255, 206, 118, ${0.2 * flicker})`)
    cone.addColorStop(0.5, `rgba(255, 168, 72, ${0.07 * flicker})`)
    cone.addColorStop(1, 'rgba(255, 168, 72, 0)')
    c.fillStyle = cone
    c.beginPath()
    c.arc(lx, 250, 185, 0, Math.PI * 2)
    c.fill()
  }
  c.restore()

  // 4. Sweeping robot headlamp search cone synced with hook angle
  if (state.status === 'playing' || state.status === 'ready') {
    c.save()
    const beamLen = 420
    const spread = 0.16
    const tipX = OX + Math.sin(state.angle) * beamLen
    const tipY = OY + Math.cos(state.angle) * beamLen
    const beam = c.createLinearGradient(OX, OY, tipX, tipY)
    beam.addColorStop(0, 'rgba(255, 232, 158, 0.14)')
    beam.addColorStop(0.65, 'rgba(255, 225, 148, 0.04)')
    beam.addColorStop(1, 'rgba(255, 225, 148, 0)')
    c.fillStyle = beam
    c.beginPath()
    c.moveTo(OX, OY)
    c.lineTo(
      OX + Math.sin(state.angle - spread) * beamLen,
      OY + Math.cos(state.angle - spread) * beamLen,
    )
    c.lineTo(
      OX + Math.sin(state.angle + spread) * beamLen,
      OY + Math.cos(state.angle + spread) * beamLen,
    )
    c.closePath()
    c.fill()
    c.restore()
  }
}

function ore(
  c: CanvasRenderingContext2D,
  o: Ore,
  state: GameState,
  x = o.x,
  y = o.y,
  time = 0,
  reducedMotion = false,
) {
  c.save()
  if (o.kind === 'gem' || o.kind === 'moleGem') {
    const glow = c.createRadialGradient(x, y, 0, x, y, 42)
    glow.addColorStop(0, 'rgba(66,255,200,.26)')
    glow.addColorStop(1, 'rgba(66,255,200,0)')
    c.fillStyle = glow
    c.fillRect(x - 42, y - 42, 84, 84)
  } else if (o.kind === 'giant') {
    const glow = c.createRadialGradient(x, y, 6, x, y, 58)
    glow.addColorStop(0, 'rgba(255,204,78,.24)')
    glow.addColorStop(1, 'rgba(255,204,78,0)')
    c.fillStyle = glow
    c.fillRect(x - 58, y - 58, 116, 116)
  } else if (o.kind === 'bag') {
    const glow = c.createRadialGradient(x, y, 0, x, y, 42)
    glow.addColorStop(
      0,
      state.buffs.clover ? 'rgba(134,255,172,.32)' : 'rgba(255,209,102,.22)',
    )
    glow.addColorStop(1, 'rgba(255,209,102,0)')
    c.fillStyle = glow
    c.fillRect(x - 42, y - 42, 84, 84)
  } else if (o.kind === 'barrel') {
    const pulse = reducedMotion ? 0.14 : 0.12 + 0.08 * Math.sin(time * 5 + o.id)
    const glow = c.createRadialGradient(x, y, 0, x, y, 44)
    glow.addColorStop(0, `rgba(255,95,48,${pulse})`)
    glow.addColorStop(1, 'rgba(255,95,48,0)')
    c.fillStyle = glow
    c.fillRect(x - 44, y - 44, 88, 88)
  }

  c.shadowColor = o.lucky ? '#ffcc58' : '#0009'
  c.shadowBlur = o.lucky ? 16 : 11
  c.shadowOffsetY = 5

  const size = o.radius * 2 + 12
  const key = spriteKey(o.kind)
  const image = sprites.get(key)
  if (image) {
    const scale = size / Math.max(image.naturalWidth, image.naturalHeight)
    const w = image.naturalWidth * scale
    const facingLeft = (o.kind === 'mole' || o.kind === 'moleGem') && (o.vx ?? 1) < 0
    if (facingLeft) {
      c.save()
      c.translate(x, y)
      c.scale(-1, 1)
      sprite(c, key, 0, 0, w)
      c.restore()
    } else {
      sprite(c, key, x, y, w)
    }
  }
  c.shadowColor = 'transparent'

  if ((o.kind === 'mole' || o.kind === 'moleGem') && o !== state.grabbed) {
    if (state.freezeRemaining > 0) {
      c.strokeStyle = 'rgba(130, 240, 255, 0.78)'
      c.lineWidth = 2
      c.beginPath()
      c.arc(x, y, o.radius + 5, 0, Math.PI * 2)
      c.stroke()
    } else if (!reducedMotion && o.vx) {
      const dir = Math.sign(o.vx)
      c.fillStyle = 'rgba(218, 198, 164, 0.28)'
      const offset = ((time * 24) % 10) * dir
      c.beginPath()
      c.arc(x - dir * 18 - offset, y + o.radius - 2, 3, 0, Math.PI * 2)
      c.arc(x - dir * 24 - offset * 0.7, y + o.radius - 5, 2, 0, Math.PI * 2)
      c.fill()
    }
  }

  if (o.kind === 'barrel' && !reducedMotion) {
    const flicker = 0.55 + 0.45 * Math.sin(time * 22 + o.id * 3)
    c.fillStyle = `rgba(255, 214, 102, ${flicker})`
    c.beginPath()
    c.arc(x - 6, y - o.radius - 3, 3.2, 0, Math.PI * 2)
    c.fill()
  }

  if (o.lucky) {
    c.fillStyle = '#ffe7a3'
    c.font = '700 14px ui-sans-serif, system-ui'
    c.textAlign = 'center'
    c.fillText('★', x, y - o.radius - 8)
  }

  if (
    (o.kind === 'gem' || o.kind === 'giant' || o.kind === 'large' || o.kind === 'moleGem') &&
    !reducedMotion
  ) {
    c.globalAlpha = Math.max(0, Math.sin(time * 2.8 + o.id * 2)) * 0.85
    c.strokeStyle = o.kind === 'giant' ? '#fff4b8' : '#eaffd5'
    c.lineWidth = 1.6
    const sx = x + o.radius * 0.72
    const sy = y - o.radius * 0.68
    c.beginPath()
    c.moveTo(sx - 5, sy)
    c.lineTo(sx + 5, sy)
    c.moveTo(sx, sy - 5)
    c.lineTo(sx, sy + 5)
    c.stroke()
  }
  c.restore()
}

function drawEffects(
  c: CanvasRenderingContext2D,
  state: GameState,
  reducedMotion: boolean,
) {
  for (const fx of state.effects) {
    const progress = Math.min(1, fx.age / fx.duration)
    const alpha = Math.max(0, 1 - progress)
    c.save()
    c.globalAlpha = alpha
    if (fx.kind === 'explosion') {
      const r = 18 + progress * 116
      const grad = c.createRadialGradient(fx.x, fx.y, 4, fx.x, fx.y, r)
      grad.addColorStop(0, 'rgba(255, 248, 200, 0.85)')
      grad.addColorStop(0.45, 'rgba(255, 118, 48, 0.52)')
      grad.addColorStop(1, 'rgba(255, 70, 20, 0)')
      c.fillStyle = grad
      c.beginPath()
      c.arc(fx.x, fx.y, r, 0, Math.PI * 2)
      c.fill()

      c.strokeStyle = '#ffcf7a'
      c.lineWidth = 3.5 * (1 - progress)
      c.beginPath()
      c.arc(fx.x, fx.y, r * 0.88, 0, Math.PI * 2)
      c.stroke()

      if (!reducedMotion) {
        for (let i = 0; i < 10; i++) {
          const a = (i / 10) * Math.PI * 2 + fx.id
          const dist = 16 + progress * 98
          c.fillStyle = i % 3 === 0 ? '#9fa7ad' : i % 2 ? '#ffd97d' : '#ff7b3b'
          c.beginPath()
          c.arc(
            fx.x + Math.cos(a) * dist,
            fx.y + Math.sin(a) * dist,
            (i % 3 === 0 ? 4.2 : 3.2) * (1 - progress * 0.55),
            0,
            Math.PI * 2,
          )
          c.fill()
        }
      }
      if (fx.text) {
        const scale = 1 + progress * 0.25
        c.translate(fx.x, fx.y - progress * 22)
        c.scale(scale, scale)
        c.font = '900 26px ui-sans-serif, system-ui'
        c.textAlign = 'center'
        c.lineWidth = 4
        c.strokeStyle = '#3d1106'
        c.strokeText(fx.text, 0, 0)
        c.fillStyle = '#ffea85'
        c.fillText(fx.text, 0, 0)
      }
    } else if (fx.kind === 'spark') {
      const r = 10 + progress * 16
      c.strokeStyle = fx.color ?? '#ffe89c'
      c.lineWidth = 2
      for (let i = 0; i < 4; i++) {
        const a = (i * Math.PI) / 2 + Math.PI / 4
        c.beginPath()
        c.moveTo(fx.x + Math.cos(a) * 4, fx.y + Math.sin(a) * 4)
        c.lineTo(fx.x + Math.cos(a) * r, fx.y + Math.sin(a) * r)
        c.stroke()
      }
      if (fx.text) {
        c.font = '900 18px ui-sans-serif, system-ui'
        c.textAlign = 'center'
        c.fillStyle = fx.color ?? '#67f3d4'
        c.fillText(fx.text, fx.x, fx.y - 16 - progress * 14)
      }
    } else if (fx.text) {
      const rise = reducedMotion ? 0 : fx.age * 28
      c.font = '800 18px ui-sans-serif, system-ui'
      c.textAlign = 'center'
      c.lineWidth = 3.5
      c.strokeStyle = '#041b1d'
      c.strokeText(fx.text, fx.x, fx.y - rise)
      c.fillStyle = fx.color ?? '#ffe5a6'
      c.fillText(fx.text, fx.x, fx.y - rise)
    }
    c.restore()
  }
}

export function drawGame(
  c: CanvasRenderingContext2D,
  state: GameState,
  options: { dark: boolean; reducedMotion: boolean; time: number },
) {
  c.save()
  if (state.shake > 0 && !options.reducedMotion) {
    const sx = Math.sin(options.time * 68) * 6 * state.shake
    const sy = Math.cos(options.time * 54) * 5 * state.shake
    c.translate(sx, sy)
  }

  const biome = LEVELS[state.level]?.biome ?? 'emerald'
  const bgName =
    biome === 'ember'
      ? 'cavern-ember'
      : biome === 'core'
        ? 'cavern-core'
        : 'cavern'

  c.fillStyle =
    biome === 'ember' ? '#1c120e' : biome === 'core' ? '#071429' : '#062c30'
  c.fillRect(0, 0, W, H)
  const cavern = sprites.get(bgName) ?? sprites.get('cavern')
  if (cavern) c.drawImage(cavern, 0, 0, W, H)

  drawCaveAtmosphere(c, state, biome, options.time, options.reducedMotion)

  // Living mining rig with strain shake and haul bounce
  c.save()
  let rigX = OX + 35
  let rigY = 83
  if (!options.reducedMotion) {
    if (state.strain > 0.35 && state.hook === 'retracting') {
      rigX += Math.sin(options.time * 42) * state.strain * 2.2
      rigY += Math.cos(options.time * 36) * state.strain * 1.2
    } else if (state.feedback && state.feedback.age < 0.32) {
      rigY -= Math.sin((state.feedback.age / 0.32) * Math.PI) * 5
    }
  }
  sprite(c, 'rig', rigX, rigY, 235)

  if (state.hook !== 'swinging' && !options.reducedMotion) {
    const spin =
      (state.hook === 'extending' ? 1 : -1) *
      options.time *
      (state.tonicRemaining > 0 ? 14 : state.strain > 0.4 ? 3.5 : 7.5)
    c.save()
    c.translate(OX, OY - 16)
    c.rotate(spin)
    c.fillStyle = state.tonicRemaining > 0 ? '#ffe588' : '#d6a449'
    for (let i = 0; i < 4; i++) {
      const a = (i * Math.PI) / 2
      c.beginPath()
      c.arc(Math.cos(a) * 6, Math.sin(a) * 6, 1.8, 0, Math.PI * 2)
      c.fill()
    }
    c.restore()
  }

  if (state.strain > 0.45 && state.hook === 'retracting' && !options.reducedMotion) {
    const pulse = (options.time * 3.2) % 1
    c.fillStyle = `rgba(148, 236, 255, ${0.85 * (1 - pulse)})`
    c.beginPath()
    c.ellipse(rigX + 54 + pulse * 10, 44 - pulse * 14, 2.5, 4, -0.4, 0, Math.PI * 2)
    c.fill()
    c.beginPath()
    c.ellipse(rigX + 66 + pulse * 12, 52 - pulse * 10, 2, 3.2, -0.2, 0, Math.PI * 2)
    c.fill()
  }
  c.restore()

  for (const o of state.ores) {
    if (o.collected || o === state.grabbed) continue
    ore(c, o, state, o.x, o.y, options.time, options.reducedMotion)
  }

  if (!options.reducedMotion) {
    for (let i = 0; i < 16; i++) {
      const x = 90 + ((i * 157.3) % 780)
      const dirY = biome === 'ember' ? -1 : 1
      const rawY = (i * 73.7 + dirY * options.time * (biome === 'ember' ? 14 + (i % 4) * 3 : 4 + (i % 3))) % 370
      const y = 180 + (rawY < 0 ? rawY + 370 : rawY)
      c.fillStyle =
        biome === 'ember'
          ? `rgba(255,156,74,${0.12 + 0.1 * Math.sin(i + options.time)})`
          : biome === 'core'
            ? `rgba(148,225,255,${0.11 + 0.09 * Math.sin(i + options.time)})`
            : `rgba(255,219,151,${0.09 + 0.08 * Math.sin(i + options.time)})`
      c.beginPath()
      c.arc(x, y, i % 2 ? 1.1 : 1.7, 0, Math.PI * 2)
      c.fill()
    }
  }

  const tip = hookPosition(state)
  if (state.hook === 'swinging' && state.status === 'playing') {
    c.save()
    if (state.buffs.laser) {
      const target = predictHookTarget(state)
      c.strokeStyle = 'rgba(72, 255, 166, 0.58)'
      c.lineWidth = 2
      c.setLineDash([6, 6])
      c.beginPath()
      c.moveTo(OX, OY)
      c.lineTo(target.x, target.y)
      c.stroke()
      if (target.ore) {
        const ringR =
          target.ore.radius +
          8 +
          (options.reducedMotion ? 0 : Math.sin(options.time * 8) * 2)
        c.setLineDash([])
        c.strokeStyle = target.ore.kind === 'barrel' ? '#ff7652' : '#58ffb0'
        c.lineWidth = 2.2
        c.beginPath()
        c.arc(target.ore.x, target.ore.y, ringR, 0, Math.PI * 2)
        c.stroke()
      }
    } else {
      c.setLineDash([2, 12])
      c.strokeStyle = '#c6ebcf2c'
      c.lineWidth = 1.2
      c.beginPath()
      c.moveTo(OX, OY)
      c.lineTo(OX + Math.sin(state.angle) * 450, OY + Math.cos(state.angle) * 450)
      c.stroke()
    }
    c.restore()
  }

  const midX = (OX + tip.x) / 2
  const midY = (OY + tip.y) / 2
  const vib =
    state.strain > 0.35 && !options.reducedMotion
      ? Math.sin(options.time * 55) * state.strain * 3.5
      : 0
  const ctrlX = midX + Math.cos(state.angle) * vib
  const ctrlY = midY - Math.sin(state.angle) * vib

  c.lineCap = 'round'
  c.strokeStyle = '#081b1c'
  c.lineWidth = 5
  c.beginPath()
  c.moveTo(OX, OY)
  c.quadraticCurveTo(ctrlX, ctrlY, tip.x, tip.y)
  c.stroke()

  c.save()
  if (state.tonicRemaining > 0) {
    c.shadowColor = '#ffd55a'
    c.shadowBlur = 10
  }
  const cable = c.createLinearGradient(OX - 2, OY, tip.x + 2, tip.y)
  if (state.tonicRemaining > 0) {
    cable.addColorStop(0, '#ffe375')
    cable.addColorStop(0.5, '#ffaa2c')
    cable.addColorStop(1, '#fff3b8')
  } else {
    cable.addColorStop(0, '#f4d092')
    cable.addColorStop(0.4, '#b5b6a1')
    cable.addColorStop(1, '#ece5bf')
  }
  c.strokeStyle = cable
  c.lineWidth = state.tonicRemaining > 0 ? 3.2 : 2.4
  c.beginPath()
  c.moveTo(OX, OY)
  c.quadraticCurveTo(ctrlX, ctrlY, tip.x, tip.y)
  c.stroke()
  c.restore()

  if (state.thrownBomb) {
    c.save()
    c.translate(state.thrownBomb.x, state.thrownBomb.y)
    c.rotate(state.thrownBomb.progress * Math.PI * 3)
    sprite(c, 'dynamite', 0, 0, 26, 30)
    c.restore()
  }

  if (state.grabbed) {
    ore(
      c,
      state.grabbed,
      state,
      tip.x,
      tip.y + state.grabbed.radius * 0.65,
      options.time,
      true,
    )
  }

  c.save()
  c.translate(tip.x, tip.y + 6)
  c.rotate(-state.angle)
  sprite(c, 'claw', 0, 6, state.grabbed ? 31 : 42, 43)
  c.restore()

  drawEffects(c, state, options.reducedMotion)

  if (state.feedback) {
    const f = state.feedback
    c.save()
    // Coin burst particles at winch mouth
    if (!options.reducedMotion && f.age < 0.7) {
      const p = f.age / 0.7
      c.globalAlpha = 1 - p
      for (let i = 0; i < 6; i++) {
        const angle = -Math.PI * 0.85 + (i / 5) * Math.PI * 0.7
        const dist = 16 + p * 48
        c.fillStyle = i % 2 ? '#ffe484' : '#f7b938'
        c.beginPath()
        c.arc(
          f.x + Math.cos(angle) * dist,
          f.y + 12 + Math.sin(angle) * dist + p * 18,
          3.2 * (1 - p * 0.5),
          0,
          Math.PI * 2,
        )
        c.fill()
      }
    }

    c.globalAlpha = Math.max(0, 1 - f.age / 1.3)
    c.fillStyle = '#ffe5a6'
    c.font = '900 30px ui-sans-serif, system-ui'
    c.textAlign = 'center'
    c.lineWidth = 4
    c.strokeStyle = '#041b1d'
    const fy = f.y + 42 - (options.reducedMotion ? 0 : f.age * 42)
    c.strokeText(`+${f.value}`, f.x, fy)
    c.fillText(`+${f.value}`, f.x, fy)
    c.restore()
  }

  // Goal reached celebratory ribbon inside the cavern
  if (state.goalBannerAge >= 0 && state.goalBannerAge < 2.2) {
    const tNorm = state.goalBannerAge / 2.2
    const alpha = tNorm < 0.15 ? tNorm / 0.15 : tNorm > 0.75 ? (1 - tNorm) / 0.25 : 1
    c.save()
    c.globalAlpha = Math.max(0, alpha)
    const bw = 290
    const bh = 36
    const bx = OX - bw / 2
    const by = 152
    const rGrad = c.createLinearGradient(bx, by, bx + bw, by)
    rGrad.addColorStop(0, 'rgba(13, 62, 50, 0.9)')
    rGrad.addColorStop(0.5, 'rgba(26, 98, 72, 0.95)')
    rGrad.addColorStop(1, 'rgba(13, 62, 50, 0.9)')
    c.fillStyle = rGrad
    c.beginPath()
    c.roundRect(bx, by, bw, bh, 999)
    c.fill()
    c.strokeStyle = '#f8cb59'
    c.lineWidth = 2
    c.stroke()
    c.font = '800 15px ui-sans-serif, system-ui'
    c.textAlign = 'center'
    c.textBaseline = 'middle'
    c.fillStyle = '#ffe999'
    c.fillText('★ GOAL REACHED ★', OX, by + bh / 2)
    c.restore()
  }

  if (state.freezeRemaining > 0) {
    c.save()
    c.strokeStyle = 'rgba(110, 232, 255, 0.55)'
    c.lineWidth = 8
    c.strokeRect(4, 4, W - 8, H - 8)
    if (!options.reducedMotion) {
      c.fillStyle = 'rgba(176, 245, 255, 0.45)'
      for (let i = 0; i < 12; i++) {
        const fx = 60 + ((i * 193) % (W - 120))
        const fy = 150 + ((i * 97 + options.time * 18) % (H - 180))
        c.beginPath()
        c.arc(fx, fy, i % 2 ? 2.2 : 1.5, 0, Math.PI * 2)
        c.fill()
      }
    }
    c.restore()
  }

  c.restore()
}
