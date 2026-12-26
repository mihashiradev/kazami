<script setup>
import { computed, ref } from 'vue'
import AsideCard from './AsideCard.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { t } from '@/i18n'

// Neighbours: services of the same stack or host. The whole row is a link
const props = defineProps({
  title: { type: String, required: true },
  items: { type: Array, required: true }, // [{ id, to, dot, name, note, title }]
})
const SHORT = 8
const all = ref(false)
const shown = computed(() => (all.value ? props.items : props.items.slice(0, SHORT)))
</script>

<template>
  <AsideCard :title="title">
    <template #action><slot name="action" /></template>
    <ul>
      <li v-for="i in shown" :key="i.id">
        <RouterLink :to="i.to" :title="i.title"><UiStatusDot :status="i.dot" /><b>{{ i.name }}</b><small>{{ i.note }}</small></RouterLink>
      </li>
    </ul>
    <button v-if="items.length > shown.length" type="button" class="acard__more" @click="all = true">{{ t('charts.timeline.more', { n: items.length - shown.length }) }}</button>
  </AsideCard>
</template>

<style scoped>
ul {
  margin: 0 -10px -6px;
}

a {
  display: flex;
  align-items: center;
  gap: 9px;
  min-height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 13px;
}

a:hover {
  background: var(--color-paper-white);
}

b {
  flex: none;
  max-width: 70%;
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

small {
  min-width: 0;
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

ul + .acard__more {
  margin-top: 12px;
}
</style>
