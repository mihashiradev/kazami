<script setup>
import { computed, reactive } from 'vue'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// Explorer facets: level, source type, project, host, source name.
// Within a group the selected values are combined (or), between groups they intersect (and).
// A value's counter takes the other filters into account, but not its own group's filter,
// so you see at once how many lines the choice will add.
const props = defineProps({
  facets: { type: Array, required: true }, // [{ key, label, items: [{ value, label, count, swatch?, selected }] }]
})
const emit = defineEmits(['toggle', 'clear'])

const LIMIT = 7
const open = reactive({})

// A section without values is not shown
const shown = computed(() => props.facets.filter((f) => f.items.length))
</script>

<template>
  <nav class="facets" :aria-label="t('logs.facets.aria')">
    <section v-for="f in shown" :key="f.key" class="facet">
      <header class="facet__head">
        <h3>{{ f.label }}</h3>
        <button v-if="f.items.some((i) => i.selected)" type="button" class="facet__clear" @click="emit('clear', f.key)">
          {{ t('logs.facets.reset') }}
        </button>
      </header>
      <ul>
        <li v-for="i in open[f.key] ? f.items : f.items.slice(0, LIMIT)" :key="i.value">
          <button
            type="button"
            class="facet__item"
            :class="{ 'is-on': i.selected, 'is-zero': !i.count }"
            :aria-pressed="i.selected"
            @click="emit('toggle', f.key, i.value)"
          >
            <span class="facet__check" aria-hidden="true" />
            <i v-if="i.swatch" class="facet__swatch" :class="`is-${i.swatch}`" aria-hidden="true" />
            <span class="facet__label" :title="i.label">{{ i.label }}</span>
            <span class="facet__count tnum">{{ num(i.count) }}</span>
          </button>
        </li>
      </ul>
      <button v-if="f.items.length > LIMIT" type="button" class="facet__more" @click="open[f.key] = !open[f.key]">
        {{ open[f.key] ? t('logs.facets.collapse') : t('logs.facets.more', { n: f.items.length - LIMIT }) }}
      </button>
    </section>
  </nav>
</template>

<style scoped>
.facets {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.facet__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  margin-bottom: 4px;
  padding: 0 8px;
}

.facet__head h3 {
  font-size: 11.5px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.facet__clear,
.facet__more {
  font-size: 11.5px;
  color: var(--color-ash-gray);
  transition: color 0.15s;
}

.facet__clear:hover,
.facet__more:hover {
  color: var(--color-ink-black);
}

.facet__more {
  margin: 2px 0 0 8px;
}

.facet ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.facet__item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  height: 28px;
  padding: 0 8px;
  border-radius: 8px;
  font-size: 12.5px;
  text-align: left;
  transition: background 0.12s;
}

.facet__item:hover {
  background: var(--hover-bg);
}

.facet__item.is-zero {
  color: var(--color-smoke-gray);
}

.facet__check {
  flex: none;
  width: 13px;
  height: 13px;
  border-radius: 4px;
  box-shadow: inset 0 0 0 1.25px var(--neutral);
  transition: background 0.15s, box-shadow 0.15s;
}

.facet__item.is-on .facet__check {
  background: var(--color-ink-black)
    url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 12 12'%3E%3Cpath d='M3 6.2 5 8l4-4.4' fill='none' stroke='white' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E")
    center / 11px no-repeat;
  box-shadow: none;
}

.facet__swatch {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

.is-error { background: var(--status-crit); }
.is-warn { background: var(--status-warn); }
.is-info { background: var(--neutral); }
.is-debug { background: var(--line-strong); }

.facet__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.facet__count {
  font-size: 11.5px;
  color: var(--color-ash-gray);
}
</style>
