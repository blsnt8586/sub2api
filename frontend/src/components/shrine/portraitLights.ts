import type { Guardian } from '@/api/cyberShrine'

const turn = 2 * Math.PI
const { sin, cos } = Math

// Time in seconds and centres in the uncropped 960 × 960 films. The same
// interpolation works on frame callbacks, seeks and the timeupdate fallback.
type Track = [seconds: number, x: number, y: number][]

function position(track: Track, time: number) {
  const index = track.findIndex(([t]) => t > time)
  if (index <= 0) {
    const [, x, y] = track[index === 0 ? 0 : track.length - 1]
    return { x, y }
  }
  const [t0, x0, y0] = track[index - 1]
  const [t1, x1, y1] = track[index]
  const fraction = (time - t0) / (t1 - t0)
  return { x: x0 + fraction * (x1 - x0), y: y0 + fraction * (y1 - y0) }
}

// Pendant centre sampled from Wangshu's 960px film. The original light ribbon
// meets it at 8s; the orbit gives way to tiny sparks at that point.
const jadePath: Track = [
  [3.5, 695, 482],
  [4, 688, 461],
  [4.5, 693, 415],
  [5, 701, 370],
  [5.5, 700, 333],
  [6, 698, 320],
  [6.5, 697, 321],
  [7, 698, 340],
  [7.5, 699, 370],
  [8, 699, 407],
  [8.5, 698, 439],
  [9, 698, 460],
  [9.5, 699, 470],
  [10, 699, 467],
  [10.5, 700, 450],
  [11, 701, 435],
  [12, 700, 439],
  [12.5, 700, 457],
]

// Yingtang's swallow turns at the edge of the window, then lands on her hand.
const swallowPath: Track = [
  [2.5, 744, 268],
  [3, 750, 247],
  [3.5, 783, 216],
  [4, 890, 178],
  [4.5, 948, 134],
  [5, 937, 113],
  [5.5, 913, 86],
  [6, 825, 106],
  [6.5, 749, 146],
  [7, 697, 208],
  [7.5, 695, 272],
  [8, 720, 320],
  [8.5, 716, 357],
  [9.5, 714, 377],
  [10.5, 714, 373],
  [11, 718, 357],
  [11.5, 723, 322],
  [12, 733, 289],
  [12.5, 740, 275],
  [13, 744, 268],
]

function glow(ctx: CanvasRenderingContext2D, x: number, y: number, radius: number, tint: string) {
  const light = ctx.createRadialGradient(x, y, 0, x, y, radius)
  light.addColorStop(0, tint)
  light.addColorStop(1, 'transparent')
  ctx.fillStyle = light
  ctx.fillRect(x - radius, y - radius, 2 * radius, 2 * radius)
}

function star(ctx: CanvasRenderingContext2D, x: number, y: number, size: number, color: string) {
  glow(ctx, x, y, size * 2.5, color)
  ctx.fillStyle = '#fffbe6'
  ctx.beginPath()
  ctx.moveTo(x, y - size)
  ctx.quadraticCurveTo(x, y, x + size * 0.7, y)
  ctx.quadraticCurveTo(x, y, x, y + size)
  ctx.quadraticCurveTo(x, y, x - size * 0.7, y)
  ctx.quadraticCurveTo(x, y, x, y - size)
  ctx.fill()
}

function moonlight(ctx: CanvasRenderingContext2D, time: number, phase: number) {
  // A fine luminous crescent traces the left edge of the moon.
  ctx.globalAlpha = 0.45 + 0.3 * sin(phase * 2)
  glow(ctx, 766, 153, 212, '#ffe0a13b')
  const arc = 3.9 + 0.48 * sin(phase)
  ctx.strokeStyle = '#ffe5af'
  ctx.lineWidth = 1.5
  ctx.beginPath()
  ctx.arc(785, 170, 151, arc - 0.48, arc + 0.48)
  ctx.stroke()
  star(ctx, 785 + 151 * cos(arc), 170 + 151 * sin(arc), 13, '#ffdb8a')

  if (time < 3.5 || time >= 12.5) return
  const { x, y } = position(jadePath, time)
  const strength = Math.min(1, (time - 3.5) / 1.3, (12.5 - time) / 1.5)
  ctx.globalAlpha = strength
  glow(ctx, x, y, 134, '#5effc03d')

  // Tilt the orbit, dimming the far side so the chain appears in front.
  if (time < 8.4) {
    const fade = strength * Math.min(1, 8.4 - time)
    ctx.strokeStyle = '#fff3b7'
    ctx.lineCap = 'round'
    ctx.beginPath()
    for (let i = 27; i >= 0; i--) {
      const a = 3.35 * time - i * 0.064
      const dx = cos(a) * 106
      const px = x + dx
      const py = y + sin(a) * 38 - dx * 0.32
      const taper = 1 - i / 27
      ctx.globalAlpha = fade * taper * (0.73 + 0.27 * sin(a))
      ctx.lineWidth = 0.5 + 3 * taper
      ctx.lineTo(px, py)
      ctx.stroke()
      ctx.beginPath()
      ctx.moveTo(px, py)
      if (i === 0) star(ctx, px, py, 17, '#d1ffcb')
    }
  }
  // Flecks rise into the mountain mist on either side of the jade.
  if (time > 7.7) {
    for (let i = 0; i < 14; i++) {
      const u = ((time - 7.7) * 0.42 + i * 0.37) % 1
      const dx = (i % 2 ? 1 : -1) * (47 + u * 61 + 16 * sin(phase * 6 + i))
      ctx.globalAlpha = strength * Math.min(1, time - 7.7) * sin(Math.PI * u)
      star(ctx, x + dx, y + 66 - 172 * u, 3 + (i % 4) * 1.7, '#c0ffcc94')
    }
  }
}

