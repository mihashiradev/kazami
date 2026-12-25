<script setup>
import { computed, ref } from 'vue'
import AsideCard from '@/components/aside/AsideCard.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { storageRow } from '@/lib/storage'
import { t } from '@/i18n'

// Health of the host's disks, arrays and pools. The hub puts what needs attention first
const props = defineProps({
  items: { type: Array, required: true }, // response of GET /hosts/{id}/storage
})
const SHORT = 6
const DOTS = { ok: 'ok', warn: 'warn', crit: 'crit', muted: 'off' }
const all = ref(false)
const rows = computed(() => (all.value ? props.items : props.items.slice(0, SHORT)).map(storageRow))
/** What a disk does not report, we do not write about */
const facts = (r) => [
  { key: 'temp', text: r.temp, warn: r.hot, title: t('hosts.storage.col.temp') },
  { key: 'wear', text: r.wear == null ? '—' : t('hosts.storage.wearShort', { v: r.wear }), warn: r.wear >= 90, title: t('hosts.storage.col.wear') },
  { key: 'worked', text: r.worked, title: t('hosts.storage.col.worked') },
].filter((f) => f.text !== '—')
</script>

<template>
  <AsideCard :title="t('hosts.storage.title')">
    <ul>
      <li v-for="r in rows" :key="r.id">
        <UiStatusDot :status="DOTS[r.tone]" />
        <div>
          <p><b>{{ r.name }}</b><em :class="`is-${r.tone}`">{{ r.label }}</em></p>
          <small :title="r.serial ? t('hosts.storage.serial', { v: r.serial }) : null">{{ r.about }}</small>
          <small v-for="n in r.notes" :key="n" class="is-warn">{{ n }}</small>
          <small v-if="facts(r).length" class="storage__facts tnum"><span v-for="f in facts(r)" :key="f.key" :class="{ 'is-warn': f.warn }" :title="f.title">{{ f.text }}</span></small>
        </div>
      </li>
    </ul>
    <button v-if="items.length > rows.length" type="button" class="acard__more" @click="all = true">{{ t('charts.timeline.more', { n: items.length - rows.length }) }}</button>
  </AsideCard>
</template>

<style scoped>
li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 10px;
  align-items: baseline;
  padding: 8px 0;
  font-size: 13px;
}

li + li {
  border-top: 1px solid var(--line);
}

p {
  display: flex;
  justify-content: space-between;
  gap: 10px;
}

b {
  font-weight: 500;
  overflow-wrap: anywhere;
}

em {
  flex: none;
  font-size: 12px;
  font-style: normal;
  color: var(--color-slate-gray);
}

small {
  display: block;
  margin-top: 1px;
  font-size: 12px;
  color: var(--color-slate-gray);
  overflow-wrap: anywhere;
}

.storage__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 0 14px;
}

.is-warn {
  color: var(--warn-text);
}

.is-crit {
  color: var(--crit-text);
}
</style>
