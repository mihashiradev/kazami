// Widget catalog for the custom Overview. Only ready cards: no queries,
// each has a few clear settings (host, metric, project…).
import {
  Activity,
  BarChart3,
  BellRing,
  Boxes,
  ChartSpline,
  FolderKanban,
  Gauge,
  History,
  LayoutGrid,
  Link2,
  Radio,
  Server,
  ScrollText,
  Send,
  StickyNote,
} from 'lucide-vue-next'
import { HOSTS, METRICS, PROJECTS } from '@/data/mock'
import { t } from '@/i18n'

// Width in columns of a 6-column grid
export const SIZES = [
  { value: 'sm', label: 'S', title: t('overview.catalog.sizes.sm'), span: 2 },
  { value: 'md', label: 'M', title: t('overview.catalog.sizes.md'), span: 3 },
  { value: 'lg', label: 'L', title: t('overview.catalog.sizes.lg'), span: 4 },
  { value: 'full', label: 'XL', title: t('overview.catalog.sizes.full'), span: 6 },
]

export const CATEGORIES = [
  { id: 'all', label: t('common.all') },
  { id: 'hosts', label: t('overview.catalog.categories.hosts') },
  { id: 'alerts', label: t('overview.catalog.categories.alerts') },
  { id: 'infra', label: t('overview.catalog.categories.infra') },
  { id: 'data', label: t('overview.catalog.categories.data') },
  { id: 'other', label: t('overview.catalog.categories.other') },
]

const metricOptions = METRICS.map((m) => ({ value: m.key, label: m.label }))
const hostOptions = () => HOSTS.map((h) => ({ value: h.id, label: h.online ? h.id : t('overview.catalog.hostOffline', { host: h.id }) }))
const projectOptions = () => PROJECTS.map((p) => ({ value: p.id, label: p.name }))
const firstOnline = () => HOSTS.find((h) => h.online)?.id

export const LINKS = [
  { value: '/hosts', label: t('overview.catalog.links.hosts') },
  { value: '/containers', label: t('overview.catalog.links.containers') },
  { value: '/metrics', label: t('overview.catalog.links.metrics') },
  { value: '/logs', label: t('overview.catalog.links.logs') },
  { value: '/dashboards', label: t('overview.catalog.links.dashboards') },
  { value: '/alerts', label: t('overview.catalog.links.alerts') },
  { value: '/notifications', label: t('overview.catalog.links.notifications') },
  { value: '/sources', label: t('overview.catalog.links.sources') },
  { value: '/ai', label: 'Kazami AI' },
  { value: '/settings', label: t('overview.catalog.links.settings') },
]

/**
 * fields are the widget settings:
 *   select (options), segmented (options), hosts (up to max), links, text, textarea
 * single: there can be only one of these on the Overview
 * title(options): the card title in the editor and the catalog
 */
