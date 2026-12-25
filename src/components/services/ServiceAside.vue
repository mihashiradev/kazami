<script setup>
import { computed, ref } from 'vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { bytesMb, duration, timeAgo } from '@/lib/format'
import { typeLabel } from '@/lib/services'
import { t } from '@/i18n'

// Next to the charts: what happened, what the service consists of (slot), how it is run and who lives in the same stack
const props = defineProps({
  service: { type: Object, required: true },
  events: { type: Array, required: true },
  neighbours: { type: Array, required: true },
})

const SHORT = 5
const all = ref(false)
const shown = computed(() => (all.value ? props.events : props.events.slice(0, SHORT)))

const facts = computed(() => {
  const s = props.service
  const list = s.containers
  const uniq = (get) => [...new Set(list.map(get).filter(Boolean))]
  const out = []
  if (list.length) {
    const ports = [...new Set(list.flatMap((c) => c.ports))]
    const started = list.filter((c) => c.startedMin != null && c.stateKey !== 'silent').map((c) => c.startedMin)
    const [now] = s.stateKey === 'down' ? [] : started.sort((a, b) => a - b)
    out.push({ key: t('containers.page.image'), value: uniq((c) => c.image).join(', '), mono: true, copy: true })
    if (now != null) out.push({ key: t('containers.page.started'), value: t('containers.ago', { v: duration(now) }) })
    out.push(
      { key: t('services.page.memLimit'), value: uniq((c) => c.memLimitMb && bytesMb(c.memLimitMb)).join(', ') || t('services.page.noLimit') },
      { key: t('containers.page.ports'), value: ports.join(', ') || t('containers.page.notPublished'), mono: ports.length > 0 },
      { key: t('containers.page.network'), value: uniq((c) => c.network).join(', '), mono: true },
      { key: 'Restart policy', value: s.swarm ? 'Swarm' : uniq((c) => c.restartPolicy).join(', '), mono: !s.swarm },
    )
  } else {
    out.push({ key: t('services.page.program'), value: typeLabel(s) }, { key: t('services.page.version'), value: s.versions.join(', ') || '—', mono: true })
    if (s.instances) out.push({ key: t('services.page.instanceNames'), value: s.instances.map((i) => i.name).join(', '), mono: true })
  }
  // Main numbers that have no chart of their own
  const drawn = new Set(s.charts.map((c) => c.of))
  for (const m of s.main) if (!drawn.has(m.key)) out.push({ key: m.label, value: [m.value, m.unit].filter(Boolean).join(' ') })
  return out
})
</script>

<template>
  <aside class="sa">
    <section>
      <h2>{{ t('services.page.events') }}</h2>
      <ol v-if="events.length" class="sa__events">
        <li v-for="e in shown" :key="e.id">
          <UiStatusDot :status="e.tone" />
          <RouterLink :to="e.to">
            <b>{{ e.text }}</b>
            <small v-if="e.detail">{{ e.detail }}</small>
          </RouterLink>
          <time class="tnum">{{ timeAgo(e.min) }}</time>
        </li>
      </ol>
      <p v-else>{{ t('services.page.noEvents') }}</p>
      <button v-if="events.length > shown.length" type="button" class="sa__more" @click="all = true">{{ t('services.page.more', { n: events.length - shown.length }) }}</button>
    </section>

    <section class="sa__links"><slot /></section>

    <section>
      <h2>{{ t('containers.page.details') }}</h2>
      <dl>
        <div v-for="f in facts" :key="f.key">
          <dt>{{ f.key }}</dt>
          <dd :class="{ mono: f.mono }"><span>{{ f.value }}</span><UiCopyButton v-if="f.copy" :text="f.value" compact :label="t('hosts.copyField', { name: f.key })" /></dd>
        </div>
      </dl>
    </section>

    <section v-if="neighbours.length">
      <h2>{{ t('services.page.sameStack', { name: service.stack }) }}</h2>
      <ul class="sa__near">
        <li v-for="n in neighbours" :key="n.id">
          <RouterLink :to="`/services/${n.id}`"><UiStatusDot :status="n.dot" /><b>{{ n.name }}</b><small>{{ n.hosts.length ? n.hosts.join(', ') : 'OTLP' }}</small></RouterLink>
        </li>
      </ul>
    </section>
  </aside>
</template>

<style scoped>
.sa {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.sa > section {
  min-width: 0;
  padding: 16px 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.sa > .sa__links {
  padding: 14px 8px 10px;
}

.sa h2 {
  margin-bottom: 8px;
  font-size: 14px;
  font-weight: 500;
}

.sa p,
.sa__more {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.sa b {
  font-weight: 500;
}

.sa small,
.sa time {
  font-size: 12px;
  color: var(--color-slate-gray);
}

/* ——— Events ——— */
.sa__events {
  margin: 0;
  padding: 0;
  list-style: none;
}

.sa__events li {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 0 10px;
  align-items: baseline;
  padding: 7px 0;
  font-size: 13px;
}

.sa__events li + li {
  border-top: 1px solid var(--line);
}

.sa__events small {
  display: block;
  margin-top: 1px;
  overflow-wrap: anywhere;
}

.sa__events a:hover b {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.sa__more {
  margin-top: 6px;
}

.sa__more:hover {
  color: var(--color-ink-black);
}

/* ——— Parameters ——— */
.sa dl {
  margin: 0 0 -4px;
}

.sa dl > div {
  display: grid;
  grid-template-columns: minmax(96px, 0.7fr) minmax(0, 1fr);
  gap: 10px;
  align-items: baseline;
  padding: 6px 0;
  font-size: 13px;
}

.sa dl > div + div {
  border-top: 1px solid var(--line);
}

.sa dt {
  color: var(--color-slate-gray);
}

.sa dd {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  overflow-wrap: anywhere;
}

.sa dd.mono span {
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 12px;
}

/* ——— Neighbors ——— */
.sa__near {
  margin: 0 -10px -6px;
}

.sa__near a {
  display: flex;
  align-items: center;
  gap: 9px;
  min-height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
}

.sa__near a:hover {
  background: var(--color-paper-white);
}

.sa__near small {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* There is plenty of width below the charts: cards in two columns (width of the page, not the column) */
@container (min-width: 700px) and (max-width: 1080px) {
  .sa {
    display: block;
    columns: 2;
    column-gap: 12px;
  }

  .sa > section {
    margin-bottom: 12px;
    break-inside: avoid;
  }
}
</style>
