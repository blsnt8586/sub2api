export const WEATHER_DAY = 24 * 60 * 60 * 1000
const MIN_WEATHER_TIME = 30 * 60 * 1000
const MAX_WEATHER_TIME = 3 * 60 * 60 * 1000

const BASE_WEATHER = [
  { id: 'sunny', name: '晴天', icon: 'sun', rain: false, description: '阳光正好，适合打理菜地。', sky: '#d8e3d5', sunlight: 2.4, exposure: 1.12, weight: 27, rainfall: 0, wind: 0.12, fog: 0 },
  { id: 'partly-cloudy', name: '晴间多云', icon: 'sun', rain: false, description: '云朵偶尔遮住太阳，作物照常生长。', sky: '#d3e0d8', sunlight: 2.05, exposure: 1.1, weight: 19, rainfall: 0, wind: 0.2, fog: 0 },
  { id: 'cloudy', name: '多云', icon: 'cloud', rain: false, description: '云层渐厚，田里的作物照常生长。', sky: '#cbd9d3', sunlight: 1.65, exposure: 1.08, weight: 18, rainfall: 0, wind: 0.24, fog: 0 },
  { id: 'fog', name: '薄雾', icon: 'cloud', rain: false, description: '薄雾沿着田埂散开，露水留在叶片上。', sky: '#c5d5d2', sunlight: 1.48, exposure: 1.06, weight: 7, rainfall: 0, wind: 0.08, fog: 0.72 },
  { id: 'drizzle', name: '小雨', icon: 'droplet', rain: true, description: '细雨落在田里，替正在生长的作物补水。', sky: '#b9cdd0', sunlight: 1.3, exposure: 1.06, weight: 13, rainfall: 0.32, wind: 0.26, fog: 0.12 },
  { id: 'rain', name: '中雨', icon: 'droplet', rain: true, description: '雨势渐密，正在生长的作物会被浇湿。', sky: '#acbfc8', sunlight: 1.05, exposure: 1.04, weight: 9, rainfall: 0.68, wind: 0.48, fog: 0.18 },
  { id: 'thunderstorm', name: '雷阵雨', icon: 'cloud', rain: true, thunder: true, description: '雷声从山谷传来，强降雨会替作物浇水。', sky: '#899da8', sunlight: 0.82, exposure: 0.98, weight: 3, rainfall: 1, wind: 0.82, fog: 0.3 },
  { id: 'windy', name: '起风', icon: 'wind', rain: false, description: '一阵阵风掠过田地，不影响作物生长。', sky: '#cadbd7', sunlight: 1.8, exposure: 1.08, weight: 4, rainfall: 0, wind: 0.92, fog: 0 },
] as const
const WINTER_SNOW = {
  drizzle: { id: 'light-snow', name: '小雪', snowfall: .35, description: '细雪飘过田埂，融雪会为作物补水。', sky: '#cbdce2', sunlight: 1.65, exposure: 1.08, wind: .14, fog: .12 },
  rain: { id: 'snow', name: '中雪', snowfall: .65, description: '雪花落上屋瓦，田里的作物得到融雪滋润。', sky: '#bbcfda', sunlight: 1.4, exposure: 1.06, wind: .30, fog: .24 },
  thunderstorm: { id: 'heavy-snow', name: '大雪', snowfall: 1, description: '大片雪花随风飘落，屋顶和树梢披上白雪。', sky: '#adbfce', sunlight: 1.2, exposure: 1.04, wind: .55, fog: .38 },
} as const
const snowProfiles = Object.values(WINTER_SNOW).map(snow => ({ ...snow, rain: false, rainfall: 0 } as const))
export const FARM_WEATHER = [...BASE_WEATHER, ...snowProfiles] as const
export type WeatherId = typeof FARM_WEATHER[number]['id']
export type FarmWeather = typeof FARM_WEATHER[number]
export function snowfall(weather: FarmWeather): number {
  return 'snowfall' in weather ? weather.snowfall : 0
}
export function watersCrops(weather: FarmWeather) { return weather.rain || snowfall(weather) > 0 }
export interface WeatherWindow { start: number; end: number; weather: FarmWeather }

