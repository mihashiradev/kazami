<script setup>
import { computed, provide, ref, useTemplateRef, watch, watchEffect } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Check, LockKeyhole } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import { Controls } from '@backend/controls'
import { savedAt, useSettingsNotes } from '@backend/settings'
import { useAuth } from '@/composables/useAuth'
import { SETTINGS_SECTIONS } from '@/config/navigation'
import { t } from '@/i18n'

// Organization settings: sections on the left (on a phone, a scrolling strip on top),
// section content on the right. Each section has its own URL, changes are saved right away.
const route = useRoute()
const router = useRouter()
const auth = useAuth()
// A section is visible to those with access to its area; one's own organizations to everyone.
// Sources also open for those with a right only in their project: they will not see others' sources in the list
const canSee = computed(() => ['orgs', 'sources'].includes(current.value.key) || auth.allowed(current.value.area))

// Counters and marks next to the sections
const notes = useSettingsNotes()
const sections = computed(() => SETTINGS_SECTIONS.filter((s) => !s.area || auth.allowed(s.area) || (s === current.value && canSee.value)).map((s) => ({ ...s, ...notes.value[s.key] })))
const current = computed(() => SETTINGS_SECTIONS.find((s) => s.key === route.meta.section) ?? SETTINGS_SECTIONS[0])

// The role has no access to general settings: open the first section it can see
watchEffect(() => {
  if (current.value.key !== 'general' || canSee.value) return
  if (auth.allowed('users')) router.replace('/settings/users')
  else if (auth.allowed('sources')) router.replace('/settings/sources')
})

// "Saved", briefly after each change
const flash = ref(false)
let timer = null
watch(savedAt, () => {
  flash.value = true
  clearTimeout(timer)
  timer = setTimeout(() => (flash.value = false), 1600)
})

// A page inside a section (a source) names itself, the section itself then moves into the path
const pageName = ref('')
provide('settingsPage', pageName)
const inner = computed(() => (route.params.id ? pageName.value || route.meta.title : ''))
const title = computed(() => inner.value || (current.value.key === 'general' ? t('common.settings') : current.value.label))
const crumbs = computed(() => [
  ...(current.value.key === 'general' ? [] : [{ label: t('common.settings'), to: '/settings' }]),
  ...(inner.value ? [{ label: current.value.label, to: current.value.to }] : []),
])

// On a narrow screen the sections are a strip: the open one must be visible in it
const nav = useTemplateRef('nav')
watch(
  [nav, () => current.value.key],
  () => {
    const item = nav.value?.querySelector('.is-active')
    if (item) nav.value.scrollLeft = item.offsetLeft - (nav.value.clientWidth - item.offsetWidth) / 2
  },
  { flush: 'post' },
)
</script>

<template>
  <PageTopBar :title="title" :crumbs="crumbs">
    <Transition name="fade">
      <span v-if="flash" class="settings__saved"><Check :size="14" />{{ t('settings.saved') }}</span>
    </Transition>
    <component :is="Controls" v-if="route.meta.controls && canSee" class="hide-sm" />
  </PageTopBar>

  <div class="settings">
    <header class="settings__head">
      <h1>{{ t('common.settings') }}</h1>
      <p>{{ t('settings.intro', { org: auth.org.value?.name }) }}</p>
    </header>

    <div class="settings__body">
      <nav ref="nav" class="snav" :aria-label="t('settings.nav.aria')">
        <RouterLink
          v-for="s in sections"
          :key="s.key"
          :to="s.to"
          class="snav__item"
          :class="{ 'is-active': current.key === s.key }"
          :aria-current="current.key === s.key ? 'page' : undefined"
        >
          <component :is="s.icon" :size="16" />
          <span class="snav__label">{{ s.label }}</span>
          <small v-if="s.note" class="snav__note">{{ s.note }}</small>
          <small v-else-if="s.count != null" class="snav__count tnum">{{ s.count }}</small>
          <i v-if="s.dot" class="snav__dot" :class="`is-${s.dot}`" />
        </RouterLink>
      </nav>

      <div v-if="!canSee" class="settings__denied">
        <LockKeyhole :size="20" />
        <i18n-t keypath="settings.denied" tag="p">
          <template #role>{{ auth.role.value?.name }}</template>
          <template #link><RouterLink to="/profile">{{ t('settings.deniedLink') }}</RouterLink></template>
        </i18n-t>
      </div>

      <div v-else class="settings__main">
        <RouterView v-slot="{ Component, route: r }">
          <Transition name="sfade" mode="out-in">
            <component :is="Component" :key="r.meta.section" />
          </Transition>
        </RouterView>
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.settings__head {
  margin-bottom: 24px;
}

.settings__head h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 36px;
  font-weight: 400;
  letter-spacing: -0.5px;
}

.settings__head p {
  margin-top: 4px;
  font-size: 14px;
  color: var(--color-slate-gray);
}

.settings__denied {
  display: flex;
  align-items: center;
  gap: 12px;
  max-width: 640px;
  padding: 18px 20px;
  border-radius: var(--radius-card);
  font-size: 14px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

.settings__denied a {
  color: var(--color-ink-black);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.settings__saved {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  color: var(--status-ok);
}

.settings__body {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: 28px;
  align-items: start;
}

.settings__main {
  container-type: inline-size;
  min-width: 0;
}

/* ——— Sections ——— */
.snav {
  position: sticky;
  top: 76px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.snav__item {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 10px;
  border-radius: 10px;
  font-size: 13.5px;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s;
}

.snav__item:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.snav__item.is-active {
  color: var(--color-ink-black);
  background: var(--active-bg);
}

.snav__label {
  flex: 1;
  white-space: nowrap;
}

.snav__count,
.snav__note {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.snav__note {
  color: var(--warn-mid);
}

.snav__dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
}

.snav__dot.is-ok {
  background: var(--status-ok);
}

.snav__dot.is-warn {
  background: var(--status-warn);
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.25s;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

.sfade-enter-active {
  transition: opacity 0.2s ease, transform 0.28s var(--ease-out);
}

.sfade-leave-active {
  transition: opacity 0.1s ease;
}

.sfade-enter-from {
  opacity: 0;
  transform: translateY(6px);
}

.sfade-leave-to {
  opacity: 0;
}

/* Narrow: the sections are a horizontal strip above the content */
@container (max-width: 860px) {
  .settings__body {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }

  .snav {
    position: sticky;
    top: 56px;
    z-index: 5;
    flex-direction: row;
    margin: 0 -14px;
    padding: 8px 14px;
    overflow-x: auto;
    scrollbar-width: none;
    background: var(--color-paper-white);
  }

  .snav__item {
    flex: none;
    height: 32px;
  }

  .snav__count,
  .snav__note {
    display: none;
  }
}

@media (max-width: 1023.98px) {
  .settings {
    padding: 24px 28px 72px;
  }
}

@media (max-width: 639.98px) {
  .settings {
    padding: 18px 14px 64px;
  }

  .settings__head h1 {
    font-size: 30px;
  }
}
</style>
