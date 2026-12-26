<script setup>
import { computed } from 'vue'
import UiMeter from '@/components/ui/UiMeter.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// Volumes: who needs them and how much is used. Swarm knows nothing about space, so only where the volume is now shows
const props = defineProps({ volumes: { type: Array, required: true } })
const sized = computed(() => props.volumes.some((v) => 'state' in v))
const FULL = 85 // from this fill level on, the volume should be enlarged
const dot = (v) => (v.state === 'lost' ? 'crit' : v.state === 'pending' ? 'warn' : v.used >= FULL ? 'warn' : 'ok')
const rank = (v) => ({ crit: 0, warn: 1, ok: 2 })[dot(v)]
const rows = computed(() => [...props.volumes].sort((a, b) => rank(a) - rank(b) || (b.used ?? -1) - (a.used ?? -1) || a.name.localeCompare(b.name, 'en', { numeric: true })))
</script>

<template>
  <div v-if="sized" class="cn">
    <div class="cn__head" aria-hidden="true">
      <span>{{ t('clusters.col.volume') }}</span><span>{{ t('clusters.col.used') }}</span><span class="is-num">{{ t('clusters.col.size') }}</span><span>{{ t('clusters.col.class') }}</span><span>{{ t('clusters.col.service') }}</span>
    </div>
    <div v-for="v in rows" :key="`${v.stack}/${v.name}`" class="cn__row">
      <span class="cn__name"><UiStatusDot :status="dot(v)" /><b>{{ v.name }}</b><small>{{ v.stack }}</small></span>
      <span v-if="v.used != null" class="cn__load"><i class="cn__k">{{ t('clusters.col.used') }}</i><UiMeter :value="v.used" :show-value="false" /><b class="tnum">{{ num(v.used) }} %</b></span>
      <span v-else class="cn__note">{{ t(`clusters.volume.${v.state === 'bound' ? 'unknown' : v.state}`) }}</span>
      <span class="is-num tnum"><i class="cn__k">{{ t('clusters.col.size') }}</i>{{ v.sizeGb ? t('clusters.volume.gb', { n: v.sizeGb < 10 ? num(v.sizeGb, 1) : num(v.sizeGb) }) : '—' }}</span>
      <span class="cn__tag">{{ v.class || '—' }}</span>
      <span class="cv__who"><RouterLink v-for="s in v.services" :key="s.id" :to="`/services/${s.id}`">{{ s.name }}</RouterLink><small v-if="!v.services.length">{{ t('clusters.volume.unused') }}</small></span>
    </div>
  </div>
  <ul v-else class="cv">
    <li v-for="v in volumes" :key="v.name + v.serviceId">
      <b>{{ v.name }}</b><RouterLink :to="`/services/${v.serviceId}`">{{ v.service }}</RouterLink><span>{{ v.nodes.length ? v.nodes.join(', ') : t('clusters.page.volumeNowhere') }}</span>
    </li>
  </ul>
</template>

<style scoped src="./table.css"></style>
<style scoped>
.cn__head,
.cn__row {
  grid-template-columns: minmax(190px, 1.6fr) minmax(150px, 1.1fr) 92px minmax(110px, 0.8fr) minmax(130px, 1.1fr);
}

.cv__who {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
}

.cv__who a:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.cv__who small {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.cv {
  overflow: hidden;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.cv li {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) minmax(0, 1.6fr);
  gap: 16px;
  padding: 13px 20px;
  font-size: 13px;
}

.cv li + li {
  border-top: 1px solid var(--line);
}

.cv b {
  overflow-wrap: anywhere;
  font-weight: 500;
}

.cv a {
  text-decoration: underline;
  text-decoration-color: var(--color-smoke-gray);
  text-underline-offset: 3px;
}

.cv span {
  color: var(--color-slate-gray);
}

@container (max-width: 680px) {
  .cv li {
    grid-template-columns: minmax(0, 1fr);
    gap: 3px;
  }
}
</style>
