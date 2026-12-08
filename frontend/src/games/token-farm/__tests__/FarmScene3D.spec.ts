import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import FarmScene3D from '../FarmScene3D.vue'
import { farmCalendar } from '../weather'
import { initialBuildings } from '../engine'
import type { ActivityAnchor, FarmSceneState, PlotAnchor } from '../scene'

const mocks = vi.hoisted(() => ({ hitTest: vi.fn(), zoom: vi.fn(), update: vi.fn(), setCalendar: vi.fn(), dispose: vi.fn(), pickActivity: (_id: 'market' | 'rewards') => {} }))
vi.mock('../scene', () => ({
  createFarmScene: (_canvas: HTMLCanvasElement, _pick: (slot: number) => void, project: (points: PlotAnchor[]) => void, _buildings: unknown, _helper: unknown, projectActivities: (points: ActivityAnchor[]) => void, pickActivity: (id: 'market' | 'rewards') => void) => {
    mocks.pickActivity = pickActivity
    project(Array.from({ length: 144 }, (_, i) => ({ x: i % 12 * 8, y: Math.floor(i / 12) * 8, visible: i < 64, hitSize: 30 })))
    projectActivities([{ id: 'market', x: 18, y: 28, visible: true, compact: false, assetStatus: 'ready' }, { id: 'rewards', x: 82, y: 28, visible: true, compact: false, assetStatus: 'ready' }])
    return { buildPreview: vi.fn(), greetVillager: vi.fn(), zoom: mocks.zoom, hitTest: mocks.hitTest, update: mocks.update, setCalendar: mocks.setCalendar, dispose: mocks.dispose, setNavigation: vi.fn() }
  },
}))

let wrapper: VueWrapper | undefined
const frames = new Map<number, FrameRequestCallback>()
let nextFrame = 1
function state(): FarmSceneState {
  return { gardenPage: 0, unlocked: 64, buildings: initialBuildings(), dog: false, visiting: false, focus: 0, badges: 0, irrigation: [], decorations: { flowerbeds: false, gazebo: false }, plots: Array.from({ length: 144 }, (_, i) => ({ crop: null, phase: 'empty', wet: false, care: null, locked: i >= 64, level: 1, label: '播种', action: 'plant' })) }
}
async function render() {
  wrapper = mount(FarmScene3D, { props: { state: state(), calendar: farmCalendar(0, 'clock-test', 0), disabled: false, effect: null }, attachTo: document.body })
  await flushPromises()
  expect(wrapper.find('.three-controls').exists()).toBe(true)
  return wrapper
}
function move(target: Element, x: number, y = 100, options: { pointerType?: string; buttons?: number } = {}) {
  const event = new MouseEvent('pointermove', { bubbles: true, clientX: x, clientY: y, buttons: options.buttons ?? 0 })
  Object.defineProperty(event, 'pointerType', { value: options.pointerType ?? 'mouse' })
  target.dispatchEvent(event)
}
async function frame() {
  const pending = [...frames.values()]; frames.clear()
  pending.forEach(callback => callback(100))
  await flushPromises()
}
beforeEach(() => {
  frames.clear(); nextFrame = 1; mocks.hitTest.mockReset(); mocks.zoom.mockReset(); mocks.update.mockReset(); mocks.dispose.mockReset()
  mocks.hitTest.mockReturnValue({ plot: 0, building: null })
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation(callback => { const id = nextFrame++; frames.set(id, callback); return id })
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(id => { frames.delete(id) })
})
afterEach(() => { wrapper?.unmount(); wrapper = undefined; vi.restoreAllMocks() })

