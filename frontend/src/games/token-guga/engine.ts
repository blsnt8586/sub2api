import { carryBuild, createCampaignState } from './rules/campaign'
import { GameSimulation } from './rules/simulation'
import type { GameEvent, GameState } from './rules/types'

export type GugaMode = 'ready' | 'playing' | 'paused' | 'lost' | 'won'
export interface GugaSave {
  version: 1
  rulesVersion: 18
  stage: number
  elapsed: number
  total: number
  muted: boolean
  completed: boolean
  bestScore: number
  state: GameState
}
const finite = (n: unknown, min: number, max: number): n is number =>
  typeof n === 'number' && Number.isFinite(n) && n >= min && n <= max

/** Reject unsupported or corrupt saves before they can replace account progress. */
export function restoreGuga(raw: string): GugaSave | null {
  try {
    if (new Blob([raw]).size > 512 * 1024) return null
    const s = JSON.parse(raw) as GugaSave
    if (s.version !== 1 || s.rulesVersion !== 18 || !Number.isInteger(s.stage) || !finite(s.stage, 1, 50) ||
      !finite(s.elapsed, 0, 86400) || !finite(s.total, 0, 1e9) || !finite(s.bestScore, 0, Number.MAX_SAFE_INTEGER) ||
      typeof s.muted !== 'boolean' || typeof s.completed !== 'boolean') return null
    const g = s.state, p = g?.player
    if (!p || g.levelId !== s.stage || !['ready', 'running', 'lost', 'won'].includes(g.status) ||
      !finite(g.score, -1e9, Number.MAX_SAFE_INTEGER) || !finite(g.time, 0, 86400) || !finite(g.levelEnd, 1, 10000) ||
      !finite(p.x, -3, 3) || !finite(p.z, 0, 10000) || !finite(p.hp, 0, 4) || p.maxHp !== 4 ||
      !Number.isInteger(p.crewCount) || !finite(p.crewCount, 1, 5) ||
      !finite(p.damage, 0, 1e12) || !finite(p.shotsPerSecond, 0.001, 1e6) ||
      !Number.isInteger(p.projectileCount) || !finite(p.projectileCount, 1, 7) ||
      !['pistol', 'rifle', 'gatling', 'shotgun', 'tech'].includes(p.weapon) ||
      !Number.isInteger(p.hp) || !Number.isInteger(p.bombCharges) || !finite(p.bombCharges, 0, 3) || !finite(p.shield, 0, 1) ||
      p.shieldMax !== 1 || !finite(p.shotCooldown, -1, 1e6) || !finite(p.magnetTimer, 0, 1e6) ||
      !['onFoot', 'car', 'minecart', 'plane', 'submarine'].includes(g.vehicle) ||
      !finite(g.combo, 0, 1e9) || !finite(g.comboTimer, 0, 1e6) || !finite(g.bestCombo, 0, 1e9) ||
      !finite(g.kills, 0, 1e9) || !finite(g.nextBulletId, 0, Number.MAX_SAFE_INTEGER)) return null
    const limits = { enemies: 1000, gates: 100, obstacles: 300, pickups: 300, bullets: 3000, events: 3000, segments: 100, hazards: 300 }
    for (const [key, limit] of Object.entries(limits)) {
      const items = g[key as keyof GameState]
      if (!Array.isArray(items) || items.length > limit) return null
    }
    for (const collection of [g.enemies, g.obstacles, g.pickups, g.gates, g.bullets]) {
      for (const item of collection) if (!item || !finite(item.x, -100, 100) || !finite(item.z, -1000, 10000)) return null
    }
    for (const e of g.enemies) if (!finite(e.hp, -1e15, 1e15) || !finite(e.maxHp, 0, 1e15) ||
      !finite(e.speed, 0, 100) || !finite(e.radius, 0, 100) || !finite(e.altitude, -10, 100) ||
      !finite(e.movementPhase, -1e6, 1e6) || typeof e.alive !== 'boolean' || typeof e.boss !== 'boolean' ||
      !['grunt', 'tank', 'sprinter', 'flyer', 'boss'].includes(e.archetype) ||
      (e.boss && (!Array.isArray(e.bossAttackLanes) || e.bossAttackLanes.some(l => ![0, 1, 2].includes(l))))) return null
    for (const gate of g.gates) if (typeof gate.label !== 'string' || !finite(gate.amount, -1e9, 1e9) ||
      !finite(gate.shotCharge, 0, 1e9) || !finite(gate.shotChargeMax, 1, 1e9) || ![-1, 1].includes(gate.side) || typeof gate.used !== 'boolean') return null
    for (const item of g.pickups) if (!['shield', 'bomb', 'magnet', 'heal'].includes(item.type) || typeof item.collected !== 'boolean') return null
    for (const item of g.obstacles) if (!finite(item.hp, -1e15, 1e15) || !finite(item.radius, 0, 100) || typeof item.alive !== 'boolean') return null
    for (const b of g.bullets) if (!finite(b.vx, -1e4, 1e4) || !finite(b.vz, -1e4, 1e4) || !finite(b.remainingRange, -100, 1e4) || typeof b.alive !== 'boolean') return null
    for (const segment of g.segments) if (!finite(segment.startZ, 0, 1e4) || !finite(segment.endZ, 0, 1e4) || typeof segment.title !== 'string') return null
    // No non-finite numbers are valid anywhere inside the simulation.
    let valid = true
    JSON.stringify(g, (_key, value) => { if (typeof value === 'number' && !Number.isFinite(value)) valid = false; return value })
    if (!valid || (s.completed && (s.stage !== 50 || g.status !== 'won'))) return null
    g.events = []
    return s
  } catch { return null }
}

