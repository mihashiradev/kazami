<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ArrowLeft, ArrowRight, GripVertical, LayoutDashboard, Plus, RotateCcw, Settings2, Trash2, Undo2 } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import OverviewWidget from './OverviewWidget.vue'
import WidgetCatalog from './WidgetCatalog.vue'
import WidgetOptions from './WidgetOptions.vue'
import { SIZES, widgetInfo, widgetTitle } from '@/lib/overview/catalog'
import { useFleetState } from '@/composables/useFleetState'
import { useOverview } from '@/composables/useOverview'
import { t } from '@/i18n'

// Custom Overview: your own cards, order and width. In setup mode
// cards are dragged by a handle, on a phone with arrows.
const editing = defineModel('editing', { type: Boolean, default: false })
const ov = useOverview()
const fleet = useFleetState()
// reset() replaces the whole array, so we always take it from the store
const layout = computed(() => ov.state.layout)

const catalogOpen = ref(false)
const fresh = ref(null)
const settingsFor = ref(null)

// Left setup mode, so we close the open widget settings
watch(editing, (v) => !v && (settingsFor.value = null))

const sizesOf = (w) => SIZES.filter((s) => widgetInfo(w.type)?.sizes.includes(s.value))

async function onAdded(w) {
  fresh.value = w.id
  await nextTick()
  document.querySelector(`[data-wid="${w.id}"]`)?.scrollIntoView({ behavior: 'smooth', block: 'center' })
  setTimeout(() => fresh.value === w.id && (fresh.value = null), 2200)
}

// ——— Removal with a way to undo ———
const removed = ref(null)
let undoTimer = null
function remove(w) {
  const r = ov.remove(w.id)
  if (!r) return
  removed.value = { ...r, title: widgetTitle(w, fleet) }
  clearTimeout(undoTimer)
  undoTimer = setTimeout(() => (removed.value = null), 6000)
}
function undo() {
  ov.restore(removed.value)
  removed.value = null
}
onBeforeUnmount(() => clearTimeout(undoTimer))

// ——— Reset to the classic view cards: on the second click ———
const confirmReset = ref(false)
let resetTimer = null
function reset() {
  if (!confirmReset.value) {
    confirmReset.value = true
    resetTimer = setTimeout(() => (confirmReset.value = false), 3000)
    return
  }
  clearTimeout(resetTimer)
  confirmReset.value = false
  ov.reset()
}

// ——— Dragging ———
const armed = ref(null) // this card was grabbed by the handle
const dragId = ref(null)
let lastKey = ''
let lastMove = 0

function onDragStart(e, w) {
  dragId.value = w.id
  e.dataTransfer.effectAllowed = 'move'
  e.dataTransfer.setData('text/plain', w.id)
}
function onDragOver(e, w) {
  if (!dragId.value) return
  e.preventDefault()
  if (w.id === dragId.value) return
  const rect = e.currentTarget.getBoundingClientRect()
  const before = e.clientX - rect.left < rect.width / 2
  const key = `${w.id}:${before}`
  const now = performance.now()
  if (key === lastKey || now - lastMove < 140) return
  lastKey = key
  lastMove = now
  const from = layout.value.findIndex((x) => x.id === dragId.value)
  let to = layout.value.findIndex((x) => x.id === w.id) + (before ? 0 : 1)
  if (from < to) to -= 1
  ov.move(dragId.value, to)
}
function onDragEnd() {
  dragId.value = null
  armed.value = null
  lastKey = ''
}

const indexOf = (w) => layout.value.findIndex((x) => x.id === w.id)
</script>