describe('farm pointer interaction', () => {
  it('applies a calendar tick without rebuilding the field', async () => {
    const w = await render(), calendar = farmCalendar(1500000, 'clock-test', 0)
    mocks.update.mockClear()
    await w.setProps({ calendar })
    expect(mocks.setCalendar).toHaveBeenLastCalledWith(calendar)
    expect(mocks.update).not.toHaveBeenCalled()
  })
  it('zooms in and out with the canvas wheel and clears stale plot hover', async () => {
    const w = await render(), canvas = w.find('canvas').element
    move(canvas, 80); await frame()
    expect(w.classes()).toContain('tool-active')
    for (const deltaY of [-100, 100]) {
      const event = new WheelEvent('wheel', { deltaY, bubbles: true, cancelable: true })
      canvas.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(true)
    }
    await flushPromises()
    expect(mocks.zoom.mock.calls).toEqual([[.15], [-.15]])
    expect(w.classes()).not.toContain('tool-active')
    expect(w.emitted('pick')).toBeUndefined()
  })

  it('normalizes line and page scrolling and caps large wheel jumps', async () => {
    const w = await render(), canvas = w.find('canvas').element
    for (const [deltaY, deltaMode] of [[-3, 1], [1, 2], [-10000, 0]]) {
      canvas.dispatchEvent(new WheelEvent('wheel', { deltaY, deltaMode, bubbles: true, cancelable: true }))
    }
    expect(mocks.zoom).toHaveBeenCalledTimes(3)
    ;[.072, -.3, .3].forEach((delta, i) => expect(mocks.zoom.mock.calls[i]![0]).toBeCloseTo(delta))
  })

  it('leaves HUD scrolling, browser zoom and open panels alone', async () => {
    const w = await render(), canvas = w.find('canvas').element
    const dispatch = (target: Element, options: WheelEventInit = {}) => {
      const event = new WheelEvent('wheel', { deltaY: 100, bubbles: true, cancelable: true, ...options })
      target.dispatchEvent(event)
      expect(event.defaultPrevented).toBe(false)
    }
    dispatch(w.find('.three-controls button').element)
    dispatch(canvas, { ctrlKey: true }); dispatch(canvas, { metaKey: true })
    dispatch(canvas, { shiftKey: true }); dispatch(canvas, { deltaX: 200 })
    dispatch(canvas, { deltaY: 0 })
    await w.setProps({ disabled: true }); dispatch(canvas)
    expect(mocks.zoom).not.toHaveBeenCalled()
  })

  it('uses actual bed hits even when a projected label points at a different plot', async () => {
    const w = await render(), canvas = w.find('canvas')
    move(canvas.element, 80); await frame()
    expect(w.find('[data-plot="0"]').classes()).toContain('hovered')
    mocks.hitTest.mockReturnValue({ plot: 3, building: null })
    move(w.find('[data-plot="1"]').element, 120); await frame()
    await canvas.trigger('pointerleave')
    expect(w.find('[data-plot="3"]').classes()).toContain('hovered')
    expect(w.find('[data-plot="1"]').classes()).not.toContain('hovered')
    expect(w.find('[data-plot="0"]').classes()).not.toContain('hovered')
    mocks.hitTest.mockReturnValue({ plot: 2, building: null })
    move(canvas.element, 160); await frame()
    expect(w.find('[data-plot="2"]').classes()).toContain('hovered')
    expect(w.findAll('.three-plot-labels .hovered')).toHaveLength(1)
    expect(w.attributes('style')).toContain('cursors/plant.png')
    expect(w.find('.farm-tool-cursor').exists()).toBe(false)
  })

  it('projects the market and daily-wish characters as accessible scene actions', async () => {
    const w = await render()
    const market = w.find('[data-action="market"]'), rewards = w.find('[data-action="rewards"]')
    expect(market.attributes('aria-label')).toContain('阿禾的集市')
    expect(market.element.getAttribute('style')).toContain('left: 18%')
    expect(market.find('img').exists()).toBe(false)
    expect(market.attributes('data-asset')).toBe('ready')
    expect(market.find('.villager-sign').text()).toContain('收购 · 今日特价')
    expect(rewards.attributes('aria-label')).toContain('小满的心愿')
    await market.trigger('click'); await rewards.trigger('click')
    expect(w.emitted('activity')).toEqual([['market'], ['rewards']])
    await w.setProps({ disabled: true })
    expect(w.find('[data-action="market"]').attributes('disabled')).toBeDefined()
  })

  it('opens activities from actual model hits and prevents clicks through panels or previews', async () => {
    const w = await render()
    mocks.pickActivity('market')
    expect(w.emitted('activity')).toEqual([['market']])
    mocks.hitTest.mockReturnValue({ activity: 'rewards', building: null, plot: null })
    move(w.find('canvas').element, 120); await frame()
    expect(w.classes()).toContain('building-hovered')
    expect(w.classes()).not.toContain('tool-active')
    await w.setProps({ disabled: true }); mocks.pickActivity('rewards')
    await w.setProps({ disabled: false, preview: true }); mocks.pickActivity('rewards')
    expect(w.emitted('activity')).toEqual([['market']])
    expect(w.find('.three-villagers').exists()).toBe(false)
  })

  it('uses only the newest pointer position in a frame and leaves unrelated plot DOM unchanged', async () => {
    const w = await render(), canvas = w.find('canvas')
    const mutations: MutationRecord[] = [], observer = new MutationObserver(records => mutations.push(...records))
    observer.observe(w.find('[data-plot="50"]').element, { attributes: true, childList: true, subtree: true })
    for (let x = 100; x < 200; x++) move(canvas.element, x)
    expect(mocks.hitTest).not.toHaveBeenCalled()
    await frame()
    expect(mocks.hitTest).toHaveBeenCalledOnce()
    expect(mocks.hitTest).toHaveBeenCalledWith(199, 100)
    const cursor = w.attributes('style')
    move(canvas.element, 220); await frame()
    expect(w.attributes('style')).toBe(cursor)
    expect(mutations).toHaveLength(0)
    observer.disconnect()
  })

  it('cancels pending hover on leave, drag, touch, disabled panels and unmount', async () => {
    const w = await render(), canvas = w.find('canvas')
    move(canvas.element, 80); await w.trigger('pointerleave'); await frame()
    expect(w.classes()).not.toContain('tool-active')
    expect(mocks.hitTest).not.toHaveBeenCalled()
    move(canvas.element, 100); await frame()
    expect(w.classes()).toContain('tool-active')
    move(canvas.element, 110, 100, { buttons: 1 }); await frame()
    expect(w.classes()).not.toContain('tool-active')
    move(canvas.element, 120, 100, { pointerType: 'touch' }); await frame()
    expect(w.classes()).not.toContain('tool-active')
    move(canvas.element, 130); await w.setProps({ disabled: true }); await frame()
    expect(w.classes()).not.toContain('tool-active')
    await w.setProps({ disabled: false }); move(canvas.element, 150)
    w.unmount(); wrapper = undefined; await frame()
    expect(frames.size).toBe(0); expect(mocks.dispose).toHaveBeenCalledOnce()
  })

  it('updates crop labels and actions after time advances and preserves keyboard plot controls', async () => {
    const w = await render(), changed = state()
    move(w.find('canvas').element, 80); await frame()
    expect(w.attributes('style')).toContain('cursors/plant.png')
    changed.plots[0] = { ...changed.plots[0]!, crop: 'carrot', phase: 'ready', label: '胡萝卜 · 收获', action: 'harvest' }
    await w.setProps({ state: changed })
    const button = w.find('[data-plot="0"]')
    expect(button.attributes('aria-label')).toContain('胡萝卜 · 收获')
    expect(button.find('.plot-status img').attributes('src')).toContain('harvest.webp')
    expect(button.find('.plot-status img').attributes('draggable')).toBe('false')
    expect(w.attributes('style')).toContain('cursors/harvest.png')
    await button.trigger('click')
    expect(w.emitted('pick')).toEqual([[0]])
  })
})
