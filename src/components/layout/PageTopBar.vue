<script setup>
import { ChevronLeft, Menu, Search } from 'lucide-vue-next'
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import UiButton from '@/components/ui/UiButton.vue'
import { useLayout } from '@/composables/useLayout'
import { useNavigation } from '@/composables/useNavigation'
import { t } from '@/i18n'

// crumbs is the path to the current page: [{ label, to }]
defineProps({
  title: { type: String, required: true },
  crumbs: { type: Array, default: () => [] },
})

const route = useRoute()
const router = useRouter()
// A section of several pages: tabs instead of the title
const { tabs: sets } = useNavigation()
const tabs = computed(() => sets.value.find((set) => set.some((p) => p.to === route.path)))
const { toggleSidebar, openPalette } = useLayout()

function back() {
  if (window.history.state?.back) router.back()
  else router.push('/')
}
</script>

<template>
  <header class="topbar">
    <div class="topbar__left">
      <UiButton icon-only size="sm" class="topbar__icon only-compact" :aria-label="t('layout.topbar.openMenu')" @click="toggleSidebar">
        <Menu />
      </UiButton>
      <UiButton icon-only size="sm" class="topbar__icon only-wide" :aria-label="t('common.back')" @click="back">
        <ChevronLeft />
      </UiButton>
      <nav v-if="crumbs.length" class="topbar__crumbs" :aria-label="t('layout.topbar.breadcrumbs')">
        <template v-for="c in crumbs" :key="c.to">
          <RouterLink :to="c.to" class="topbar__crumb">{{ c.label }}</RouterLink>
          <span class="topbar__sep" aria-hidden="true">/</span>
        </template>
      </nav>
      <nav v-if="tabs" class="topbar__tabs" :aria-label="t('layout.topbar.tabs')">
        <RouterLink v-for="p in tabs" :key="p.to" :to="p.to" class="topbar__tab" :aria-current="p.to === route.path ? 'page' : undefined">{{ p.label }}</RouterLink>
      </nav>
      <slot v-else name="title"><span class="topbar__title">{{ title }}</span></slot>
    </div>
    <div class="topbar__right">
      <slot />
      <UiButton icon-only class="topbar__icon only-compact" :aria-label="t('common.search')" @click="openPalette">
        <Search />
      </UiButton>
    </div>
  </header>
</template>

<style scoped>
.topbar {
  position: sticky;
  top: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  height: 56px;
  padding: 0 24px 0 16px;
  background: color-mix(in srgb, var(--color-paper-white) 86%, transparent);
  backdrop-filter: blur(12px);
}

.topbar__left,
.topbar__right {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.topbar__icon {
  color: var(--color-slate-gray);
}

.topbar__icon:hover {
  color: var(--color-ink-black);
}

.topbar__icon :deep(svg) {
  width: 18px;
  height: 18px;
}

.topbar__title {
  font-size: 14px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.topbar__tabs {
  display: flex;
  gap: 2px;
  min-width: 0;
  padding: 3px;
  border-radius: 9999px;
  background: var(--surface-card-mist);
  overflow-x: auto;
  scrollbar-width: none;
}

.topbar__tab {
  flex: none;
  padding: 0 12px;
  border-radius: 9999px;
  font-size: 13px;
  line-height: 26px;
  white-space: nowrap;
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.topbar__tab:hover,
.topbar__tab[aria-current] {
  color: var(--color-ink-black);
}

.topbar__tab[aria-current] {
  background: var(--seg-thumb);
  box-shadow: var(--shadow-subtle);
}

.topbar__crumbs {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 14px;
  white-space: nowrap;
}

.topbar__crumb {
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.topbar__crumb:hover {
  color: var(--color-ink-black);
}

.topbar__sep {
  color: var(--color-smoke-gray);
}

@media (max-width: 639.98px) {
  .topbar__crumbs .topbar__crumb:not(:last-of-type),
  .topbar__crumbs .topbar__sep:not(:last-of-type) {
    display: none;
  }
}

@media (max-width: 639.98px) {
  .topbar {
    padding: 0 10px 0 8px;
  }
}
</style>
