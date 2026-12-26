<script setup>
import { computed, ref, shallowRef } from 'vue'
import { ChartSpline, Copy, EllipsisVertical, FileText, GripVertical, Info, Maximize2, Pencil, Trash2 } from 'lucide-vue-next'
import UiPopover from '@/components/ui/UiPopover.vue'
import WidgetBody from './WidgetBody.vue'
import { titleWith, typeInfo } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'

// A widget card on a dashboard: title, menu and content.
// In edit mode: drag by the header and resize by the corner.
const props = defineProps({
  widget: { type: Object, required: true },
  vars: { type: Object, default: () => ({}) },
  editing: { type: Boolean, default: false },
  canEdit: { type: Boolean, default: true },
  colWidth: { type: Number, default: 80 }, // width of a grid column with the gap
  rowHeight: { type: Number, default: 84 }, // height of a row with the gap
})
const emit = defineEmits(['edit', 'duplicate', 'remove', 'expand', 'resize', 'resized'])

const heading = computed(() => props.widget.type === 'heading')
const title = computed(() => titleWith(props.widget.title, props.vars) || typeInfo(props.widget.type).label)

const data = shallowRef(null)
const metricsLink = computed(() => {
  if (data.value?.link) return data.value.link // counting over logs
  const qs = data.value?.queries.map((q) => q.resolved) ?? []
  return qs.length ? { path: '/metrics', query: { q: qs } } : null
})

// ——— Resizing: we drag the corner, width and height snap to the grid ———
const resizing = ref(null)
function startResize(e) {
  e.preventDefault()
  e.currentTarget.setPointerCapture(e.pointerId)
  resizing.value = { x: e.clientX, y: e.clientY, w: props.widget.w, h: props.widget.h }
}
function onResize(e) {
  const r = resizing.value
  if (!r) return
  const w = Math.min(12, Math.max(2, Math.round(r.w + (e.clientX - r.x) / props.colWidth)))
  const h = Math.min(12, Math.max(2, Math.round(r.h + (e.clientY - r.y) / props.rowHeight)))
  if (w !== props.widget.w || h !== props.widget.h) emit('resize', { w, h })
}
function endResize() {
  if (!resizing.value) return
  resizing.value = null
  emit('resized')
}
</script>

<template>
  <article class="wframe" :class="{ 'is-editing': editing, 'is-resizing': resizing, 'is-heading': heading }" :draggable="editing && !resizing">
    <header class="wframe__head">
      <GripVertical v-if="editing" :size="14" class="wframe__grip" aria-hidden="true" />
      <h3 :title="title">{{ title }}</h3>
      <span v-if="widget.description" class="wframe__info" :title="widget.description"><Info :size="13" /></span>

      <UiPopover :width="210" align="end" class="wframe__menu">
        <template #trigger="{ toggle, open }">
          <button type="button" class="wframe__btn" :class="{ 'is-open': open }" :aria-label="t('dashboards.frame.actions')" @click="toggle">
            <EllipsisVertical :size="15" />
          </button>
        </template>
        <template #default="{ close }">
          <div class="wmenu">
            <button v-if="canEdit" type="button" @click="(emit('edit'), close())"><Pencil :size="14" />{{ t('dashboards.frame.configure') }}</button>
            <button v-if="!heading" type="button" @click="(emit('expand'), close())"><Maximize2 :size="14" />{{ t('dashboards.frame.expand') }}</button>
            <button v-if="canEdit" type="button" @click="(emit('duplicate'), close())"><Copy :size="14" />{{ t('dashboards.frame.duplicate') }}</button>
            <RouterLink v-if="metricsLink" :to="metricsLink" @click="close"><component :is="data.link ? FileText : ChartSpline" :size="14" />{{ t(data.link ? 'dashboards.frame.openLogs' : 'dashboards.frame.openMetrics') }}</RouterLink>
            <button v-if="canEdit" type="button" class="is-danger" @click="(emit('remove'), close())"><Trash2 :size="14" />{{ t('common.delete') }}</button>
          </div>
        </template>
      </UiPopover>
    </header>

    <WidgetBody v-if="!heading" class="wframe__body" :widget="widget" :vars="vars" @data="data = $event" />

    <span
      v-if="editing && !heading"
      class="wframe__resize"
      :title="t('dashboards.frame.resize')"
      @mousedown.prevent
      @pointerdown="startResize"
      @pointermove="onResize"
      @pointerup="endResize"
      @pointercancel="endResize"
    />
  </article>
</template>

<style scoped>
.wframe {
  --w-bg: var(--color-paper-white);
  --surface-card-mist: var(--color-paper-white);
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 8px;
  height: 100%;
  min-width: 0;
  padding: 12px 14px 12px;
  border: 1px solid var(--border-hairline);
  border-radius: var(--radius-card);
  background: var(--w-bg);
  transition: box-shadow 0.2s, border-color 0.2s;
}

.wframe:hover {
  border-color: var(--line);
}

.wframe.is-editing {
  border-style: dashed;
  border-color: var(--line-strong);
}

.wframe.is-editing .wframe__head {
  cursor: grab;
}

.wframe.is-resizing {
  box-shadow: var(--shadow-float);
}

.wframe__head {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 24px;
}

.wframe__head h3 {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 13.5px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.wframe__grip {
  flex: none;
  color: var(--color-smoke-gray);
}

/* Section heading: no card, pressed close to the widgets below it */
.wframe.is-heading {
  justify-content: flex-end;
  padding: 0 4px 2px;
  border-color: transparent;
  background: none;
}

.wframe.is-heading.is-editing {
  padding: 0 12px 6px;
  border-color: var(--line-strong);
}

.wframe.is-heading h3 {
  font-size: 16px;
}

.wframe__info {
  display: grid;
  color: var(--color-smoke-gray);
}

.wframe__btn {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 7px;
  color: var(--color-ash-gray);
  opacity: 0;
  transition: opacity 0.15s, background 0.15s, color 0.15s;
}

.wframe:hover .wframe__btn,
.wframe.is-editing .wframe__btn,
.wframe__btn.is-open,
.wframe__btn:focus-visible {
  opacity: 1;
}

.wframe__btn:hover,
.wframe__btn.is-open {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.wframe__body {
  flex: 1;
}

.wframe__resize {
  position: absolute;
  right: 3px;
  bottom: 3px;
  width: 16px;
  height: 16px;
  border-right: 2px solid var(--neutral);
  border-bottom: 2px solid var(--neutral);
  border-bottom-right-radius: 6px;
  cursor: nwse-resize;
  touch-action: none;
}

.wmenu {
  display: flex;
  flex-direction: column;
}

.wmenu > * {
  display: flex;
  align-items: center;
  gap: 9px;
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
  color: var(--color-ink-soft);
}

.wmenu > *:hover {
  background: var(--hover-bg);
}

.wmenu svg {
  color: var(--color-slate-gray);
}

.wmenu .is-danger,
.wmenu .is-danger svg {
  color: var(--status-crit);
}

@media (hover: none) {
  .wframe__btn {
    opacity: 1;
  }
}
</style>
