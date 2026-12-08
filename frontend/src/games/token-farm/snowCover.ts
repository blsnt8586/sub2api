import type * as THREE from 'three'

// Relative absorption, minimum slope, and retained surface detail under the snow.
const surfaces = {
  meadow: [.94, .16, .18], soil: [.92, .48, .44], timber: [.66, .42, .42],
  roof: [.96, .24, .30], canopy: [.58, .52, .64], path: [.48, .36, .38],
} as const
type Surface = keyof typeof surfaces

/** Share a single snow line across terrain, buildings and asynchronously loaded trees. */
export function createSnowCover() {
  const amount = { value: 0 }
  const attached = new WeakSet<THREE.Material>()
  function attach(material: THREE.Material, surface: Surface) {
    if (attached.has(material)) return
    attached.add(material)
    const previous = material.onBeforeCompile
    const cacheKey = material.customProgramCacheKey()
    material.customProgramCacheKey = () => `${cacheKey}:farm-snow-v3`
    material.onBeforeCompile = function (shader, renderer) {
      previous.call(this, shader, renderer)
      shader.uniforms.farmSnow = amount
      const [density, slope, detail] = surfaces[surface]
      shader.uniforms.snowDensity = { value: density }
      shader.uniforms.snowSlope = { value: slope }
      shader.uniforms.snowDetail = { value: detail }
      shader.vertexShader = `varying float snowFacing; varying vec2 snowPosition;\n${shader.vertexShader}`
        .replace('#include <project_vertex>', `#include <project_vertex>
          snowFacing = dot(normalize(transformedNormal), viewMatrix[1].xyz);
          vec4 snowLocal = vec4(transformed, 1.);
          #ifdef USE_INSTANCING
            snowLocal = instanceMatrix * snowLocal;
          #endif
          snowPosition = (modelMatrix * snowLocal).xz;`)
      shader.fragmentShader = `uniform float farmSnow, snowDensity, snowSlope, snowDetail; varying float snowFacing; varying vec2 snowPosition;
        float snowHash(vec2 p) {
          vec3 h = fract(vec3(p.xyx) * .1031);
          h += dot(h, h.yzx + 33.33);
          return fract((h.x + h.y) * h.z);
        }
        float snowNoise(vec2 p) {
          vec2 cell = floor(p), f = fract(p);
          f = f * f * (3. - 2. * f);
          return mix(mix(snowHash(cell), snowHash(cell + vec2(1,0)), f.x),
                     mix(snowHash(cell + vec2(0,1)), snowHash(cell + 1.), f.x), f.y);
        }
        ${shader.fragmentShader}`
        .replace('#include <roughnessmap_fragment>', `#include <roughnessmap_fragment>
          if (farmSnow > 0.) {
            vec2 p = vec2(dot(snowPosition, vec2(.90,.44)), dot(snowPosition, vec2(-.44,.90)));
            float drift = .56 * snowNoise(p * vec2(.19,.48)) + .30 * snowNoise(p * 1.1 + 12.) + .14 * snowNoise(p * 3.8);
            float facing = smoothstep(snowSlope, snowSlope + .42, snowFacing);
            float cover = facing * snowDensity * smoothstep(.44 - farmSnow * .31, .78 - farmSnow * .32, drift);
            float relief = dot(diffuseColor.rgb, vec3(.21,.72,.07));
            vec3 powder = mix(vec3(.60,.70,.80), vec3(.95,.98,1.), .28 + drift * .72);
            powder *= mix(1., .78 + .22 * relief, snowDetail);
            diffuseColor.rgb = mix(diffuseColor.rgb, powder, cover);
            roughnessFactor = mix(roughnessFactor, .96, cover);
          }`)
    }
    material.needsUpdate = true
  }
  return { amount, attach }
}
export type SnowCover = ReturnType<typeof createSnowCover>
