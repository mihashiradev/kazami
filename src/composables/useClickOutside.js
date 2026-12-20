import { onMounted, onBeforeUnmount } from 'vue'

/** Calls handler on a click outside all the passed elements. */
export function useClickOutside(targets, handler) {
  const listener = (e) => {
    const inside = targets.some((t) => t.value?.contains?.(e.target) || t.value?.$el?.contains?.(e.target))
    if (!inside) handler(e)
  }
  onMounted(() => document.addEventListener('pointerdown', listener, true))
  onBeforeUnmount(() => document.removeEventListener('pointerdown', listener, true))
}
