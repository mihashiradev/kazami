import { reactive, watch } from 'vue'
import { WIDGETS, widgetInfo } from '@/lib/overview/catalog'
import { t } from '@/i18n'

// The Overview view and the custom view layout. Stored locally for the user.
export const MODES = [
  { value: 'classic', label: t('overview.modes.classic.label'), hint: t('overview.modes.classic.hint') },
  { value: 'simple', label: t('overview.modes.simple.label'), hint: t('overview.modes.simple.hint') },
  { value: 'custom', label: t('overview.modes.custom.label'), hint: t('overview.modes.custom.hint') },
]

const KEY = 'kazami:overview:v1'
let seq = 0
const uid = () => `w${Date.now().toString(36)}${(++seq).toString(36)}`

// The custom view starts with the cards of the classic one
export const defaultLayout = () => WIDGETS.filter((w) => w.classic).map((w) => ({ id: uid(), type: w.type, size: w.size, options: {} }))

function load() {
  try {
    const raw = JSON.parse(window.localStorage.getItem(KEY))
    if (raw && MODES.some((m) => m.value === raw.mode)) {
      return { mode: raw.mode, layout: Array.isArray(raw.layout) ? raw.layout.filter((w) => widgetInfo(w.type)) : defaultLayout() }
    }
  } catch {
    /* by default */
  }
  return { mode: 'classic', layout: defaultLayout() }
}

const state = reactive(load())
watch(
  state,
  (v) => {
    try {
      window.localStorage.setItem(KEY, JSON.stringify(v))
    } catch {
      /* not saved, no big deal */
    }
  },
  { deep: true },
)

export function useOverview() {
  return {
    state,
    has: (type) => state.layout.some((w) => w.type === type),
    add(type, { size, options } = {}) {
      const info = widgetInfo(type)
      const w = { id: uid(), type, size: size ?? info.size, options: { ...(info.defaults?.() ?? {}), ...options } }
      state.layout.push(w)
      return w
    },
    remove(id) {
      const i = state.layout.findIndex((w) => w.id === id)
      if (i < 0) return null
      const [w] = state.layout.splice(i, 1)
      return { w, i }
    },
    restore({ w, i }) {
      state.layout.splice(Math.min(i, state.layout.length), 0, w)
    },
    move(id, to) {
      const from = state.layout.findIndex((w) => w.id === id)
      if (from < 0 || to < 0 || to >= state.layout.length || from === to) return
      const [w] = state.layout.splice(from, 1)
      state.layout.splice(to, 0, w)
    },
    reset() {
      state.layout = defaultLayout()
    },
  }
}
