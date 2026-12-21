import { computed, unref } from 'vue'
import { searchHints, searchItems } from '@backend/shell'
import { MAIN_NAV, EXTRA_PAGES } from '@/config/navigation'
import { normalize } from '@/lib/format'
import { t } from '@/i18n'

// Group keys; labels are search.group.<key>
const GROUPS = ['pages', 'dashboards', 'hosts', 'containers', 'alerts', 'projects', 'sources']
const PER_GROUP = 6

const PAGES = [...MAIN_NAV, ...EXTRA_PAGES].map((p) => ({
  id: `page:${p.to}`,
  group: 'pages',
  title: p.label,
  subtitle: t('search.page'),
  to: p.to,
  icon: p.icon,
  keywords: p.keywords ?? '',
}))

const indexed = (item) => ({
  ...item,
  haystack: normalize(`${item.title} ${item.subtitle} ${item.keywords ?? ''}`),
  needle: normalize(item.title),
})

function group(items, labels = {}) {
  let i = 0
  return GROUPS.map((g) => ({ label: labels[g] ?? t(`search.group.${g}`), items: items.filter((it) => it.group === g) }))
    .filter((g) => g.items.length)
    .map((g) => ({ ...g, items: g.items.map((it) => ({ ...it, index: i++ })) }))
}

/** Search over sections and everything the hub provides: hosts, containers, alerts, projects, sources. */
export function useSearch(query) {
  const results = computed(() => {
    const q = normalize(unref(query).trim())
    if (!q) return group([...PAGES.slice(0, 6), ...searchHints()], { hosts: t('search.attention') })
    const tokens = q.split(/\s+/)
    const found = [...PAGES, ...searchItems()]
      .map(indexed)
      .filter((it) => tokens.every((tok) => it.haystack.includes(tok)))
      .map((it) => ({ ...it, score: it.needle.startsWith(q) ? 0 : it.needle.includes(q) ? 1 : 2 }))
      .sort((a, b) => a.score - b.score)
    const limited = GROUPS.flatMap((g) => found.filter((it) => it.group === g).slice(0, PER_GROUP))
    return group(limited)
  })

  const flat = computed(() => results.value.flatMap((g) => g.items))
  return { results, flat }
}

/** Splits text into parts to highlight a match. */
export function highlight(text, query) {
  const q = normalize(query.trim()).split(/\s+/)[0]
  if (!q) return [{ text, hit: false }]
  const at = normalize(text).indexOf(q)
  if (at < 0) return [{ text, hit: false }]
  return [
    { text: text.slice(0, at), hit: false },
    { text: text.slice(at, at + q.length), hit: true },
    { text: text.slice(at + q.length), hit: false },
  ].filter((p) => p.text)
}
