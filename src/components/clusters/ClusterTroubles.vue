<script setup>
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { troubleText, troubleTone } from '@/lib/clusters'
import { duration } from '@/lib/format'
import { t } from '@/i18n'

// What does not start and why. A row leads to the service page
defineProps({ items: { type: Array, required: true }, kind: { type: String, default: '' } })
</script>

<template>
  <section class="ctr">
    <h2>{{ t('clusters.page.troubles') }}</h2>
    <ul>
      <li v-for="x in items" :key="x.serviceId + x.reason">
        <RouterLink :to="`/services/${x.serviceId}`">
          <UiStatusDot :status="troubleTone(x)" />
          <b>{{ x.service }}<small v-if="x.stack">{{ x.stack }}</small></b>
          <span class="ctr__why">{{ troubleText({ stuck: x.stuck, trouble: x }, kind) }}<small v-if="x.detail" :title="x.detail">{{ x.detail }}</small></span>
          <span class="ctr__n tnum">{{ x.count ? t('clusters.page.missing', x.count) : t('clusters.page.oldWorks') }}</span>
          <time v-if="x.sinceMin != null" class="tnum">{{ duration(x.sinceMin) }}</time>
        </RouterLink>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.ctr {
  margin-bottom: 12px;
  padding: 16px 20px 10px;
  border-radius: var(--radius-card);
  background: var(--warn-bg);
}

h2 {
  margin-bottom: 6px;
  font-size: 15px;
  font-weight: 500;
}

a {
  display: grid;
  grid-template-columns: 8px minmax(120px, 0.8fr) minmax(0, 2fr) 180px 72px;
  align-items: baseline;
  gap: 12px;
  padding: 9px 0;
  font-size: 13.5px;
}

li + li {
  border-top: 1px solid var(--line);
}

b {
  font-weight: 500;
}

a:hover b {
  text-decoration: underline;
  text-underline-offset: 3px;
}

small {
  font-size: 12.5px;
  font-weight: 400;
  color: var(--color-slate-gray);
}

b small {
  margin-left: 7px;
}

.ctr__why {
  min-width: 0;
}

.ctr__n {
  text-align: right;
}

.ctr__why small {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

time {
  text-align: right;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

@container (max-width: 680px) {
  a {
    grid-template-columns: 8px minmax(0, 1fr) auto;
  }

  .ctr__why {
    grid-area: 2 / 2 / auto / -1;
  }

  .ctr__why small {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .ctr__n {
    display: none;
  }
}
</style>
