<script setup>
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppSidebar from '@/components/layout/AppSidebar.vue'
import CommandPalette from '@/components/layout/CommandPalette.vue'
import { useLayout } from '@/composables/useLayout'
import { useHotkey, isTypingTarget } from '@/composables/useHotkey'

const route = useRoute()
const { sidebarOpen, paletteOpen, closeSidebar, openPalette, closePalette } = useLayout()

watch(() => route.fullPath, closeSidebar)

// The sign-in page has no menu; until the route is known, draw nothing so that the menu does not flash
const ready = computed(() => route.matched.length > 0)
const bare = computed(() => route.meta.bare)

// Ctrl/⌘ K — by key code, so that it also works with a Russian keyboard layout
useHotkey(
  (e) => e.code === 'KeyK' && (e.metaKey || e.ctrlKey) && !route.meta.bare,
  (e) => {
    e.preventDefault()
    paletteOpen.value ? closePalette() : openPalette()
  },
)
useHotkey(
  (e) => !route.meta.bare && e.code === 'Slash' && !e.ctrlKey && !e.metaKey && !isTypingTarget(e) && !paletteOpen.value,
  (e) => {
    e.preventDefault()
    openPalette()
  },
)
useHotkey((e) => e.key === 'Escape' && sidebarOpen.value, closeSidebar)
</script>

<template>
  <RouterView v-if="ready && bare" />
  <div v-else-if="ready" class="shell">
    <AppSidebar />
    <Transition name="scrim">
      <div v-if="sidebarOpen" class="shell__scrim" aria-hidden="true" @click="closeSidebar" />
    </Transition>
    <main class="shell__main">
      <RouterView />
    </main>
    <CommandPalette />
  </div>
</template>

<style scoped>
.shell {
  display: grid;
  grid-template-columns: var(--sidebar-w) minmax(0, 1fr);
  height: 100%;
}

.shell__main {
  min-width: 0;
  overflow-y: auto;
  background: var(--color-paper-white);
}

:global(html.is-scroll-locked) .shell__main {
  overflow: hidden;
}

.shell__scrim {
  position: fixed;
  inset: 0;
  z-index: 50;
  background: rgb(23 25 28 / 0.22);
}

.scrim-enter-active,
.scrim-leave-active {
  transition: opacity 0.25s ease;
}

.scrim-enter-from,
.scrim-leave-to {
  opacity: 0;
}

@media (max-width: 1023.98px) {
  .shell {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
