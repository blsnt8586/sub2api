import { CROPS, careNeeded, clearPlot, cropFor, harvest, cropUnlock, plant, plotPhase, tend, water, weed, type CropId, type Farm, type Plot, type FarmTool } from './engine'
import { HELPER_HOME, HELPER_WORK_MS, helperStand, helperTravelMs, type HelperAction, type HelperJob } from './helperModel'
export { HELPER_ACTIONS, helperPose, type HelperAction, type HelperJob } from './helperModel'

function stamp(plot: Plot): string { return [plot.crop ?? '', plot.plantedAt, plot.season, plot.residue, plot.landLevel].join(':') }
function taskTool(farm: Farm, index: number, action: HelperAction, now: number): FarmTool | null {
  const p = farm.plots[index]!, phase = plotPhase(p, now, index)
  if (action === 'plant') return !p.crop && phase === 'empty' ? 'plant' : null
  if (action === 'clear') return phase === 'spent' || phase === 'dead' ? 'clear' : null
  if (action === 'harvest') return phase === 'ready' ? 'harvest' : null
  if (!p.crop || phase === 'ready' || phase === 'spent' || phase === 'dead') return null
  return careNeeded(p, now, index) ?? (!p.watered ? 'water' : null)
}
export function helperQuote(farm: Farm, action: HelperAction, selection: CropId | readonly CropId[], now: number) {
  const selected = [...new Set(typeof selection === 'string' ? [selection] : selection)]
  const valid = selected.filter(id => CROPS.some(crop => crop.id === id)), crop = valid[0] ?? 'carrot'
  const locked = valid.find(id => !cropUnlock(farm, id).unlocked)
  const present = farm.layout && new Set(farm.layout.map(i=>i.id))
  const targets = farm.plots.slice(0, farm.unlocked).flatMap((_, index) => (!present || present.has(`plot:${farm.landSlots[index]}`)) && taskTool(farm, index, action, now) ? [index] : [])
  const plantings: { index: number; crop: CropId }[] = []
  const available = valid.filter(id => cropUnlock(farm, id).unlocked && farm.seeds[id] > 0)
  const remaining = new Map(available.map(id => [id, farm.seeds[id]]))
  // Round-robin the selected crops, filling spare beds from the remaining stock.
  if (action === 'plant') while (plantings.length < targets.length) {
    const before = plantings.length
    for (const id of available) {
      if (plantings.length === targets.length) break
      const stock = remaining.get(id)!
      if (!stock) continue
      plantings.push({ index: targets[plantings.length]!, crop: id }); remaining.set(id, stock - 1)
    }
    if (plantings.length === before) break
  }
  const allocations = valid.map(id => ({ crop: id, count: plantings.filter(item => item.crop === id).length }))
  const count = action === 'plant' ? plantings.length : targets.length
  const cost = count ? 6 + count * 2 : 0
  let error = ''
  if (farm.helper) error = '帮手正在干活，等这一趟忙完吧。'
  else if (action === 'plant' && !selected.length) error = '请选择要播种的作物。'
  else if (action === 'plant' && valid.length !== selected.length) error = '请选择有效的作物。'
  else if (action === 'plant' && locked) error = `${cropFor(locked).name}：${cropUnlock(farm, locked).label}后解锁。`
  else if (!count) error = action === 'plant' ? targets.length ? '先补充种子吧。' : '暂时没有可播种的空地。' : action === 'care' ? '菜地暂时不需要照料。' : action === 'clear' ? '暂时没有需要清理的残株。' : '暂时没有成熟的作物。'
  else if (farm.coins < cost) error = `雇佣帮手需要 ${cost} 金币。`
  return { action, crop, count, cost, targets: targets.slice(0, count), plantings, allocations, error }
}
export function hireHelper(farm: Farm, action: HelperAction, selection: CropId | readonly CropId[], now: number): string | null {
  const quote = helperQuote(farm, action, selection, now)
  if (quote.error) return quote.error
  let previous = HELPER_HOME, time = now
  const steps = quote.targets.map((index, ordinal) => {
    const slot = farm.landSlots[index]!, target = helperStand(slot), departAt = time, arriveAt = time + helperTravelMs(previous, target), finishAt = arriveAt + HELPER_WORK_MS
    const step = { index, slot, ...(action === 'plant' ? { crop: quote.plantings[ordinal]!.crop } : {}), stamp: stamp(farm.plots[index]!), tool: taskTool(farm, index, action, now)!, from: { ...previous }, departAt, arriveAt, finishAt }
    previous = target; time = finishAt
    return step
  })
  farm.coins -= quote.cost
  if (action === 'plant') for (const item of quote.allocations) farm.seeds[item.crop] -= item.count
  farm.helper = { id: crypto.randomUUID(), action, crop: quote.crop, startedAt: now, paid: quote.cost, cursor: 0, worked: 0, skipped: 0, refunded: 0, steps, homeAt: time + helperTravelMs(previous, HELPER_HOME) }
  farm.lastSeen = Math.max(farm.lastSeen, now)
  return null
}

/** Apply due visits once, also on reload/offline return. Animation never mutates game state. */
export function settleHelper(farm: Farm, now: number): { changed: boolean; finished: HelperJob | null } {
  const job = farm.helper
  if (!job) return { changed: false, finished: null }
  let changed = false
  while (job.cursor < job.steps.length && job.steps[job.cursor]!.finishAt <= now) {
    const step = job.steps[job.cursor]!, p = farm.plots[step.index]!, crop = step.crop ?? job.crop
    let worked = false
    if (farm.landSlots[step.index] === step.slot && stamp(p) === step.stamp) {
      const at = Math.max(step.finishAt, p.simulatedAt)
      if (job.action === 'plant' && !p.crop && p.residue === 'none') {
        // Seeds were reserved on hire. Let the normal planting function consume this one.
        farm.seeds[crop]++
        worked = !plant(farm, step.index, crop, at)
        if (!worked) farm.seeds[crop]--
      } else if (job.action === 'clear') worked = !clearPlot(farm, step.index, at)
      else if (job.action === 'harvest') worked = !('error' in harvest(farm, step.index, at))
      else if (job.action === 'care') {
        for (let pass = 0; pass < 3; pass++) {
          const tool = taskTool(farm, step.index, 'care', at)
          if (tool !== 'water' && tool !== 'weed' && tool !== 'tend') break
          if (({ water, weed, tend })[tool](farm, step.index, at)) break
          worked = true
        }
      }
    }
    if (worked) job.worked++
    else {
      job.skipped++; job.refunded += 2; farm.coins += 2
      if (job.action === 'plant') farm.seeds[crop]++
    }
    job.cursor++; changed = true
  }
  if (changed) farm.lastSeen = Math.max(farm.lastSeen, now)
  if (now >= job.homeAt) { farm.helper = null; return { changed: true, finished: job } }
  return { changed, finished: null }
}
