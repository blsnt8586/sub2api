import type { CropId, FarmTool } from './engine'
import { MAX_PLOTS } from './land'
import { plotPosition } from './worldLayout'

export const HELPER_HOME = { x: -2.5, z: -6.15 }
export const HELPER_SPEED = 3.8
export const HELPER_WORK_MS = 2300
export const HELPER_ACTIONS = [
  { id: 'plant', name: '播种', description: '按选中的作物播种空地', tool: 'plant', price: 2 },
  { id: 'care', name: '照料', description: '浇水、除草和除虫', tool: 'water', price: 2 },
  { id: 'clear', name: '清理', description: '清走残株，留出空地', tool: 'clear', price: 2 },
  { id: 'harvest', name: '收获', description: '采摘成熟作物，送入仓库', tool: 'harvest', price: 2 },
] as const
export type HelperAction = typeof HELPER_ACTIONS[number]['id']
export interface HelperPoint { x: number; z: number }
export interface HelperStep {
  index: number
  slot: number
  /** Per-plot seed for mixed sowing. Older single-crop contracts use job.crop. */
  crop?: CropId
  stamp: string
  tool: FarmTool
  from: HelperPoint
  departAt: number
  arriveAt: number
  finishAt: number
}
export interface HelperJob {
  id: string
  action: HelperAction
  crop: CropId
  startedAt: number
  paid: number
  cursor: number
  worked: number
  skipped: number
  refunded: number
  steps: HelperStep[]
  homeAt: number
}
export interface HelperPose { x: number; z: number; rotation: number; phase: 'idle' | 'walking' | 'working'; tool: FarmTool; progress: number; slot: number | null }

export function helperStand(slot: number): HelperPoint {
  const p = plotPosition(slot)
  return { x: p.x - 1.1, z: p.z + .98 }
}
export function helperRoute(from: HelperPoint, to: HelperPoint): HelperPoint[] {
  // Follow the furrows around bed edges. Never take a diagonal shortcut through crops.
  return [from, { x: to.x, z: from.z }, to]
}
export function helperTravelMs(from: HelperPoint, to: HelperPoint): number {
  return Math.max(700, Math.ceil((Math.abs(to.x - from.x) + Math.abs(to.z - from.z)) / HELPER_SPEED * 1000))
}
function alongRoute(from: HelperPoint, to: HelperPoint, ratio: number) {
  const route = helperRoute(from, to), distance = Math.abs(to.x - from.x) + Math.abs(to.z - from.z)
  let remaining = Math.min(1, Math.max(0, ratio)) * distance
  for (let i = 1; i < route.length; i++) {
    const a = route[i - 1]!, b = route[i]!, length = Math.hypot(b.x - a.x, b.z - a.z)
    if (remaining <= length && length > .0001) {
      const t = remaining / length
      return { x: a.x + (b.x - a.x) * t, z: a.z + (b.z - a.z) * t, rotation: Math.atan2(b.x - a.x, b.z - a.z) }
    }
    remaining -= length
  }
  return { ...to, rotation: 0 }
}
export function helperPose(job: HelperJob | null | undefined, now: number, stand = helperStand, home = HELPER_HOME): HelperPose {
  const idle: HelperPose = { ...home, rotation: .6, phase: 'idle', tool: 'plant', progress: 0, slot: null }
  if (!job) return idle
  const step = job.steps.find(item => now < item.finishAt)
  if (step) {
    const ordinal = job.steps.indexOf(step), target = stand(step.slot)
    if (now < step.arriveAt) return { ...alongRoute(ordinal ? stand(job.steps[ordinal-1]!.slot) : home, target, (now - step.departAt) / (step.arriveAt - step.departAt)), phase: 'walking', tool: step.tool, progress: 0, slot: step.slot }
    return { ...target, rotation: Math.PI / 2, phase: 'working', tool: step.tool, progress: Math.max(0, Math.min(1, (now - step.arriveAt) / HELPER_WORK_MS)), slot: step.slot }
  }
  const last = job.steps.at(-1)!
  if (now < job.homeAt) return { ...alongRoute(stand(last.slot), home, (now - last.finishAt) / (job.homeAt - last.finishAt)), phase: 'walking', tool: last.tool, progress: 1, slot: null }
  return idle
}

/** Validate saved work as strictly as saved plots; old v7 saves simply have no helper. */
export function validHelperJob(job: HelperJob, landSlots: readonly number[], now: number, cropIds: readonly string[]): boolean {
  const int = (v: number, max: number) => Number.isSafeInteger(v) && v >= 0 && v <= max
  if (!job || typeof job !== 'object' || typeof job.id !== 'string' || job.id.length > 80 || !HELPER_ACTIONS.some(a => a.id === job.action) || !cropIds.includes(job.crop) || !int(job.startedAt, now + 60000) || !int(job.paid, 10000) || !int(job.cursor, MAX_PLOTS) || !int(job.worked, MAX_PLOTS) || !int(job.skipped, MAX_PLOTS) || !int(job.refunded, job.paid) || !Array.isArray(job.steps) || !job.steps.length || job.steps.length > MAX_PLOTS || job.cursor > job.steps.length || job.cursor !== job.worked + job.skipped || job.paid !== 6 + job.steps.length * 2 || job.refunded !== job.skipped * 2) return false
  const seen = new Set<number>()
  let previous = HELPER_HOME, finishAt = job.startedAt
  for (const step of job.steps) {
    if (!step || !int(step.index, landSlots.length - 1) || step.slot !== landSlots[step.index] || seen.has(step.index) || typeof step.stamp !== 'string' || step.stamp.length > 150 || !step.from || step.from.x !== previous.x || step.from.z !== previous.z || step.departAt !== finishAt || step.arriveAt !== step.departAt + helperTravelMs(previous, helperStand(step.slot)) || step.finishAt !== step.arriveAt + HELPER_WORK_MS) return false
    const tools: readonly string[] = job.action === 'care' ? ['water', 'weed', 'tend'] : [job.action]
    if (!tools.includes(step.tool) || (step.crop !== undefined && (job.action !== 'plant' || !cropIds.includes(step.crop)))) return false
    seen.add(step.index); previous = helperStand(step.slot); finishAt = step.finishAt
  }
  return job.homeAt === finishAt + helperTravelMs(previous, HELPER_HOME)
}
