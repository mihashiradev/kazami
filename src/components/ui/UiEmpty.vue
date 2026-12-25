<script setup>
// No data: the same card on all pages, what will be here and what to do for that.
// tone="ok" — empty because all is well; compact — inside a section, not instead of the page;
// bare — inside another card: no background, centered in the free space; spin — waiting for data
defineProps({
  icon: { type: [Object, Function], default: null },
  title: { type: String, default: '' },
  text: { type: String, default: '' },
  tone: { type: String, default: '' },
  compact: { type: Boolean, default: false },
  bare: { type: Boolean, default: false },
  spin: { type: Boolean, default: false },
})
</script>

<template>
  <div class="empty" :class="{ 'is-compact': compact, 'is-ok': tone === 'ok', 'is-bare': bare, 'is-spin': spin }">
    <span v-if="icon" class="empty__icon"><component :is="icon" :size="compact ? 17 : 21" :stroke-width="1.7" /></span>
    <h2 v-if="title">{{ title }}</h2>
    <p v-if="text">{{ text }}</p>
    <div v-if="$slots.default" class="empty__actions"><slot /></div>
  </div>
</template>

<style scoped>
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 300px;
  padding: 40px 24px;
  border-radius: var(--radius-card);
  text-align: center;
  background: var(--surface-card-mist);
}

.empty__icon {
  display: grid;
  place-items: center;
  width: 46px;
  height: 46px;
  margin-bottom: 6px;
  border-radius: 14px;
  color: var(--color-slate-gray);
  background: var(--color-paper-white);
}

.is-ok .empty__icon {
  color: var(--status-ok);
}

.is-spin .empty__icon svg {
  animation: empty-spin 1.1s linear infinite;
}

@keyframes empty-spin {
  to {
    transform: rotate(360deg);
  }
}

.empty h2 {
  font-size: 16px;
  font-weight: 500;
}

.empty p {
  max-width: 480px;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
  text-wrap: balance;
}

.empty__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 10px;
}

.is-compact {
  gap: 6px;
  min-height: 128px;
  padding: 22px 20px;
}

.is-compact .empty__icon {
  width: 34px;
  height: 34px;
  margin-bottom: 2px;
  border-radius: 11px;
}

.is-compact h2 {
  font-size: 14px;
}

.is-compact p {
  font-size: 13px;
}

.is-bare {
  flex: 1;
  min-height: 96px;
  padding: 8px 0;
  color: inherit;
  background: none;
}

.is-bare .empty__icon {
  background: rgb(var(--lift) / 0.7);
}

.is-bare p {
  color: var(--t-mid, var(--color-slate-gray));
}
</style>
