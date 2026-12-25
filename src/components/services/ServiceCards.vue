<script setup>
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { iconOf, typeLabel } from '@/lib/services'
import { t } from '@/i18n'

// Services as tiles: on the host and source pages. host: count containers on this host
const props = defineProps({
  services: { type: Array, required: true },
  host: { type: String, default: '' },
})
const here = (s) => s.containers.filter((c) => c.host === props.host).length || 1
const note = (s) => (props.host && s.total > 1 ? t('services.host.containersHere', { n: here(s), total: s.total }) : typeLabel(s))
</script>

<template>
  <ul class="scards">
    <li v-for="s in services" :key="s.id">
      <RouterLink :to="`/services/${s.id}`">
        <component :is="iconOf(s)" :size="16" :stroke-width="1.6" aria-hidden="true" />
        <span class="scards__text">
          <strong>{{ s.name }}</strong>
          <small class="tnum">{{ note(s) }}</small>
        </span>
        <UiStatusDot :status="s.dot" :label="s.label" />
      </RouterLink>
    </li>
  </ul>
</template>

<style scoped>
.scards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
  gap: 8px;
}

.scards a {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 52px;
  padding: 8px 14px;
  border-radius: 12px;
  font-size: 13px;
  background: var(--surface-card-mist);
  transition: background 0.15s;
}

.scards a:hover {
  background: var(--active-bg);
}

.scards svg {
  flex: none;
  color: var(--color-ink-mid);
}

.scards__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.scards strong {
  font-weight: 500;
}

.scards strong,
.scards small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.scards small {
  font-size: 11.5px;
  color: var(--color-slate-gray);
}
</style>
