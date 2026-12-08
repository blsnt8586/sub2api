import { describe, expect, it, vi } from 'vitest'
import * as THREE from 'three'
import { careNeeded, createFarm, harvest, plant, plotPhase, restoreFarm, settle, water, type Farm } from '../engine'
import { createFarmWeatherScene } from '../farmWeatherScene'
import { FARM_WEATHER, WEATHER_DAY, farmCalendar, snowfall, FARM_DAY_MINUTES, weatherAppearance, firstRainBetween, weatherAt, weatherForecast, weatherWindowAt } from '../weather'

const START = 1794400000000
const FARM_ID = 'weather-test-farm'
function rainStart(after: number, farmId = FARM_ID, origin = START) {
  let cursor = after
  for (let i = 0; i < 100; i++) {
    const window = weatherWindowAt(cursor, farmId, origin)
    if (window.weather.rain && window.start >= after) return window.start
    cursor = window.end
  }
  throw new Error('Expected rain in a 100-window forecast')
}
function farmAt(now: number): Farm { const farm = createFarm(now); farm.id = FARM_ID; return farm }

describe('personal deterministic farm weather', () => {
  it('cycles through all four seasons in 7–10 real days with stable, varied boundaries', () => {
    const durations = new Set<number>(), springLengths = new Set<number>()
    for (const id of [FARM_ID, 'other-farm', 'third-farm']) {
      let cursor = START
      for (let year = 0; year < 64; year++) {
        const spring = cursor
        for (const season of ['spring', 'summer', 'autumn', 'winter']) {
          const current = farmCalendar(cursor, id, START)
          expect(current.season.id).toBe(season)
          expect(farmCalendar(current.seasonEndsAt - 1, id, START).season).toEqual(current.season)
          expect(farmCalendar(current.seasonEndsAt, id, START).season).toEqual(current.nextSeason)
          if (season === 'spring') springLengths.add(current.seasonEndsAt - cursor)
          cursor = current.seasonEndsAt
        }
        expect((cursor - spring) / WEATHER_DAY).toBeGreaterThanOrEqual(7)
        expect((cursor - spring) / WEATHER_DAY).toBeLessThanOrEqual(10)
        durations.add(cursor - spring)
      }
    }
    expect(durations.size).toBeGreaterThan(2)
    expect(springLengths.size).toBeGreaterThan(2)
    const later = START + 975 * WEATHER_DAY, farm = farmAt(START)
    const restored = restoreFarm(JSON.stringify(farm), later)!
    expect(farmCalendar(later, restored.id, restored.createdAt)).toEqual(farmCalendar(later, farm.id, START))
    expect(farmCalendar(START, 'other-farm', START)).not.toEqual(farmCalendar(START, farm.id, START))
  })
  it('starts in spring in the morning and advances the farm day, lights and sky art together', () => {
    const dayMs = FARM_DAY_MINUTES * 60_000
    const read = (offset: number) => farmCalendar(START + offset, FARM_ID, START)
    const opening = read(0), [hour, minute] = opening.clock.split(':').map(Number)
    expect(opening.day).toBe(1)
    expect(hour).toBeGreaterThanOrEqual(7); expect(hour).toBeLessThanOrEqual(10)
    expect(read(-1)).toEqual(opening)
    expect(read(dayMs)).toMatchObject({ day: 2, clock: opening.clock })
    const midnight = Math.ceil((1440 - hour! * 60 - minute!) * dayMs / 1440)
    expect(read(midnight - 1)).toMatchObject({ day: 1, clock: '23:59' })
    expect(read(midnight)).toMatchObject({ day: 2, clock: '00:00', phase: '夜间' })
    expect(read(midnight + dayMs / 2)).toMatchObject({ clock: '12:00', phase: '白天' })
    expect(weatherAppearance(FARM_WEATHER[0], read(midnight).light.daylight).art).toBe('clear-night')
    expect(weatherAppearance(FARM_WEATHER[0], read(midnight + dayMs / 2).light.daylight).art).toBe('sunny')
  })
  it('uses per-farm reproducible weather with varied half-hour to three-hour windows', () => {
    const forecast = weatherForecast(START + 1000, FARM_ID, START)
    expect(forecast.length).toBeGreaterThanOrEqual(5)
    expect(forecast.length).toBeLessThanOrEqual(17)
    expect(weatherForecast(START + 1000, FARM_ID, START)).toEqual(forecast)
    expect(weatherForecast(START + 1000, 'other-farm', START)).not.toEqual(forecast)
    expect(new Set(FARM_WEATHER.map(item => item.id))).toEqual(new Set(['sunny', 'partly-cloudy', 'cloudy', 'fog', 'drizzle', 'rain', 'thunderstorm', 'windy', 'light-snow', 'snow', 'heavy-snow']))
    expect(forecast.map(item => item.weather.id)).toEqual(forecast.map(item => weatherAt(item.start, FARM_ID, START).id))
    const durations = forecast.map(item => item.end - item.start)
    expect(durations.every(duration => duration >= .5 * 3600000 && duration <= 3 * 3600000)).toBe(true)
    expect(new Set(durations).size).toBeGreaterThan(1)
    expect(forecast[forecast.length - 1]!.end).toBeGreaterThanOrEqual(START + WEATHER_DAY)
  })
  it('covers day boundaries and different farm ages without gaps or synchronized updates', () => {
    const counts = new Set<number>(), ids = new Set<string>(), changeTimes = new Set<number>()
    for (const farmId of [FARM_ID, 'other-farm', 'third-farm']) {
      for (let day = -1; day < 30; day++) {
        const from = START + day * WEATHER_DAY
        const forecast = weatherForecast(from, farmId, START)
        counts.add(forecast.length)
        expect(forecast[0]!.start).toBe(from)
        expect(forecast.at(-1)!.end).toBe(from + WEATHER_DAY)
        for (const [i, window] of forecast.entries()) {
          ids.add(window.weather.id); changeTimes.add(window.end % WEATHER_DAY)
          // Winter entry/exit may split one existing precipitation window in two.
          if (window.end - window.start < .5 * 3600000) {
            const boundary = [window.start, window.end].some(at => farmCalendar(at - 1, farmId, START).season.id !== farmCalendar(at, farmId, START).season.id)
            expect(boundary).toBe(true)
          }
          expect(window.end).toBeGreaterThan(window.start)
          expect(window.end - window.start).toBeLessThanOrEqual(3 * 3600000)
          expect(weatherWindowAt(window.end - 1, farmId, START)).toEqual(window)
          expect(weatherWindowAt(window.end, farmId, START).start).toBe(window.end)
          if (i > 0) expect(forecast[i - 1]!.end).toBe(window.start)
        }
      }
    }
    expect(counts.size).toBeGreaterThan(1)
    expect(changeTimes.size).toBeGreaterThan(30)
    expect(ids.size).toBe(FARM_WEATHER.length)
    const origin = START - 999 * WEATHER_DAY - 35127
    const forecast = weatherForecast(START, FARM_ID, origin)
    expect(forecast[0]!.start).toBeLessThanOrEqual(START)
    expect(forecast.at(-1)!.end).toBeGreaterThanOrEqual(START + WEATHER_DAY)
    const farm = farmAt(origin), restored = restoreFarm(JSON.stringify(farm), START)!
    expect(restored).not.toBeNull()
    expect(weatherForecast(START, restored.id, restored.createdAt)).toEqual(forecast)
  })
  it('forecasts snow only in winter and waters crops on arrival and across an offline snowfall', () => {
    let winter = START
    for (let i = 0; i < 3; i++) winter = farmCalendar(winter, FARM_ID, START).seasonEndsAt
    const end = farmCalendar(winter, FARM_ID, START).seasonEndsAt
    const forecast = weatherForecast(winter, FARM_ID, START, end - winter)
    expect(forecast.every(({ weather }) => !weather.rain)).toBe(true)
    const snow = forecast.find(({ weather }) => snowfall(weather) > 0)!
    expect(weatherAppearance(snow.weather, 1).art).toBe('snow')
    expect(weatherAt(snow.start, FARM_ID, START)).toEqual(snow.weather)
    expect(weatherForecast(end, FARM_ID, START).every(({ weather }) => snowfall(weather) === 0)).toBe(true)
    const farm = farmAt(START)
    expect(plant(farm, 0, 'carrot', snow.start - 1)).toBeNull()
    expect(plant(farm, 1, 'carrot', snow.start)).toBeNull()
    settle(farm, snow.start + 1)
    for (const plot of farm.plots.slice(0, 2)) expect(plot).toMatchObject({ watered: true, rainWatered: true })
  })
  it('excludes rain at the maturity boundary and follows the correct farm', () => {
    const rain = rainStart(START + 3600000)
    expect(weatherAt(rain - 1, FARM_ID, START).rain).toBe(false)
    expect(firstRainBetween(rain - 1, rain, FARM_ID, START)).toBeNull()
    expect(firstRainBetween(rain, rain + 1, FARM_ID, START)).toBe(rain)
    expect(firstRainBetween(rain, rain, FARM_ID, START)).toBeNull()
    for (const farmId of [FARM_ID, 'other-farm']) {
      const start = START + 12345, until = start + WEATHER_DAY
      const first = weatherForecast(start, farmId, START).find(item => item.weather.rain)
      expect(firstRainBetween(start, until, farmId, START)).toBe(first ? Math.max(start, first.start) : null)
    }
  })
  it('rainwaters planted crops offline using that farm’s deterministic forecast', () => {
    const start = rainStart(START + 3600000), farm = farmAt(START); farm.xp = 1200; farm.seeds.watermelon = 2
    expect(plant(farm, 0, 'watermelon', start - 3600000)).toBeNull()
    const xp = farm.xp, coins = farm.coins
    expect(firstRainBetween(farm.plots[0]!.plantedAt, start + 1, farm.id, farm.createdAt)).toBe(start)
    settle(farm, start + 1)
    expect(farm.plots[0]).toMatchObject({ watered: true, rainWatered: true, residue: 'none' })
    expect(careNeeded(farm.plots[0]!, start + 1, 0)).not.toBe('water')
    expect(water(farm, 0, start + 2)).toContain('湿润')
    expect(farm.xp).toBe(xp); expect(farm.coins).toBe(coins)
    expect(restoreFarm(JSON.stringify(farm), start + 2)!.plots[0]!.rainWatered).toBe(true)
  })
  it('does not water crops that mature before rain begins', () => {
    const rain = rainStart(START + 3600000), farm = farmAt(START)
    expect(plant(farm, 0, 'carrot', rain - 13 * 60 * 1000)).toBeNull()
    settle(farm, rain + 1)
    expect(plotPhase(farm.plots[0]!, rain + 1, 0)).toBe('ready')
    expect(farm.plots[0]!.rainWatered).toBe(false); expect(farm.plots[0]!.watered).toBe(false)
  })
  it('applies rain to each active season and migrates saves without weather fields', () => {
    const first = rainStart(START + 3600000), farm = farmAt(START); farm.xp = 450; farm.seeds.tomato = 1
    expect(plant(farm, 0, 'tomato', first - 1200000)).toBeNull()
    settle(farm, first + 1); expect(farm.plots[0]!.rainWatered).toBe(true)
    const mature = farm.plots[0]!.readyAt; settle(farm, mature)
    expect('error' in harvest(farm, 0, mature)).toBe(false)
    expect(farm.plots[0]!.season).toBe(2); expect(farm.plots[0]!.rainWatered).toBe(true)
    const old: Farm = JSON.parse(JSON.stringify(farm)); delete (old as Partial<Farm>).weatherSince
    for (const plot of old.plots) delete (plot as Partial<typeof plot>).rainWatered
    const restored = restoreFarm(JSON.stringify(old), mature + 2)!
    expect(restored.weatherSince).toBe(mature + 2); expect(restored.plots[0]!.rainWatered).toBe(false)
  })
  it('shows bounded rain, ground splashes, wind and a reduced-motion-safe lightning flash', () => {
    const clock = vi.spyOn(performance, 'now').mockReturnValue(0)
    const scene = new THREE.Group(), weather = createFarmWeatherScene(scene), bounds = { minX: -5, maxX: 5, minZ: -5, maxZ: 5 }
    weather.setWeather('drizzle', bounds); weather.update(12, false)
    expect(weather.root.userData.weather).toBe('drizzle'); expect(weather.root.visible).toBe(true)
    const drizzleVertices = weather.root.geometry.drawRange.count
    const splashes = scene.getObjectByName('farm-weather-splashes')!, wind = scene.getObjectByName('farm-weather-wind')!, lightning = scene.getObjectByName('farm-weather-lightning') as THREE.PointLight
    expect(drizzleVertices).toBeGreaterThan(0); expect(splashes.visible).toBe(true)
    weather.setWeather('rain', bounds); clock.mockReturnValue(36000); weather.update(12, false)
    expect(weather.root.geometry.drawRange.count).toBeGreaterThan(drizzleVertices)
    expect(weather.root.geometry.drawRange.count).toBeLessThanOrEqual(weather.root.geometry.getAttribute('position').count)
    expect((weather.root.material as THREE.ShaderMaterial).depthTest).toBe(true)
    expect(weather.update(12, false)).toBeGreaterThan(0)
    weather.setWeather('windy', bounds); clock.mockReturnValue(72000); weather.update(14, false); expect(wind.visible).toBe(true)
    weather.setWeather('thunderstorm', bounds, true); weather.update(0, false); expect(lightning.intensity).toBeGreaterThan(0); expect(wind.visible).toBe(false)
    weather.update(0, true); expect(weather.root.visible).toBe(false); expect(splashes.visible).toBe(false); expect(wind.visible).toBe(false); expect(lightning.intensity).toBe(0)
    weather.setWeather('heavy-snow', bounds, true); weather.update(5, false)
    const flakes = scene.getObjectByName('farm-weather-snow') as THREE.Points
    expect(flakes.visible).toBe(true); expect(flakes.geometry.drawRange.count).toBe(480)
    expect(weather.root.visible).toBe(false); expect(splashes.visible).toBe(false); expect(lightning.intensity).toBe(0)
    weather.update(6, true); expect(flakes.visible).toBe(false)
    weather.setWeather('sunny', bounds); clock.mockReturnValue(108000); weather.update(14, false); expect(weather.root.visible).toBe(false)
    clock.mockRestore(); weather.dispose(); expect(scene.children).toHaveLength(0)
  })
})
