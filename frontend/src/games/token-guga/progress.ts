import { restoreGuga, type GugaSave } from './engine'

export type SaveStatus = 'loading' | 'saved' | 'pending' | 'saving' | 'offline' | 'conflict' | 'unsupported'
interface Remote { state: string; updated_at: string }
interface Local { userId: number; baseVersion: string; pending: boolean; state: string }
function equalValue(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object' || Array.isArray(a) !== Array.isArray(b)) return false
  const x = a as Record<string, unknown>, y = b as Record<string, unknown>, keys = Object.keys(x)
  return keys.length === Object.keys(y).length && keys.every(key => Object.prototype.hasOwnProperty.call(y, key) && equalValue(x[key], y[key]))
}
export interface ProgressDependencies {
  userId: number
  currentUser: () => number | undefined
  storage: Pick<Storage, 'getItem' | 'setItem'>
  load: () => Promise<Remote | null>
  save: (state: string, expected: string) => Promise<Remote>
  changed: (status: SaveStatus) => void
}

/** A loaded cloud revision is mandatory; offline and incompatible data never trigger blind PUTs. */
export class GugaProgress {
  readonly key: string
  status: SaveStatus = 'loading'
  private version = ''
  private ready = false
  private stopped = false
  private pending: string | null = null
  private lastState: string | null = null
  private inFlight: Promise<void> | null = null
  private timer: ReturnType<typeof setTimeout> | undefined
  constructor(private readonly deps: ProgressDependencies) { this.key = `token-guga-v1:${deps.userId}` }
  private owned() { return this.deps.currentUser() === this.deps.userId }
  private active() { return !this.stopped && this.owned() }
  private change(status: SaveStatus) { this.status = status; this.deps.changed(status) }
  private local(): Local | null {
    try {
      const value = JSON.parse(this.deps.storage.getItem(this.key) ?? 'null') as Local | null
      return value?.userId === this.deps.userId && typeof value.baseVersion === 'string' &&
        typeof value.pending === 'boolean' && typeof value.state === 'string' && restoreGuga(value.state) ? value : null
    } catch { return null }
  }
  private cache(state: string, pending: boolean) {
    try { this.deps.storage.setItem(this.key, JSON.stringify({ userId: this.deps.userId, baseVersion: this.version, pending, state } satisfies Local)) }
    catch { /* Cloud persistence remains available when browser storage is full. */ }
  }
  async load(preferCloud = false): Promise<{ save: GugaSave | null; playable: boolean }> {
    // Never race a GET/revision reset against the previous PUT.
    if (this.inFlight) await this.inFlight
    if (this.timer) { clearTimeout(this.timer); this.timer = undefined }
    this.ready = false; this.change('loading')
    const local = this.local()
    try {
      const remote = await this.deps.load()
      if (!this.active()) return { save: null, playable: false }
      this.version = remote?.updated_at ?? ''
      const save = remote ? restoreGuga(remote.state) : null
      if (remote && !save) { this.change('unsupported'); return { save: null, playable: false } }
      // A page may close after the server commits but before the acknowledgment
      // arrives. PostgreSQL jsonb can reorder keys, so compare parsed values.
      const acknowledged = !!remote && !!local && equalValue(JSON.parse(local.state), JSON.parse(remote.state))
      if (!preferCloud && local?.pending && local.baseVersion !== this.version && !acknowledged) {
        this.change('conflict'); return { save: local ? restoreGuga(local.state) : save, playable: false }
      }
      this.ready = true
      if (!preferCloud && local?.pending && local.baseVersion === this.version && !acknowledged) {
        this.pending = local.state; this.lastState = local.state; this.change('pending')
        return { save: restoreGuga(local.state), playable: true }
      }
      this.pending = null
      this.lastState = remote?.state ?? null
      if (remote) this.cache(remote.state, false)
      this.change('saved')
      return { save, playable: true }
    } catch {
      if (!this.active()) return { save: null, playable: false }
      this.version = local?.baseVersion ?? ''; this.lastState = local?.state ?? null; this.change('offline')
      return { save: local ? restoreGuga(local.state) : null, playable: true }
    }
  }
  stage(state: string) {
    if (!this.active() || !restoreGuga(state) || ['loading', 'unsupported', 'conflict'].includes(this.status)) return
    if (state === this.lastState) return
    this.lastState = state
    this.pending = state; this.cache(state, true)
    if (!this.ready || this.status === 'offline') return
    if (!this.inFlight) this.change('pending')
    if (!this.timer) this.timer = setTimeout(() => { this.timer = undefined; void this.flush() }, 8000)
  }
  async flush(): Promise<void> {
    if (this.timer) { clearTimeout(this.timer); this.timer = undefined }
    if (this.inFlight) {
      await this.inFlight
      if (this.active() && this.pending) return this.flush()
      return
    }
    if (!this.active() || !this.ready || !this.pending || ['conflict', 'unsupported', 'offline'].includes(this.status)) return
    const state = this.pending
    this.pending = null; this.change('saving')
    this.inFlight = (async () => {
      try {
        const result = await this.deps.save(state, this.version)
        // An acknowledged PUT must update the local base revision even after
        // navigation, or returning to this game would create a false conflict.
        if (!this.owned()) return
        this.version = result.updated_at
        this.cache(this.pending ?? state, this.pending !== null)
        if (this.active()) {
          this.change(this.pending ? 'pending' : 'saved')
          if (this.pending && !this.timer) this.timer = setTimeout(() => { this.timer = undefined; void this.flush() }, 8000)
        }
      } catch (error: unknown) {
        if (!this.active()) return
        this.pending ??= state
        const e = error as { status?: number; response?: { status?: number } }
        this.ready = false
        this.change((e.status ?? e.response?.status) === 409 ? 'conflict' : 'offline')
      } finally { this.inFlight = null }
    })()
    await this.inFlight
  }
  dispose() { this.stopped = true; if (this.timer) clearTimeout(this.timer) }
}
