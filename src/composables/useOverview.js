import { reactive, watch } from 'vue'
import { orgPref, prefsOwner, readPref, writePref } from '@backend/prefs'
import { uid } from '@/lib/dashboards/look'
import { WIDGETS, widgetInfo } from '@/lib/overview/catalog'
import { t } from '@/i18n'

// The Overview view and the custom view layout: personal and separate in each organization.
export const MODES = [
  { value: 'classic', label: t('overview.modes.classic.label'), hint: t('overview.modes.classic.hint') },
  { value: 'simple', label: t('overview.modes.simple.label'), hint: t('overview.modes.simple.hint') },
  { value: 'custom', label: t('overview.modes.custom.label'), hint: t('overview.modes.custom.hint') },
]

// The custom view starts with the cards of the classic one
export const defaultLayout = () => WIDGETS.filter((w) => w.classic).map((w) => ({ id: uid(), type: w.type, size: w.size, options: {} }))

const key = () => orgPref('overview')

function load() {
  const saved = key() && readPref(key())
  const known = saved && MODES.some((m) => m.value === saved.mode)
  return {
    mode: known ? saved.mode : 'classic',
    layout: known && Array.isArray(saved.layout) ? saved.layout.filter((w) => widgetInfo(w.type)).map((w) => ({ ...w, options: { ...w.options } })) : defaultLayout(),
  }
}

const state = reactive(load())
let saved = JSON.stringify(state)
watch(
  () => `${prefsOwner()} ${key()}`,
  () => {
    Object.assign(state, load())
    saved = JSON.stringify(state)
  },
  { flush: 'sync' },
)
watch(
  state,
  () => {
    const text = JSON.stringify(state)
    if (text === saved || !key()) return
    saved = text
    writePref(key(), JSON.parse(text))
  },
  { deep: true },
)

export function useOverview() {
  return {
    state,
    has: (type) => state.layout.some((w) => w.type === type),
    add(type, { size, options = {} } = {}) {
      const w = { id: uid(), type, size: size ?? widgetInfo(type).size, options }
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