<template>
  <div class="custom" :class="{ 'is-editing': editing }">
    <!-- Setup mode panel -->
    <Transition name="bar">
      <div v-if="editing" class="editbar">
        <p>
          <b>{{ t('overview.custom.editTitle') }}</b>&nbsp;
          <i18n-t keypath="overview.custom.editHint" tag="span" class="hide-sm" scope="global">
            <template #grip><GripVertical :size="14" class="editbar__grip" /></template>
          </i18n-t>
        </p>
        <div class="editbar__actions">
          <UiButton variant="quiet" size="sm" @click="reset"><RotateCcw />{{ confirmReset ? t('overview.custom.resetConfirm') : t('overview.custom.reset') }}</UiButton>
          <UiButton variant="ghost" size="sm" @click="catalogOpen = true"><Plus />{{ t('overview.picker.title') }}</UiButton>
        </div>
      </div>
    </Transition>

    <!-- Empty Overview -->
    <div v-if="!layout.length" class="empty">
      <LayoutDashboard :size="28" />
      <h3>{{ t('overview.custom.emptyTitle') }}</h3>
      <p>{{ t('overview.custom.emptyText') }}</p>
      <div class="empty__actions">
        <UiButton variant="primary" @click="catalogOpen = true"><Plus />{{ t('overview.picker.title') }}</UiButton>
        <UiButton variant="ghost" @click="ov.reset()">{{ t('overview.custom.likeClassic') }}</UiButton>
      </div>
    </div>

    <TransitionGroup v-else tag="div" name="cell" class="cgrid">
      <div
        v-for="w in layout"
        :key="w.id"
        :data-wid="w.id"
        class="cell"
        :class="[`s-${w.size}`, { 'is-fresh': fresh === w.id, 'is-dragging': dragId === w.id, 'is-full-only': w.type === 'projects' }]"
        :draggable="editing && armed === w.id"
        @dragstart="onDragStart($event, w)"
        @dragover="onDragOver($event, w)"
        @drop.prevent
        @dragend="onDragEnd"
      >
        <div v-if="editing" class="chrome">
          <button type="button" class="chrome__grip" :aria-label="t('overview.custom.drag')" :title="t('overview.custom.drag')" @pointerdown="armed = w.id" @pointerup="armed = null">
            <GripVertical :size="16" />
          </button>
          <span class="chrome__title">{{ widgetTitle(w, fleet) }}</span>

          <span v-if="sizesOf(w).length > 1" class="chrome__sizes" role="radiogroup" :aria-label="t('overview.custom.width')">
            <button
              v-for="s in sizesOf(w)"
              :key="s.value"
              type="button"
              role="radio"
              :aria-checked="w.size === s.value"
              :class="{ 'is-on': w.size === s.value }"
              :title="s.title"
              @click="w.size = s.value"
            >
              {{ s.label }}
            </button>
          </span>

          <span class="chrome__move">
            <button type="button" :disabled="indexOf(w) === 0" :aria-label="t('overview.custom.earlier')" :title="t('overview.custom.earlier')" @click="ov.move(w.id, indexOf(w) - 1)"><ArrowLeft :size="15" /></button>
            <button type="button" :disabled="indexOf(w) === layout.length - 1" :aria-label="t('overview.custom.later')" :title="t('overview.custom.later')" @click="ov.move(w.id, indexOf(w) + 1)"><ArrowRight :size="15" /></button>
          </span>

          <UiPopover
            v-if="widgetInfo(w.type)?.fields"
            :open="settingsFor === w.id"
            :width="'min(320px, calc(100vw - 32px))'"
            align="end"
            @update:open="settingsFor = $event ? w.id : null"
          >
            <template #trigger="{ toggle }">
              <button type="button" class="chrome__btn" :class="{ 'is-on': settingsFor === w.id }" :aria-label="t('overview.custom.widgetSettings')" :title="t('common.settings')" @click="toggle">
                <Settings2 :size="15" />
              </button>
            </template>
            <div class="wset">
              <b>{{ widgetInfo(w.type).name }}</b>
              <WidgetOptions v-model="w.options" :fields="widgetInfo(w.type).fields" />
            </div>
          </UiPopover>

          <button type="button" class="chrome__btn is-danger" :aria-label="t('overview.custom.removeAria')" :title="t('common.remove')" @click="remove(w)"><Trash2 :size="15" /></button>
        </div>

        <div class="cell__body">
          <OverviewWidget :widget="w" />
        </div>
      </div>

      <button v-if="editing" key="__add" type="button" class="cell s-sm addcell" @click="catalogOpen = true">
        <Plus :size="20" />
        {{ t('overview.picker.title') }}
      </button>
    </TransitionGroup>

    <WidgetCatalog v-model:open="catalogOpen" @added="onAdded" />

    <Transition name="toast">
      <div v-if="removed" class="toast" role="status">
        {{ t('overview.custom.removed', { title: removed.title }) }}
        <button type="button" @click="undo"><Undo2 :size="14" />{{ t('overview.custom.restore') }}</button>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.custom {
  container-type: inline-size;
}

/* ——— Setup panel ——— */
.editbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px 16px;
  margin-bottom: 16px;
  padding: 10px 10px 10px 18px;
  border-radius: 14px;
  font-size: 13.5px;
  color: var(--blue-ink);
  background: var(--blue-bg);
}

.editbar b {
  font-weight: 500;
}

.editbar__grip {
  vertical-align: -2px;
}

.editbar__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.bar-enter-active,
.bar-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.bar-enter-from,
.bar-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}

/* ——— Grid ——— */
.cgrid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 12px;
}

