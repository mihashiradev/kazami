<script setup>
import { Search, X } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import OrgSwitcher from './OrgSwitcher.vue'
import ProjectSwitcher from './ProjectSwitcher.vue'
import SidebarItem from './SidebarItem.vue'
import SidebarGroup from './SidebarGroup.vue'
import { computed } from 'vue'
import { SETTINGS_NAV } from '@/config/navigation'
import AccountMenu from '@/components/account/AccountMenu.vue'
import { useAuth } from '@/composables/useAuth'
import { useOrganizations } from '@/composables/useOrganizations'
import { useLayout } from '@/composables/useLayout'
import { useNavigation } from '@/composables/useNavigation'
import { useProjectScope } from '@/composables/useProjectScope'
import { useShell } from '@backend/shell'
import { t } from '@/i18n'

const { sidebarOpen, openPalette, closeSidebar } = useLayout()

// "Settings" is seen by those who have access to at least one of its sections
const auth = useAuth()
const canSettings = computed(() => auth.allowed('org') || auth.allowed('users') || auth.allowed('sources'))
const { current: org } = useOrganizations()

const { counts, favorites } = useShell()
const { project } = useProjectScope()
const { main } = useNavigation()
// With a project selected, its overview is the "Overview"
const nav = computed(() =>
  main.value.filter((item) => item.to !== '/ai' || auth.aiOn.value).map((item) => ({
    ...item,
    count: counts.value[item.to],
    ...(item.to === '/' && project.value && { to: `/projects/${project.value.id}` }),
  })),
)
</script>

<template>
  <aside class="sidebar" :class="{ 'is-open': sidebarOpen }" :aria-label="t('layout.sidebar.navigation')">
    <div class="sidebar__top">
      <OrgSwitcher v-if="org" />
      <UiButton icon-only size="sm" class="sidebar__icon" :aria-label="t('common.search')" :title="t('layout.sidebar.searchHint')" @click="openPalette">
        <Search />
      </UiButton>
      <UiButton icon-only size="sm" class="sidebar__icon only-compact" :aria-label="t('layout.sidebar.closeMenu')" @click="closeSidebar">
        <X />
      </UiButton>
    </div>

    <ProjectSwitcher v-if="org" />

    <div class="sidebar__scroll">
      <!-- Without an organization there are no sections: only the profile and help -->
      <template v-if="org">
        <nav :aria-label="t('layout.sidebar.main')">
          <SidebarGroup>
            <SidebarItem v-for="item in nav" :key="item.label" v-bind="item" />
          </SidebarGroup>
        </nav>

        <SidebarGroup :title="t('layout.sidebar.favorites')">
          <SidebarItem v-for="f in favorites" :key="f.to" v-bind="f" exact />
          <RouterLink v-if="!favorites.length" to="/dashboards" class="sidebar__hint">
            {{ t('layout.sidebar.favoritesHint') }}
          </RouterLink>
        </SidebarGroup>
      </template>
    </div>

    <div class="sidebar__bottom">
      <!-- The number is the sources that have no project chosen yet -->
      <SidebarItem v-if="canSettings" v-bind="SETTINGS_NAV" :count="auth.allowed('sources') ? counts['/settings/sources'] : 0" />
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