function hash(value: string): number {
  let state = 0x811c9dc5
  for (let i = 0; i < value.length; i++) state = Math.imul(state ^ value.charCodeAt(i), 0x01000193)
  state ^= state >>> 16; state = Math.imul(state, 0x7feb352d); state ^= state >>> 15
  state = Math.imul(state, 0x846ca68b); return (state ^ (state >>> 16)) >>> 0
}

function random(seed: number) {
  let state = seed >>> 0
  return () => {
    state += 0x6d2b79f5
    let value = state
    value = Math.imul(value ^ (value >>> 15), value | 1)
    value ^= value + Math.imul(value ^ (value >>> 7), value | 61)
    return ((value ^ (value >>> 14)) >>> 0) / 4294967296
  }
}

function dailyWindows(seed: string, origin: number, day: number): WeatherWindow[] {
  const start = origin + day * WEATHER_DAY
  const next = random(hash(`${seed}:${day}`)), windows: WeatherWindow[] = []
  const windowCount = 12 + Math.floor(next() * 5)
  let cursor = start, remaining = WEATHER_DAY, previous: FarmWeather | undefined
  for (let slot = 0; slot < windowCount; slot++) {
    const slotsLeft = windowCount - slot
    const lower = Math.max(MIN_WEATHER_TIME, remaining - MAX_WEATHER_TIME * (slotsLeft - 1))
    const upper = Math.min(MAX_WEATHER_TIME, remaining - MIN_WEATHER_TIME * (slotsLeft - 1))
    const duration = slot === windowCount - 1
      ? remaining
      : Math.round((lower + next() * (upper - lower)) / 60000) * 60000
    remaining -= duration

    const totalWeight = BASE_WEATHER.reduce((sum, item) => sum + (item.id === previous?.id ? 0 : item.weight), 0)
    let roll = next() * totalWeight
    const weather = BASE_WEATHER.find(item => {
      const weight = item.id === previous?.id ? 0 : item.weight
      roll -= weight
      return roll < 0
    }) ?? BASE_WEATHER[0]!
    windows.push({ start: cursor, end: cursor + duration, weather })
    cursor += duration; previous = weather
  }
  return windows
}

/** Per-farm forecast, reproducible from its saved id and creation time on every device. */
export function weatherWindowAt(now: number, farmId = 'default-farm', origin = 0): WeatherWindow {
  const safeOrigin = Number.isFinite(origin) ? origin : 0
  const day = Math.floor((now - safeOrigin) / WEATHER_DAY)
  const window = dailyWindows(farmId, safeOrigin, day).find(window => now >= window.start && now < window.end)!
  if (!window.weather.rain) return window
  // Preserve the underlying precipitation schedule (including offline crop care).
  // Clip just the wet window at winter entry/exit so forecast and HUD agree to the millisecond.
  const { index, start, end } = seasonAt(now, farmId, safeOrigin)
  if (index % 4 === 3) {
    const id = WINTER_SNOW[window.weather.id].id
    return { start: Math.max(window.start, start), end: Math.min(window.end, end), weather: snowProfiles.find(snow => snow.id === id)! }
  }
  if (index % 4 === 2) return { ...window, end: Math.min(window.end, end) }
  if (index > 0 && index % 4 === 0) return { ...window, start: Math.max(window.start, start) }
  return window
}

export function weatherAt(now: number, farmId = 'default-farm', origin = 0): FarmWeather {
  return weatherWindowAt(now, farmId, origin).weather
}

/** Forecast variable-duration weather windows over the next day. */
export function weatherForecast(now: number, farmId = 'default-farm', origin = 0, horizon = WEATHER_DAY): WeatherWindow[] {
  const forecast: WeatherWindow[] = []
  const until = now + horizon
  let cursor = now
  while (cursor < until && forecast.length < 50) {
    const window = weatherWindowAt(cursor, farmId, origin)
    forecast.push(window)
    cursor = window.end
  }
  return forecast
}

