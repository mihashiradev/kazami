import { computed } from 'vue'
import { checksOn } from '@backend/checks'
import { clustersOn } from '@backend/clusters'
import { tracesOn } from '@backend/traces'
import { workloads } from '@backend/workloads'
import { extraPages, mainNav, pageTabs } from '@/config/navigation'

// Menu, section tabs and pages for search, considering what the organization put in the menu and what is on in the hub
const on = computed(() => ({ traces: tracesOn.value, checks: checksOn.value, clusters: clustersOn.value }))
const main = computed(() => mainNav(workloads.value, on.value))
const tabs = computed(() => pageTabs(workloads.value, on.value))
const extra = computed(() => extraPages(workloads.value, on.value))

export const useNavigation = () => ({ main, tabs, extra })
