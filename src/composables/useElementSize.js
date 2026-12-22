import { onScopeDispose, ref, watch } from 'vue'

/** Element size. The element may appear later than the page (data is still loading) or be replaced by another */
export function useElementSize(target) {
  const width = ref(0)
  const height = ref(0)
  const observer = new ResizeObserver(([entry]) => {
    width.value = entry.contentRect.width
    height.value = entry.contentRect.height
  })
  watch(
    () => target.value?.$el ?? target.value, // element or component
    (el) => {
      observer.disconnect()
      if (el) observer.observe(el)
    },
    { flush: 'post', immediate: true },
  )
  onScopeDispose(() => observer.disconnect())
  return { width, height }
}
