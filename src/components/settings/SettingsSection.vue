<script setup>
// A card for a group of settings: title, explanation, actions on the right and the content
defineProps({
  title: { type: String, required: true },
  description: { type: String, default: '' },
  tone: { type: String, default: '' }, // danger — the danger zone
})
</script>

<template>
  <section class="ssec" :class="tone && `is-${tone}`">
    <header class="ssec__head">
      <div class="ssec__titles">
        <h2>{{ title }}</h2>
        <p v-if="description || $slots.description"><slot name="description">{{ description }}</slot></p>
      </div>
      <div v-if="$slots.actions" class="ssec__actions"><slot name="actions" /></div>
    </header>
    <slot />
  </section>
</template>

<style scoped>
.ssec {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
  padding: 22px 24px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  scroll-margin-top: 80px;
}

.ssec.is-danger {
  background: transparent;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--status-crit) 30%, transparent);
}

.ssec__head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px 16px;
}

.ssec__titles {
  min-width: 0;
  flex: 1 1 280px;
}

.ssec__head h2 {
  font-size: 16px;
  font-weight: 500;
}

.ssec__head p {
  max-width: 680px;
  margin-top: 3px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.ssec__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.ssec :deep(.k-input) {
  background: var(--color-paper-white);
}

/* The card is taller than its rows (a long one is next to it): the rows share its height */
.ssec > :deep(:has(> .srow)) {
  flex: 1 0 auto;
  display: flex;
  flex-direction: column;
}

.ssec > :deep(* > .srow) {
  flex: 1 0 auto;
}

@media (max-width: 639.98px) {
  .ssec {
    padding: 18px;
  }
}
</style>