.cell {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.s-sm { grid-column: span 2; }
.s-md { grid-column: span 3; }
.s-lg { grid-column: span 4; }
.s-full { grid-column: span 6; }

.cell__body {
  flex: 1;
  min-height: 0;
}

.cell.is-full-only .cell__body {
  padding-top: 20px;
}

/* A freshly added card is highlighted briefly */
.cell.is-fresh .cell__body {
  border-radius: var(--radius-card);
  animation: fresh 2.2s var(--ease-out);
}

@keyframes fresh {
  0%,
  40% {
    box-shadow: 0 0 0 3px var(--status-ok);
  }
  100% {
    box-shadow: 0 0 0 3px transparent;
  }
}

/* ——— Setup mode ——— */
.is-editing .cell__body {
  pointer-events: none;
  user-select: none;
}

.is-editing .cell {
  padding: 6px;
  border-radius: calc(var(--radius-card) + 6px);
  box-shadow: inset 0 0 0 1.5px var(--line-strong);
  background: var(--color-paper-white);
  transition: box-shadow 0.15s, opacity 0.15s;
}

.is-editing .cell:hover {
  box-shadow: inset 0 0 0 1.5px var(--color-slate-gray);
}

.cell.is-dragging {
  opacity: 0.35;
}

.chrome {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 34px;
  padding: 0 2px 6px;
  font-size: 13px;
}

.chrome__grip {
  display: grid;
  flex: none;
  place-items: center;
  width: 26px;
  height: 28px;
  border-radius: 7px;
  color: var(--color-slate-gray);
  cursor: grab;
  touch-action: none;
}

.chrome__grip:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.chrome__grip:active {
  cursor: grabbing;
}

.chrome__title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.chrome__sizes,
.chrome__move {
  display: inline-flex;
  flex: none;
  padding: 2px;
  border-radius: 8px;
  background: var(--surface-card-mist);
}

.chrome__sizes button,
.chrome__move button {
  display: grid;
  place-items: center;
  min-width: 26px;
  height: 24px;
  padding: 0 5px;
  border-radius: 6px;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--color-slate-gray);
  transition: background 0.12s, color 0.12s;
}

.chrome__sizes button:hover,
.chrome__move button:hover:not(:disabled) {
  color: var(--color-ink-black);
}

.chrome__sizes button.is-on {
  color: var(--color-ink-black);
  background: var(--color-paper-white);
  box-shadow: 0 1px 2px rgb(var(--tone) / 0.08);
}

.chrome__move button:disabled {
  opacity: 0.35;
}

.chrome__btn {
  display: grid;
  flex: none;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  color: var(--color-slate-gray);
  transition: background 0.12s, color 0.12s;
}

.chrome__btn:hover,
.chrome__btn.is-on {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.chrome__btn.is-danger:hover {
  color: var(--status-crit);
}

.wset {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 6px;
  max-height: min(520px, 70vh);
  overflow-y: auto;
}

.wset > b {
  font-size: 13.5px;
  font-weight: 500;
}

.addcell {
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 180px;
  border-radius: calc(var(--radius-card) + 6px);
  font-size: 14px;
  color: var(--color-slate-gray);
  background: transparent;
  box-shadow: none !important;
  outline: 1.5px dashed var(--color-smoke-gray);
  outline-offset: -1.5px;
  transition: color 0.15s, background 0.15s;
}

.addcell:hover {
  color: var(--color-ink-black);
  background: var(--surface-card-mist);
}

/* Reordering is smooth */
.cell-move {
  transition: transform 0.28s var(--ease-out);
}

.cell-enter-active {
  transition: opacity 0.25s, transform 0.3s var(--ease-out);
}

.cell-leave-active {
  transition: opacity 0.15s;
}

.cell-enter-from {
  opacity: 0;
  transform: scale(0.97);
}

.cell-leave-to {
  opacity: 0;
}

/* ——— Empty Overview ——— */
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 64px 24px;
  border-radius: var(--radius-card);
  text-align: center;
  background: var(--surface-card-mist);
}

.empty svg {
  color: var(--color-ash-gray);
}

.empty h3 {
  margin-top: 6px;
  font-size: 17px;
  font-weight: 500;
}

.empty p {
  max-width: 420px;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.empty__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 12px;
}

/* ——— Undo of removal ——— */
.toast {
  position: fixed;
  bottom: 24px;
  left: 50%;
  z-index: 90;
  display: flex;
  align-items: center;
  gap: 14px;
  max-width: calc(100vw - 32px);
  padding: 10px 10px 10px 18px;
  border-radius: 14px;
  font-size: 13.5px;
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  box-shadow: var(--shadow-float);
  transform: translateX(-50%);
}

.toast button {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 12px;
  border-radius: 9px;
  color: var(--color-paper-white);
  background: rgb(var(--on-ink) / 0.14);
}

.toast button:hover {
  background: rgb(var(--on-ink) / 0.22);
}

.toast-enter-active,
.toast-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translate(-50%, 10px);
}

/* ——— Responsiveness: the grid is computed from the content width ——— */
@container (max-width: 1080px) {
  .cgrid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .s-sm,
  .s-md {
    grid-column: span 1;
  }
  .s-lg,
  .s-full {
    grid-column: span 2;
  }
}

@container (max-width: 640px) {
  .cgrid {
    grid-template-columns: minmax(0, 1fr);
  }
  .s-sm,
  .s-md,
  .s-lg,
  .s-full {
    grid-column: span 1;
  }
  .chrome__sizes {
    display: none;
  }
  .addcell {
    min-height: 96px;
  }
}

@container (min-width: 1500px) {
  .cgrid {
    gap: 16px;
  }
}
</style>
