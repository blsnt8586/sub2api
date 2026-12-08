import { describe, expect, it } from 'vitest'
import { GugaEngine, restoreGuga } from '../engine'
import { createCampaignState } from '../rules/campaign'

function finishStage(engine: GugaEngine) {
  engine.state.enemies = []; engine.state.gates = []; engine.state.pickups = []; engine.state.obstacles = []
  engine.state.player.z = engine.state.levelEnd
  engine.tick(1 / 60)
}

describe('Guga campaign', () => {
  it('roundtrips all fifty source stages including bosses', () => {
    for (let stage = 1; stage <= 50; stage++) {
      const engine = new GugaEngine()
      engine.stage = stage; engine.simulation.state = createCampaignState(stage)
      const restored = restoreGuga(engine.serialize())
      expect(restored?.stage, `stage ${stage}`).toBe(stage)
      expect(restored?.state.enemies.filter(e => e.boss)).toHaveLength(stage % 10 === 0 ? 1 : 0)
      expect(new GugaEngine(restored).state.player).toEqual(engine.state.player)
    }
  })
  it('keeps real simulation deterministic across frame rates and freezes when paused', () => {
    const fast = new GugaEngine(), slow = new GugaEngine()
    fast.start(); slow.start(); fast.axis = slow.axis = -0.7
    for (let i = 0; i < 120; i++) fast.tick(1 / 60)
    for (let i = 0; i < 40; i++) slow.tick(1 / 20)
    expect(slow.state.player.z).toBeCloseTo(fast.state.player.z, 6)
    expect(slow.state.player.x).toBeCloseTo(fast.state.player.x, 6)
    fast.pause(); const before = fast.serialize(); fast.tick(5)
    expect(fast.serialize()).toBe(before)
    const resumed = new GugaEngine(restoreGuga(before))
    expect(resumed.mode).toBe('ready'); resumed.start(); resumed.tick(1 / 60)
    expect(resumed.state.player.z).toBeGreaterThan(fast.state.player.z)
  })
  it('carries the squad and weapons into the next stage and preserves completion', () => {
    const engine = new GugaEngine(); engine.start()
    Object.assign(engine.state.player, { weapon: 'rifle', crewCount: 4, damage: 26, bombCharges: 2 })
    finishStage(engine)
    expect(engine.stage).toBe(2)
    expect(engine.state.player).toMatchObject({ weapon: 'rifle', crewCount: 4, damage: 26, bombCharges: 2 })
    for (let stage = 2; stage <= 50; stage++) finishStage(engine)
    expect(engine.mode).toBe('won'); expect(engine.completed).toBe(true)
    const restored = new GugaEngine(restoreGuga(engine.serialize()))
    expect(restored.mode).toBe('won'); expect(restored.stage).toBe(50)
    const best = restored.bestScore
    restored.restart()
    expect(restored.stage).toBe(1); expect(restored.completed).toBe(false); expect(restored.bestScore).toBe(best)
  })
  it('retries the lost stage with upgrades and a fresh full health squad', () => {
    const engine = new GugaEngine(); engine.start()
    Object.assign(engine.state.player, { weapon: 'gatling', crewCount: 3, damage: 42, hp: 0 })
    engine.tick(1 / 60); expect(engine.mode).toBe('lost')
    engine.start()
    expect(engine.state.player).toMatchObject({ weapon: 'gatling', crewCount: 3, damage: 42, hp: 4 })
    expect(engine.state.player.z).toBe(2)
  })
  it('supports negative gate penalties and rejects unknown or broken saves', () => {
    const engine = new GugaEngine(); engine.state.score = -50
    expect(restoreGuga(engine.serialize())?.state.score).toBe(-50)
    const valid = JSON.parse(engine.serialize())
    for (const mutate of [
      (s: typeof valid) => { s.version = 2 },
      (s: typeof valid) => { s.rulesVersion++ },
      (s: typeof valid) => { s.stage = 51 },
      (s: typeof valid) => { s.state.player.crewCount = 999 },
      (s: typeof valid) => { s.state.player.weapon = 'unknown' },
      (s: typeof valid) => { s.state.enemies[0].speed = null },
      (s: typeof valid) => { s.state.gates[0].shotChargeMax = 0 },
      (s: typeof valid) => { s.completed = true },
    ]) {
      const state = structuredClone(valid); mutate(state)
      expect(restoreGuga(JSON.stringify(state))).toBeNull()
    }
    expect(restoreGuga('null')).toBeNull()
    expect(restoreGuga('{')).toBeNull()
    expect(restoreGuga(' '.repeat(512 * 1024 + 1))).toBeNull()
  })
})
