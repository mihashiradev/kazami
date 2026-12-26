import { computed, shallowRef, watch } from 'vue'
import { BookOpen } from 'lucide-vue-next'
import { pages } from '@backend/pages'
import { useSearchItems } from '@backend/shell'
import { useAuth } from '@/composables/useAuth'
import { useNavigation } from '@/composables/useNavigation'
import { SETTINGS_SECTIONS } from '@/config/navigation'
import { matching } from '@/lib/search'
import { t } from '@/i18n'

// Group keys; labels are search.group.<key>
const GROUPS = ['pages', 'dashboards', 'hosts', 'clusters', 'services', 'containers', 'checks', 'alerts', 'projects', 'sources', 'users', 'settings', 'help']
const PER_GROUP = 6
const PAGES_SHOWN = 6

const pageItem = (group, subtitle) => (p) => ({ id: `page:${p.to}`, group, title: p.label, subtitle, to: p.to, icon: p.icon, keywords: p.keywords ?? '' })

function grouped(items, labels = {}) {
  let i = 0
  return GROUPS.map((g) => ({ label: labels[g] ?? t(`search.group.${g}`), items: items.filter((it) => it.group === g).slice(0, PER_GROUP) }))
    .filter((g) => g.items.length)
    .map((g) => ({ ...g, items: g.items.map((it) => ({ ...it, index: i++ })) }))
}

/**
 * Search over sections, settings, help and everything in the organization.
 * @param query the search string
 * @param open whether the window is open: a closed one does not ask the hub
 */
export function useSearch(query, open) {
  const auth = useAuth()
  const { main, extra } = useNavigation()
  const { items, busy, failed } = useSearchItems(query, open)
  const pagesNow = computed(() => [...main.value, ...extra.value].filter((p) => p.to !== '/ai' || auth.aiOn.value).map(pageItem('pages', t('search.page'))))
  const settings = computed(() =>
    SETTINGS_SECTIONS.filter((s) => pages[s.page] && (!s.area || auth.allowed(s.area))).map(pageItem('settings', t('nav.settings'))),
  )

  // Help is loaded when search is first opened: it does not belong in the main app file
  const docs = shallowRef(null)
  watch(open, async (v) => v && !docs.value && (docs.value = await import('@/lib/docs')), { immediate: true })
  const help = computed(() =>
    (docs.value?.searchDocs(query.value) ?? []).map((r) => ({
      id: `help:${r.doc.slug}#${r.anchor ?? ''}`, group: 'help', title: r.doc.title, subtitle: r.snippet, icon: BookOpen,
      to: { path: `/help/${r.doc.slug}`, hash: r.anchor ? `#${r.anchor}` : '' },
    })),
  )

  const results = computed(() => {
    if (!query.value.trim()) return grouped([...pagesNow.value.slice(0, PAGES_SHOWN), ...items.value], { hosts: t('search.attention') })
    return grouped([...matching([...pagesNow.value, ...settings.value], query.value), ...items.value, ...help.value])
  })
  const flat = computed(() => results.value.flatMap((g) => g.items))
  return { results, flat, busy, failed }
}
