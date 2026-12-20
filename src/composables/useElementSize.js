import { ref, onMounted, onBeforeUnmount } from 'vue'

export function useElementSize(target) {
  const width = ref(0)
  const height = ref(0)
  let observer
  onMounted(() => {
    observer = new ResizeObserver(([entry]) => {
      width.value = entry.contentRect.width
      height.value = entry.contentRect.height
    })
    // target can be an element or a component
    const el = target.value?.$el ?? target.value
    if (el) observer.observe(el)
  })
  onBeforeUnmount(() => observer?.disconnect())
  return { width, height }
}
