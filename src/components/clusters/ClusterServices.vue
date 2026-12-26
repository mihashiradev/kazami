<script setup>
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { isShort, reasonText } from '@/lib/clusters'
import { splitImage } from '@/lib/containerRows'
import { t } from '@/i18n'

// Cluster services: how many containers are needed and how many run. A service without a single container is here too
defineProps({ services: { type: Array, required: true } })
const share = (s) => (s.desired ? Math.min(1, s.running / s.desired) : 1)
const dot = (s) => (!s.desired ? 'off' : !isShort(s) ? 'ok' : s.running ? 'warn' : 'crit')
</script>

<template>
  <div class="cn">
    <div class="cn__head" aria-hidden="true">
      <span>{{ t('clusters.col.service') }}</span><span>{{ t('clusters.col.version') }}</span><span>{{ t('clusters.col.mode') }}</span><span>{{ t('clusters.col.work') }}</span><span>{{ t('clusters.col.note') }}</span>
    </div>
    <RouterLink v-for="s in services" :key="s.id" :to="`/services/${s.id}`" class="cn__row">
      <span class="cn__name"><UiStatusDot :status="dot(s)" /><b>{{ s.name }}</b><small>{{ s.stack }}</small></span>
      <span class="cn__tag" :title="s.image">{{ splitImage(s.image).tag || '—' }}</span>
      <span>{{ t(`clusters.mode.${s.mode}`) }}</span>
      <span class="cn__work"><i :class="`is-${dot(s)}`" :style="{ '--p': share(s) }" /><b class="tnum">{{ s.desired ? t('clusters.col.of', { n: s.running, total: s.desired }) : t('clusters.col.zero') }}</b></span>
      <span class="cn__note">{{ s.trouble ? reasonText(s.trouble.reason) : s.updating ? t('clusters.col.updating') : '' }}</span>
    </RouterLink>
  </div>
</template>

<style scoped src="./table.css"></style>
<style scoped>
.cn__head,
.cn__row {
  grid-template-columns: minmax(190px, 1.5fr) minmax(100px, 0.8fr) minmax(130px, 0.9fr) minmax(170px, 1.1fr) minmax(150px, 1.2fr);
}

.cn__work {
  display: flex;
  align-items: center;
  gap: 10px;
}

.cn__work i {
  position: relative;
  flex: 0 0 64px;
  height: 6px;
  overflow: hidden;
  border-radius: 3px;
  background: var(--line);
}

.cn__work i::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: 3px;
  background: var(--status-ok);
  transform: scaleX(var(--p));
  transform-origin: left;
}

.cn__work .is-warn::after {
  background: var(--status-warn);
}

.cn__work .is-crit::after {
  background: var(--status-crit);
}

.cn__work .is-off::after {
  background: var(--neutral);
}
</style>
