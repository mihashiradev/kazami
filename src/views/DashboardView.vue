<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Check, Copy, EllipsisVertical, LayoutDashboard, Pencil, Plus, Settings2, Star, Trash2, X } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import TelemetryControls from '@/components/widgets/TelemetryControls.vue'
import WidgetFrame from '@/components/dashboards/WidgetFrame.vue'
import WidgetBody from '@/components/dashboards/WidgetBody.vue'
import WidgetWizard from '@/components/dashboards/WidgetWizard.vue'
import DashboardForm from '@/components/dashboards/DashboardForm.vue'
import { DASH_ICONS, colorValue, useDashboards } from '@/composables/useDashboards'
import { useElementSize } from '@/composables/useElementSize'
import { WIDGET_TYPES, variableOptions } from '@/lib/dashboards/widgets'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// Dashboard: a 12-column grid. In edit mode widgets are dragged
// by the header and resized by the corner; adding and configuring goes through a wizard.
// Dashboard variables ($host and the like) are in the URL: ?var-host=db-01.
const route = useRoute()
const router = useRouter()
const dash = useDashboards()

const d = computed(() => dash.find(route.params.id))
const editing = ref(route.query.edit === '1')
watch(
  () => route.params.id,
  () => (editing.value = route.query.edit === '1'),
)
watch(editing, (v) => {
  if (!v && route.query.edit) router.replace({ query: { ...route.query, edit: undefined } })
})

// ——— Variables ———
const vars = computed(() =>
  Object.fromEntries((d.value?.variables ?? []).map((v) => [v.name, route.query[`var-${v.name}`] ?? v.default ?? 'all'])),
)
const setVar = (name, value) => router.replace({ query: { ...route.query, [`var-${name}`]: value } })
const varOptions = (v) => [{ value: 'all', label: t('common.all') }, ...variableOptions(v.source).map((x) => ({ value: x, label: x }))]

// ——— Grid ———
const grid = ref(null)
const { width } = useElementSize(grid)
const GAP = 12
const ROW = 72
const narrow = computed(() => width.value > 0 && width.value < 720)
const colWidth = computed(() => (width.value - GAP * 11) / 12 + GAP)

// ——— Dragging ———
const dragId = ref(null)
function onDragStart(w, e) {
  dragId.value = w.id
  e.dataTransfer.effectAllowed = 'move'
  e.dataTransfer.setData('text/plain', w.id)
}
function onDragEnter(w) {
  if (dragId.value && dragId.value !== w.id) dash.moveWidget(d.value, dragId.value, w.id)
}
const onDragEnd = () => (dragId.value = null)

// ——— Widget wizard ———
const wizardOpen = ref(false)
const editingWidget = ref(null)
function addWidget() {
  editingWidget.value = null
  wizardOpen.value = true
}
function editWidget(w) {
  editingWidget.value = w
  wizardOpen.value = true
}
const saveWidget = (w) => dash.saveWidget(d.value, w)

// Deletion that can be undone
const removed = ref(null)
let undoTimer
function removeWidget(w) {
  const index = d.value.widgets.indexOf(w)
  dash.removeWidget(d.value, w.id)
  removed.value = { w, index }
  clearTimeout(undoTimer)
  undoTimer = setTimeout(() => (removed.value = null), 6000)
}
function undo() {
  const { w, index } = removed.value
  d.value.widgets.splice(index, 0, w)
  removed.value = null
}
onBeforeUnmount(() => clearTimeout(undoTimer))

const resize = (w, size) => Object.assign(w, size)
const expanded = ref(null)

// ——— Dashboard properties, copy, deletion ———
const formOpen = ref(false)
const confirmOpen = ref(false)
const allTags = computed(() => [...new Set(dash.list.flatMap((x) => x.tags))].sort())
const saveProps = (fields) => dash.update(d.value, fields)
function duplicate() {
  const copy = dash.duplicate(d.value)
  router.push(`/dashboards/${copy.id}`)
}
function remove() {
  dash.remove(d.value.id)
  router.replace('/dashboards')
}

const crumbs = [{ label: t('dashboards.title'), to: '/dashboards' }]
const updated = computed(() => (d.value ? timeAgo(Math.round((Date.now() - d.value.updatedAt) / 60000)) : ''))
</script>

