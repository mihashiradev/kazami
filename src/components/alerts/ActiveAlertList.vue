<script setup>
import { BellOff, Check, Undo2 } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import AlertLabels from './AlertLabels.vue'
import ChannelBadge from '@/components/notifications/ChannelBadge.vue'
import { useAlerting } from '@/composables/useAlerting'
import { forLabel, renderTemplate, severityInfo } from '@/lib/alerting'
import { duration } from '@/lib/format'
import { clock, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Active alerts: what is firing, how much, where the notification went.
// Clicking a row shows details, the buttons acknowledge and silence.
defineProps({
  alerts: { type: Array, required: true },
  labelLimit: { type: Number, default: 4 },
})
const emit = defineEmits(['open', 'silence'])
const al = useAlerting()

const STATUS_TEXT = { firing: t('alerts.status.firing'), pending: t('alerts.status.pending'), acked: t('alerts.status.acked'), silenced: t('alerts.status.silenced') }
const STATUS_TONE = { firing: 'crit', pending: 'warn', acked: 'muted', silenced: 'muted' }

const minutes = (ms) => Math.max(1, Math.round((Date.now() - ms) / 60000))
const summary = (a) => renderTemplate(a.rule.summary || a.rule.name, a.labels, a.valueText)
const channelsOf = (ids) => ids.map((id) => al.state.channels.find((c) => c.id === id)).filter(Boolean)
const sevColor = (a) => (a.status === 'firing' || a.status === 'pending' ? severityInfo(a.rule.severity).color : undefined)
</script>

<template>
  <div class="alist-box">
    <ul class="alist">
      <li
        v-for="a in alerts"
        :key="a.key"
        class="arow"
        :class="`is-${a.status}`"
        tabindex="0"
        @click="emit('open', a)"
        @keydown.enter="emit('open', a)"
      >
        <span class="arow__sev" :style="{ background: sevColor(a) }" />
        <div class="arow__main">
          <div class="arow__title">
            <strong>{{ a.rule.name }}</strong>
            <UiBadge :tone="STATUS_TONE[a.status]">{{ STATUS_TEXT[a.status] }}</UiBadge>
            <UiBadge v-if="a.rule.severity === 'critical'" tone="crit">{{ t('alerts.severity.criticalBadge') }}</UiBadge>
          </div>
          <p class="arow__summary">{{ summary(a) }}</p>
          <AlertLabels :labels="a.labels" :limit="labelLimit" />
        </div>
        <div class="arow__meta">
          <b class="tnum">{{ a.valueText }}</b>
          <span class="tnum">
            <template v-if="a.status === 'pending'">{{ t('alerts.list.pendingOf', { elapsed: duration(minutes(a.since)), total: forLabel(a.rule.for) }) }}</template>
            <template v-else-if="a.status === 'acked'">{{ a.ack.by }} · {{ clock(a.ack.at) }}</template>
            <template v-else-if="a.status === 'silenced'">{{ t('alerts.list.until', { time: stamp(a.silence.endsAt) }) }}</template>
            <template v-else>{{ duration(minutes(a.firedAt)) }}</template>
          </span>
          <span class="arow__channels">
            <ChannelBadge v-for="c in channelsOf(a.route.channels)" :key="c.id" :channel="c" compact />
          </span>
        </div>
        <div class="arow__actions" @click.stop>
          <UiButton v-if="!a.ack" variant="quiet" size="sm" icon-only :title="t('alerts.actions.ack')" @click="al.ack(a)"><Check /></UiButton>
          <UiButton v-else variant="quiet" size="sm" icon-only :title="t('alerts.actions.unack')" @click="al.unack(a)"><Undo2 /></UiButton>
          <UiButton v-if="!a.silence" variant="quiet" size="sm" icon-only :title="t('alerts.actions.silence')" @click="emit('silence', a)"><BellOff /></UiButton>
        </div>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.alist-box {
  container-type: inline-size;
}

.alist {
  display: flex;
  flex-direction: column;
  margin: 0;
  padding: 0;
  list-style: none;
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  overflow: hidden;
}

.arow {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto auto;
  gap: 16px;
  align-items: center;
  padding: 14px 16px 14px 20px;
  cursor: pointer;
  outline: none;
  transition: background 0.15s;
}

.arow + .arow {
  border-top: 1px solid var(--border-hairline);
}

.arow:hover,
.arow:focus-visible {
  background: var(--hover-bg);
}

.arow__sev {
  position: absolute;
  top: 12px;
  bottom: 12px;
  left: 0;
  width: 3px;
  border-radius: 0 3px 3px 0;
  background: var(--border-hairline);
}

.arow.is-acked,
.arow.is-silenced {
  color: var(--color-slate-gray);
}

.arow__main {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.arow__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.arow__title strong {
  font-size: 14px;
  font-weight: 500;
}

.arow__summary {
  overflow: hidden;
  font-size: 13px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-ink-soft);
}

.arow__meta {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.arow__meta b {
  font-size: 15px;
  font-weight: 500;
  color: var(--color-ink-black);
}

.arow__channels,
.arow__actions {
  display: flex;
  gap: 3px;
}

@container (max-width: 640px) {
  .arow {
    grid-template-columns: minmax(0, 1fr) auto;
  }

  .arow__actions {
    display: none;
  }
}
</style>