function lantern(ctx: CanvasRenderingContext2D, time: number, phase: number) {
  const bird = position(swallowPath, time)
  glow(ctx, bird.x, bird.y, 116, '#ffaf523d')
  // A short trail of embers hangs in the air behind the wings. The film
  // supplies its own flare on landing, so keep that moment free of sparks.
  const flight = Math.min(1, time - 2.4, 9.4 - time)
  if (flight <= 0) return
  for (let i = 1; i <= 10; i++) {
    const u = i / 11
    const { x, y } = position(swallowPath, time - 1.2 * u)
    ctx.globalAlpha = flight * sin(Math.PI * u) * 0.85
    star(ctx, x + 22 * sin(i * 5 + phase), y + 68 * u + 16 * cos(i * 2), 3 + (i % 3) * 2, '#ffb450bc')
  }
}

// The last two points are the actual twin stars that flare at 7.5s.
const constellation = [
  [609, 174],
  [678, 113],
  [723, 150],
  [783, 86],
  [865, 26],
]

function prism(ctx: CanvasRenderingContext2D, time: number, phase: number) {
  const strength = Math.min(1, (time - 4.8) / 2.5, (12.5 - time) / 2.5)
  if (strength <= 0) return
  ctx.strokeStyle = '#d7d4ff'
  ctx.lineWidth = 1.4
  ctx.beginPath()
  for (const [x, y] of constellation) ctx.lineTo(x, y)
  ctx.globalAlpha = strength * 0.54
  ctx.stroke()
  constellation.forEach(([x, y], i) => {
    const brightness = 0.5 + 0.5 * cos(phase * 6 - i)
    ctx.globalAlpha = strength * (0.5 + brightness * 0.5)
    star(ctx, x, y, 5 + brightness * 8, '#c3acff96')
  })
}

// Track the light source on Tinglan's handheld projector, not the moving tail.
const projectorPath: Track = [
  [0, 622, 703],
  [2, 626, 721],
  [3, 626, 708],
  [4, 639, 674],
  [5, 646, 652],
  [7, 649, 653],
  [9, 648, 658],
  [12, 643, 667],
  [13, 635, 690],
  [14, 622, 703],
]

function tide(ctx: CanvasRenderingContext2D, time: number, phase: number) {
  const source = position(projectorPath, time)
  glow(ctx, source.x, source.y, 86, '#60eaff50')
  // A second stream of tiny bubbles rises opposite the whale's own plume.
  for (let i = 0; i < 8; i++) {
    const u = ((phase / turn) * 3 + i / 8) % 1
    const x = source.x - 56 + 29 * sin(i * 12 + 6 * u)
    const y = source.y - 84 - u * 535
    const r = 2.2 + (i % 4) * 1.8
    ctx.globalAlpha = 0.76 * sin(u * Math.PI)
    ctx.strokeStyle = '#a8f4ffb0'
    ctx.lineWidth = 1.4
    ctx.beginPath()
    ctx.arc(x, y, r, 0, turn)
    ctx.stroke()
    star(ctx, x - r * 0.5, y - r * 0.72, r * 0.7, '#71edffb3')
  }
}

const tracks = { gpt: moonlight, claude: lantern, gemini: prism, deepseek: tide }

// Use the decoder's clock, not a separate animation loop. A blocked video,
// hidden tab, closed dialog or switched guardian must not keep ticking.
export function illuminatePortrait(guardian: Guardian, video: HTMLVideoElement, canvas: HTMLCanvasElement) {
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  // Only the transparent light overlay is scaled. Keep the artwork and all
  // paths in their native coordinates, including the square cover crop.
  const edge = Math.max(canvas.clientWidth, canvas.clientHeight)
  const pixels = Math.ceil(edge * window.devicePixelRatio)
  const size = Math.min(960, pixels || 960)
  canvas.width = canvas.height = size
  if (size !== 960) ctx.scale(size / 960, size / 960)
  const draw = (time: number) => {
    ctx.clearRect(0, 0, 960, 960)
    ctx.globalAlpha = 1
    const phase = (turn * time) / (video.duration || 15)
    tracks[guardian](ctx, time, phase)
  }
  if (typeof video.requestVideoFrameCallback !== 'function') {
    const update = () => draw(video.currentTime)
    video.addEventListener('timeupdate', update)
    return () => video.removeEventListener('timeupdate', update)
  }
  const frame: VideoFrameRequestCallback = (_, { mediaTime }) => {
    draw(mediaTime)
    handle = video.requestVideoFrameCallback(frame)
  }
  let handle = video.requestVideoFrameCallback(frame)
  return () => video.cancelVideoFrameCallback(handle)
}
