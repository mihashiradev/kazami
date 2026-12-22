<script setup>
import { ref, watch, nextTick } from 'vue'
import { useRouter } from 'vue-router'
import { CornerDownLeft } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiKbd from '@/components/ui/UiKbd.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import { useLayout } from '@/composables/useLayout'
import { useSearch } from '@/composables/useSearch'
import { highlight } from '@/lib/search'
import { t } from '@/i18n'

const router = useRouter()
const { paletteOpen } = useLayout()

const query = ref('')
const active = ref(0)
const input = ref(null)
const list = ref(null)
const { results, flat, busy, failed } = useSearch(query, paletteOpen)

watch(query, () => (active.value = 0))

watch(paletteOpen, async (open) => {
  if (!open) return
  query.value = ''
  active.value = 0
  await nextTick()
  input.value?.focus()
})

function scrollToActive() {
  nextTick(() => list.value?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' }))
}

function move(step) {
  const n = flat.value.length
  if (!n) return
  active.value = (active.value + step + n) % n
  scrollToActive()
}

function go(item) {
  if (!item) return
  paletteOpen.value = false
  router.push(item.to)
}

function onKey(e) {
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    move(1)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    move(-1)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    go(flat.value[active.value])
  }
}
</script>

<template>
  <UiModal v-model:open="paletteOpen" :label="t('common.search')" :width="640">
    <div class="palette">
      <UiSearchInput
        ref="input"
        v-model="query"
        size="lg"
        :placeholder="t('search.placeholder')"
        :aria-label="t('common.search')"
        aria-controls="palette-results"
        @keydown="onKey"
      >
        <template #end><UiKbd class="hide-sm">esc</UiKbd></template>
      </UiSearchInput>

      <div id="palette-results" ref="list" class="palette__results" role="listbox">
        <Transition name="palette-swap" mode="out-in">
          <div v-if="results.length" :key="query ? 'q' : 'idle'" class="palette__groups">
            <section v-for="g in results" :key="g.label" class="palette__group">
              <div class="palette__group-title">{{ g.label }}</div>
              <TransitionGroup tag="ul" name="palette-item">
                <li v-for="item in g.items" :key="item.id" :style="{ '--i': item.index }">
                  <button
                    type="button"
                    role="option"
                    class="palette__item"
                    :class="{ 'is-active': item.index === active }"
                    :data-active="item.index === active"
                    :aria-selected="item.index === active"
                    @mousemove="active = item.index"
                    @click="go(item)"
                  >
                    <span class="palette__icon">
                      <UiLetterBadge v-if="item.badge" :letter="item.badge.letter" :tint="item.badge.tint" size="sm" />
                      <component :is="item.icon" v-else />
                    </span>
                    <span class="palette__text">
                      <span class="palette__title">
                        <template v-for="(part, k) in highlight(item.title, query)" :key="k">
                          <mark v-if="part.hit">{{ part.text }}</mark><template v-else>{{ part.text }}</template>
                        </template>
                      </span>
                      <span class="palette__subtitle">{{ item.subtitle }}</span>
                    </span>
                    <UiStatusDot v-if="item.status" :status="item.status" class="palette__status" />
                    <CornerDownLeft class="palette__enter" aria-hidden="true" />
                  </button>
                </li>
              </TransitionGroup>
            </section>
          </div>
          <div v-else key="empty" class="palette__empty" :aria-busy="busy">
            {{ busy ? t('search.busy') : t('search.noResults', { query }) }}
          </div>
        </Transition>
        <p v-if="failed" class="palette__failed" role="alert">{{ failed }}</p>
      </div>

      <footer class="palette__foot hide-sm">
        <span><UiKbd>↑</UiKbd><UiKbd>↓</UiKbd> {{ t('search.select') }}</span>
        <span><UiKbd>↵</UiKbd> {{ t('search.open') }}</span>
        <span><UiKbd>Ctrl</UiKbd><UiKbd>K</UiKbd> {{ t('search.anywhere') }}</span>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.palette {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.palette :deep(.ui-search) {
  border-bottom: 1px solid var(--border-hairline);
}

.palette__results {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 6px 8px 8px;
  overscroll-behavior: contain;
}

.palette__group {
  padding-top: 6px;
}

.palette__group-title {
  padding: 6px 10px 4px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.palette__item {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  min-height: 48px;
  padding: 6px 10px;
  border-radius: 12px;
  text-align: left;
  transition: background 0.12s;
}

.palette__item.is-active {
  background: var(--surface-card-mist);
}

.palette__icon {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 9px;
  background: var(--color-fog-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  color: var(--color-ink-mid);
}

.palette__icon svg {
  width: 16px;
  height: 16px;
  stroke-width: 1.6;
}

.palette__text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.palette__title {
  font-size: 14px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.palette__title mark {
  background: var(--color-blush-peach);
  color: var(--color-sienna-brown);
  border-radius: 3px;
  padding: 0 1px;
}

.palette__subtitle {
  font-size: 12px;
  color: var(--color-ash-gray);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.palette__enter {
  width: 15px;
  height: 15px;
  flex: none;
  color: var(--color-slate-gray);
  opacity: 0;
  transform: translateX(-4px);
  transition: opacity 0.15s, transform 0.15s var(--ease-out);
}

.palette__item.is-active .palette__enter {
  opacity: 1;
  transform: none;
}

.palette__empty {
  padding: 36px 16px;
  text-align: center;
  font-size: 14px;
  color: var(--color-slate-gray);
}

.palette__foot {
  display: flex;
  gap: 18px;
  padding: 10px 16px;
  border-top: 1px solid var(--border-hairline);
  background: var(--color-fog-white);
  font-size: 12px;
  color: var(--color-slate-gray);
}

.palette__foot span {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

/* Results animation: groups change, rows slide in one after another */
.palette-swap-enter-active,
.palette-swap-leave-active {
  transition: opacity 0.12s ease;
}

.palette-swap-enter-from,
.palette-swap-leave-to {
  opacity: 0;
}

.palette-item-enter-active {
  transition: opacity 0.22s ease, transform 0.26s var(--ease-out);
  transition-delay: calc(min(var(--i), 8) * 18ms);
}

.palette-item-enter-from {
  opacity: 0;
  transform: translateY(6px);
}

.palette-item-leave-active {
  display: none;
}

.palette-item-move {
  transition: transform 0.2s var(--ease-out);
}

.palette__failed {
  padding: 8px 12px;
  font-size: 12.5px;
  color: var(--status-crit);
}
</style>
