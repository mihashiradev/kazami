<script setup>
import { computed } from 'vue'
import { Bot, Container, Server, Waypoints } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { SOURCE_STATUS } from '@/lib/sources'
import { typeLabel } from '@/lib/services'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// What the service consists of: on which hosts, in which containers and who reports about it.
// From here you see where to look for the cause: in the program, on the server or in the data itself
const props = defineProps({
  service: { type: Object, required: true },
  hosts: { type: Array, required: true },
  source: { type: Object, default: null },
})
defineEmits(['containers'])

const MAX = 4
const containers = computed(() => props.service.containers)
const host = (h) => (h.cpu == null ? t('services.state.silent') : `CPU ${num(h.cpu)} % · ${t('hosts.chart.disk')} ${num(h.disk)} %`)
</script>

<template>
  <section class="sl" :aria-label="t('services.page.links')">
    <div>
      <h3><Server :size="14" />{{ t('services.page.linkHosts') }}</h3>
      <ul v-if="hosts.length">
        <li v-for="h in hosts.slice(0, MAX)" :key="h.id">
          <RouterLink :to="`/hosts/${h.id}`"><UiStatusDot :status="h.status" /><b>{{ h.id }}</b><small class="tnum">{{ host(h) }}</small></RouterLink>
        </li>
        <li v-if="hosts.length > MAX"><button type="button" @click="$emit('containers')">{{ t('services.page.more', { n: hosts.length - MAX }) }}</button></li>
      </ul>
      <p v-else>{{ t('services.page.noHosts') }}</p>
    </div>

    <div>
      <h3><Container :size="14" />{{ t('services.page.linkContainers') }}</h3>
      <ul v-if="containers.length">
        <li v-for="c in containers.slice(0, MAX)" :key="c.id">
          <RouterLink :to="`/hosts/${c.host}/containers/${c.name}`"><UiStatusDot :status="c.state.dot" /><b>{{ c.name }}</b><small>{{ c.host }} · {{ c.state.label }}</small></RouterLink>
        </li>
        <li v-if="containers.length > MAX"><button type="button" @click="$emit('containers')">{{ t('services.page.more', { n: containers.length - MAX }) }}</button></li>
      </ul>
      <p v-else>{{ service.origin === 'otlp' ? t('services.page.unknownContainers') : t('services.page.noContainers') }}</p>
    </div>

    <div>
      <h3><Waypoints :size="14" />{{ t('services.page.linkSources') }}</h3>
      <ul>
        <li v-if="service.origin !== 'otlp'" class="sl__plain"><Bot :size="14" /><b>{{ t('services.page.agent') }}</b><small>{{ t('services.page.agentNote') }}</small></li>
        <li v-if="source">
          <RouterLink :to="`/settings/sources/${source.id}`">
            <UiStatusDot :status="SOURCE_STATUS[source.status].dot" /><b>{{ source.name }}</b>
            <small>{{ service.origin === 'otlp' ? t('services.page.otlpNote') : t('services.page.typedNote', { type: typeLabel(service) }) }}</small>
          </RouterLink>
        </li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.sl {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px 28px;
  margin-bottom: 26px;
  padding: 14px 8px 10px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.sl > div + div {
  border-left: 1px solid var(--line);
  padding-left: 16px;
}

.sl h3 {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 4px;
  padding: 0 10px;
  font-size: 12.5px;
  font-weight: 400;
  color: var(--color-slate-gray);
}

.sl a,
.sl button,
.sl__plain {
  display: flex;
  align-items: center;
  gap: 9px;
  width: 100%;
  min-height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
}

.sl a:hover,
.sl button:hover {
  background: var(--color-paper-white);
}

.sl button,
.sl p,
.sl__plain svg {
  color: var(--color-slate-gray);
}

.sl p {
  padding: 6px 10px;
  font-size: 13px;
  line-height: 1.45;
}

.sl b {
  flex: none;
  max-width: 60%;
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sl small {
  min-width: 0;
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

@container (max-width: 900px) {
  .sl {
    grid-template-columns: minmax(0, 1fr);
  }

  .sl > div + div {
    border-top: 1px solid var(--line);
    border-left: 0;
    padding: 12px 0 0;
  }
}
</style>
