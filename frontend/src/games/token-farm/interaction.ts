import type { FarmTool } from './engine'

export const TOOL_NAMES: Record<FarmTool, string> = {
  plant: '播种', water: '浇水', weed: '除草', tend: '除虫', fertilize: '施肥', harvest: '收获', clear: '清理', upgrade: '升级',
}

export interface PlotInteraction {
  locked: boolean
  phase: string
  care: string | null
  wet: boolean
  fertilized?: boolean
}

/** The same action drives the plot button, pointer tool and actual cultivation. */
export function plotTool(plot: PlotInteraction, selected: FarmTool = 'plant'): FarmTool | null {
  if (plot.locked) return null
  if (plot.phase === 'ready') return 'harvest'
  if (plot.phase === 'spent' || plot.phase === 'dead') return 'clear'
  if (plot.phase === 'empty') return selected === 'upgrade' ? 'upgrade' : 'plant'
  if (plot.care === 'water' || plot.care === 'weed' || plot.care === 'tend') return plot.care
  // Fertilizer and land upgrades remain deliberate choices because they spend stock/coins.
  if (selected === 'fertilize' && !plot.fertilized) return 'fertilize'
  if (!plot.wet) return 'water'
  return null
}
