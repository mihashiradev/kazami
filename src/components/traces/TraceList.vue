<script setup>
import { computed } from 'vue'
import { CircleAlert } from 'lucide-vue-next'
import { num } from '@/lib/format'
import { stamp } from '@/lib/time'
import { spanText, traceLink } from '@/lib/traces'
import { t } from '@/i18n'

// The found traces. The bar is the duration relative to the longest in the list, its colors show how long each service worked itself
const props = defineProps({
  items: { type: Array, required: true },
  colors: { type: Map, required: true },
})
const longest = computed(() => Math.max(1, ...props.items.map((x) => x.took)))
const rows = computed(() =>
  props.items.map((x) => {
    const head = x.root ?? x.found
    const own = x.services.reduce((n, s) => n + s.own, 0) || 1
    return {
      ...x, head,
      // The match is not the first span but a nested one: say which
      inner: x.root && x.found.id !== x.root.id ? x.found : null,
      to: traceLink(x.id, x.root && x.found.id === x.root.id ? null : x.found.id),
      width: `${Math.max(2, Math.sqrt(x.took / longest.value) * 100)}%`, // root: short requests stay visible next to a long one
      parts: x.services.map((s) => ({ ...s, width: `${(s.own / own) * 100}%` })),
      title: x.services.map((s) => `${s.service} — ${spanText(s.own)}`).join('\n'),
    }
  }),
)
</script>

<template>
  <ul class="tl">
    <li v-for="x in rows" :key="x.id">
      <RouterLink :to="x.to" class="tl__row" :class="{ 'is-bad': x.errors }">
        <span class="tl__time tnum">{{ stamp(x.start, { sec: true }) }}</span>
        <span class="tl__what">
          <span class="tl__name"><i :style="{ background: colors.get(x.head.service) }" aria-hidden="true" /><b>{{ x.head.name }}</b><small>{{ x.head.service }}</small></span>
          <span v-if="x.inner" class="tl__inner"><i :style="{ background: colors.get(x.inner.service) }" aria-hidden="true" />{{ x.inner.service }} · {{ x.inner.name }} · <span class="tnum">{{ spanText(x.inner.took) }}</span></span>
          <span v-else-if="!x.root" class="tl__inner">{{ t('traces.list.noRoot') }}</span>
        </span>
        <span class="tl__bar" :title="x.title"><span :style="{ width: x.width }"><i v-for="p in x.parts" :key="p.service" :style="{ width: p.width, background: colors.get(p.service) }" /></span></span>
        <span class="tl__took tnum">{{ spanText(x.took) }}</span>
        <span class="tl__count tnum">{{ t('traces.list.spans', { n: num(x.spans) }, x.spans) }}</span>
        <span class="tl__bad tnum"><template v-if="x.errors"><CircleAlert :size="13" aria-hidden="true" />{{ t('traces.list.errors', { n: num(x.errors) }, x.errors) }}</template></span>
      </RouterLink>
    </li>
  </ul>
</template>

<style scoped>
.tl {
  margin: 0;
  padding: 0 6px 8px;
  list-style: none;
}

.tl__row {
  display: grid;
  grid-template-columns: max-content minmax(180px, 1.15fr) minmax(90px, 1fr) 72px 86px 84px;
  gap: 14px;
  align-items: center;
  min-height: 42px;
  padding: 6px 10px;
  border-radius: 10px;
  font-size: 13px;
  transition: background 0.12s;
}

.tl__row:hover {
  background: var(--active-bg);
}

.tl__time {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.tl__what {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.tl__name {
  display: flex;
  align-items: baseline;
  gap: 7px;
  min-width: 0;
}

.tl__name i,
.tl__inner i {
  flex: none;
  align-self: center;
  width: 8px;
  height: 8px;
  border-radius: 3px;
}

.tl__name b {
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tl__name small {
  flex: none;
  max-width: 45%;
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-ash-gray);
}

.tl__inner {
  display: flex;
  gap: 6px;
  align-items: center;
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

.tl__inner i {
  width: 6px;
  height: 6px;
}

.tl__bar {
  display: block;
  height: 8px;
}

.tl__bar > span {
  display: flex;
  gap: 1px;
  height: 100%;
  overflow: hidden;
  border-radius: 3px;
}

.tl__bar i {
  flex: none;
  min-width: 1px;
}

.tl__took {
  font-weight: 500;
  text-align: right;
}

.tl__count {
  font-size: 12px;
  text-align: right;
  color: var(--color-slate-gray);
}

.tl__bad {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  white-space: nowrap;
  color: var(--crit-text);
}

@container (max-width: 820px) {
  .tl__row {
    grid-template-columns: max-content minmax(0, 1fr) 72px 84px;
  }

  .tl__bar,
  .tl__count {
    display: none;
  }
}

@container (max-width: 520px) {
  .tl__row {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 2px 12px;
    padding: 9px 10px;
  }

  .tl__what {
    grid-row: 1;
    grid-column: 1;
  }

  .tl__took {
    grid-row: 1;
    grid-column: 2;
  }

  .tl__time {
    grid-row: 2;
    grid-column: 1;
  }

  .tl__bad {
    grid-row: 2;
    grid-column: 2;
  }
}
</style>
