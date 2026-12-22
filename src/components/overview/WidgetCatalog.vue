<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { ArrowLeft, Check, Plus, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import OverviewWidget from './OverviewWidget.vue'
import WidgetOptions from './WidgetOptions.vue'
import { CATEGORIES, SIZES, WIDGETS } from '@/lib/overview/catalog'
import { useFleetState } from '@/composables/useFleetState'
import { useOverview } from '@/composables/useOverview'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Catalog of ready widgets: choose → set up with a live preview → add
const open = defineModel('open', { type: Boolean, default: false })
const emit = defineEmits(['added'])
const ov = useOverview()
const fleet = useFleetState()

const cat = ref('all')
const query = ref('')
const picked = ref(null) // type of the chosen widget
const draft = ref({ size: 'sm', options: {} })

watch(open, (v) => {
  if (!v) return
  cat.value = 'all'
  query.value = ''
  picked.value = null
})

const list = computed(() => {
  const q = normalize(query.value.trim())
  // Already added single cards go at the end of the list
  return WIDGETS.filter((w) => (cat.value === 'all' || w.category === cat.value) && (!q || normalize(`${w.name} ${w.description}`).includes(q))).sort((a, b) => Number(taken(a)) - Number(taken(b)))
})
const counts = computed(() => Object.fromEntries(CATEGORIES.map((c) => [c.id, c.id === 'all' ? WIDGETS.length : WIDGETS.filter((w) => w.category === c.id).length])))
const taken = (w) => Boolean(w.single && ov.has(w.type))

const info = computed(() => WIDGETS.find((w) => w.type === picked.value))
const sizeOptions = computed(() => SIZES.filter((s) => info.value?.sizes.includes(s.value)).map((s) => ({ value: s.value, label: `${s.label} · ${s.title.toLowerCase()}` })))
const preview = computed(() => ({ id: 'preview', type: picked.value, size: draft.value.size, options: draft.value.options }))

const body = ref(null)
async function pick(w) {
  if (taken(w)) return
  picked.value = w.type
  draft.value = { size: w.size, options: w.defaults?.(fleet) ?? {} }
  await nextTick()
  body.value?.scrollTo?.({ top: 0 })
}

function add() {
  const w = ov.add(picked.value, { size: draft.value.size, options: draft.value.options })
  open.value = false
  emit('added', w)
}
</script>

<template>
  <UiModal v-model:open="open" :width="960" :max-height="780" :label="t('overview.picker.title')">
    <div class="cat">
      <header class="cat__head">
        <UiButton v-if="picked" variant="quiet" size="sm" icon-only :aria-label="t('overview.picker.back')" @click="picked = null"><ArrowLeft /></UiButton>
        <h2>{{ picked ? info.name : t('overview.picker.title') }}</h2>
        <UiSearchInput v-if="!picked" v-model="query" class="cat__search" :placeholder="t('overview.picker.search')" />
        <button type="button" class="cat__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <Transition name="cat-step" mode="out-in">
        <!-- Step 1: catalog -->
        <div v-if="!picked" key="list" ref="body" class="cat__body">
          <nav class="cat__cats" :aria-label="t('overview.picker.categories')">
            <button v-for="c in CATEGORIES" :key="c.id" type="button" class="cat__cat" :class="{ 'is-on': cat === c.id }" @click="cat = c.id">
              {{ c.label }}<small class="tnum">{{ counts[c.id] }}</small>
            </button>
          </nav>

          <div class="cat__grid">
            <button v-for="w in list" :key="w.type" type="button" class="item" :class="{ 'is-taken': taken(w) }" :disabled="taken(w)" @click="pick(w)">
              <span class="pv" :class="`pv--${w.preview}`" aria-hidden="true">
                <template v-if="w.preview === 'stat'"><b /><i /><svg viewBox="0 0 100 24" preserveAspectRatio="none"><path d="M0 18 L12 15 L24 17 L36 10 L48 12 L60 6 L72 9 L84 4 L100 7" /></svg></template>
                <template v-else-if="w.preview === 'chart'"><svg viewBox="0 0 100 40" preserveAspectRatio="none"><path d="M0 30 C15 28 20 14 35 18 S60 30 70 16 S90 10 100 12" /><path class="is-2" d="M0 34 C18 33 25 24 40 26 S62 34 75 26 S92 22 100 24" /></svg></template>
                <template v-else-if="w.preview === 'bars'"><span v-for="n in [86, 64, 52, 38]" :key="n" :style="{ width: `${n}%` }" /></template>
                <template v-else-if="w.preview === 'tiles'"><span v-for="n in 12" :key="n" :class="{ 'is-warn': n === 5, 'is-crit': n === 9 }" /></template>
                <template v-else-if="w.preview === 'list'"><span v-for="n in 4" :key="n"><i :class="{ 'is-crit': n === 1 }" /><b /></span></template>
                <template v-else-if="w.preview === 'stats'"><span v-for="n in 4" :key="n"><b /><i /></span></template>
                <template v-else-if="w.preview === 'meters'"><span v-for="n in [58, 34, 72]" :key="n"><i :style="{ width: `${n}%` }" /></span></template>
                <template v-else-if="w.preview === 'log'"><span v-for="n in 5" :key="n" :class="{ 'is-crit': n % 2 }" /></template>
                <template v-else-if="w.preview === 'links'"><span v-for="n in 4" :key="n" /></template>
                <template v-else><span /><span /><span class="is-short" /></template>
              </span>
              <span class="item__text">
                <b><component :is="w.icon" :size="15" />{{ w.name }}</b>
                <small>{{ w.description }}</small>
              </span>
              <span v-if="taken(w)" class="item__taken"><Check :size="13" />{{ t('overview.picker.taken') }}</span>
              <span v-else class="item__add"><Plus :size="15" /></span>
            </button>
            <p v-if="!list.length" class="cat__empty">{{ t('overview.picker.empty') }}</p>
          </div>
        </div>

        <!-- Step 2: setup with a live preview -->
        <div v-else key="setup" class="setup">
          <div class="setup__preview">
            <small>{{ t('overview.picker.previewNote') }}</small>
            <div class="setup__frame" :class="`is-${draft.size}`">
              <OverviewWidget :widget="preview" />
            </div>
          </div>
          <div class="setup__form">
            <p class="setup__desc">{{ info.description }}</p>
            <div v-if="sizeOptions.length > 1" class="k-field">
              <span>{{ t('overview.picker.width') }}</span>
              <UiSegmented v-model="draft.size" class="setup__seg" :options="sizeOptions" size="sm" :label="t('overview.picker.width')" />
            </div>
            <WidgetOptions v-if="info.fields" v-model="draft.options" :fields="info.fields" />
            <p v-else class="setup__desc">{{ t('overview.picker.noSettings') }}</p>
            <div class="setup__actions">
              <UiButton variant="ghost" @click="picked = null">{{ t('common.back') }}</UiButton>
              <UiButton variant="primary" @click="add"><Plus />{{ t('overview.picker.addToOverview') }}</UiButton>
            </div>
          </div>
        </div>
      </Transition>
    </div>
  </UiModal>
</template>

<style scoped>
.cat {
  display: flex;
  flex-direction: column;
  height: min(780px, calc(100dvh - 140px));
}

.cat__head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 16px 16px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.cat__head h2 {
  flex: 1;
  min-width: 0;
  font-size: 17px;
  font-weight: 500;
}

.cat__search {
  width: 260px;
}

.cat__x {
  display: grid;
  flex: none;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.cat__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

/* ——— Catalog ——— */
.cat__body {
  display: grid;
  flex: 1;
  grid-template-columns: 200px minmax(0, 1fr);
  min-height: 0;
}

.cat__cats {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 14px 12px;
  border-right: 1px solid var(--border-hairline);
}

.cat__cat {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 34px;
  padding: 0 10px;
  border-radius: 9px;
  font-size: 13.5px;
  text-align: left;
  white-space: nowrap;
  transition: background 0.12s;
}

.cat__cat small {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.cat__cat:hover {
  background: var(--hover-bg);
}

.cat__cat.is-on {
  background: var(--active-bg);
  font-weight: 500;
}

.cat__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  align-content: start;
  gap: 10px;
  padding: 16px 18px 20px;
  overflow-y: auto;
}

.cat__empty {
  grid-column: 1 / -1;
  padding: 40px 0;
  font-size: 13.5px;
  text-align: center;
  color: var(--color-slate-gray);
}

.item {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 10px 10px 14px;
  border-radius: 14px;
  text-align: left;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s, transform 0.15s;
}

.item:hover:not(:disabled) {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.item:active:not(:disabled) {
  transform: scale(0.99);
}

.item.is-taken {
  cursor: default;
  opacity: 0.6;
}

.item__text {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 0 4px;
}

.item__text b {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 14px;
  font-weight: 500;
}

.item__text b svg {
  color: var(--color-slate-gray);
}

.item__text small {
  font-size: 12.5px;
  line-height: 1.4;
  color: var(--color-slate-gray);
}

.item__add {
  position: absolute;
  top: 16px;
  right: 16px;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  opacity: 0;
  transform: scale(0.8);
  transition: opacity 0.15s, transform 0.15s;
}

.item:hover .item__add,
.item:focus-visible .item__add {
  opacity: 1;
  transform: none;
}

.item__taken {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 4px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

/* ——— Schematic previews ——— */
.pv {
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 6px;
  height: 92px;
  padding: 14px 16px;
  overflow: hidden;
  border-radius: 10px;
  background: var(--color-paper-white);
  --pv-ink: var(--line-strong);
}

.pv svg {
  width: 100%;
  overflow: visible;
}

.pv path {
  fill: none;
  stroke: var(--color-ink-black);
  stroke-width: 1.6;
  vector-effect: non-scaling-stroke;
}

.pv path.is-2 {
  stroke: var(--blue-muted);
}

.pv--stat b {
  width: 46%;
  height: 16px;
  border-radius: 4px;
  background: var(--color-ink-black);
}

.pv--stat i {
  width: 28%;
  height: 6px;
  border-radius: 3px;
  background: var(--status-ok);
  opacity: 0.6;
}

.pv--stat svg {
  height: 22px;
}

.pv--chart svg {
  height: 60px;
}

.pv--bars span {
  height: 7px;
  border-radius: 4px;
  background: var(--color-ink-black);
  opacity: 0.75;
}

.pv--bars span:first-child {
  background: var(--status-crit);
  opacity: 1;
}

.pv--tiles {
  display: grid;
  grid-template-columns: repeat(6, 1fr);
  gap: 4px;
  align-content: center;
}

.pv--tiles span {
  height: 24px;
  border-radius: 4px;
  background: var(--green-bg);
}

.pv--tiles span.is-warn {
  background: var(--warn-soft);
}

.pv--tiles span.is-crit {
  background: var(--crit-soft);
}

.pv--list span {
  display: flex;
  align-items: center;
  gap: 6px;
}

.pv--list i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--status-ok);
}

.pv--list i.is-crit {
  background: var(--status-crit);
}

.pv--list b {
  flex: 1;
  height: 6px;
  border-radius: 3px;
  background: var(--pv-ink);
}

.pv--stats {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 10px;
  align-content: center;
}

.pv--stats span {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.pv--stats b {
  width: 70%;
  height: 12px;
  border-radius: 3px;
  background: var(--color-ink-black);
}

.pv--stats i {
  height: 5px;
  border-radius: 3px;
  background: var(--pv-ink);
}

.pv--meters span {
  height: 6px;
  border-radius: 3px;
  background: var(--line-soft);
}

.pv--meters i {
  display: block;
  height: 100%;
  border-radius: 3px;
  background: var(--color-ink-black);
  opacity: 0.7;
}

.pv--log {
  gap: 5px;
}

.pv--log span {
  height: 6px;
  border-left: 2px solid var(--pv-ink);
  background: var(--pv-ink);
  opacity: 0.6;
}

.pv--log span.is-crit {
  border-left-color: var(--status-crit);
  background: var(--crit-soft);
  opacity: 1;
}

.pv--links {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
  align-content: center;
}

.pv--links span {
  height: 22px;
  border-radius: 6px;
  background: var(--surface-card-mist);
  box-shadow: inset 0 0 0 1px var(--line);
}

.pv--text {
  background: var(--orange-bg);
  --pv-ink: var(--warn-soft);
}

.pv--text span {
  height: 6px;
  border-radius: 3px;
  background: var(--pv-ink);
}

.pv--text span.is-short {
  width: 60%;
}

/* ——— Setup ——— */
.setup {
  display: grid;
  flex: 1;
  grid-template-columns: minmax(0, 1.25fr) minmax(300px, 1fr);
  min-height: 0;
}

.setup__preview {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 18px 20px;
  overflow: auto;
  background: var(--color-fog-white);
}

.setup__preview > small {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.setup__frame {
  width: 100%;
  margin: auto 0;
  pointer-events: none;
}

.setup__frame.is-sm {
  max-width: 340px;
}

.setup__frame.is-md {
  max-width: 480px;
}

.setup__form {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 20px 24px;
  overflow-y: auto;
}

.setup__desc {
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.setup__seg {
  align-self: flex-start;
}

.setup__actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: auto;
  padding-top: 8px;
}

.cat-step-enter-active,
.cat-step-leave-active {
  transition: opacity 0.15s, transform 0.2s var(--ease-out);
}

.cat-step-enter-from {
  opacity: 0;
  transform: translateX(8px);
}

.cat-step-leave-to {
  opacity: 0;
}

@media (max-width: 639.98px) {
  .cat {
    height: calc(100dvh - 24px);
  }
}

@media (max-width: 760px) {
  .cat__head {
    flex-wrap: wrap;
    padding: 14px 14px 12px 18px;
  }
  .cat__search {
    order: 3;
    width: 100%;
  }
  .cat__body {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: auto minmax(0, 1fr);
  }
  .cat__cats {
    flex-direction: row;
    padding: 10px 14px;
    overflow-x: auto;
    border-right: 0;
    border-bottom: 1px solid var(--border-hairline);
    scrollbar-width: none;
  }
  .cat__grid {
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 200px), 1fr));
    padding: 14px;
  }
  .setup {
    grid-template-columns: minmax(0, 1fr);
    overflow-y: auto;
  }
  .setup__preview,
  .setup__form {
    overflow: visible;
  }
  .setup__form {
    padding: 18px;
  }
}
</style>
