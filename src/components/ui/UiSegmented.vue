<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

// variant: track — on a grey backing, plain — inside a tinted card.
// The selected item is highlighted by a "slider" that moves between items.
const model = defineModel({ type: [String, Number] })
const props = defineProps({
  options: { type: Array, required: true },
  label: { type: String, default: '' },
  variant: { type: String, default: 'track' },
  size: { type: String, default: 'md' },
})

const root = ref(null)
const thumb = ref(null)
const animate = ref(false)

function measure() {
  const el = root.value?.querySelector('button.is-active')
  thumb.value = el ? { left: el.offsetLeft, width: el.offsetWidth } : null
}

let observer
onMounted(() => {
  measure()
  // The first measurement has no animation, so the slider does not slide out of a corner on load
  requestAnimationFrame(() => (animate.value = true))
  observer = new ResizeObserver(measure)
  observer.observe(root.value)
})
onBeforeUnmount(() => observer?.disconnect())

watch([model, () => props.options], () => nextTick(measure))

// If the items do not fit and scroll, keep the selected one in view
watch(model, () =>
  nextTick(() => {
    const box = root.value
    const el = box?.querySelector('button.is-active')
    if (!el || box.scrollWidth <= box.clientWidth) return
    if (el.offsetLeft < box.scrollLeft || el.offsetLeft + el.offsetWidth > box.scrollLeft + box.clientWidth) {
      box.scrollTo({ left: el.offsetLeft - 12, behavior: 'smooth' })
    }
  }),
)

function select(value) {
  model.value = value
}
</script>

<template>
  <div
    ref="root"
    class="ui-seg"
    :class="[`ui-seg--${variant}`, `ui-seg--${size}`, { 'is-animated': animate }]"
    role="tablist"
    :aria-label="label"
  >
    <span
      v-if="thumb"
      class="ui-seg__thumb"
      :style="{ width: `${thumb.width}px`, transform: `translateX(${thumb.left}px)` }"
      aria-hidden="true"
    />
    <button
      v-for="o in options"
      :key="o.value"
      type="button"
      role="tab"
      :aria-selected="model === o.value"
      :class="{ 'is-active': model === o.value }"
      @click="select(o.value)"
    >
      {{ o.label }}
    </button>
  </div>
</template>

<style scoped>
.ui-seg {
  position: relative;
  display: inline-flex;
  gap: 2px;
  max-width: 100%;
  overflow-x: auto;
  scrollbar-width: none;
}

.ui-seg::-webkit-scrollbar {
  display: none;
}

.ui-seg__thumb {
  position: absolute;
  top: 0;
  left: 0;
  height: 28px;
  border-radius: 9999px;
  background: var(--color-paper-white);
  pointer-events: none;
}

.ui-seg--track .ui-seg__thumb {
  top: 3px;
  box-shadow: var(--shadow-subtle);
}

.ui-seg--sm .ui-seg__thumb {
  height: 26px;
}

.ui-seg.is-animated .ui-seg__thumb {
  transition: transform 0.35s var(--ease-out), width 0.35s var(--ease-out);
}

.ui-seg button {
  position: relative;
  flex: none;
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 13px;
  white-space: nowrap;
  color: var(--t-mid, var(--color-slate-gray));
  transition: background 0.15s, color 0.2s;
}

.ui-seg--sm button {
  height: 26px;
  padding: 0 11px;
  font-size: 12.5px;
}

.ui-seg button:hover {
  color: var(--t-ink, var(--color-ink-black));
}

.ui-seg button.is-active {
  color: var(--t-ink, var(--color-ink-black));
}

.ui-seg--track {
  padding: 3px;
  border-radius: 9999px;
  background: var(--surface-card-mist);
}

.ui-seg--plain button:not(.is-active):hover {
  background: rgb(255 255 255 / 0.55);
}

.ui-seg--plain button.is-active {
  font-weight: 500;
}
</style>
