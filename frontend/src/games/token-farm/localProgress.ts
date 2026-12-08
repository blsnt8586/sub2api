import { restoreFarm, type Farm } from './engine'

// Keep the CAS token in the SAME localStorage write as its farm. Never adopt a
// token from another tab, or use a client clock (lastSeen) as a cloud revision.
export function encodeProgress(farm: Farm, base: string | null, dirty: boolean) {
  return JSON.stringify({ format: 1, base, dirty, state: farm })
}

export function decodeProgress(raw: string | null, now: number) {
  if (!raw) return null
  try {
    const value = JSON.parse(raw)
    if (value?.format === undefined) {
      const farm = restoreFarm(raw, now) // Pre-envelope local cache: no proven cloud baseline.
      return farm && { farm, base: null, dirty: true }
    }
    if (value.format !== 1 || !(value.base === null || typeof value.base === 'string') || typeof value.dirty !== 'boolean') return null
    const farm = restoreFarm(JSON.stringify(value.state), now)
    return farm && { farm, base: value.base as string | null, dirty: value.dirty as boolean }
  } catch { return null }
}
