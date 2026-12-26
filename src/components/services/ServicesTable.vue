<script setup>
import { computed, reactive } from 'vue'
import { ChevronDown, ChevronRight, Plug } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import { bytesMb, num } from '@/lib/format'
import { iconOf, typeLabel } from '@/lib/services'
import { t } from '@/i18n'

// Services in groups. System ones are collapsed until the person searches (expand): there are many,
// and without this they would hide databases and applications
const props = defineProps({
  groups: { type: Array, required: true },
  expand: { type: Boolean, default: false },
  hideProject: { type: Boolean, default: false },
  canConnect: { type: Function, default: () => false }, // whether the project's programs can be connected
})
defineEmits(['connect'])

const toggled = reactive({}) // group key → whether it is open, if the person decided
const isOpen = (g) => toggled[g.key] ?? (props.expand || !g.folded)
const toggle = (g) => (toggled[g.key] = !isOpen(g))

// No service has its own readings or failures, so the column would be empty
const offered = (s) => s.metrics === 'off' && s.tone !== 'muted' && props.canConnect(s.project.id)
const hasMain = computed(() => props.groups.some((g) => g.rows.some((s) => s.main.length || s.reason || offered(s))))

const under = (s) => [s.stack, s.versions.join(', ') || typeLabel(s)].filter(Boolean).join(' · ')
const where = (s) => (s.hosts.length > 2 || !s.hosts.length ? (s.hosts.length ? t('services.hosts', s.hosts.length) : 'OTLP') : s.hosts.join(', '))
</script>

<template>
  <div class="st" :class="{ 'no-main': !hasMain }" role="table" :aria-label="t('services.list.title')">
    <div class="st-row st-head" role="row">
      <span role="columnheader">{{ t('services.col.service') }}</span>
      <span role="columnheader" class="col-where">{{ t('services.col.where') }}</span>
      <span role="columnheader">{{ t('services.col.state') }}</span>
      <span v-if="hasMain" role="columnheader" class="col-main">{{ t('services.col.main') }}</span>
      <span role="columnheader" class="is-num">{{ t('services.col.cpu') }}</span>
      <span role="columnheader" class="is-num">{{ t('services.col.memory') }}</span>
      <span />
    </div>

    <section v-for="g in groups" :key="g.key" role="rowgroup">
      <button v-if="g.label" type="button" class="st-group" :aria-expanded="isOpen(g)" @click="toggle(g)">
        <component :is="isOpen(g) ? ChevronDown : ChevronRight" :size="14" aria-hidden="true" />
        <UiLetterBadge v-if="g.project" :letter="g.project.letter" :tint="g.project.tint" size="xs" />
        <strong>{{ g.label }}</strong>
        <span class="tnum">{{ g.rows.length }}</span>
        <UiBadge v-if="g.problems" tone="warn">{{ t('services.problemsN', { n: g.problems }) }}</UiBadge>
      </button>

      <template v-if="!g.label || isOpen(g)">
        <RouterLink v-for="s in g.rows" :key="s.id" :to="`/services/${s.id}`" class="st-row st-item" :class="{ 'is-quiet': s.tone === 'muted' }" role="row">
          <span class="st-name" role="cell">
            <UiStatusDot :status="s.dot" />
            <component :is="iconOf(s)" class="st-icon" :size="16" :stroke-width="1.6" aria-hidden="true" />
            <span class="st-title">
              <strong>{{ s.name }}</strong>
              <small>{{ under(s) }}<span v-if="s.hosts.length" class="st-host"> · {{ where(s) }}</span></small>
            </span>
          </span>
          <span class="st-where col-where" role="cell" :title="s.hosts.join(', ')">
            <UiLetterBadge v-if="!hideProject" :letter="s.project.letter" :tint="s.project.tint" size="xs" :title="s.project.name" />
            <span>{{ where(s) }}</span>
          </span>
          <span class="st-state" role="cell">
            <UiBadge :tone="s.tone">{{ s.label }}</UiBadge>
            <small v-if="s.total > 1" class="tnum">{{ s.origin === 'otlp' ? t('services.instancesN', s.total) : t('services.running', { n: s.running, total: s.total }) }}</small>
          </span>
          <span v-if="hasMain" class="st-main col-main" role="cell">
            <template v-if="s.main.length">
              <span v-for="m in s.main.slice(0, 2)" :key="m.key">
                <b class="tnum" :class="`is-${m.level ?? 'ok'}`">{{ m.value }}<template v-if="m.unit">{{ m.unit.startsWith('/') ? '' : ' ' }}{{ m.unit }}</template></b>
                <small>{{ m.label }}</small>
              </span>
            </template>
            <small v-else-if="s.reason" class="st-reason" :title="s.reason">{{ s.reason }}</small>
            <button v-else-if="offered(s)" type="button" class="st-connect" @click.prevent="$emit('connect', s)">
              <Plug :size="13" aria-hidden="true" />{{ t('services.offer.short') }}
            </button>
          </span>
          <span class="is-num tnum" role="cell">{{ s.cpu == null ? '—' : `${num(s.cpu, 1)} %` }}</span>
          <span class="is-num tnum" role="cell">{{ bytesMb(s.mem) }}</span>
          <ChevronRight class="st-go" :size="15" aria-hidden="true" />
        </RouterLink>
      </template>
    </section>
  </div>
