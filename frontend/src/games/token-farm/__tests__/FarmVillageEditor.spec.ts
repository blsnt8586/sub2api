import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import FarmVillageEditor from '../FarmVillageEditor.vue'
import { createFarm } from '../engine'
import { initialVillage, type BuildGhost, type VillageItem } from '../villageLayout'

function setup() {
  const farm = createFarm(Date.now())
  farm.irrigation[0] = true
  const items = initialVillage(farm), commit = vi.fn((): string | null => null)
  const w = mount(FarmVillageEditor, { props: { farm, items, commit, anchor: null, arrange: () => null } })
  const ghost = () => w.emitted<[BuildGhost]>('preview')!.at(-1)![0]
  async function point(x: number, z: number, tap = true) {
    w.vm.point(x, z, tap); await nextTick()
    const h = ghost()
    await w.setProps({ anchor: h?.pinned || h?.selected ? { id: h.item.id, x: 270, y: 340 } : null })
  }
  const action = (name: string) => w.get(`[data-action="${name}"]`)
  return { w, farm, items, commit, ghost, point, action }
}

describe('on-map placement', () => {
  it('quotes an additional tool rack at the cell, not a move, and authorizes only the confirmed price', async () => {
    const { w, farm, items, commit, ghost, point, action } = setup()
    expect(w.get('[data-kind=cart]').text()).toContain('免费摆放')
    const rack = w.get('[data-kind=tools]'); expect(rack.text()).toContain('添置 · 50 金币')
    await rack.trigger('click'); await point(3, 2)
    expect(ghost().item.id).not.toBe(items.find(i => i.kind === 'tools')!.id)
    expect(action('confirm').attributes('aria-label')).toBe('购买并放置 · 50 金币')
    expect(w.get('.arc-caption').text()).toContain('购后剩 130'); expect(commit).not.toHaveBeenCalled()
    await w.setProps({ farm: { ...farm, coins: 49 } }); expect(action('confirm').attributes('disabled')).toBeDefined()
    expect(w.get('.arc-caption').text()).toContain('还差 1 金币')
    await action('cancel').trigger('click'); expect(commit).not.toHaveBeenCalled()
    await w.setProps({ farm }); w.vm.choose('tools'); await point(3, 2); await action('confirm').trigger('click')
    expect(commit).toHaveBeenCalledWith(expect.objectContaining({ kind: 'tools' }), false, false, 50)
    expect(w.get('footer').text()).toContain('已添置园艺工具架，花费 50 金币')
  })
  it('pins even a blocked tile, allows retargeting, and commits only the confirmed sprinkler preview', async () => {
    const { w, items, commit, ghost, point, action } = setup()
    const bed = items.find(i => i.kind === 'plot')!
    w.vm.choose('sprinkler'); await point(bed.x, bed.z, false)
    expect(w.find('.build-wheel').exists()).toBe(false)
    await point(bed.x, bed.z)
    expect(w.get('.arc-caption').text()).toContain('这里是菜地')
    expect(action('confirm').attributes('disabled')).toBeDefined()
    await action('confirm').trigger('click'); expect(commit).not.toHaveBeenCalled()
    await point(3, 2)
    expect(action('confirm').attributes('aria-label')).toBe('确认安装')
    expect(action('confirm').attributes('disabled')).toBeUndefined()
    expect(w.find('.builder').exists()).toBe(false)
    expect(w.get('.arc-caption').text()).toContain('块菜地')
    await point(6, 2, false); await action('rotate').trigger('click')
    expect(ghost().item).toMatchObject({ x: 3, z: 2, r: 1 })
    expect(commit).not.toHaveBeenCalled()
    await action('confirm').trigger('click')
    expect(commit).toHaveBeenCalledTimes(1)
    expect(commit).toHaveBeenCalledWith(expect.objectContaining({ kind: 'sprinkler', x: 3, z: 2, r: 1 }), false, false, undefined)
    expect(w.find('.shelf').exists()).toBe(true)
  })
  it('cancels a move without altering the original item, and never confirms an offscreen ghost', async () => {
    const { w, items, commit, point, action } = setup()
    const bed: VillageItem = items.find(i => i.kind === 'plot')!, original = { ...bed }
    await point(bed.x, bed.z); await action('move').trigger('click'); await point(3, 2)
    expect(action('confirm').attributes('aria-label')).toBe('确认移动')
    await action('rotate').trigger('click'); await w.setProps({ anchor: null })
    expect(w.find('[data-action=confirm]').exists()).toBe(false)
    await w.get('[aria-label=取消选址]').trigger('click')
    expect(commit).not.toHaveBeenCalled(); expect(bed).toEqual(original)
    expect(w.find('.shelf').exists()).toBe(true)
  })
  it('shows the expansion price at the cell and preserves the blocker when coins are insufficient', async () => {
    const { w, farm, commit, point, action } = setup()
    w.vm.choose('plot'); await point(3, 2)
    expect(action('confirm').attributes('aria-label')).toBe('开垦 · 100 金币')
    expect(w.get('.arc-caption').text()).toContain('100 金币')
    await w.setProps({ farm: { ...farm, coins: 0 } })
    expect(action('confirm').attributes('disabled')).toBeDefined()
    expect(w.get('.arc-caption').text()).toContain('余额不足')
    await action('cancel').trigger('click'); expect(commit).not.toHaveBeenCalled()
  })
})
