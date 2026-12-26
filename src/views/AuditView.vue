<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowRight, Download, History } from 'lucide-vue-next'
import { useAudit } from '@backend/audit'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { AUDIT_GROUPS } from '@/lib/audit'
import { clock, dayShort, stamp } from '@/lib/time'
import { t } from '@/i18n'

// Audit log: who changed what and when. Filters live in the URL, so a link can be shared
const route = useRoute()
const router = useRouter()
const param = (key, known) =>
  computed({
    get: () => (!known || known.includes(route.query[key]) ? (route.query[key] ?? '') : ''),
    set: (v) => router.replace({ query: { ...route.query, [key]: v || undefined } }),
  })
const DAYS = { day: 1, week: 7, month: 30 }
const who = param('who')
const group = param('about', Object.keys(AUDIT_GROUPS))
const period = param('period', Object.keys(DAYS))
const opened = Date.now() // what the period is counted from: otherwise the query would change every minute

const log = useAudit(() => ({ who: who.value, group: group.value, from: period.value ? opened - DAYS[period.value] * 86_400_000 : null, to: null }))

const groupOptions = [{ value: '', label: t('audit.everything') }, ...Object.keys(AUDIT_GROUPS).map((g) => ({ value: g, label: t(`audit.groups.${g}`) }))]
const periodOptions = [{ value: '', label: t('audit.allTime') }, ...Object.keys(DAYS).map((p) => ({ value: p, label: t(`audit.periods.${p}`) }))]
const whoOptions = computed(() => {
  const list = [{ value: '', label: t('audit.everyone') }, ...log.people.value, { value: 'system', label: t('auth.system') }]
  // The person or token may already be deleted, the filter by them still works
  if (!list.some((o) => o.value === who.value)) list.push({ value: who.value, label: log.items.value.find((a) => a.who === who.value)?.by ?? t('audit.gone') })
  return list
})

const days = computed(() => {
  const out = []
  for (const a of log.items.value) {
    const day = dayShort(a.at)
    if (out.at(-1)?.day !== day) out.push({ day, items: [] })
    out.at(-1).items.push(a)
  }
  return out
})
const filtered = computed(() => who.value || group.value || period.value)

const open = ref('')
const text = (v) => {
  if (v === null || v === undefined || v === '') return '—'
  if (typeof v === 'boolean') return t(v ? 'common.yes' : 'common.no')
  if (Array.isArray(v) && v.every((x) => typeof x === 'string')) return v.join(', ') || '—'
  return typeof v === 'object' ? JSON.stringify(v) : String(v)
}
</script>

<template>
  <PageTopBar :title="t('nav.audit')">
    <UiButton v-if="log.canRead.value" variant="ghost" size="sm" as="a" :href="log.file.value.href" :download="log.file.value.name"><Download /><span class="hide-sm">{{ t('audit.export') }}</span></UiButton>
  </PageTopBar>

  <div class="audit">
    <header class="audit__head">
      <h1>{{ t('nav.audit') }}</h1>
      <p>{{ t('audit.lead') }}</p>
    </header>

    <UiEmpty v-if="!log.canRead.value" class="audit__alone" :icon="History" :text="t('audit.noAccess')" />
    <template v-else>
      <div v-if="days.length || filtered || !log.ready.value" class="audit__filters">
        <UiSelect v-model="who" :options="whoOptions" size="sm" :aria-label="t('audit.who')" />
        <UiSelect v-model="group" :options="groupOptions" size="sm" :aria-label="t('audit.about')" />
        <UiSelect v-model="period" :options="periodOptions" size="sm" :aria-label="t('audit.period')" />
      </div>

      <section v-for="d in days" :key="d.day" class="audit__day">
        <h2>{{ d.day }}</h2>
        <ul>
          <li v-for="a in d.items" :key="a.id" class="rec">
            <time class="tnum" :title="stamp(a.at, { sec: true })">{{ clock(a.at) }}</time>
            <div class="rec__what">
              <p>
                <button type="button" class="rec__who" :title="t('audit.onlyThis')" @click="who = a.who ?? ''">{{ a.by }}</button>
                <span v-if="a.token" class="k-chip">{{ t('audit.token') }}</span>
                {{ a.action }}<template v-if="a.target"> · <code>{{ a.target }}</code></template>
              </p>
              <button v-if="a.changes.length" type="button" class="rec__more" :aria-expanded="open === a.id" @click="open = open === a.id ? '' : a.id">
                {{ t('audit.changes', a.changes.length) }}
              </button>
              <dl v-if="open === a.id" class="rec__diff">
                <template v-for="c in a.changes" :key="c.field">
                  <dt>{{ c.field }}</dt>
                  <dd><s>{{ text(c.from) }}</s><ArrowRight :size="13" /><span>{{ text(c.to) }}</span></dd>
                </template>
              </dl>
            </div>
            <span class="rec__ip tnum">{{ a.ip }}</span>
          </li>
        </ul>
      </section>

      <p v-if="log.failed.value" class="audit__err" role="alert">{{ log.failed.value }}</p>
      <UiNothing v-else-if="!days.length && log.ready.value && filtered" :text="t('audit.notFound')" @reset="router.replace({ query: {} })" />
      <UiEmpty v-else-if="!days.length && log.ready.value" class="audit__alone" :icon="History" :text="t('settings.security.auditEmpty')" />
      <UiButton v-if="log.next.value" variant="ghost" class="audit__next" :disabled="log.busy.value" @click="log.more()">{{ t('audit.more') }}</UiButton>
    </template>
  </div>