</template>

<style scoped>
.st {
  container-type: inline-size;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  padding: 6px 8px 8px;
}

.st-row {
  display: grid;
  grid-template-columns: minmax(200px, 1.3fr) minmax(130px, 0.8fr) 120px minmax(230px, 1.2fr) 64px 76px 16px;
  align-items: center;
  gap: 16px;
  padding: 0 12px;
}

.no-main .st-row {
  grid-template-columns: minmax(200px, 1.6fr) minmax(130px, 1fr) minmax(120px, 0.6fr) 90px 90px 16px;
}

.st-head {
  position: sticky;
  top: 56px;
  z-index: 2;
  height: 34px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
  background: var(--surface-card-mist);
}

.st-group {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 38px;
  margin-top: 6px;
  padding: 4px 12px;
  border-radius: 10px;
  font-size: 12.5px;
  text-align: left;
  color: var(--color-slate-gray);
  background: rgb(var(--lift) / 0.55);
}

.st-group strong {
  font-weight: 500;
  color: var(--color-ink-black);
}

.st-item {
  min-height: 52px;
  padding-block: 6px;
  border-radius: 10px;
  font-size: 13px;
  transition: background 0.12s;
}

.st-item + .st-item {
  box-shadow: 0 -1px 0 var(--line);
}

.st-item:hover,
.st-item:hover + .st-item {
  box-shadow: none;
}

.st-item:hover {
  background: var(--color-paper-white);
}

.st-item.is-quiet strong {
  color: var(--color-slate-gray);
}

.st-name,
.st-where {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}

.st-icon {
  flex: none;
  color: var(--color-ink-mid);
}

.st-title {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.st-title strong {
  font-weight: 500;
}

.st-title strong,
.st-title small,
.st-where span:last-child {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.st small {
  font-size: 11.5px;
  color: var(--color-slate-gray);
}

.st-state {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
}

.st-main {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.st-main > span {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.st-main b {
  font-weight: 500;
  white-space: nowrap;
}

.st-main small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.st .st-reason {
  grid-column: 1 / -1;
  color: var(--color-ink-soft);
}

.st-connect {
  display: inline-flex;
  align-items: center;
  justify-self: start;
  gap: 6px;
  height: 28px;
  padding: 0 11px;
  border-radius: 9999px;
  font-size: 12.5px;
  white-space: nowrap;
  color: var(--color-ink-soft);
  box-shadow: inset 0 0 0 1px var(--line-strong);
}

.st-connect:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.is-num {
  text-align: right;
}

.is-warn {
  color: var(--warn-text);
}

.is-crit {
  color: var(--status-crit);
}

.st-go {
  color: var(--color-smoke-gray);
}

.st-item:hover .st-go {
  color: var(--color-ink-black);
}

.st-host {
  display: none;
}

@container (max-width: 940px) {
  .st-row {
    grid-template-columns: minmax(0, 1.2fr) 112px minmax(0, 1fr) 60px 72px 16px;
    gap: 12px;
  }

  .no-main .st-row {
    grid-template-columns: minmax(0, 1fr) 112px 60px 72px 16px;
  }

  /* There is no host column, and it is the only thing that tells identical services apart */
  .st-host {
    display: inline;
  }

  .col-where {
    display: none;
  }
}

@container (max-width: 680px) {
  .st-head {
    display: none;
  }

  .st-row,
  .no-main .st-row {
    grid-template-columns: minmax(0, 1fr) auto 14px;
    row-gap: 8px;
    padding: 10px 8px;
  }

  .st-item > .is-num {
    display: none;
  }

  .st-state {
    align-items: flex-end;
  }

  .st-main {
    grid-row: 2;
    grid-column: 1 / 3;
    padding-left: 40px;
  }

  .st-main:empty {
    display: none;
  }

  .st-go {
    grid-row: 1;
    grid-column: 3;
  }
}
</style>
