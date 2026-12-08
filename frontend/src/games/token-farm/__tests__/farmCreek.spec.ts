import { describe, expect, it } from 'vitest'
import * as THREE from 'three'
import { createFarmCreek, onCreekBank } from '../farmCreek'
import { createSnowCover } from '../snowCover'
import { POND_CENTER, plotPosition } from '../worldLayout'

describe('mill creek', () => {
  it('reserves the creek and pond for water, while leaving all cultivable beds outside the banks', () => {
    for (const [x, z] of [[0, 0], [1.27, -4.38], [2.30, -5.26]]) {
      expect(onCreekBank(POND_CENTER.x + x, POND_CENTER.z + z)).toBe(true)
    }
    for (let i = 0; i < 144; i++) {
      const { x, z } = plotPosition(i)
      expect(onCreekBank(x, z)).toBe(false)
    }
  })

  it('pauses the actual water shader in reduced motion and removes the water on disposal', () => {
    const world = new THREE.Group()
    const creek = createFarmCreek(world, createSnowCover())
    const water = creek.root.getObjectByName('creek-water') as THREE.Mesh<THREE.BufferGeometry, THREE.MeshStandardMaterial>
    const shader = { uniforms: {}, vertexShader: '#include <begin_vertex>', fragmentShader: '#include <color_fragment>' } as Parameters<THREE.Material['onBeforeCompile']>[0]
    water.material.onBeforeCompile(shader, {} as THREE.WebGLRenderer)
    creek.update(27, false)
    expect(shader.uniforms.creekTime.value).toBe(27)
    creek.update(28, true)
    expect(shader.uniforms.creekTime.value).toBe(0)
    creek.dispose()
    expect(world.children).toHaveLength(0)
  })
})
