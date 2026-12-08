import * as THREE from 'three'
import { POND_CENTER } from './worldLayout'
import { FARM_WEATHER, snowfall, type FarmWeather, type WeatherId } from './weather'

/** Bounded shader effects keep weather inexpensive even on large farms. */
export function createFarmWeatherScene(parent: THREE.Object3D) {
  const bounds = new THREE.Vector4(-16, 16, -13, 15)
  const lineCount = 520
  // Each pair shares a seed. A new landing point is chosen on each descent.
  const linePositions = new Float32Array(lineCount * 6)
  const lineEnds = new Float32Array(lineCount * 2)
  for (let i = 0; i < lineCount; i++) {
    for (let end = 0; end < 2; end++) {
      linePositions.set([i + .5, (i * .61803399) % 1, (i * .75487767) % 1], i * 6 + end * 3)
      lineEnds[i * 2 + end] = end
    }
  }
  const rainGeometry = new THREE.BufferGeometry()
  rainGeometry.setAttribute('position', new THREE.BufferAttribute(linePositions, 3))
  rainGeometry.setAttribute('end', new THREE.BufferAttribute(lineEnds, 1))
  const rainMaterial = new THREE.ShaderMaterial({
    transparent: true, depthWrite: false,
    uniforms: { time: { value: 0 }, bounds: { value: bounds }, amount: { value: 0 }, wind: { value: 0 } },
    vertexShader: `
      attribute float end;
      uniform float time, amount, wind;
      uniform vec4 bounds;
      varying float opacity;
      float hash(vec2 seed) { return fract(sin(dot(seed, vec2(12.9898, 78.233))) * 43758.5453); }
      void main() {
        float age = time * (.95 + .42 * position.z) + position.y;
        vec2 seed = vec2(position.x, floor(age));
        vec2 landing = mix(bounds.xz + .55, bounds.yw - .55, vec2(hash(seed), hash(seed + 17.3)));
        float height = (1. - fract(age)) * (3.8 + 1.6 * position.z);
        float trail = (.10 + .27 * amount) * (.6 + .8 * position.y);
        float y = height + end * trail;
        vec2 gust = vec2(.04 + wind * (.24 + .08 * sin(time * .7 + landing.y * .12)), .04);
        vec3 p = vec3(landing.x - gust.x * y, .21 + y, landing.y - gust.y * y);
        // Fade at the island silhouette for every orthographic camera angle.
        vec3 towardsCamera = vec3(viewMatrix[0][2], viewMatrix[1][2], viewMatrix[2][2]);
        vec2 ground = p.xz - y * towardsCamera.xz / max(.1, towardsCamera.y);
        vec2 margin = min(ground - bounds.xz, bounds.yw - ground);
        float edge = smoothstep(.2, 1.3, min(margin.x, margin.y));
        opacity = edge * (1. - .94 * end) * (.16 + .34 * amount) * (.5 + .5 * position.z);
        gl_Position = projectionMatrix * modelViewMatrix * vec4(p, 1.);
      }`,
    fragmentShader: `varying float opacity;
      void main() { gl_FragColor = vec4(.72, .80, .83, opacity); }`,
  })
  const rain = new THREE.LineSegments(rainGeometry, rainMaterial)
  rain.name = 'farm-weather-rain'; rain.frustumCulled = false; rain.visible = false; parent.add(rain)

  const flakeCount = 480
  const seeds = Float32Array.from({ length: flakeCount * 3 }, (_, i) => {
    const flake = Math.floor(i / 3) + .5
    return (flake * [.75487767, .61803399, .56984029][i % 3]!) % 1
  })
  const snowGeometry = new THREE.BufferGeometry()
  snowGeometry.setAttribute('position', new THREE.BufferAttribute(seeds, 3))
  const snowMaterial = new THREE.ShaderMaterial({
    transparent: true, depthWrite: false,
    uniforms: { time: { value: 0 }, bounds: { value: bounds }, amount: { value: 0 } },
    vertexShader: `uniform float time, amount; uniform vec4 bounds; varying float opacity;
      void main() {
        float phase = fract(position.y + time * (.08 + .06 * position.z));
        float y = (1. - phase) * 6.;
        vec2 land = mix(bounds.xz + .5, bounds.yw - .5, position.xz);
        land += vec2(sin(time * .8 + position.x * 42.) * .24 + phase * amount, cos(time * .54 + position.z * 31.) * .17);
        gl_Position = projectionMatrix * modelViewMatrix * vec4(land.x, .22 + y, land.y, 1.);
        gl_PointSize = 2. + 3.2 * position.z;
        opacity = smoothstep(0., .12, phase) * (1. - smoothstep(.86, 1., phase)) * (.55 + .4 * position.z);
      }`,
    fragmentShader: `varying float opacity;
      void main() {
        float radius = length(gl_PointCoord - .5);
        gl_FragColor = vec4(.90,.96,1., opacity * (1. - smoothstep(.18,.5,radius)));
      }`,
  })
  const snow = new THREE.Points(snowGeometry, snowMaterial)
  snow.name = 'farm-weather-snow'; snow.frustumCulled = false; snow.visible = false; parent.add(snow)

  // Surface waves stay attached to the pond's water plane.
  const splashCount = 22
  const splashGeometry = new THREE.RingGeometry(.82, 1, 24).rotateX(-Math.PI / 2)
  splashGeometry.setAttribute('phase', new THREE.InstancedBufferAttribute(
    Float32Array.from({ length: splashCount }, (_, i) => (i * .61803399) % 1), 1,
  ))
  const splashMaterial = new THREE.ShaderMaterial({
    transparent: true, depthWrite: false,
    uniforms: { time: { value: 0 }, amount: { value: 0 } },
    vertexShader: `attribute float phase; uniform float time, amount; varying float opacity;
      void main() {
        float age = fract(time * (.67 + .18 * fract(phase * 17.)) + phase);
        float radius = .018 + age * .14;
        opacity = (1. - smoothstep(.12, 1., age)) * amount * .48;
        gl_Position = projectionMatrix * modelViewMatrix * instanceMatrix * vec4(position * radius, 1.);
      }`,
    fragmentShader: `varying float opacity; void main() { gl_FragColor = vec4(.73, .82, .81, opacity); }`,
  })
  const splashes = new THREE.InstancedMesh(splashGeometry, splashMaterial, splashCount)
  for (let i = 0; i < splashCount; i++) {
    const angle = i * 2.39996, radius = Math.sqrt((i + .5) / splashCount)
    splashes.setMatrixAt(i, new THREE.Matrix4().makeTranslation(
      POND_CENTER.x + Math.cos(angle) * radius * 1.1, .357, POND_CENTER.z + Math.sin(angle) * radius * 1.6,
    ))
  }
  splashes.name = 'farm-weather-splashes'; splashes.frustumCulled = false; splashes.visible = false; parent.add(splashes)

  const windCount = 120, windPositions = new Float32Array(windCount * 6), windEnds = new Float32Array(windCount * 2)
  for (let i = 0; i < windCount; i++) for (let end = 0; end < 2; end++) {
    const at = i * 6 + end * 3
    windPositions[at] = (i * .754877666) % 1; windPositions[at + 1] = (i * .618033989) % 1; windPositions[at + 2] = (i * .569840291) % 1
    windEnds[i * 2 + end] = end
  }
  const windGeometry = new THREE.BufferGeometry()
  windGeometry.setAttribute('position', new THREE.BufferAttribute(windPositions, 3)); windGeometry.setAttribute('end', new THREE.BufferAttribute(windEnds, 1))
  const windMaterial = new THREE.ShaderMaterial({
    transparent: true, depthWrite: false,
    uniforms: { time: { value: 0 }, bounds: { value: bounds }, strength: { value: 0 } },
    vertexShader: `attribute float end;uniform float time;uniform vec4 bounds;uniform float strength;
      void main(){float drift=fract(position.x+time*(.04+strength*.08));vec3 p=vec3(mix(bounds.x,bounds.y,drift)+end*(.35+strength*.6),1.2+position.y*4.,mix(bounds.z,bounds.w,position.z));gl_Position=projectionMatrix*modelViewMatrix*vec4(p,1.);}`,
    fragmentShader: 'uniform float strength;void main(){gl_FragColor=vec4(.9,.95,.87,.18+strength*.2);}',
  })
  const wind = new THREE.LineSegments(windGeometry, windMaterial)
  wind.name = 'farm-weather-wind'; wind.frustumCulled = false; wind.visible = false; parent.add(wind)

  const lightning = new THREE.PointLight('#e6f1ff', 0, 65, 1.65)
  lightning.name = 'farm-weather-lightning'; lightning.position.set(0, 20, 0); parent.add(lightning)
  let profile: FarmWeather = FARM_WEATHER[0]!
  // Start at the current forecast on entry. Later changes cross-fade in wall-clock time,
  // independent of frame rate and of the simulation that settles crop care.
  let seen = false, started = 0, rainFrom = 0, windFrom = 0, snowFrom = 0, flakes = 0
  let rainfall: number = profile.rainfall, breeze: number = profile.wind
  function interpolate(now: number) {
    const t = Math.min(1, Math.max(0, (now - started) / 36000))
    const fade = t * t * (3 - 2 * t)
    flakes = snowFrom + (snowfall(profile) - snowFrom) * fade
    rainfall = rainFrom + (profile.rainfall - rainFrom) * fade
    breeze = windFrom + (profile.wind - windFrom) * fade
  }
  return {
    root: rain,
    splashRoot: splashes,
    setWeather(id: WeatherId, area: { minX: number; maxX: number; minZ: number; maxZ: number; centerX?: number; centerZ?: number }, immediate = false) {
      if (!seen || immediate || profile.id !== id) {
        const at = performance.now()
        interpolate(at)
        profile = FARM_WEATHER.find(item => item.id === id)!
        rainFrom = seen && !immediate ? rainfall : profile.rainfall
        snowFrom = seen && !immediate ? flakes : snowfall(profile)
        windFrom = seen && !immediate ? breeze : profile.wind
        started = at; seen = true
      }
      rain.userData.weather = id; rain.userData.wind = profile.wind
      bounds.set(area.minX, area.maxX, area.minZ, area.maxZ)
      lightning.position.set(area.centerX ?? (area.minX + area.maxX) / 2, 20, area.centerZ ?? (area.minZ + area.maxZ) / 2)
    },
    update(elapsed: number, reduced: boolean) {
      interpolate(performance.now())
      const count = Math.round(flakeCount * flakes)
      snow.visible = count > 0 && !reduced
      snowGeometry.setDrawRange(0, count)
      snowMaterial.uniforms.time!.value = elapsed
      snowMaterial.uniforms.amount!.value = flakes
      const drops = Math.round(lineCount * rainfall)
      rain.visible = drops > 0 && !reduced
      splashes.visible = rain.visible
      wind.visible = breeze > .65 && rainfall < .05 && !reduced
      rainMaterial.uniforms.amount!.value = rainfall
      rainMaterial.uniforms.wind!.value = breeze
      splashes.count = Math.ceil(splashCount * rainfall)
      splashMaterial.uniforms.amount!.value = rainfall
      windMaterial.uniforms.strength!.value = breeze
      rainGeometry.setDrawRange(0, drops * 2)
      rainMaterial.uniforms.time!.value = elapsed; splashMaterial.uniforms.time!.value = elapsed; windMaterial.uniforms.time!.value = elapsed
      const phase = elapsed % 21.7
      const firstFlash = phase < .11 ? 1 - phase / .11 : 0
      const secondFlash = phase > .28 && phase < .36 ? 1 - (phase - .28) / .08 : 0
      lightning.intensity = profile.id === 'thunderstorm' && rainfall > .8 && !reduced ? Math.max(firstFlash * 5.2, secondFlash * 2.8) : 0
      return rainfall
    },
    dispose() {
      for (const object of [rain, snow, splashes, wind, lightning]) object.removeFromParent()
      snowGeometry.dispose(); snowMaterial.dispose()
      rainGeometry.dispose(); rainMaterial.dispose(); splashes.dispose(); splashGeometry.dispose(); splashMaterial.dispose(); windGeometry.dispose(); windMaterial.dispose()
    },
  }
}
