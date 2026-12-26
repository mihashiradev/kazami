import { computed } from 'vue'
import { tracesOn } from '@backend/traces'
import { workloads } from '@backend/workloads'
import { extraPages, mainNav, pageTabs } from '@/config/navigation'

// Menu, section tabs and pages for search, considering what the organization put in the menu
const main = computed(() => mainNav(workloads.value, tracesOn.value))
const tabs = computed(() => pageTabs(workloads.value))
const extra = computed(() => extraPages(workloads.value))

export const useNavigation = () => ({ main, tabs, extra })
