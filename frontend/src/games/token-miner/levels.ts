export const SHAFT_COUNT = 100
export const SHAFTS_PER_CHAPTER = 10

export type MineLayout =
  | 'scattered'
  | 'veins'
  | 'deep'
  | 'walls'
  | 'crystals'
  | 'gauntlet'
  | 'vault'

export type MineBiome = 'emerald' | 'ember' | 'core'

export interface Shaft {
  target: number
  seconds: number
  swingSpeed: number
  chapter: number
  biome: MineBiome
  boss: boolean
  valueRatio: number
  layout: MineLayout
  gems: number
}

const baseLayouts: MineLayout[] = ['scattered', 'veins', 'deep', 'walls', 'crystals']
const deepLayouts: MineLayout[] = [
  'scattered',
  'veins',
  'deep',
  'walls',
  'crystals',
  'gauntlet',
  'vault',
]

/** Smoothly escalating 100-shaft progression across three cavern biomes and seven organic layouts. */
export const LEVELS: Shaft[] = Array.from({ length: SHAFT_COUNT }, (_, level) => {
  const chapter = Math.floor(level / SHAFTS_PER_CHAPTER)
  const step = level % SHAFTS_PER_CHAPTER
  const boss = step === SHAFTS_PER_CHAPTER - 1
  const biome: MineBiome = chapter < 3 ? 'emerald' : chapter < 6 ? 'ember' : 'core'
  const pool = level < 20 ? baseLayouts : deepLayouts
  const layout = pool[(step + chapter * 2) % pool.length]!

  const target =
    level === 0
      ? 650
      : Math.round((750 + level * 46 + chapter * 110 + (boss ? 260 : 0)) / 10) * 10

  const seconds =
    level === 0
      ? 60
      : Math.max(56, 66 - Math.floor(chapter * 1.1)) + (boss ? 8 : 0)

  const swingSpeed = Math.min(
    1.7,
    Number((0.96 + chapter * 0.055 + step * 0.025).toFixed(3)),
  )

  const gems =
    level === 0
      ? 0
      : boss
        ? 3
        : step === 2 || step === 5 || step === 8
          ? 2
          : 0

  const valueRatio = Math.max(1.32, Number((1.65 - level * 0.003).toFixed(3)))

  return {
    target,
    seconds,
    swingSpeed,
    chapter,
    biome,
    boss,
    valueRatio,
    layout,
    gems,
  }
})

export const earnsUpgrade = (level: number) =>
  level < SHAFT_COUNT - 1 && (level + 1) % SHAFTS_PER_CHAPTER === 0
