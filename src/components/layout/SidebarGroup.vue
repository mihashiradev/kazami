<script setup>
defineProps({ title: { type: String, default: '' } })
</script>

<template>
  <div class="sidebar-group" role="group" :aria-label="title || undefined">
    <div v-if="title" class="sidebar-group__title">{{ title }}</div>
    <slot />
  </div>
</template>

<style scoped>
.sidebar-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sidebar-group__title {
  padding: 0 10px 6px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}
</style>
