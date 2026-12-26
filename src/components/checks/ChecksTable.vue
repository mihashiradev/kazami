<script setup>
import { computed } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import DayBars from './DayBars.vue'
import { KINDS, certText, dayCells, msText, percent } from '@/lib/checks'
import { duration } from '@/lib/format'
import { t } from '@/i18n'

// Checks: whether the address answers, how the last 30 days went and how long the certificate has left
const props = defineProps({
  groups: { type: Array, required: true }, // [{ key, project, rows }]; project: null means no heading
  hideProject: { type: Boolean, default: false },
})
// None has a certificate, so the column would be empty
const hasCert = computed(() => props.groups.some((g) => g.rows.some((c) => c.cert)))
const who = (c) => c.host || t('checks.hub')
const under = (c) => c.reason || (c.stateKey === 'down' ? '' : null)
const bare = (target) => target.replace(/^https?:\/\//, '').replace(/\/$/, '')
</script>

<template>
  <div class="ct" :class="{ 'no-cert': !hasCert }" role="table" :aria-label="t('checks.list.title')">
    <div class="ct-row ct-head" role="row">
      <span role="columnheader">{{ t('checks.col.check') }}</span>
      <span role="columnheader" class="col-from">{{ t('checks.col.from') }}</span>
      <span role="columnheader">{{ t('checks.col.state') }}</span>
      <span role="columnheader" class="col-days">{{ t('checks.col.days') }}</span>
      <span role="columnheader" class="is-num col-ms">{{ t('checks.col.ms') }}</span>
      <span v-if="hasCert" role="columnheader" class="is-num col-cert">{{ t('checks.col.cert') }}</span>
      <span />
    </div>

    <section v-for="g in groups" :key="g.key" role="rowgroup">
      <p v-if="g.project" class="ct-group"><UiLetterBadge :letter="g.project.letter" :tint="g.project.tint" size="xs" /><strong>{{ g.project.name }}</strong><span class="tnum">{{ g.rows.length }}</span></p>
      <RouterLink v-for="c in g.rows" :key="c.id" :to="`/checks/${c.id}`" class="ct-row ct-item" :class="{ 'is-quiet': c.stateKey === 'paused' }" role="row">
        <span class="ct-name" role="cell">
          <UiStatusDot :status="c.dot" />
          <component :is="KINDS[c.kind].icon" class="ct-icon" :size="16" :stroke-width="1.6" aria-hidden="true" />
          <span class="ct-title"><strong>{{ c.name }}</strong><small :title="c.target">{{ bare(c.target) }}</small></span>
        </span>
        <span class="ct-from col-from" role="cell">
          <UiLetterBadge v-if="!hideProject && !g.project" :letter="c.project.letter" :tint="c.project.tint" size="xs" :title="c.project.name" />
          <span>{{ who(c) }}</span>
        </span>
        <span class="ct-state" role="cell">
          <UiBadge :tone="c.tone">{{ c.label }}<template v-if="c.stateKey === 'down' && c.since"> · {{ duration((Date.now() - c.since) / 60_000) }}</template></UiBadge>
          <small v-if="under(c)" :title="c.reason">{{ c.reason }}</small>
        </span>
        <span class="ct-days col-days" role="cell">
          <DayBars :cells="dayCells(c.days, 30, c.today)" :label="percent(c.uptime)" />
          <b class="tnum">{{ percent(c.uptime) }}</b>
        </span>
        <span class="is-num tnum col-ms" role="cell">{{ msText(c.ms) }}</span>
        <span v-if="hasCert" class="is-num tnum col-cert" :class="c.cert && `is-${c.cert.tone}`" role="cell">{{ c.cert ? certText(c.cert) : '—' }}</span>
        <ChevronRight class="ct-go" :size="15" aria-hidden="true" />
      </RouterLink>
    </section>
  </div>
</template>

<style scoped>
.ct {
  container-type: inline-size;
  padding: 6px 8px 8px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.ct-row {
  display: grid;
  grid-template-columns: minmax(200px, 1.2fr) minmax(90px, 0.45fr) minmax(170px, 0.9fr) minmax(240px, 1.25fr) 76px 92px 16px;
  align-items: center;
  gap: 20px;
  padding: 0 12px;
}

.no-cert .ct-row {
  grid-template-columns: minmax(200px, 1.2fr) minmax(90px, 0.45fr) minmax(170px, 0.9fr) minmax(240px, 1.25fr) 76px 16px;
}

.ct-head {
  position: sticky;
  top: 56px;
  z-index: 2;
  height: 34px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
  background: var(--surface-card-mist);
}

.ct-group {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 38px;
  margin-top: 6px;
  padding: 4px 12px;
  border-radius: 10px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
  background: rgb(var(--lift) / 0.55);
}

.ct-group strong {
  font-weight: 500;
  color: var(--color-ink-black);
}

.ct-item {
  min-height: 56px;
  padding-block: 7px;
  border-radius: 10px;
  font-size: 13px;
  transition: background 0.12s;
}

.ct-item + .ct-item {
  box-shadow: 0 -1px 0 var(--line);
}

.ct-item:hover,
.ct-item:hover + .ct-item {
  box-shadow: none;
}

.ct-item:hover {
  background: var(--color-paper-white);
}

.ct-item.is-quiet strong {
  color: var(--color-slate-gray);
}

.ct-name,
.ct-from {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}

.ct-icon {
  flex: none;
  color: var(--color-ink-mid);
}

.ct-title,
.ct-state {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.ct-state {
  align-items: flex-start;
  gap: 3px;
}

.ct-title strong {
  font-weight: 500;
}

.ct-title strong,
.ct small,
.ct-from > span:last-child {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ct small {
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.ct-days {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 62px;
  align-items: center;
  gap: 14px;
}

.ct-days b {
  font-weight: 400;
  text-align: right;
  white-space: nowrap;
}

.is-num {
  text-align: right;
  white-space: nowrap;
}

.ct-item .is-warn {
  color: var(--warn-text);
}

.ct-item .is-crit {
  color: var(--crit-text);
}

.ct-go {
  color: var(--color-smoke-gray);
}

.ct-item:hover .ct-go {
  color: var(--color-ink-black);
}

@container (max-width: 1080px) {
  .ct-row {
    grid-template-columns: minmax(180px, 1.2fr) minmax(150px, 0.8fr) minmax(200px, 1fr) 72px 84px 16px;
    gap: 14px;
  }

  .no-cert .ct-row {
    grid-template-columns: minmax(180px, 1.2fr) minmax(150px, 0.8fr) minmax(200px, 1fr) 72px 16px;
  }

  .col-from {
    display: none;
  }
}

@container (max-width: 780px) {
  .ct-head {
    display: none;
  }

  .ct-row,
  .no-cert .ct-row {
    grid-template-columns: minmax(0, 1fr) auto 14px;
    gap: 8px 12px;
    padding: 10px 8px;
  }

  .ct-item > .col-ms,
  .ct-item > .col-cert {
    display: none;
  }

  .ct-state {
    align-items: flex-end;
    max-width: 44cqi;
  }

  .ct-go {
    grid-row: 1;
    grid-column: 3;
  }

  .ct-days {
    grid-row: 2;
    grid-column: 1 / -1;
    padding-left: 18px;
  }
}
</style>
