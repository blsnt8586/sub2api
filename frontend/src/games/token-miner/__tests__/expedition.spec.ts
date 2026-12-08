import { describe, expect, it } from 'vitest'
import {
  activateTonic,
  advance,
  buyShopItem,
  createGame,
  discard,
  earnsUpgrade,
  finishEarly,
  launch,
  LEVELS,
  nextShaft,
  WORLD,
  type GameState,
  type Ore,
  type Upgrade,
} from '../engine'

function predictedX(o: Ore, leadSec: number): number {
  if (!o.vx || o.minX === undefined || o.maxX === undefined) return o.x
  let x = o.x + o.vx * leadSec
  if (x < o.minX) x = o.minX + (o.minX - x)
  if (x > o.maxX) x = o.maxX - (x - o.maxX)
  return Math.max(o.minX, Math.min(o.maxX, x))
}

function chooseOre(s: GameState): { ore: Ore; angle: number } | undefined {
  const candidates = s.ores.filter((o) => !o.collected && o.kind !== 'barrel')
  const scored: { ore: Ore; angle: number; priority: number }[] = []
  const needGem = s.gems < LEVELS[s.level]!.gems

  for (const o of candidates) {
    const dist = Math.hypot(o.x - WORLD.originX, o.y - WORLD.originY)
    const tx = predictedX(o, dist / 470)
    const a = Math.atan2(tx - WORLD.originX, o.y - WORLD.originY)
    if (Math.abs(a) >= 1.15) continue

    const blocker = s.ores.find((block) => {
      if (block.collected || block === o) return false
      const dx = block.x - WORLD.originX
      const dy = block.y - WORLD.originY
      const along = dx * Math.sin(a) + dy * Math.cos(a)
      const across = Math.abs(dx * Math.cos(a) - dy * Math.sin(a))
      return along > 0 && along < dist - o.radius && across < block.radius + 9
    })
    if (blocker) {
      if (needGem && (o.kind === 'gem' || o.kind === 'moleGem') && blocker.kind !== 'barrel') {
        const ba = Math.atan2(blocker.x - WORLD.originX, blocker.y - WORLD.originY)
        scored.push({ ore: blocker, angle: ba, priority: 5000 })
      }
      continue
    }

    const isGem = o.kind === 'gem' || o.kind === 'moleGem'
    const priority = needGem && isGem ? 10000 + o.value : o.value / o.weight
    scored.push({ ore: o, angle: a, priority })
  }

  scored.sort((a, b) => b.priority - a.priority)
  return scored[0]
}

describe('Full mining expedition balance', () => {
  it('can complete one hundred organic shafts with legal actions, shop items, and gear', () => {
    for (const seed of [1, 7, 42, 99, 2026]) {
      let s = createGame(seed)
      for (let level = 0; level < LEVELS.length; level++) {
        s.status = 'playing'
        if (s.tonics > 0 && level >= 15) activateTonic(s)

        for (let frame = 0; frame < 20000 && s.status === 'playing'; frame++) {
          if (s.goalReached && s.remaining < 16 && s.hook === 'swinging') {
            finishEarly(s)
            break
          }
          if (s.hook === 'swinging') {
            const plan = chooseOre(s)
            if (plan && Math.abs(s.angle - plan.angle) < 0.022) {
              launch(s)
            }
          }
          if (
            s.grabbed &&
            (s.grabbed.kind === 'smallRock' ||
              s.grabbed.kind === 'rock' ||
              s.grabbed.kind === 'boulder') &&
            s.bombs > 0 &&
            !s.thrownBomb
          ) {
            discard(s)
          }
          advance(s, 1 / 120)
        }
        if (s.status === 'playing' && s.goalReached) {
          finishEarly(s)
        }

        expect(
          s.status,
          `seed ${seed}, shaft ${level + 1}, score ${s.score}/${LEVELS[level]!.target}, gems ${s.gems}/${LEVELS[level]!.gems}`,
        ).toBe(level === LEVELS.length - 1 ? 'complete' : 'won')

        if (level < LEVELS.length - 1) {
          for (const offer of s.shopOffers) {
            if (
              offer === 'polish' ||
              offer === 'clover' ||
              offer === 'rockBook' ||
              offer === 'tonic'
            ) {
              buyShopItem(s, offer)
            }
          }
          const upgrade = earnsUpgrade(level)
            ? (['winch', 'assay', 'clock'] as Upgrade[]).find(
                (k) => s.equipment[k] < 3,
              )!
            : null
          s = nextShaft(s, seed + (level + 1) * 7919, upgrade)!
        }
      }
    }
  })
})
