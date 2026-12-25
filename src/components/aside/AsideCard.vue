<script setup>
// Right column card: title, an action to its right and the content
defineProps({ title: { type: String, default: '' } })
</script>

<template>
  <section class="acard">
    <header v-if="title">
      <h2>{{ title }}</h2>
      <slot name="action" />
    </header>
    <slot />
  </section>
</template>

<style scoped>
.acard {
  min-width: 0;
  padding: 16px 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.acard header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 24px;
  margin-bottom: 6px;
}

.acard h2 {
  font-size: 14px;
  font-weight: 500;
}

.acard :deep(.acard__more) {
  margin-top: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.acard :deep(.acard__more:hover) {
  color: var(--color-ink-black);
}

@container (min-width: 700px) and (max-width: 1080px) {
  .acard {
    margin-bottom: 12px;
    break-inside: avoid;
  }
}
</style>
