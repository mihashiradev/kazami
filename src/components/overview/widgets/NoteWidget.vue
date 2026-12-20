<script setup>
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import { t } from '@/i18n'

// A note for the team. Links in the text become clickable.
defineProps({ options: { type: Object, required: true } })
const parts = (text) => (text ?? '').split(/(https?:\/\/[^\s]+)/g)
</script>

<template>
  <UiCard class="note" variant="tint" tint="orange" :aria-label="options.title || t('overview.catalog.widgets.note.name')">
    <UiCardHeader :title="options.title || t('overview.catalog.widgets.note.name')" />
    <p v-if="options.text" class="note__text">
      <template v-for="(p, i) in parts(options.text)" :key="i">
        <a v-if="i % 2" :href="p" target="_blank" rel="noopener noreferrer">{{ p }}</a>
        <template v-else>{{ p }}</template>
      </template>
    </p>
    <p v-else class="note__empty">{{ t('overview.w.note.empty') }}</p>
  </UiCard>
</template>

<style scoped>
.note {
  gap: 8px;
}

.note__text {
  font-size: 14px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.note__text a {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.note__empty {
  font-size: 13px;
  color: var(--color-slate-gray);
}
</style>
