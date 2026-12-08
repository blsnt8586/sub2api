import { describe, expect, it } from 'vitest'
import {
  activateFreeze,
  activateTonic,
  advance,
  buyShopItem,
  createGame,
  discard,
  finishEarly,
  hookPosition,
  launch,
  LEVELS,
  nextShaft,
  predictHookTarget,
  retryShaft,
  WORLD,
  type GameState,
  type Ore,
} from '../engine'

function corridor(kind: Ore['kind'] = 'token'): GameState {
  const state = createGame(42)
  const original = state.ores.find((o) => o.kind === kind) ?? {
    id: 0,
    kind,
    x: WORLD.originX,
    y: 300,
    radius: 20,
    value: 100,
    weight: 1,
    collected: false,
  }
  state.ores = [{ ...original, id: 0, x: WORLD.originX, y: 300 }]
  state.angle = 0
  state.status = 'playing'
  return state
}

describe('Token Miner classic arcade rules', () => {
  it('requires actual crystal retrieval even when the score quota has already been exceeded', () => {
    const s = corridor('token')
    s.level = 9
    s.score = LEVELS[9]!.target + 1000
    s.ores.push({ ...s.ores[0]!, id: 900, kind: 'gem', x: 700, y: 500 })
    launch(s)
    advance(s, 1.5)
    expect(s.gems).toBe(0)
    expect(s.goalReached).toBe(false)
    expect(s.status).toBe('playing')
    s.remaining = 0.1
    advance(s, 1)
    expect(s.status).toBe('lost')

    const finalCrystal = corridor('gem')
    finalCrystal.level = 9
    finalCrystal.gems = 2
    finalCrystal.score = LEVELS[9]!.target
    launch(finalCrystal)
    advance(finalCrystal, 1.2)
    expect(finalCrystal.gems).toBe(3)
    expect(finalCrystal.status).toBe('won')
  })

  it('keeps playing after reaching goal so players can dig more coins or finishEarly', () => {
    const s = createGame(42)
    expect(s.goalBannerAge).toBe(-1)
    expect(createGame(42, 3).moleLanes.length).toBeGreaterThan(0)
    s.status = 'playing'
    s.angle = 0
    s.ores = [
      { id: 0, kind: 'giant', x: WORLD.originX, y: 230, radius: 37, value: 700, weight: 1, collected: false },
      { id: 1, kind: 'token', x: WORLD.originX, y: 360, radius: 15, value: 120, weight: 1, collected: false },
    ]
    launch(s)
    advance(s, 1)
    expect(s.goalReached).toBe(true)
    expect(s.goalBannerAge).toBeGreaterThanOrEqual(0)
    expect(s.status).toBe('playing')

    s.angle = 0
    launch(s)
    advance(s, 1.4)
    expect(s.status).toBe('won')
    expect(s.allCleared).toBe(true)
    expect(s.earnedCoins).toBeGreaterThan(200)

    // Test manual finishEarly while uncollected ores remain
    const s2 = createGame(42)
    s2.status = 'playing'
    s2.angle = 0
    s2.ores = [
      { id: 0, kind: 'giant', x: WORLD.originX, y: 230, radius: 37, value: 700, weight: 1, collected: false },
      { id: 1, kind: 'token', x: 220, y: 450, radius: 15, value: 120, weight: 1, collected: false },
    ]
    expect(finishEarly(s2)).toBe(false)
    launch(s2)
    advance(s2, 1)
    expect(s2.goalReached).toBe(true)
    expect(s2.status).toBe('playing')
    expect(finishEarly(s2)).toBe(true)
    expect(s2.status).toBe('won')
    expect(s2.allCleared).toBe(false)
  })

  it('offers varied organic layouts and keeps all 100 shafts funded and reachable', () => {
    const conditions = new Set<string>()
    for (let level = 0; level < LEVELS.length; level++) {
      for (let seed = 0; seed < 5; seed++) {
        const s = createGame(seed, level)
        expect(s).toEqual(createGame(seed, level))
        conditions.add(s.condition)
        expect(s.ores.reduce((sum, o) => sum + o.value, 0)).toBeGreaterThan(
          LEVELS[level]!.target * 1.15,
        )
        for (const o of s.ores) {
          expect(
            Math.abs(Math.atan2(o.x - WORLD.originX, o.y - WORLD.originY)),
          ).toBeLessThan(1.22)
          for (const other of s.ores) {
            if (o.id !== other.id) {
              expect(Math.hypot(o.x - other.x, o.y - other.y)).toBeGreaterThan(
                o.radius + other.radius,
              )
            }
          }
        }
      }
    }
    expect(conditions.size).toBe(6)
  })

  it('earns exactly one capped upgrade per clear and carries progress & shop buffs forward', () => {
    const s = createGame(42)
    expect(nextShaft(s, 77, 'winch')).toBeNull()
    s.status = 'won'
    s.level = 9
    s.total = 900
    s.coins = 500
    expect(buyShopItem(s, 'laser')).toBe(true)
    expect(buyShopItem(s, 'laser')).toBe(false)
    const next = nextShaft(s, 77, 'clock')!
    expect(next.level).toBe(10)
    expect(next.total).toBe(900)
    expect(next.remaining).toBe(LEVELS[10]!.seconds + 10)
    expect(next.equipment).toEqual({ winch: 0, clock: 1, assay: 0 })
    expect(next.buffs.laser).toBe(true)
    expect(next.coins).toBe(500 - s.shopPrices.laser)
    expect(s.equipment.clock).toBe(0)
    s.equipment.clock = 3
    expect(nextShaft(s, 77, 'clock')).toBeNull()
    s.status = 'complete'
    expect(nextShaft(s, 77, 'assay')).toBeNull()
  })

  it('applies equipment and rockBook buff to retrieval and rock values', () => {
    const slow = corridor('rock')
    const fast = corridor('rock')
    fast.equipment.winch = 3
    launch(slow)
    launch(fast)
    advance(slow, 1.2)
    advance(fast, 1.2)
    expect(slow.grabbed).not.toBeNull()
    expect(fast.grabbed).toBeNull()

    const plain = createGame(7, 4)
    const assay = createGame(7, 4, 0, { winch: 0, clock: 0, assay: 3 })
    for (const gem of plain.ores.filter((o) => o.kind === 'gem')) {
      expect(assay.ores[gem.id]!.value).toBeCloseTo(gem.value * 1.6, -1)
    }

    const rockNormal = createGame(7, 0)
    const rockBooked = createGame(7, 0, 0, { winch: 0, clock: 0, assay: 0 }, {
      buffs: { laser: false, polish: false, clover: false, rockBook: true },
    })
    const normalSum = rockNormal.ores
      .filter((o) => o.kind === 'rock' || o.kind === 'smallRock')
      .reduce((acc, o) => acc + o.value, 0)
    const bookSum = rockBooked.ores
      .filter((o) => o.kind === 'rock' || o.kind === 'smallRock')
      .reduce((acc, o) => acc + o.value, 0)
    expect(bookSum).toBe(normalSum * 3)
  })

  it('chains barrel explosions across nearby barrels and destroys trapped rocks', () => {
    const s = createGame(42, 3)
    s.status = 'playing'
    s.angle = 0
    s.ores = [
      { id: 0, kind: 'barrel', x: WORLD.originX, y: 280, radius: 22, value: 0, weight: 1, collected: false },
      { id: 1, kind: 'barrel', x: WORLD.originX + 90, y: 280, radius: 22, value: 0, weight: 1, collected: false },
      { id: 2, kind: 'rock', x: WORLD.originX + 180, y: 280, radius: 26, value: 20, weight: 3.5, collected: false },
      { id: 3, kind: 'token', x: 140, y: 500, radius: 19, value: 100, weight: 1, collected: false },
    ]
    s.combo = 3
    launch(s)
    advance(s, 0.3)
    expect(s.ores[0]!.collected).toBe(true)
    expect(s.ores[1]!.collected).toBe(true)
    expect(s.ores[2]!.collected).toBe(true)
    expect(s.ores[3]!.collected).toBe(false)
    expect(s.combo).toBe(0)
    expect(s.shake).toBeGreaterThan(0)
  })

  it('patrols moles, counts crystal moles toward gem quotas, and freezes time/moles cleanly', () => {
    const s = createGame(12, 8)
    s.status = 'playing'
    const mole: Ore = {
      id: 0,
      kind: 'moleGem',
      x: 420,
      y: 260,
      radius: 22,
      value: 640,
      weight: 1.1,
      collected: false,
      vx: 80,
      minX: 350,
      maxX: 610,
    }
    s.ores = [mole]
    advance(s, 0.5)
    expect(mole.x).toBeCloseTo(460, 1)

    const beforeRemaining = s.remaining
    s.freezes = 1
    expect(activateFreeze(s)).toBe(true)
    expect(s.freezes).toBe(0)
    expect(s.freezeRemaining).toBe(8)
    advance(s, 5)
    expect(s.remaining).toBeCloseTo(beforeRemaining, 5)
    expect(mole.x).toBeCloseTo(460, 1)
    advance(s, 5)
    expect(s.freezeRemaining).toBe(0)
    expect(s.remaining).toBeCloseTo(beforeRemaining - 2, 3)

    mole.x = WORLD.originX
    mole.vx = 0
    s.angle = 0
    launch(s)
    advance(s, 1.5)
    expect(s.gems).toBe(1)
    expect(s.score).toBeGreaterThan(0)
  })

  it('stacks combo multipliers on consecutive valuable grabs and resets on rock or miss', () => {
    const s = createGame(42)
    s.status = 'playing'
    s.angle = 0
    s.condition = 'stable'
    s.ores = [
      { id: 0, kind: 'token', x: WORLD.originX, y: 230, radius: 15, value: 100, weight: 1, collected: false },
      { id: 1, kind: 'token', x: WORLD.originX, y: 290, radius: 15, value: 100, weight: 1, collected: false },
      { id: 2, kind: 'rock', x: WORLD.originX, y: 350, radius: 28, value: 20, weight: 1, collected: false },
    ]
    launch(s)
    advance(s, 1)
    expect(s.combo).toBe(1)
    expect(s.score).toBe(100)

    s.angle = 0
    launch(s)
    advance(s, 1)
    expect(s.combo).toBe(2)
    expect(s.score).toBe(210)

    s.angle = 0
    launch(s)
    advance(s, 1.4)
    expect(s.combo).toBe(0)
    expect(s.score).toBe(230)
  })

  it('boosts reel speed with turbo tonic and predicts aim with laser sight', () => {
    const slow = corridor('boulder')
    slow.ores[0]!.weight = 5.2
    slow.ores[0]!.radius = 35
    const turbo = corridor('boulder')
    turbo.ores[0]!.weight = 5.2
    turbo.ores[0]!.radius = 35
    turbo.tonics = 1
    expect(activateTonic(turbo)).toBe(true)
    expect(turbo.tonics).toBe(0)
    launch(slow)
    launch(turbo)
    advance(slow, 1.2)
    advance(turbo, 1.2)
    expect(slow.grabbed).not.toBeNull()
    expect(turbo.grabbed).toBeNull()

    const aim = corridor('gem')
    const prediction = predictHookTarget(aim)
    expect(prediction.ore?.kind).toBe('gem')
  })

  it('slides thrown dynamite down the cable and blasts grabbed ore without awarding it', () => {
    const state = corridor('rock')
    expect(discard(state)).toBe(false)
    launch(state)
    advance(state, 0.35)
    expect(discard(state)).toBe(true)
    expect(state.thrownBomb).not.toBeNull()
    expect(discard(state)).toBe(false)
    expect(state.bombs).toBe(1)
    advance(state, 2)
    expect(state.thrownBomb).toBeNull()
    expect(state.score).toBe(0)
    expect(state.grabbed).toBeNull()
    expect(state.ores[0]!.collected).toBe(true)
  })

  it('rolls deterministic mystery bag rewards and restores entry loadout on retryShaft', () => {
    const a = createGame(99, 2, 500, { winch: 1, clock: 0, assay: 0 }, {
      coins: 200,
      bombs: 3,
      tonics: 1,
      freezes: 1,
      buffs: { laser: true, polish: false, clover: true, rockBook: true },
    })
    a.status = 'playing'
    a.angle = 0
    a.ores = [
      { id: 4, kind: 'bag', x: WORLD.originX, y: 260, radius: 21, value: 160, weight: 1, collected: false },
    ]
    launch(a)
    advance(a, 1.2)
    expect(a.score).toBeGreaterThan(0)

    a.tonics = 0
    a.bombs = 0
    a.status = 'lost'
    const retried = retryShaft(a, 99)
    expect(retried.coins).toBe(200)
    expect(retried.bombs).toBe(3)
    expect(retried.tonics).toBe(1)
    expect(retried.freezes).toBe(1)
    expect(retried.buffs).toEqual({
      laser: true,
      polish: false,
      clover: true,
      rockBook: true,
    })
    expect(retried.total).toBe(500)
  })

  it('freezes physics and countdown when paused', () => {
    const state = corridor()
    launch(state)
    advance(state, 0.1)
    state.status = 'paused'
    const snapshot = structuredClone(state)
    advance(state, 90)
    expect(state).toEqual(snapshot)
    expect(launch(state)).toBe(false)
    expect(discard(state)).toBe(false)
  })

  it('expires without crediting a dangling ore, even after a long frame', () => {
    const state = corridor('rock')
    state.remaining = 0.5
    launch(state)
    advance(state, 120)
    expect(state.status).toBe('lost')
    expect(state.remaining).toBe(0)
    expect(state.score).toBe(0)
    expect(state.total).toBe(0)
  })

  it('advances only after a settled target and completes the final expedition', () => {
    for (const level of [0, 1, LEVELS.length - 1]) {
      const state = corridor('gem')
      state.level = level
      state.gems = LEVELS[level]!.gems
      state.score = LEVELS[level]!.target - 100
      state.total = state.score + 1000
      launch(state)
      advance(state, 1.2)
      expect(state.status).toBe(level === LEVELS.length - 1 ? 'complete' : 'won')
      expect(state.total).toBe(LEVELS[level]!.target + 1500)
    }
  })

  it('returns an empty hook from the edge and can launch again', () => {
    const state = corridor()
    state.ores[0]!.x = 100
    state.angle = 0.5
    launch(state)
    advance(state, 3)
    expect(state.hook).toBe('swinging')
    expect(state.length).toBe(WORLD.restLength)
    expect(state.score).toBe(0)
    expect(launch(state)).toBe(true)
  })

  it('keeps a 60 Hz and a long-frame simulation equivalent', () => {
    const a = corridor('rock')
    const b = corridor('rock')
    launch(a)
    launch(b)
    for (let i = 0; i < 120; i++) advance(a, 1 / 60)
    advance(b, 2)
    expect(a.score).toBe(b.score)
    expect(a.hook).toBe(b.hook)
    expect(hookPosition(a).y).toBeCloseTo(hookPosition(b).y, 4)
    expect(a.remaining).toBeCloseTo(b.remaining, 4)
  })

  it('ignores invalid frame deltas and clamps the requested level', () => {
    const state = corridor()
    const before = structuredClone(state)
    for (const dt of [NaN, Infinity, -1, 0]) advance(state, dt)
    expect(state).toEqual(before)
    expect(createGame(42, 99).level).toBe(LEVELS.length - 1)
    expect(createGame(42, -5).level).toBe(0)
  })
})
