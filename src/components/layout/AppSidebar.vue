<script setup>
import { Search, X } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import OrgSwitcher from './OrgSwitcher.vue'
import SidebarItem from './SidebarItem.vue'
import SidebarGroup from './SidebarGroup.vue'
import { computed } from 'vue'
import { MAIN_NAV, ALL_PROJECTS, SETTINGS_NAV } from '@/config/navigation'
import AccountMenu from '@/components/account/AccountMenu.vue'
import { useAuth } from '@/composables/useAuth'
import { DASH_ICONS, colorValue, useDashboards } from '@/composables/useDashboards'
import { PROJECTS } from '@/data/mock'
import { useLayout } from '@/composables/useLayout'
import { useAlerting } from '@/composables/useAlerting'
import { useSources } from '@/composables/useSources'
import { t } from '@/i18n'

const { sidebarOpen, openPalette, closeSidebar } = useLayout()

// "Settings" is seen by those who have access to users or organization settings
const auth = useAuth()
const canSettings = computed(() => auth.allowed('org') || auth.allowed('users'))

// Favorite dashboards come from the builder; order: recently changed first
const dash = useDashboards()
const favorites = computed(() =>
  dash.list
    .filter((d) => d.favorite)
    .sort((a, b) => b.updatedAt - a.updatedAt)
    .map((d) => ({ to: `/dashboards/${d.id}`, label: d.title, icon: DASH_ICONS[d.icon], iconColor: colorValue(d.color) })),
)

// The counter on "Alerts" is how many are firing and not yet acknowledged
const alerting = useAlerting()
const firing = computed(() => alerting.active.value.filter((a) => a.status === 'firing').length)
// …and on "Sources", how many are not bound to projects
const sources = useSources()
const nav = computed(() =>
  MAIN_NAV.map((item) =>
    item.to === '/alerts' ? { ...item, count: firing.value } : item.to === '/sources' ? { ...item, count: sources.counts.value.unknown } : item,
  ),
)
</script>

<template>
  <aside class="sidebar" :class="{ 'is-open': sidebarOpen }" :aria-label="t('layout.sidebar.navigation')">
    <div class="sidebar__top">
      <OrgSwitcher />
      <UiButton icon-only size="sm" class="sidebar__icon" :aria-label="t('common.search')" :title="t('layout.sidebar.searchHint')" @click="openPalette">
        <Search />
      </UiButton>
      <UiButton icon-only size="sm" class="sidebar__icon only-compact" :aria-label="t('layout.sidebar.closeMenu')" @click="closeSidebar">
        <X />
      </UiButton>
    </div>

    <div class="sidebar__scroll">
      <nav :aria-label="t('layout.sidebar.main')">
        <SidebarGroup>
          <SidebarItem v-for="item in nav" :key="item.to" v-bind="item" />
        </SidebarGroup>
      </nav>

      <SidebarGroup :title="t('layout.sidebar.projects')">
        <SidebarItem
          v-for="p in PROJECTS"
          :key="p.id"
          :to="`/projects/${p.id}`"
          :label="p.name"
          :badge="{ letter: p.letter, tint: p.tint }"
        />
        <SidebarItem v-bind="ALL_PROJECTS" exact />
      </SidebarGroup>

      <SidebarGroup :title="t('layout.sidebar.favorites')">
        <SidebarItem v-for="f in favorites" :key="f.to" v-bind="f" exact />
        <RouterLink v-if="!favorites.length" to="/dashboards" class="sidebar__hint">
          {{ t('layout.sidebar.favoritesHint') }}
        </RouterLink>
      </SidebarGroup>
    </div>

    <div class="sidebar__bottom">
      <SidebarItem v-if="canSettings" v-bind="SETTINGS_NAV" />
      <div class="sidebar__account">
        <AccountMenu />
      </div>
    </div>
  </aside>
</template>

<style scoped>
.sidebar__hint {
  display: block;
  padding: 4px 10px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--color-ash-gray);
}

.sidebar__hint:hover {
  color: var(--color-slate-gray);
}

.sidebar {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--sidebar-bg);
  border-right: 1px solid var(--border-hairline);
}

.sidebar__top {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 22px 12px 6px 18px;
  min-width: 0;
}

.sidebar__icon {
  color: var(--color-slate-gray);
}

.sidebar__icon:hover {
  color: var(--color-ink-black);
}

.sidebar__scroll {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 24px;
  padding: 16px 12px;
  overflow-y: auto;
  scrollbar-width: thin;
}

.sidebar__bottom {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 12px 12px;
  border-top: 1px solid var(--border-hairline);
}

.sidebar__account {
  display: flex;
  align-items: center;
  gap: 6px;
}

/* Mobile and tablet: a slide-out panel */
@media (max-width: 1023.98px) {
  .sidebar {
    position: fixed;
    inset: 0 auto 0 0;
    z-index: 60;
    width: min(300px, 86vw);
    transform: translateX(-102%);
    transition: transform 0.28s var(--ease-out), box-shadow 0.28s;
  }
  .sidebar.is-open {
    transform: none;
    box-shadow: var(--shadow-subtle-2);
  }
  .sidebar__top {
    padding-top: 16px;
  }
}
</style>