export class GugaEngine {
  readonly simulation = new GameSimulation()
  mode: GugaMode = 'ready'
  stage = 1
  elapsed = 0
  total = 0
  muted = false
  completed = false
  bestScore = 0
  axis = 0
  revision = 0
  private accumulator = 0

  constructor(save?: GugaSave | null) {
    if (save) {
      this.stage = save.stage; this.elapsed = save.elapsed; this.total = save.total
      this.muted = save.muted; this.completed = save.completed; this.bestScore = save.bestScore
      this.simulation.state = structuredClone(save.state)
      this.axis = save.state.player.x / 2
      this.mode = save.completed ? 'won' : save.state.status === 'lost' ? 'lost' : 'ready'
    }
  }
  get state() { return this.simulation.state }
  start() {
    if (this.mode === 'won') return
    if (this.mode === 'lost') {
      const { player, score } = this.state
      this.simulation.state = createCampaignState(this.stage, player.weapon)
      Object.assign(this.state.player, {
        weapon: player.weapon, crewCount: player.crewCount,
        damage: Math.max(this.state.player.damage, player.damage), shotsPerSecond: player.shotsPerSecond,
        projectileCount: player.projectileCount, bombCharges: player.bombCharges,
      })
      this.state.score = score; this.elapsed = 0; this.axis = 0
    }
    this.mode = 'playing'; this.state.status = 'running'; this.accumulator = 0; this.revision++
  }
  pause() { if (this.mode === 'playing') { this.mode = 'paused'; this.accumulator = 0; this.revision++ } }
  restart() {
    this.simulation.state = createCampaignState(1)
    this.stage = 1; this.elapsed = 0; this.total = 0; this.completed = false; this.axis = 0
    this.mode = 'ready'; this.accumulator = 0; this.revision++
  }
  tick(delta: number): GameEvent[] {
    if (this.mode !== 'playing') return []
    const events: GameEvent[] = []
    this.accumulator += Math.min(Math.max(delta, 0), 0.1)
    // Fixed simulation steps preserve movement and weapon cadence on slower devices.
    while (this.accumulator >= 1 / 60 && this.mode === 'playing') {
      this.simulation.setMove(this.axis)
      this.simulation.update(1 / 60)
      events.push(...this.state.events)
      this.elapsed += 1 / 60; this.total += 1 / 60; this.accumulator -= 1 / 60
      this.bestScore = Math.max(this.bestScore, this.state.score)
      if (this.state.status === 'lost') { this.mode = 'lost'; this.revision++ }
      else if (this.state.status === 'won') {
        if (this.stage === 50) { this.mode = 'won'; this.completed = true; this.revision++ }
        else {
          const old = this.state
          this.stage++; this.elapsed = 0
          this.simulation.state = createCampaignState(this.stage, old.player.weapon)
          carryBuild(this.state, old.player)
          this.state.score = old.score + 250; this.state.kills = old.kills; this.state.bestCombo = old.bestCombo
          this.state.status = 'running'; this.revision++
        }
      }
    }
    return events
  }
  bomb(): GameEvent[] {
    if (this.mode !== 'playing') return []
    this.state.events = []
    this.simulation.useBomb()
    this.revision++
    return [...this.state.events]
  }
  serialize(): string {
    return JSON.stringify({
      version: 1, rulesVersion: 18, stage: this.stage, elapsed: this.elapsed, total: this.total,
      muted: this.muted, completed: this.completed, bestScore: Math.max(this.bestScore, this.state.score),
      state: { ...this.state, events: [] },
    } satisfies GugaSave)
  }
}
