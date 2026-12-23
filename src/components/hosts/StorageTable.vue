<script setup>
import { computed } from 'vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { storageRow } from '@/lib/storage'
import { t } from '@/i18n'

// Health of the host's disks, arrays and pools. The hub puts what needs attention first
const props = defineProps({
  items: { type: Array, required: true }, // response of GET /hosts/{id}/storage
})
const rows = computed(() => props.items.map(storageRow))
const DOTS = { ok: 'ok', warn: 'warn', crit: 'crit', muted: 'off' }
</script>

<template>
  <table class="storage">
    <thead>
      <tr>
        <th>{{ t('hosts.storage.col.device') }}</th>
        <th>{{ t('hosts.storage.col.state') }}</th>
        <th class="is-num">{{ t('hosts.storage.col.temp') }}</th>
        <th class="is-num">{{ t('hosts.storage.col.wear') }}</th>
        <th class="is-num hide-narrow">{{ t('hosts.storage.col.worked') }}</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="r in rows" :key="r.id">
        <td>
          <span class="storage__name">
            <UiStatusDot :status="DOTS[r.tone]" />
            <span>
              <strong>{{ r.name }}</strong>
              <small :title="r.serial ? t('hosts.storage.serial', { v: r.serial }) : null">{{ r.about }}</small>
            </span>
          </span>
        </td>
        <td>
          <UiBadge :tone="r.tone">{{ r.label }}</UiBadge>
          <small v-for="n in r.notes" :key="n">{{ n }}</small>
        </td>
        <td class="is-num tnum" :class="{ 'is-warn': r.hot }">{{ r.temp }}</td>
        <td class="is-num tnum" :class="{ 'is-warn': r.wear >= 90 }">{{ r.wear == null ? '—' : `${r.wear} %` }}</td>
        <td class="is-num tnum hide-narrow">{{ r.worked }}</td>
      </tr>
    </tbody>
  </table>
</template>

<style scoped>
.storage {
  width: 100%;
  padding: 8px;
  border-spacing: 0;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  font-size: 13px;
}

.storage th {
  height: 34px;
  padding: 0 12px;
  font-size: 11.5px;
  font-weight: 400;
  text-align: left;
  color: var(--color-ash-gray);
}

.storage td {
  height: 56px;
  padding: 8px 12px;
  border-top: 1px solid var(--line);
}

.storage .is-num {
  text-align: right;
  white-space: nowrap;
}

.storage__name {
  display: flex;
  align-items: center;
  gap: 10px;
}

.storage strong {
  display: block;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.storage small {
  display: block;
  font-size: 11.5px;
  color: var(--color-ash-gray);
  overflow-wrap: anywhere;
}

.storage td > small {
  margin-top: 3px;
}

.is-warn {
  color: var(--status-warn);
}

@container (max-width: 760px) {
  .hide-narrow {
    display: none;
  }
}

@container (max-width: 520px) {
  .storage th,
  .storage td {
    padding-inline: 8px;
  }
}
</style>