</template>

<style scoped>
.audit {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.audit__head h1 {
  font-size: 24px;
  font-weight: 500;
}

.audit__head p {
  margin-top: 4px;
  font-size: 14px;
  color: var(--color-slate-gray);
}

.audit__err {
  font-size: 13px;
  color: var(--status-crit);
}

.audit__filters {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 24px 0 18px;
}

.audit__alone {
  margin-top: 24px;
}

.audit__day {
  display: grid;
  grid-template-columns: 96px minmax(0, 1fr);
  gap: 4px 12px;
}

.audit__day + .audit__day {
  margin-top: 12px;
}

.audit__day h2 {
  position: sticky;
  top: 72px;
  align-self: start;
  padding-top: 14px;
  font-size: 12px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.audit__day ul {
  margin: 0;
  padding: 4px 20px;
  border-radius: var(--radius-card);
  list-style: none;
  background: var(--surface-card-mist);
}

.audit__next {
  margin-top: 18px;
}

.rec {
  display: grid;
  grid-template-columns: 52px minmax(0, 1fr) auto;
  gap: 14px;
  padding: 9px 0;
  font-size: 13.5px;
  line-height: 1.45;
}

.rec + .rec {
  border-top: 1px solid var(--border-hairline);
}

.rec time,
.rec__ip {
  font-size: 12px;
  line-height: 20px;
  color: var(--color-slate-gray);
}

.rec__what {
  min-width: 0;
}

.rec__who {
  font-weight: 500;
}

.rec__who:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.rec code,
.rec__diff {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.rec code {
  overflow-wrap: anywhere;
}

.rec__more {
  font-size: 12.5px;
  color: var(--color-slate-gray);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.rec__more:hover {
  color: var(--color-ink-black);
}

.rec__diff {
  display: grid;
  grid-template-columns: minmax(90px, auto) minmax(0, 1fr);
  gap: 6px 16px;
  margin: 8px 0 4px;
  padding: 10px 14px;
  border-radius: 12px;
  background: var(--color-paper-white);
}

.rec__diff dt {
  color: var(--color-slate-gray);
}

.rec__diff dd {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  margin: 0;
  overflow-wrap: anywhere;
}

.rec__diff s {
  color: var(--color-slate-gray);
}

@container (max-width: 760px) {
  .audit__day {
    grid-template-columns: minmax(0, 1fr);
  }

  .audit__day h2 {
    position: static;
    padding-top: 0;
  }

  .audit__day ul {
    padding: 4px 16px;
  }
}

@container (max-width: 560px) {
  .rec {
    grid-template-columns: 44px minmax(0, 1fr);
    row-gap: 2px;
  }

  .rec__ip {
    grid-column: 2;
  }
}
</style>
