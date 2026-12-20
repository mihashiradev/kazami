import { onMounted, onBeforeUnmount } from 'vue'

export function isTypingTarget(e) {
  const el = e.target
  return el instanceof HTMLElement && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName))
}

/** A global keyboard shortcut for the component's lifetime. */
export function useHotkey(match, handler) {
  const listener = (e) => {
    if (match(e)) handler(e)
  }
  onMounted(() => window.addEventListener('keydown', listener))
  onBeforeUnmount(() => window.removeEventListener('keydown', listener))
}