/** Half-open range: rain starting exactly when a crop matures cannot water it. */
export function firstRainBetween(from: number, until: number, farmId = 'default-farm', origin = 0): number | null {
  if (!Number.isFinite(from) || !Number.isFinite(until) || until <= from) return null
  let cursor = from
  while (cursor < until) {
    const window = weatherWindowAt(cursor, farmId, origin)
    if (watersCrops(window.weather)) return cursor
    cursor = window.end
  }
  return null
}

export const FARM_DAY_MINUTES = 50
const GAME_DAY = FARM_DAY_MINUTES * 60_000
const HOUR = 3_600_000
const MEAN_SEASON = 51 * HOUR
const SEASONS = [
  { id: 'spring', name: '春季', meadow: '#efffd6', foliage: '#9abb64', tint: .52 },
  { id: 'summer', name: '夏季', meadow: '#e1f2dc', foliage: '#668840', tint: .16 },
  { id: 'autumn', name: '秋季', meadow: '#ffe1ac', foliage: '#d49649', tint: .86 },
  { id: 'winter', name: '冬季', meadow: '#d4d7c6', foliage: '#a59d85', tint: .76 },
] as const

// Spring boundaries are 204h apart on average. Offsetting each by at most 18h
// guarantees 168–240h between springs, including for old saves after long absences.
function seasonBoundary(farmId: string, index: number) {
  if (index === 0) return 0
  const spreadHours = index % 4 === 0 ? 18 : 8
  const offsetHours = hash(`${farmId}:season:${index}`) % (2 * spreadHours + 1) - spreadHours
  return index * MEAN_SEASON + offsetHours * HOUR
}

function seasonAt(at: number, farmId: string, origin: number) {
  const age = Math.max(0, at - origin)
  let index = Math.floor(age / MEAN_SEASON)
  if (age < seasonBoundary(farmId, index)) index--
  else if (age >= seasonBoundary(farmId, index + 1)) index++
  return { index, start: origin + seasonBoundary(farmId, index), end: origin + seasonBoundary(farmId, index + 1) }
}

export function farmCalendar(at: number, farmId: string, origin: number) {
  const age = Math.max(0, at - origin)
  const { index, start, end } = seasonAt(at, farmId, origin)
  const seasonIndex = index % 4
  const yearProgress = (seasonIndex + (origin + age - start) / (end - start)) / 4

  // Start in daylight. The offset is in whole farm minutes so every clock agrees at midnight.
  const openingMinute = 7 * 60 + hash(`${farmId}:morning`) % 181
  const minuteCount = Math.floor(age * 1440 / GAME_DAY) + openingMinute
  const minuteOfDay = minuteCount % 1440
  const clock = [Math.floor(minuteOfDay / 60), minuteOfDay % 60].map(n => String(n).padStart(2, '0')).join(':')
  const angle = minuteOfDay / 1440 * Math.PI * 2
  const altitude = -Math.cos(angle) + .24 * Math.sin((yearProgress - .125) * Math.PI * 2)
  const t = Math.max(0, Math.min(1, (altitude + .18) / .48))
  const daylight = t * t * (3 - 2 * t)
  const light = { daylight, east: Math.sin(angle), twilight: 4 * daylight * (1 - daylight) }
  const phase = daylight < .1 ? '夜间' : daylight > .9 ? '白天' : minuteOfDay < 720 ? '清晨' : '黄昏'
  return {
    season: SEASONS[seasonIndex]!, nextSeason: SEASONS[(seasonIndex + 1) % 4]!, seasonEndsAt: end,
    day: 1 + Math.floor(minuteCount / 1440), clock, phase, light,
  }
}
export type FarmCalendar = ReturnType<typeof farmCalendar>

export function weatherAppearance(weather: FarmWeather, daylight: number) {
  const dark = daylight < .35
  if (dark && (weather.id === 'sunny' || weather.id === 'partly-cloudy')) {
    return { name: weather.id === 'sunny' ? '晴夜' : '夜间多云', art: weather.id === 'sunny' ? 'clear-night' : 'cloudy', description: '夜色渐深，田里的作物照常生长。' }
  }
  return { name: weather.name, art: snowfall(weather) ? 'snow' : weather.id, description: weather.description }
}
