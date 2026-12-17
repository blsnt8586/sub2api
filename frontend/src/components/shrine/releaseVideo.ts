import type { ObjectDirective } from 'vue'

// A removed <video> can keep buffering its old URL long after a switch or close.
export const vReleaseVideo: ObjectDirective<HTMLVideoElement> = {
  beforeUnmount(video) {
    video.removeAttribute('src')
    video.load()
  },
}
