import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import Icon from '@/components/icons/Icon.vue'
import FarmBusinessPanel from '../FarmBusinessPanel.vue'
import { createFarm, marketOrder } from '../engine'

vi.mock('@/components/icons/Icon.vue', () => ({ default: { template: '<span aria-hidden="true" />' } }))

const now = 1_794_410_000_000
function render(tab: 'market' | 'workshop' | 'collection' | 'estate', farm = createFarm(now)) {
  return mount(FarmBusinessPanel, { props: { tab, farm, now }, global: { stubs: { Icon } } })
}

describe('FarmBusinessPanel', () => {
  it('provides one navigation row for the four business areas', async () => {
    const wrapper = render('market')
    const tabs = wrapper.findAll('.business-tabs button')
    expect(tabs.map(button => button.text())).toEqual(['小镇集市', '加工工坊', '种植收藏', '农场设施'])
    expect(tabs[0]!.attributes('aria-current')).toBe('page')
    await tabs[1]!.trigger('click')
    expect(wrapper.emitted('navigate')?.[0]).toEqual(['workshop'])
  })

  it('shows market stock, blocks an understocked order, and emits delivery when ready', async () => {
    const farm = createFarm(now)
    const order = marketOrder(farm)
    const wrapper = render('market', farm)
    expect(wrapper.find('.market-board').text()).toContain(order.name)
    expect(wrapper.find('.primary-action').attributes('disabled')).toBeDefined()
    if (order.crop) farm.inventory[order.crop] = order.amount
    else farm.products[order.product!] = order.amount
    await wrapper.setProps({ farm: { ...farm, inventory: { ...farm.inventory }, products: { ...farm.products } } })
    expect(wrapper.find('.primary-action').attributes('disabled')).toBeUndefined()
    await wrapper.find('.primary-action').trigger('click')
    expect(wrapper.emitted('deliver')).toHaveLength(1)
    await wrapper.find('.merchant-actions button').trigger('click')
    expect(wrapper.emitted('open')?.[0]).toEqual(['warehouse'])
    await wrapper.findAll('.merchant-actions button')[1]!.trigger('click')
    expect(wrapper.emitted('open')?.[1]).toEqual(['shop'])
  })

  it('filters the crop collection and emits a claim only from the ready crop', async () => {
    const farm = createFarm(now)
    farm.collection.carrot = 20
    const wrapper = render('collection', farm)
    await wrapper.find('.collection-overview button').trigger('click')
    expect(wrapper.findAll('.collection-grid article')).toHaveLength(1)
    expect(wrapper.find('[data-collection="carrot"] .collection-reward button').text()).toBe('领取奖励')
    await wrapper.find('[data-collection="carrot"] .collection-reward button').trigger('click')
    expect(wrapper.emitted('collect')?.[0]).toEqual(['carrot'])
    await wrapper.find('.catalog-search input').setValue('不存在的作物')
    expect(wrapper.find('.business-empty').exists()).toBe(true)
  })

  it('filters workshop recipes by readiness and emits production and sale actions', async () => {
    const farm = createFarm(now)
    farm.xp = 100
    farm.inventory.wheat = 3
    farm.products.flour = 2
    const wrapper = render('workshop', farm)
    const flour = wrapper.find('[data-recipe="flour"]')
    expect(flour.find('article > button').text()).toBe('开始制作')
    await flour.find('article > button').trigger('click')
    expect(wrapper.emitted('produce')?.[0]).toEqual(['flour'])
    await flour.find('.product-stock button').trigger('click')
    expect(wrapper.emitted('sell')?.[0]).toEqual(['flour'])
    await wrapper.find('.ready-filter input').setValue(true)
    expect(wrapper.findAll('.recipe-grid article').map(article => article.attributes('data-recipe'))).toEqual(['flour'])
  })

  it('opens the owned pavilion instead of charging its construction price again', async () => {
    const farm = createFarm(now); farm.decorations.gazebo = true
    const wrapper = render('estate', farm), pavilion = () => wrapper.findAll('.decorations article')[1]!
    for (const stage of [1, 2, 3]) {
      await wrapper.setProps({ farm: { ...farm, buildings: { ...farm.buildings, gazebo: stage } } })
      expect(pavilion().text()).toContain(`凉亭 Lv.${stage}`)
      expect(pavilion().get('button').text()).toBe(stage < 3 ? '查看升级' : '查看外观')
      await pavilion().get('button').trigger('click')
    }
    expect(wrapper.emitted('previewGazebo')).toHaveLength(3); expect(wrapper.emitted('decorate')).toBeUndefined()
  })
  it('shows estate progress and connects expansion, irrigation, dog, and decoration actions', async () => {
    const farm = createFarm(now)
    farm.unlocked = 8
    farm.xp = 500
    farm.coins = 10_000
    const wrapper = render('estate', farm)
    expect(wrapper.find('.estate-milestone').exists()).toBe(true)
    await wrapper.find('.estate-services .upgrade-row').trigger('click')
    expect(wrapper.emitted('expand')).toHaveLength(1)
    await wrapper.findAll('.estate-services .upgrade-row')[1]!.trigger('click')
    expect(wrapper.emitted('adopt')).toHaveLength(1)
    await wrapper.find('[data-irrigation="0"] button').trigger('click')
    expect(wrapper.emitted('irrigation')?.[0]).toEqual([0])
    await wrapper.find('.estate-panel.decorations article button').trigger('click')
    expect(wrapper.emitted('decorate')?.[0]).toEqual(['flowerbeds'])
  })
})