<template>
  <PageTopBar :title="d?.title ?? t('dashboards.view.dashboard')" :crumbs="crumbs">
    <TelemetryControls class="hide-sm" />
  </PageTopBar>

  <div v-if="!d" class="dview dview--missing">
    <h1>{{ t('dashboards.view.notFound') }}</h1>
    <p>{{ t('dashboards.view.notFoundHint') }}</p>
    <UiButton as="RouterLink" to="/dashboards" variant="primary">{{ t('dashboards.view.all') }}</UiButton>
  </div>

  <div v-else class="dview" :class="{ 'is-editing': editing }">
    <header class="dview__head">
      <span class="dview__badge" :style="{ background: colorValue(d.color) }">
        <component :is="DASH_ICONS[d.icon] ?? LayoutDashboard" :size="20" />
      </span>
      <div class="dview__titles">
        <div class="dview__title-row">
          <h1>{{ d.title }}</h1>
          <button
            type="button"
            class="dview__star"
            :class="{ 'is-on': d.favorite }"
            :aria-pressed="d.favorite"
            :title="d.favorite ? t('dashboards.unfavorite') : t('dashboards.view.favoriteHint')"
            @click="dash.toggleFavorite(d)"
          >
            <Star :size="18" />
          </button>
        </div>
        <p>
          <span v-if="d.description">{{ d.description }} · </span>
          <span class="tnum">{{ t('dashboards.view.updated', { ago: updated }) }}</span>
          <span v-for="tg in d.tags" :key="tg" class="dview__tag"># {{ tg }}</span>
        </p>
      </div>

      <div class="dview__actions">
        <template v-if="editing">
          <UiButton size="sm" variant="ghost" @click="addWidget"><Plus />{{ t('dashboards.view.widget') }}</UiButton>
          <UiButton size="sm" variant="primary" @click="editing = false"><Check />{{ t('common.done') }}</UiButton>
        </template>
        <template v-else>
          <UiButton size="sm" variant="ghost" @click="addWidget"><Plus /><span class="hide-sm">{{ t('dashboards.view.widget') }}</span></UiButton>
          <UiButton size="sm" variant="ghost" @click="editing = true"><Pencil /><span class="hide-sm">{{ t('common.edit') }}</span></UiButton>
        </template>
        <UiPopover :width="220" align="end">
          <template #trigger="{ toggle }">
            <UiButton size="sm" icon-only :aria-label="t('common.more')" @click="toggle"><EllipsisVertical /></UiButton>
          </template>
          <template #default="{ close }">
            <div class="dmenu">
              <button type="button" @click="((formOpen = true), close())"><Settings2 :size="14" />{{ t('dashboards.view.propsVars') }}</button>
              <button type="button" @click="(duplicate(), close())"><Copy :size="14" />{{ t('dashboards.view.duplicate') }}</button>
              <button type="button" class="is-danger" @click="((confirmOpen = true), close())"><Trash2 :size="14" />{{ t('dashboards.view.delete') }}</button>
            </div>
          </template>
        </UiPopover>
      </div>
    </header>

    <div v-if="d.variables.length" class="dview__vars">
      <label v-for="v in d.variables" :key="v.name" class="dview__var">
        <span>{{ v.label }}</span>
        <UiSelect :model-value="vars[v.name]" :options="varOptions(v)" size="sm" @update:model-value="setVar(v.name, $event)" />
      </label>
    </div>

    <p v-if="editing" class="dview__hint">
      {{ t('dashboards.view.editHint') }}
    </p>

    <div
      v-if="d.widgets.length"
      ref="grid"
      class="dgrid"
      :class="{ 'is-narrow': narrow }"
      :style="{ '--row': `${ROW}px`, '--gap': `${GAP}px` }"
    >
      <WidgetFrame
        v-for="w in d.widgets"
        :key="w.id"
        :widget="w"
        :vars="vars"
        :editing="editing"
        :col-width="colWidth"
        :row-height="ROW + GAP"
        class="dgrid__item"
        :class="{ 'is-dragging': dragId === w.id }"
        :style="narrow ? { gridRow: `span ${w.h}` } : { gridColumn: `span ${w.w}`, gridRow: `span ${w.h}` }"
        @dragstart="onDragStart(w, $event)"
        @dragenter.prevent="onDragEnter(w)"
        @dragover.prevent
        @dragend="onDragEnd"
        @drop.prevent="onDragEnd"
        @edit="editWidget(w)"
        @duplicate="dash.duplicateWidget(d, w)"
        @remove="removeWidget(w)"
        @expand="expanded = w"
        @resize="resize(w, $event)"
      />
      <button v-if="editing" type="button" class="dgrid__add" :style="narrow ? null : { gridColumn: 'span 3', gridRow: 'span 2' }" @click="addWidget">
        <Plus :size="18" />{{ t('dashboards.view.addWidget') }}
      </button>
    </div>

    <div v-else ref="grid" class="dview__empty">
      <h2>{{ t('dashboards.view.empty') }}</h2>
      <p>{{ t('dashboards.view.emptyHint') }}</p>
      <div class="dview__kinds">
        <span v-for="wt in WIDGET_TYPES" :key="wt.type"><component :is="wt.icon" :size="14" />{{ wt.label }}</span>
      </div>
      <UiButton variant="primary" @click="addWidget"><Plus />{{ t('dashboards.view.addWidget') }}</UiButton>
    </div>

    <Transition name="undo">
      <div v-if="removed" class="dview__undo" role="status">
        {{ t('dashboards.view.widgetRemoved', { title: removed.w.title }) }}
        <button type="button" @click="undo">{{ t('dashboards.view.restore') }}</button>
        <button type="button" :aria-label="t('common.close')" @click="removed = null"><X :size="14" /></button>
      </div>
    </Transition>
  </div>

  <WidgetWizard v-if="d" v-model:open="wizardOpen" :widget="editingWidget" :variables="d.variables" :vars="vars" @save="saveWidget" />
  <DashboardForm v-if="d" v-model:open="formOpen" :dashboard="d" :all-tags="allTags" @save="saveProps" />

  <UiModal :open="!!expanded" :width="1180" :max-height="760" :label="t('dashboards.view.expanded')" @update:open="(v) => !v && (expanded = null)">
    <div v-if="expanded" class="dexpand">
      <header>
        <h2>{{ expanded.title }}</h2>
        <button type="button" :aria-label="t('common.close')" @click="expanded = null"><X :size="18" /></button>
      </header>
      <WidgetBody class="dexpand__body" :widget="expanded" :vars="vars" />
    </div>
  </UiModal>

  <UiModal v-model:open="confirmOpen" :width="440" :label="t('dashboards.view.delete')">
    <div v-if="d" class="dconfirm">
      <h2>{{ t('dashboards.view.confirmTitle', { title: d.title }) }}</h2>
      <p>{{ t('dashboards.view.confirmText', d.widgets.length) }}</p>
      <footer>
        <UiButton variant="ghost" @click="confirmOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" class="is-danger" @click="remove">{{ t('common.delete') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.dview {
  container-type: inline-size;
  padding: 28px clamp(24px, 2.6vw, 48px) 80px;
}

.dview--missing {
  max-width: 560px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  padding-top: 64px;
}

.dview--missing h1 {
  font-size: 24px;
  font-weight: 500;
}

.dview--missing p {
  color: var(--color-slate-gray);
}

.dview__head {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  margin-bottom: 16px;
}

.dview__badge {
  display: grid;
  place-items: center;
  flex: none;
  width: 40px;
  height: 40px;
  border-radius: 11px;
  color: #fff;
}

.dview__titles {
  flex: 1;
  min-width: 0;
}

.dview__title-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dview__title-row h1 {
  min-width: 0;
  font-size: 22px;
  font-weight: 500;
  letter-spacing: -0.3px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dview__titles p {
  margin-top: 3px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.dview__tag {
  margin-left: 8px;
  padding: 1px 7px;
  border-radius: 6px;
  font-size: 11.5px;
  color: var(--color-ink-soft);
  background: rgb(0 0 0 / 0.05);
}

.dview__star {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-smoke-gray);
  transition: color 0.15s, background 0.15s, transform 0.2s var(--ease-out);
}

.dview__star:hover {
  color: #d4892a;
  background: var(--hover-bg);
}

.dview__star.is-on {
  color: #e0a43a;
}

.dview__star.is-on svg {
  fill: currentColor;
}

.dview__star:active {
  transform: scale(0.85);
}

.dview__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dmenu {
  display: flex;
  flex-direction: column;
}

.dmenu button {
  display: flex;
  align-items: center;
  gap: 9px;
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
}

.dmenu button:hover {
  background: var(--hover-bg);
}

.dmenu svg {
  color: var(--color-slate-gray);
}

.dmenu .is-danger,
.dmenu .is-danger svg {
  color: var(--status-crit);
}

.dview__vars {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 16px;
  margin-bottom: 16px;
}

.dview__var {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.dview__var :deep(select) {
  min-width: 150px;
}

.dview__hint {
  margin-bottom: 14px;
  padding: 10px 14px;
  border-radius: 12px;
  font-size: 12.5px;
  color: var(--blue-ink);
  background: var(--blue-bg);
}

/* ——— Grid ——— */
.dgrid {
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  grid-auto-rows: var(--row);
  grid-auto-flow: row dense;
  gap: var(--gap);
}

.dgrid.is-narrow {
  grid-template-columns: minmax(0, 1fr);
}

.dgrid__item {
  min-height: 0;
  transition: opacity 0.15s;
}

.dgrid__item.is-dragging {
  opacity: 0.4;
}

.dgrid__add {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 120px;
  border: 1.5px dashed #d3d4d9;
  border-radius: var(--radius-card);
  font-size: 13px;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s, border-color 0.15s;
}

.dgrid__add:hover {
  border-color: var(--color-ink-black);
  color: var(--color-ink-black);
  background: var(--color-fog-white);
}

.dview__empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 64px 24px;
  border: 1.5px dashed #dcdde1;
  border-radius: var(--radius-card);
  text-align: center;
}

.dview__empty h2 {
  font-size: 18px;
  font-weight: 500;
}

.dview__empty p {
  max-width: 460px;
  font-size: 13.5px;
  color: var(--color-slate-gray);
}

.dview__kinds {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 6px;
  max-width: 560px;
  margin-bottom: 6px;
}

.dview__kinds span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12px;
  color: var(--color-ink-soft);
  background: var(--surface-card-mist);
}

.dview__undo {
  position: fixed;
  bottom: 20px;
  left: 50%;
  z-index: 60;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 8px 8px 16px;
  border-radius: 9999px;
  font-size: 13px;
  color: #fff;
  background: var(--color-ink-black);
  box-shadow: var(--shadow-float);
  transform: translateX(-50%);
}

.dview__undo button {
  display: grid;
  place-items: center;
  height: 28px;
  padding: 0 12px;
  border-radius: 9999px;
  color: var(--color-ink-black);
  background: #fff;
}

.dview__undo button:last-child {
  width: 28px;
  padding: 0;
  color: rgb(255 255 255 / 0.7);
  background: none;
}

.undo-enter-active,
.undo-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.undo-enter-from,
.undo-leave-to {
  opacity: 0;
  transform: translate(-50%, 8px);
}

/* ——— Modals ——— */
.dexpand {
  --w-bg: var(--color-paper-white);
  --surface-card-mist: var(--color-paper-white);
  display: flex;
  flex-direction: column;
  height: min(680px, calc(100dvh - 140px));
  padding: 16px 20px 20px;
}

.dexpand header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.dexpand h2 {
  font-size: 17px;
  font-weight: 500;
}

.dexpand header button {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.dexpand header button:hover {
  background: var(--hover-bg);
}

.dexpand__body {
  flex: 1;
}

.dconfirm {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 22px 24px 18px;
}

.dconfirm h2 {
  font-size: 17px;
  font-weight: 500;
}

.dconfirm p {
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.dconfirm footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 8px;
}

.dconfirm .is-danger {
  background: var(--status-crit);
}

@media (max-width: 1023.98px) {
  .dview {
    padding: 22px 24px 64px;
  }
}

@media (max-width: 639.98px) {
  .dview {
    padding: 16px 14px 56px;
  }

  .dview__head {
    flex-wrap: wrap;
  }
}
</style>
