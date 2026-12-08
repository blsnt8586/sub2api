import * as THREE from 'three'

/** One pair of uniforms serves both the instanced leaves and asynchronously loaded leaf cards. */
export function createCanopyTint() {
  const tint = { value: new THREE.Color() }
  const strength = { value: 0 }
  return {
    set(color: string, amount: number) {
      tint.value.set(color)
      strength.value = amount
    },
    apply(shader: THREE.WebGLProgramParametersWithUniforms) {
      shader.uniforms.canopyTint = tint
      shader.uniforms.canopyStrength = strength
      shader.fragmentShader = `uniform vec3 canopyTint; uniform float canopyStrength;\n${shader.fragmentShader}`
        .replace('#include <color_fragment>', `#include <color_fragment>
          float leafLight = dot(diffuseColor.rgb, vec3(.2126, .7152, .0722));
          diffuseColor.rgb = mix(diffuseColor.rgb, canopyTint * (.18 + 1.8 * leafLight), canopyStrength);`)
    },
  }
}
export type CanopyTint = ReturnType<typeof createCanopyTint>
