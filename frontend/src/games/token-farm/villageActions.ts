import { applyIrrigation, emptyPlot, unlockPlot, type Farm } from './engine'
import { initialVillage, nextPlotSlot, placementError, validLayout, type VillageItem } from './villageLayout'
import { buildPrice, isBuildSupply, noStockReason, supportsLegacyStock, villageStock } from './villageStock'

export function editVillage(farm: Farm, item: VillageItem, remove = false, confirmed = false,
  { quotedPrice, now = Date.now() }: { quotedPrice?: number; now?: number } = {}): string | null {
  const items = farm.layout ?? initialVillage(farm), previous = items.find(i => i.id === item.id)
  if (previous && previous.kind !== item.kind) return '物件已变更'
  const slot = item.kind === 'plot' ? Number(item.id.slice(5)) : -1
  const n = farm.landSlots.indexOf(slot), plot = farm.plots[n]
  const stock = villageStock(farm, item.kind, items.filter(i => i.kind === item.kind).length)
  // Never turn a free edit into a debit. Only a confirmed quote may buy a new copy.
  if (quotedPrice !== undefined) {
    if (previous || remove || stock.available || quotedPrice !== buildPrice(item.kind)) return '建造报价已变更，请重新选择物件'
    if (farm.coins < quotedPrice) return `需要 ${quotedPrice} 金币，余额不足`
  }
  if (remove && !previous) return '这个物件已拆除'
  if (remove && plot && (plot.crop || plot.residue !== 'none') && !confirmed) return '拆除将清除地里的作物'
  if (!remove) {
    const error = placementError(items, item)
    if (error) return error
    if (!previous && item.kind !== 'plot' && !stock.available && quotedPrice === undefined) return noStockReason(item.kind, stock)
  }
  const next = items.filter(i=>i.id !== item.id)
  if (!remove) next.push({...item})
  const purchase = !remove && item.kind === 'plot' && n < 0
  if (purchase && nextPlotSlot(farm.landSlots, items) !== slot) return '请先使用已开垦的菜地'
  if (!validLayout(next, purchase ? [...farm.landSlots,slot] : farm.landSlots)) return '布局无效'
  if (purchase) { const error = unlockPlot(farm, slot); if (error) return error }
  if (quotedPrice !== undefined && isBuildSupply(item.kind)) {
    farm.coins -= quotedPrice
    farm.buildStock[item.kind] = stock.owned + 1
  }
  // Old saves could place unlimited copies. Preserve the excess even after they're put away.
  if (remove && stock.placed > stock.allowance && supportsLegacyStock(item.kind)) {
    farm.legacyBuildStock = { ...farm.legacyBuildStock, [item.kind]: stock.placed }
  }
  if (remove && plot) {
    farm.plots[n] = emptyPlot(plot.landLevel)
    // A rebuilt empty bed must not resurrect a prepaid visit to a deleted one.
    const step = farm.helper?.steps.slice(farm.helper.cursor).find(s=>s.slot===slot)
    if (step) step.stamp = 'removed'
  }
  farm.version = 12; farm.layout = next
  if (!remove && (!previous || previous.x !== item.x || previous.z !== item.z) && (item.kind === 'plot' || item.kind === 'sprinkler')) applyIrrigation(farm, now)
  return null
}