export const WIDGETS = [
  // ——— Cards of the classic Overview ———
  {
    type: 'fleet',
    name: t('overview.catalog.widgets.fleet.name'),
    description: t('overview.catalog.widgets.fleet.description'),
    category: 'hosts',
    icon: LayoutGrid,
    preview: 'stats',
    sizes: ['md', 'lg', 'full'],
    size: 'lg',
    single: true,
    classic: true,
  },
  {
    type: 'events',
    name: t('overview.catalog.widgets.events.name'),
    description: t('overview.catalog.widgets.events.description'),
    category: 'alerts',
    icon: History,
    preview: 'list',
    sizes: ['sm', 'md'],
    size: 'sm',
    single: true,
    classic: true,
    bare: true,
  },
  {
    type: 'hostMetrics',
    name: t('overview.catalog.widgets.hostMetrics.name'),
    description: t('overview.catalog.widgets.hostMetrics.description'),
    category: 'hosts',
    icon: ChartSpline,
    preview: 'chart',
    sizes: ['lg', 'full'],
    size: 'lg',
    single: true,
    classic: true,
  },
  {
    type: 'alerts',
    name: t('overview.catalog.widgets.alerts.name'),
    description: t('overview.catalog.widgets.alerts.description'),
    category: 'alerts',
    icon: BellRing,
    preview: 'list',
    sizes: ['sm', 'md'],
    size: 'sm',
    single: true,
    classic: true,
  },
  {
    type: 'containers',
    name: t('overview.catalog.widgets.containers.name'),
    description: t('overview.catalog.widgets.containers.description'),
    category: 'infra',
    icon: Boxes,
    preview: 'bars',
    sizes: ['sm', 'md'],
    size: 'sm',
    single: true,
    classic: true,
  },
  {
    type: 'channels',
    name: t('overview.catalog.widgets.channels.name'),
    description: t('overview.catalog.widgets.channels.description'),
    category: 'data',
    icon: Send,
    preview: 'list',
    sizes: ['sm', 'md'],
    size: 'sm',
    single: true,
    classic: true,
  },
  {
    type: 'sources',
    name: t('overview.catalog.widgets.sources.name'),
    description: t('overview.catalog.widgets.sources.description'),
    category: 'data',
    icon: Radio,
    preview: 'list',
    sizes: ['sm', 'md'],
    size: 'sm',
    single: true,
    classic: true,
  },
  {
    type: 'projects',
    name: t('overview.catalog.widgets.projects.name'),
    description: t('overview.catalog.widgets.projects.description'),
    category: 'other',
    icon: FolderKanban,
    preview: 'tiles',
    sizes: ['full'],
    size: 'full',
    single: true,
    classic: true,
    bare: true,
  },

  // ——— Ready widgets ———
  {
    type: 'metricStat',
    name: t('overview.catalog.widgets.metricStat.name'),
    description: t('overview.catalog.widgets.metricStat.description'),
    category: 'hosts',
    icon: Gauge,
    preview: 'stat',
    sizes: ['sm', 'md'],
    size: 'sm',
    fields: [
      { key: 'host', label: t('overview.catalog.fields.host'), type: 'select', options: hostOptions },
      { key: 'metric', label: t('overview.catalog.fields.metric'), type: 'select', options: () => metricOptions },
    ],
    defaults: () => ({ host: firstOnline(), metric: 'cpu' }),
    title: (o, M) => `${M(o.metric)?.label ?? ''} · ${o.host}`,
  },
  {
    type: 'metricChart',
    name: t('overview.catalog.widgets.metricChart.name'),
    description: t('overview.catalog.widgets.metricChart.description'),
    category: 'hosts',
    icon: Activity,
    preview: 'chart',
    sizes: ['md', 'lg', 'full'],
    size: 'md',
    fields: [
      { key: 'metric', label: t('overview.catalog.fields.metric'), type: 'segmented', options: () => metricOptions },
      { key: 'hosts', label: t('overview.catalog.fields.hostsMax', { n: 5 }), type: 'hosts', max: 5 },
    ],
    defaults: () => ({ metric: 'cpu', hosts: HOSTS.filter((h) => h.online && h.project === 'prod').slice(0, 3).map((h) => h.id) }),
    title: (o, M) => t('overview.catalog.titles.metricChart', { metric: M(o.metric)?.label ?? '' }),
  },
  {
    type: 'topHosts',
    name: t('overview.catalog.widgets.topHosts.name'),
    description: t('overview.catalog.widgets.topHosts.description'),
    category: 'hosts',
    icon: BarChart3,
    preview: 'bars',
    sizes: ['sm', 'md'],
    size: 'sm',
    fields: [
      { key: 'metric', label: t('overview.catalog.fields.metric'), type: 'segmented', options: () => metricOptions.filter((m) => m.value !== 'net') },
      { key: 'project', label: t('overview.catalog.fields.project'), type: 'select', options: () => [{ value: 'all', label: t('overview.catalog.allProjects') }, ...projectOptions()] },
      { key: 'count', label: t('overview.catalog.fields.count'), type: 'segmented', options: () => [3, 5, 8].map((n) => ({ value: n, label: String(n) })) },
    ],
    defaults: () => ({ metric: 'cpu', project: 'all', count: 5 }),
    title: (o, M) => t('overview.catalog.titles.topHosts', { metric: M(o.metric)?.label ?? '' }),
  },
  {
    type: 'hostMap',
    name: t('overview.catalog.widgets.hostMap.name'),
    description: t('overview.catalog.widgets.hostMap.description'),
    category: 'hosts',
    icon: LayoutGrid,
    preview: 'tiles',
    sizes: ['md', 'lg', 'full'],
    size: 'md',
    fields: [
      { key: 'metric', label: t('overview.catalog.fields.metric'), type: 'segmented', options: () => metricOptions.filter((m) => m.value !== 'net') },
      { key: 'project', label: t('overview.catalog.fields.project'), type: 'select', options: () => [{ value: 'all', label: t('overview.catalog.allProjects') }, ...projectOptions()] },
    ],
    defaults: () => ({ metric: 'cpu', project: 'all' }),
    title: (o, M) => t('overview.catalog.titles.hostMap', { metric: M(o.metric)?.label ?? '' }),
  },
  {
    type: 'host',
    name: t('overview.catalog.widgets.host.name'),
    description: t('overview.catalog.widgets.host.description'),
    category: 'hosts',
    icon: Server,
    preview: 'meters',
    sizes: ['sm'],
    size: 'sm',
    fields: [{ key: 'host', label: t('overview.catalog.fields.host'), type: 'select', options: hostOptions }],
    defaults: () => ({ host: firstOnline() }),
    title: (o) => o.host,
  },
  {
    type: 'project',
    name: t('overview.catalog.widgets.project.name'),
    description: t('overview.catalog.widgets.project.description'),
    category: 'other',
    icon: FolderKanban,
    preview: 'stats',
    sizes: ['sm', 'md'],
    size: 'sm',
    fields: [{ key: 'project', label: t('overview.catalog.fields.project'), type: 'select', options: projectOptions }],
    defaults: () => ({ project: PROJECTS[0]?.id }),
    title: (o) => PROJECTS.find((p) => p.id === o.project)?.name ?? t('overview.catalog.widgets.project.name'),
  },
  {
    type: 'logErrors',
    name: t('overview.catalog.widgets.logErrors.name'),
    description: t('overview.catalog.widgets.logErrors.description'),
    category: 'infra',
    icon: ScrollText,
    preview: 'log',
    sizes: ['md', 'lg', 'full'],
    size: 'md',
    fields: [
      {
        key: 'levels',
        label: t('overview.catalog.fields.level'),
        type: 'segmented',
        options: () => [
          { value: 'error', label: t('overview.catalog.errorsOnly') },
          { value: 'error,warn', label: t('overview.catalog.errorsWarnings') },
        ],
      },
      { key: 'host', label: t('overview.catalog.fields.host'), type: 'select', options: () => [{ value: '', label: t('overview.catalog.allHosts') }, ...hostOptions()] },
    ],
    defaults: () => ({ levels: 'error', host: '' }),
    title: (o) => (o.host ? t('overview.catalog.titles.logErrorsHost', { host: o.host }) : t('overview.catalog.widgets.logErrors.name')),
  },
  {
    type: 'links',
    name: t('overview.catalog.widgets.links.name'),
    description: t('overview.catalog.widgets.links.description'),
    category: 'other',
    icon: Link2,
    preview: 'links',
    sizes: ['sm', 'md', 'lg', 'full'],
    size: 'sm',
    fields: [{ key: 'links', label: t('overview.catalog.fields.sections'), type: 'links' }],
    defaults: () => ({ links: ['/logs', '/metrics', '/dashboards', '/alerts'] }),
  },
  {
    type: 'note',
    name: t('overview.catalog.widgets.note.name'),
    description: t('overview.catalog.widgets.note.description'),
    category: 'other',
    icon: StickyNote,
    preview: 'text',
    sizes: ['sm', 'md', 'lg', 'full'],
    size: 'sm',
    fields: [
      { key: 'title', label: t('overview.catalog.fields.title'), type: 'text', placeholder: t('overview.catalog.notePlaceholderTitle') },
      { key: 'text', label: t('overview.catalog.fields.text'), type: 'textarea', placeholder: t('overview.catalog.notePlaceholderText') },
    ],
    defaults: () => ({ title: t('overview.catalog.widgets.note.name'), text: '' }),
    title: (o) => o.title || t('overview.catalog.widgets.note.name'),
  },
]

export const widgetInfo = (type) => WIDGETS.find((w) => w.type === type)
export const metricInfo = (key) => METRICS.find((m) => m.key === key)
export const spanOf = (size) => SIZES.find((s) => s.value === size)?.span ?? 2

/** Widget instance title: "CPU · web-01" instead of the generic "Host metric" */
export function widgetTitle(w) {
  const info = widgetInfo(w.type)
  return info?.title ? info.title(w.options ?? {}, metricInfo) : info?.name ?? w.type
}

