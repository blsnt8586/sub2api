/** Browser-only practice checkpoints. These values never authorize credit or rewards. */
export interface ArcadeCheckpoint {
  version: 1
  id: string
  seed: number
  level: number
  score: number
  cleared: boolean
  lives: number
  equipment: { winch: number; clock: number; assay: number }
  coins?: number
  bombs?: number
  tonics?: number
  freezes?: number
  buffs?: { laser?: boolean; polish?: boolean; clover?: boolean; rockBook?: boolean }
}

const key = (game: 'miner' | 'ocean', user: number) =>
  `token-park-${game}-campaign-v1:${user}`

function isValidOptionalBuffs(raw: unknown): boolean {
  if (raw === undefined) return true
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return false
  const buffs = raw as Record<string, unknown>
  return ['laser', 'polish', 'clover', 'rockBook'].every(
    (k) => buffs[k] === undefined || typeof buffs[k] === 'boolean',
  )
}

export function readCheckpoint(
  game: 'miner' | 'ocean',
  user: number,
): ArcadeCheckpoint | null {
  try {
    const p = JSON.parse(
      localStorage.getItem(key(game, user)) ?? 'null',
    ) as ArcadeCheckpoint | null
    if (
      !p ||
      p.version !== 1 ||
      typeof p.id !== 'string' ||
      p.id.length > 100 ||
      !p.id ||
      !Number.isSafeInteger(p.seed) ||
      p.seed < 0 ||
      !Number.isInteger(p.level) ||
      p.level < 0 ||
      p.level >= (game === 'miner' ? 100 : 60) ||
      !Number.isSafeInteger(p.score) ||
      p.score < 0 ||
      p.score > 1e9 ||
      typeof p.cleared !== 'boolean' ||
      !Number.isInteger(p.lives) ||
      p.lives < 1 ||
      p.lives > 3 ||
      !p.equipment ||
      !['winch', 'clock', 'assay'].every((k) => {
        const n = p.equipment[k as keyof typeof p.equipment]
        return Number.isInteger(n) && n >= 0 && n <= 3
      })
    ) {
      return null
    }
    if (
      p.coins !== undefined &&
      (!Number.isInteger(p.coins) || p.coins < 0 || p.coins > 1e7)
    ) {
      return null
    }
    if (
      p.bombs !== undefined &&
      (!Number.isInteger(p.bombs) || p.bombs < 0 || p.bombs > 6)
    ) {
      return null
    }
    if (
      p.tonics !== undefined &&
      (!Number.isInteger(p.tonics) || p.tonics < 0 || p.tonics > 4)
    ) {
      return null
    }
    if (
      p.freezes !== undefined &&
      (!Number.isInteger(p.freezes) || p.freezes < 0 || p.freezes > 4)
    ) {
      return null
    }
    if (!isValidOptionalBuffs(p.buffs)) {
      return null
    }
    return p
  } catch {
    return null
  }
}

export function writeCheckpoint(
  game: 'miner' | 'ocean',
  user: number,
  value: ArcadeCheckpoint,
) {
  try {
    localStorage.setItem(key(game, user), JSON.stringify(value))
    return true
  } catch {
    return false
  }
}

export function clearCheckpoint(game: 'miner' | 'ocean', user: number) {
  try {
    localStorage.removeItem(key(game, user))
  } catch {
    /* Storage can be unavailable. */
  }
}
