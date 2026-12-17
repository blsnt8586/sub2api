import { describe, expect, it, vi } from 'vitest'
import { illuminatePortrait } from '../portraitLights'

function surfaces() {
  const video = document.createElement('video')
  const canvas = document.createElement('canvas')
  const ctx = {
    scale: vi.fn(),
    clearRect: vi.fn(),
    createRadialGradient: vi.fn((...coords: number[]) => {
      expect(coords.every(Number.isFinite)).toBe(true)
      return { addColorStop() {} }
    }),
    fillRect() {},
    beginPath() {},
    arc() {},
    moveTo() {},
    lineTo() {},
    quadraticCurveTo() {},
    stroke() {},
    fill() {},
  }
  vi.spyOn(canvas, 'getContext').mockReturnValue(ctx as unknown as CanvasRenderingContext2D)
  return { video, canvas, ctx }
}

describe('guardian light tracks', () => {
  it('scales only the overlay to the displayed cover size while retaining the original coordinates', () => {
    const { video, canvas, ctx } = surfaces()
    Object.defineProperty(canvas, 'clientWidth', { value: 480 })
    Object.defineProperty(canvas, 'clientHeight', { value: 360 })
    Object.defineProperty(video, 'requestVideoFrameCallback', { value: undefined })
    const dispose = illuminatePortrait('gpt', video, canvas)
    expect([canvas.width, canvas.height]).toEqual([480, 480])
    expect(ctx.scale).toHaveBeenCalledWith(0.5, 0.5)
    video.currentTime = 5.75
    video.dispatchEvent(new Event('timeupdate'))
    expect(ctx.clearRect).toHaveBeenCalledWith(0, 0, 960, 960)
    expect(ctx.createRadialGradient).toHaveBeenCalledWith(699, 326.5, 0, 699, 326.5, 134)
    dispose?.()
  })

  it('follows the decoded pendant frame, then cancels the pending frame on disposal', () => {
    const { video, canvas, ctx } = surfaces()
    const request = vi
      .fn<(cb: VideoFrameRequestCallback) => number>()
      .mockReturnValueOnce(1)
      .mockReturnValue(2)
    video.requestVideoFrameCallback = request
    video.cancelVideoFrameCallback = vi.fn()
    const dispose = illuminatePortrait('gpt', video, canvas)
    expect([canvas.width, canvas.height]).toEqual([960, 960])
    expect(ctx.clearRect).not.toHaveBeenCalled()
    request.mock.calls[0][0](0, { mediaTime: 5.75 } as VideoFrameCallbackMetadata)
    // Halfway between the 5.5s and 6s keyframes; currentTime is still zero.
    expect(ctx.createRadialGradient).toHaveBeenCalledWith(699, 326.5, 0, 699, 326.5, 134)
    dispose?.()
    expect(video.cancelVideoFrameCallback).toHaveBeenCalledWith(2)
  })

  it.each(['claude', 'gemini', 'deepseek'] as const)('detaches the %s fallback clock on disposal', (role) => {
    const { video, canvas, ctx } = surfaces()
    Object.defineProperty(video, 'requestVideoFrameCallback', { value: undefined })
    const dispose = illuminatePortrait(role, video, canvas)
    expect([canvas.width, canvas.height]).toEqual([960, 960])
    video.currentTime = 8
    video.dispatchEvent(new Event('timeupdate'))
    expect(ctx.createRadialGradient).toHaveBeenCalled()
    dispose?.()
    video.dispatchEvent(new Event('timeupdate'))
    expect(ctx.clearRect).toHaveBeenCalledTimes(1)
  })

  it('only lights the constellation during the star response, including after seeking back', () => {
    const { video, canvas, ctx } = surfaces()
    Object.defineProperty(video, 'requestVideoFrameCallback', { value: undefined })
    const dispose = illuminatePortrait('gemini', video, canvas)
    for (const time of [0, 8, 13, 2]) {
      ctx.createRadialGradient.mockClear()
      video.currentTime = time
      video.dispatchEvent(new Event('timeupdate'))
      expect(ctx.createRadialGradient.mock.calls.length > 0).toBe(time === 8)
    }
    expect(ctx.clearRect).toHaveBeenCalledTimes(4)
    dispose?.()
  })
})
