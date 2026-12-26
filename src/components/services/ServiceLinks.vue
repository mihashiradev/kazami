<script setup>
import { computed } from 'vue'
import { Bot, Container, Server, Unlink, Waypoints } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { typeLabel } from '@/lib/services'
import { num } from '@/lib/format'
import { t } from '@/i18n'

// What the service consists of: on which hosts, in which containers and who reports about it.
// From here you see where to look for the cause: in the program, on the server or in the data itself
const props = defineProps({
  service: { type: Object, required: true },
  hosts: { type: Array, required: true },
  sources: { type: Array, default: () => [] }, // [{ id, name, dot, kind, cut }], cut: the link was set by a person
  canLink: { type: Boolean, default: false },
})
defineEmits(['containers', 'link', 'unlink'])

const MAX = 4
const containers = computed(() => props.service.containers)
const note = (s) => (s.kind === 'typed' || (s.cut && s.kind === 'scrape' && props.service.type) ? t('services.page.typedNote', { type: typeLabel(props.service) }) : t(`services.page.${s.kind}Note`))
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
        <li v-if="hosts.length > MAX"><button type="button" @click="$emit('containers')">{{ t('charts.timeline.more', { n: hosts.length - MAX }) }}</button></li>
      </ul>
      <p v-else>{{ t(service.cluster ? 'clusters.service.noHosts' : 'services.page.noHosts') }}</p>
    </div>

    <div>
      <h3><Container :size="14" />{{ t('services.page.linkContainers') }}</h3>
      <ul v-if="containers.length">
        <li v-for="c in containers.slice(0, MAX)" :key="c.id">
          <RouterLink :to="`/hosts/${c.host}/containers/${c.name}`"><UiStatusDot :status="c.state.dot" /><b>{{ c.name }}</b><small>{{ c.host }} · {{ c.state.label }}</small></RouterLink>
        </li>
        <li v-if="containers.length > MAX"><button type="button" @click="$emit('containers')">{{ t('charts.timeline.more', { n: containers.length - MAX }) }}</button></li>
      </ul>
      <template v-else>
        <p>{{ service.cluster ? t('clusters.service.noContainers') : service.origin === 'otlp' ? t('services.page.unknownContainers') : t('services.page.noContainers') }}</p>
        <button v-if="service.origin === 'otlp' && canLink" type="button" class="sl__act" @click="$emit('link')">{{ t('services.link.open') }}</button>
      </template>
    </div>

    <div>
      <h3><Waypoints :size="14" />{{ t('services.page.linkSources') }}</h3>
      <ul>
        <li v-if="service.origin !== 'otlp'" class="sl__plain"><Bot :size="14" /><b>{{ t('services.page.agent') }}</b><small>{{ t('services.page.agentNote') }}</small></li>
        <li v-for="s in sources" :key="s.id" class="sl__source">
          <RouterLink :to="`/settings/sources/${s.id}`"><UiStatusDot :status="s.dot" /><b>{{ s.name }}</b><small>{{ note(s) }}</small></RouterLink>
          <button v-if="canLink && s.cut" type="button" class="sl__cut" :title="t('services.link.cut')" :aria-label="t('services.link.cut')" @click="$emit('unlink', s)"><Unlink :size="14" /></button>
        </li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.sl {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
}

.sl > div + div {
  padding-top: 12px;
  border-top: 1px solid var(--line);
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

.sl .sl__act {
  width: auto;
  margin: 2px 10px 4px;
  color: var(--color-ink-soft);
  box-shadow: inset 0 0 0 1px var(--line-strong);
}

.sl__source {
  display: flex;
  align-items: center;
}

.sl__source a {
  flex: 1;
  min-width: 0;
}

.sl .sl__cut {
  flex: none;
  justify-content: center;
  width: 32px;
  padding: 0;
}

.sl small {
  min-width: 0;
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-slate-gray);
}
</style>
