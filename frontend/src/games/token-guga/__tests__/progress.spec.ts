import { afterEach, describe, expect, it, vi } from 'vitest'
import { GugaEngine } from '../engine'
import { GugaProgress, type ProgressDependencies } from '../progress'

const state = () => new GugaEngine().serialize()
function setup(overrides: Partial<ProgressDependencies> = {}) {
  const data = new Map<string, string>()
  const deps: ProgressDependencies = {
    userId: 1, currentUser: () => 1,
    storage: { getItem: key => data.get(key) ?? null, setItem: (key, value) => { data.set(key, value) } },
    load: vi.fn().mockResolvedValue(null),
    save: vi.fn().mockImplementation(async (saved: string) => ({ state: saved, updated_at: 'v1' })),
    changed: vi.fn(), ...overrides,
  }
  return { progress: new GugaProgress(deps), deps, data }
}
afterEach(() => vi.useRealTimers())

describe('Guga account progress', () => {
  it('loads before writing, supplies the exact cloud revision and caches the acknowledgment', async () => {
    const { progress, deps, data } = setup({ load: vi.fn().mockResolvedValue({ state: state(), updated_at: 'exact-token' }) })
    progress.stage(state()); await progress.flush(); expect(deps.save).not.toHaveBeenCalled()
    expect((await progress.load()).playable).toBe(true)
    const updated = new GugaEngine(); updated.state.score = 10
    progress.stage(updated.serialize()); await progress.flush()
    expect(deps.save).toHaveBeenCalledWith(updated.serialize(), 'exact-token')
    expect(JSON.parse(data.get(progress.key)!)).toMatchObject({ userId: 1, pending: false, baseVersion: 'v1' })
    progress.dispose()
  })
  it('does not write unsupported future saves even after reload or attempted play', async () => {
    const raw = JSON.parse(state()); raw.version = 99
    const { progress, deps } = setup({ load: vi.fn().mockResolvedValue({ state: JSON.stringify(raw), updated_at: 'future' }) })
    expect(await progress.load()).toEqual({ save: null, playable: false })
    expect(progress.status).toBe('unsupported')
    progress.stage(state()); await progress.flush(); await progress.load(true); await progress.flush()
    expect(deps.save).not.toHaveBeenCalled(); progress.dispose()
  })
  it('blocks a stale PUT on 409 and explicitly reloads cloud without replaying the old save', async () => {
    const remote = new GugaEngine(); remote.state.score = 500
    const load = vi.fn().mockResolvedValueOnce(null).mockResolvedValueOnce({ state: remote.serialize(), updated_at: 'other-tab' })
    const { progress, deps } = setup({ load, save: vi.fn().mockRejectedValue({ status: 409 }) })
    await progress.load(); progress.stage(state()); await progress.flush()
    expect(progress.status).toBe('conflict')
    progress.stage(state()); await progress.flush(); expect(deps.save).toHaveBeenCalledTimes(1)
    expect((await progress.load(true)).save?.state.score).toBe(500)
    expect(progress.status).toBe('saved'); await progress.flush(); expect(deps.save).toHaveBeenCalledTimes(1)
    progress.dispose()
  })
  it('keeps offline play local and checks cloud before reconnecting', async () => {
    const newer = new GugaEngine(); newer.state.score = 500
    const load = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ state: newer.serialize(), updated_at: 'newer-device' })
    const { progress, deps } = setup({ load })
    expect((await progress.load()).playable).toBe(true)
    progress.stage(state()); await progress.flush(); expect(deps.save).not.toHaveBeenCalled()
    expect((await progress.load()).playable).toBe(false); expect(progress.status).toBe('conflict')
    expect(deps.save).not.toHaveBeenCalled(); progress.dispose()
  })
  it('isolates users and refuses writes after an account switch', async () => {
    let userId = 1
    const first = setup({ currentUser: () => userId })
    await first.progress.load(); first.progress.stage(state())
    userId = 2; await first.progress.flush(); expect(first.deps.save).not.toHaveBeenCalled()
    const second = setup({ userId: 2, currentUser: () => userId, storage: first.deps.storage })
    expect(second.progress.key).not.toBe(first.progress.key)
    expect((await second.progress.load()).save).toBeNull()
    first.progress.dispose(); second.progress.dispose()
  })
  it('serializes overlapping saves using the newest acknowledged revision', async () => {
    let resolve!: (value: { state: string; updated_at: string }) => void
    const save = vi.fn().mockImplementationOnce(() => new Promise(r => { resolve = r })).mockImplementation(async (saved: string) => ({ state: saved, updated_at: 'v2' }))
    const { progress } = setup({ save }); await progress.load()
    progress.stage(state()); const one = progress.flush()
    const newer = new GugaEngine(); newer.state.score = 30; progress.stage(newer.serialize())
    const two = progress.flush(); expect(save).toHaveBeenCalledTimes(1)
    resolve({ state: state(), updated_at: 'v1' }); await Promise.all([one, two])
    expect(save).toHaveBeenNthCalledWith(2, newer.serialize(), 'v1')
    expect(progress.status).toBe('saved'); progress.dispose()
  })
  it('records an in-flight acknowledgment after navigation without false conflicts on return', async () => {
    let resolve!: (value: { state: string; updated_at: string }) => void
    const { progress, deps, data } = setup({ save: vi.fn().mockImplementation(() => new Promise(r => { resolve = r })) })
    await progress.load(); progress.stage(state()); const saving = progress.flush(); progress.dispose()
    resolve({ state: state(), updated_at: 'committed-on-leave' }); await saving
    expect(JSON.parse(data.get(progress.key)!)).toMatchObject({ pending: false, baseVersion: 'committed-on-leave' })
    const returned = new GugaProgress({ ...deps, load: async () => ({ state: state(), updated_at: 'committed-on-leave' }) })
    expect((await returned.load()).playable).toBe(true); expect(returned.status).toBe('saved'); returned.dispose()
  })
  it('throttles cloud autosave while caching local progress immediately', async () => {
    vi.useFakeTimers()
    const { progress, deps, data } = setup(); await progress.load()
    progress.stage(state()); expect(data.has(progress.key)).toBe(true)
    await vi.advanceTimersByTimeAsync(7999); expect(deps.save).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1); expect(deps.save).toHaveBeenCalledTimes(1); progress.dispose()
  })
  it('does not resend unchanged state on pause, pagehide and navigation', async () => {
    const { progress, deps } = setup(); await progress.load()
    progress.stage(state()); await progress.flush()
    progress.stage(state()); await progress.flush()
    expect(deps.save).toHaveBeenCalledTimes(1); progress.dispose()
  })
  it('recognizes a committed save after its acknowledgment was lost during reload', async () => {
    const value = JSON.parse(state())
    const reordered = JSON.stringify(Object.fromEntries(Object.entries(value).reverse()))
    const { progress, data, deps } = setup({ load: async () => ({ state: reordered, updated_at: 'new-committed-revision' }) })
    data.set(progress.key, JSON.stringify({ userId: 1, state: state(), pending: true, baseVersion: 'old-revision' }))
    expect((await progress.load()).playable).toBe(true); expect(progress.status).toBe('saved')
    expect(JSON.parse(data.get(progress.key)!)).toMatchObject({ pending: false, baseVersion: 'new-committed-revision' })
    await progress.flush(); expect(deps.save).not.toHaveBeenCalled(); progress.dispose()
  })
})
