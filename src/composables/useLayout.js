import { ref } from 'vue'

// Shell state: the mobile menu and the search command palette.
const sidebarOpen = ref(false)
const paletteOpen = ref(false)

export function useLayout() {
  return {
    sidebarOpen,
    paletteOpen,
    toggleSidebar: () => (sidebarOpen.value = !sidebarOpen.value),
    closeSidebar: () => (sidebarOpen.value = false),
    openPalette: () => {
      sidebarOpen.value = false
      paletteOpen.value = true
    },
    closePalette: () => (paletteOpen.value = false),
  }
}
