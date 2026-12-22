<script setup>
import { computed } from 'vue'
import { CircleCheck } from 'lucide-vue-next'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiStat from '@/components/ui/UiStat.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { useFleetState } from '@/composables/useFleetState'
import { timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// There can be hundreds of containers, so the main page shows only the picture by state
// and what needs a reaction. The full list is on the "Containers" page.
const LIMIT = 4

const { containers, containerStates: states, containerIssues: issues } = useFleetState()
const shown = computed(() => issues.value.slice(0, LIMIT))
const hidden = computed(() => issues.value.length - shown.value.length)

const DOT = { restarting: 'crit', exited: 'crit', unhealthy: 'warn', silent: 'off' }

const issueCount = computed(() => issues.value.reduce((n, i) => n + (i.count ?? 1), 0))
const note = computed(() => (issueCount.value ? t('widgets.containers.needAttention', issueCount.value) : t('widgets.containers.allOk')))
</script>

<template>
  <UiCard class="containers-card" :aria-label="t('nav.containers')">
    <UiCardHeader :title="t('nav.containers')">
      <UiLinkMore to="/containers">{{ t('common.all') }}</UiLinkMore>
    </UiCardHeader>

    <UiStat
      :value="containers.running"
      :of="containers.total"
      :note="t('widgets.containers.running', { note })"
      :note-tone="issueCount ? 'warn' : 'muted'"
    />

    <div class="cc__states">
      <div class="cc__bar" role="img" :aria-label="states.map((s) => `${s.label}: ${s.n}`).join(', ')">
        <span
          v-for="(s, i) in states"
          :key="s.key"
          class="cc__seg"
          :class="`is-${s.key}`"
          :style="{ flexGrow: s.n, animationDelay: `${i * 70}ms` }"
          :title="`${s.label}: ${s.n}`"
        />
      </div>
      <ul class="cc__legend">
        <li v-for="s in states" :key="s.key">
          <span class="cc__swatch" :class="`is-${s.key}`" />
          {{ s.label }}
          <b class="tnum">{{ s.n }}</b>
        </li>
      </ul>
    </div>

    <ul v-if="shown.length" class="cc__issues" :aria-label="t('widgets.containers.attention')">
      <li v-for="i in shown" :key="i.id">
        <RouterLink :to="i.to" class="cc__issue">
          <UiStatusDot :status="DOT[i.kind]" class="cc__dot" />
          <span class="cc__main">
            <span class="cc__name">
              <template v-if="i.kind === 'silent'">
                {{ t('widgets.containers.count', i.count) }}
              </template>
              <template v-else>{{ i.name }}</template>
              <small>{{ i.host }}</small>
            </span>
            <span class="cc__reason">{{ i.reason }}</span>
          </span>
          <span class="cc__side">
            <span class="cc__badge" :class="`is-${i.kind}`">{{ i.badge }}</span>
            <span class="cc__time">{{ timeAgo(i.sinceMin) }}</span>
          </span>
        </RouterLink>
      </li>
    </ul>

    <div v-else class="cc__empty">
      <CircleCheck :size="18" aria-hidden="true" />
      {{ containers.total ? t('widgets.containers.empty') : t('widgets.containers.none') }}
    </div>

    <UiLinkMore v-if="hidden > 0" to="/containers" class="cc__more">
      {{ t('widgets.containers.moreIssues', hidden) }}
    </UiLinkMore>
  </UiCard>
</template>

<style scoped>
.containers-card {
  --cc-ok: var(--status-ok);
  --cc-warn: var(--status-warn);
  --cc-crit: var(--status-crit);
  --cc-off: var(--neutral);
  gap: 14px;
}

/* ——— States ——— */
.cc__states {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.cc__bar {
  display: flex;
  gap: 3px;
  height: 8px;
}

.cc__seg {
  min-width: 8px;
  border-radius: 9999px;
  transform-origin: left;
  animation: cc-grow 0.6s var(--ease-out) both;
}

@keyframes cc-grow {
  from {
    transform: scaleX(0);
    opacity: 0;
  }
}

.is-ok { background: var(--cc-ok); }
.is-unhealthy { background: var(--cc-warn); }
.is-restarting,
.is-exited { background: var(--cc-crit); }
.is-silent,
.is-stopped { background: var(--cc-off); }

.is-silent {
  background: repeating-linear-gradient(135deg, var(--cc-off) 0 3px, transparent 3px 6px);
  box-shadow: inset 0 0 0 1px var(--cc-off);
}

.cc__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 3px 12px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.cc__legend li {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.cc__legend b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.cc__swatch {
  width: 8px;
  height: 8px;
  border-radius: 3px;
}

/* ——— Problems ——— */
.cc__issues li + li .cc__issue {
  border-top: 1px solid var(--t-line, var(--line));
}

.cc__issue {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: start;
  gap: 10px;
  padding: 9px 0;
}

.cc__dot {
  margin-top: 6px;
}

.cc__main,
.cc__side {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.cc__side {
  align-items: flex-end;
}

.cc__name {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.cc__name small {
  font-size: 11.5px;
  font-weight: 400;
  color: var(--color-ash-gray);
}

.cc__issue:hover .cc__name {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.cc__reason {
  font-size: 12px;
  color: var(--color-slate-gray);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.cc__badge {
  padding: 1px 7px;
  border-radius: 9999px;
  font-size: 11px;
  line-height: 16px;
  white-space: nowrap;
}

.cc__badge.is-restarting,
.cc__badge.is-exited {
  background: rgb(204 74 54 / 0.12);
  color: var(--crit-text);
}

.cc__badge.is-unhealthy {
  background: rgb(212 137 42 / 0.15);
  color: var(--warn-text);
}

.cc__badge.is-silent {
  background: rgb(var(--tone) / 0.06);
  color: var(--color-slate-gray);
}

.cc__time {
  font-size: 11.5px;
  color: var(--color-ash-gray);
  white-space: nowrap;
}

.cc__empty {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 0;
  font-size: 13px;
  color: var(--status-ok);
}

.cc__more {
  margin-top: auto;
}
</style>
