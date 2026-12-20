<script setup>
defineProps({
  title: { type: String, default: '' },
  as: { type: String, default: 'h3' },
})
</script>

<template>
  <header class="ui-card-header">
    <component :is="as" class="ui-card-header__title">
      <slot name="title">{{ title }}</slot>
    </component>
    <div v-if="$slots.default" class="ui-card-header__aside">
      <slot />
    </div>
  </header>
</template>

<style scoped>
.ui-card-header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
}

.ui-card-header__title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 500;
  letter-spacing: -0.1px;
}

.ui-card-header__aside {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--t-mid, var(--color-slate-gray));
  white-space: nowrap;
}
</style>
