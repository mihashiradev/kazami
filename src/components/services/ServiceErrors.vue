<script setup>
import { computed } from 'vue'
import { LEVEL_LABEL } from '@/lib/logFields'
import { num } from '@/lib/format'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Frequent errors and warnings over the period: similar lines are folded, bar length is the share of repeats
const props = defineProps({
  lines: { type: Array, required: true }, // [{ key, level, msg, n, last }]
  query: { type: Object, required: true }, // this service's filters in "Logs"
})
const most = computed(() => Math.max(1, ...props.lines.map((l) => l.n)))
</script>

<template>
  <section class="se">
    <header>
      <h2>{{ t('services.page.frequent') }}</h2>
      <RouterLink :to="{ path: '/logs', query }">{{ t('containers.page.inExplorer') }}</RouterLink>
    </header>
    <ul v-if="lines.length">
      <li v-for="l in lines" :key="l.key" :class="`is-${l.level}`">
        <RouterLink :to="{ path: '/logs', query: { ...query, level: l.level } }">
          <span class="se__n tnum" :title="LEVEL_LABEL[l.level]"><i :style="{ width: `${Math.max(4, (l.n / most) * 100)}%` }" /><b>{{ num(l.n) }}</b></span>
          <code>{{ l.msg }}</code>
          <time class="tnum">{{ stamp(l.last) }}</time>
        </RouterLink>
      </li>
    </ul>
    <p v-else>{{ t('services.page.noErrors') }}</p>
  </section>
</template>

<style scoped>
.se {
  container-type: inline-size;
  min-width: 0;
  padding: 16px 12px 10px 20px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.se header {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 12px;
  margin-bottom: 8px;
}

.se h2 {
  font-size: 15px;
  font-weight: 500;
}

.se header a,
.se p {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.se header a:hover {
  color: var(--color-ink-black);
}

.se p {
  padding-bottom: 6px;
}

.se li {
  border-top: 1px solid var(--line);
}

.se li a {
  display: grid;
  grid-template-columns: 92px minmax(0, 1fr) auto;
  gap: 16px;
  align-items: center;
  min-height: 34px;
  margin: 0 -8px;
  padding: 0 8px;
  border-radius: 8px;
}

.se li a:hover {
  background: var(--color-paper-white);
}

.se__n {
  position: relative;
  display: flex;
  align-items: center;
  height: 20px;
}

.se__n i {
  position: absolute;
  inset: 0 auto 0 0;
  border-radius: 5px;
  background: color-mix(in srgb, var(--status-warn) 22%, transparent);
}

.is-error .se__n i {
  background: color-mix(in srgb, var(--status-crit) 20%, transparent);
}

.se__n b {
  position: relative;
  padding-left: 8px;
  font-size: 12.5px;
  font-weight: 500;
}

.se code {
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.se time {
  font-size: 12px;
  color: var(--color-slate-gray);
}

@container (max-width: 560px) {
  .se li a {
    grid-template-columns: 56px minmax(0, 1fr);
    gap: 10px;
    padding: 6px 8px;
  }

  .se code {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .se time {
    display: none;
  }
}
</style>
