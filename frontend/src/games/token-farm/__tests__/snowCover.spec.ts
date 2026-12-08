import { describe, expect, it } from 'vitest'
import * as THREE from 'three'
import { createSnowCover } from '../snowCover'

describe('winter surface snow', () => {
  it('preserves Three.js vertex projection while adding surface coverage', () => {
    const material = new THREE.MeshStandardMaterial()
    const cover = createSnowCover()
    cover.attach(material, 'soil')
    const shader = {
      uniforms: {},
      vertexShader: '#include <project_vertex>',
      fragmentShader: '#include <roughnessmap_fragment>',
    } as Parameters<THREE.Material['onBeforeCompile']>[0]

    material.onBeforeCompile(shader, {} as THREE.WebGLRenderer)

    expect(shader.vertexShader).toContain('#include <project_vertex>')
    expect(shader.vertexShader).toContain('snowPosition = (modelMatrix * snowLocal).xz')
    expect(shader.fragmentShader).toContain('#include <roughnessmap_fragment>')
    expect(shader.fragmentShader).toContain('diffuseColor.rgb = mix(diffuseColor.rgb, powder, cover)')
    expect(shader.uniforms).toMatchObject({ snowDensity: { value: .92 }, snowSlope: { value: .48 } })
    expect(material.customProgramCacheKey()).toContain('farm-snow-v3')
  })

  it('uses different accumulation thresholds for soil, canopy and roof surfaces', () => {
    const cover = createSnowCover()
    const thresholds = [
      ['soil', .92, .48],
      ['canopy', .58, .52],
      ['roof', .96, .24],
    ] as const

    for (const [surface, density, slope] of thresholds) {
      const material = new THREE.MeshStandardMaterial()
      cover.attach(material, surface)
      const shader = {
        uniforms: {},
        vertexShader: '#include <project_vertex>',
        fragmentShader: '#include <roughnessmap_fragment>',
      } as Parameters<THREE.Material['onBeforeCompile']>[0]
      material.onBeforeCompile(shader, {} as THREE.WebGLRenderer)
      expect(shader.uniforms).toMatchObject({ snowDensity: { value: density }, snowSlope: { value: slope } })
    }
  })
})
