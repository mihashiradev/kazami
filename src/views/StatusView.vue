<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { usePublicStatus } from '@backend/checks'
import DayBars from '@/components/checks/DayBars.vue'
import IncidentList from '@/components/checks/IncidentList.vue'
import { dayCells, percent } from '@/lib/checks'
import { clock } from '@/lib/time'
import { t } from '@/i18n'

// Public status page. It is seen without signing in, so only names, states and days are here
const route = useRoute()
const { page, missing, off, failed } = usePublicStatus(() => route.params.slug)
const notice = computed(() => (missing.value ? 'notFound' : off.value ? 'off' : ''))
watch([page, notice], () => (document.title = page.value?.title ?? t(notice.value ? `checks.public.${notice.value}` : 'nav.page.status')), { immediate: true })

const overall = computed(() => {
  const list = page.value.checks
  const down = list.filter((c) => c.state === 'down').length
  if (down) return { tone: down === list.length ? 'crit' : 'warn', text: down === list.length ? t('checks.public.allDown') : t('checks.public.someDown', { n: down, total: list.length }) }
  return list.some((c) => c.state === 'up') ? { tone: 'ok', text: t('checks.public.allUp') } : { tone: 'off', text: t('checks.public.unknown') }
})
const WORD = { up: 'up', down: 'down', unknown: 'noData' }
const cells = (c) => dayCells(c.days, 90, page.value.today, (d) => d.uptime)
const incidents = computed(() => page.value.incidents.map((i) => ({ at: Date.parse(i.startedAt), till: i.endedAt && Date.parse(i.endedAt), text: i.name })))
</script>

<template>
  <main class="st">
    <div v-if="notice" class="st__missing">
      <h1>{{ t(`checks.public.${notice}`) }}</h1>
      <p>{{ t(`checks.public.${notice}Text`) }}</p>
    </div>
    <p v-else-if="!page && failed" class="st__missing" role="alert">{{ t('checks.public.failed') }}</p>

    <template v-else-if="page">
      <header>
        <h1>{{ page.title }}</h1>
        <p v-if="page.text">{{ page.text }}</p>
      </header>
      <p v-if="page.checks.length" class="st__all" :class="`is-${overall.tone}`" role="status"><i />{{ overall.text }}</p>
      <p v-else class="st__none">{{ t('checks.public.nothing') }}</p>

      <ul v-if="page.checks.length" class="st__card">
        <li v-for="(c, k) in page.checks" :key="k">
          <div>
            <b>{{ c.name }}</b>
            <span :class="`is-${c.state}`">{{ t(`checks.public.${WORD[c.state]}`) }}</span>
          </div>
          <DayBars :cells="cells(c)" :height="30" :label="t('checks.public.uptime', { v: percent(c.uptime) })" />
          <p class="tnum"><span>{{ t('checks.page.ago90') }}</span><span>{{ t('checks.public.uptime', { v: percent(c.uptime) }) }}</span><span>{{ t('checks.page.today') }}</span></p>
        </li>
      </ul>

      <section v-if="page.checks.length" class="st__card st__inc">
        <h2>{{ t('checks.public.incidents') }}</h2>
        <IncidentList :items="incidents" :empty="t('checks.public.noIncidents')" :now="t('checks.public.now')" />
      </section>
      <footer class="tnum">
        <span>{{ failed ? t('checks.public.failed') : t('checks.public.updated', { time: clock(Date.parse(page.updatedAt)) }) }}</span>
        <span>{{ t('checks.public.made') }}</span>
      </footer>
    </template>
  </main>
</template>

<style scoped>
.st {
  max-width: 820px;
  min-height: 100%;
  margin: 0 auto;
  padding: clamp(28px, 7vh, 72px) 20px 40px;
}

.st > header {
  margin-bottom: 22px;
}

.st h1 {
  font-size: 28px;
  font-weight: 500;
  letter-spacing: -0.6px;
  overflow-wrap: anywhere;
}

.st > header p {
  margin-top: 8px;
  font-size: 14px;
  line-height: 1.5;
  white-space: pre-line;
  color: var(--color-slate-gray);
}

.st__all {
  --tone: var(--status-ok);

  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
  padding: 18px 22px;
  border-radius: var(--radius-card);
  font-size: 17px;
  font-weight: 500;
  background: color-mix(in srgb, var(--tone) 12%, transparent);
}

.st__all i {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--tone);
}

.st__all.is-warn {
  --tone: var(--status-warn);
}

.st__all.is-crit {
  --tone: var(--status-crit);
}

.st__all.is-off {
  --tone: var(--color-smoke-gray);
}

.st__card {
  container-type: inline-size;
  margin-bottom: 12px;
  padding: 6px 22px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.st__card > li {
  padding: 16px 0;
}

.st__card > li + li {
  border-top: 1px solid var(--line);
}

.st__card > li > div {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
  font-size: 14.5px;
}

.st__card > li b {
  min-width: 0;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.st__card > li div span {
  flex: none;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.st__card > li div .is-down {
  color: var(--crit-text);
}

.st__card > li > p {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  margin-top: 7px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.st__inc {
  padding-block: 16px;
}

.st__inc h2 {
  margin-bottom: 6px;
  font-size: 14.5px;
  font-weight: 500;
}

.st__missing {
  padding-top: 18vh;
  text-align: center;
}

.st__none,
.st__missing p {
  margin-top: 8px;
  color: var(--color-slate-gray);
}

.st footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 6px 20px;
  padding: 8px 2px;
  font-size: 12px;
  color: var(--color-ash-gray);
}
</style>
