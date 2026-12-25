<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'

const props = defineProps({
  to: { type: String, required: true },
  label: { type: String, required: true },
  icon: { type: [Object, Function], default: null },
  iconColor: { type: String, default: '' },
  iconFill: { type: Boolean, default: false },
  count: { type: Number, default: 0 },
  badge: { type: Object, default: null },
  exact: { type: Boolean, default: false },
  keywords: { type: String, default: '' }, // used by search
  also: { type: Array, default: () => [] }, // other addresses of the same section
})

// The section is highlighted on nested pages too: /hosts/web-01 → "Hosts"
const route = useRoute()
const within = (to) => route.path === to || route.path.startsWith(`${to}/`)
const active = computed(() => (props.exact ? route.path === props.to : within(props.to) || props.also.some(within)))
</script>

<template>
  <RouterLink
    :to="to"
    class="nav-item"
    :class="{ 'is-active': active }"
    active-class=""
    exact-active-class=""
    :aria-current="active ? 'page' : undefined"
  >
    <UiLetterBadge v-if="badge" :letter="badge.letter" :tint="badge.tint" size="xs" />
    <component
      :is="icon"
      v-else-if="icon"
      class="nav-item__icon"
      :class="{ 'is-filled': iconColor && iconFill }"
      :style="iconColor ? { color: iconColor } : null"
    />
    <span class="nav-item__label">{{ label }}</span>
    <span v-if="count" class="nav-item__count tnum">{{ count }}</span>
  </RouterLink>
</template>

<style scoped>
.nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 30px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 14px;
  color: var(--color-ink-soft);
  transition: background 0.15s;
}

.nav-item:hover {
  background: var(--hover-bg);
}

.nav-item.is-active {
  background: var(--active-bg);
  color: var(--color-ink-black);
  font-weight: 500;
}

.nav-item__icon {
  width: 16px;
  height: 16px;
  flex: none;
  stroke-width: 1.6;
  color: var(--color-ink-mid);
}

.nav-item__icon.is-filled {
  fill: currentColor;
  stroke-width: 1.2;
}

.nav-item__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav-item__count {
  font-size: 12px;
  font-weight: 400;
  color: var(--color-slate-gray);
}

@media (max-width: 1023.98px) {
  .nav-item {
    height: 36px;
    font-size: 15px;
  }
}
</style>
