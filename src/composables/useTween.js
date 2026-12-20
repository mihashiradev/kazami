import { ref, watch, onBeforeUnmount } from 'vue'

const reducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

const ease = (k) => 1 - Math.pow(1 - k, 3)

/** Smoothly animates an array of numbers to new values (null — no animation). */
export function useTweenedArray(source, duration = 600) {
  const output = ref([...source.value])
  let frame = 0

  watch(
    source,
    (to) => {
      cancelAnimationFrame(frame)
      const from = output.value
      if (reducedMotion() || from.length !== to.length) {
        output.value = [...to]
        return
      }
      const start = performance.now()
      const step = (now) => {
        const k = Math.min(1, (now - start) / duration)
        const e = ease(k)
        output.value = to.map((v, i) => (v == null || from[i] == null ? v : from[i] + (v - from[i]) * e))
        if (k < 1) frame = requestAnimationFrame(step)
      }
      frame = requestAnimationFrame(step)
    },
    { deep: true },
  )

  onBeforeUnmount(() => cancelAnimationFrame(frame))
  return output
}
