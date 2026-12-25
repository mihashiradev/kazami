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
import { pages } from '@backend/pages'
import { HOST_METRICS, metricInfo } from '@/lib/metrics'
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

const metricOptions = HOST_METRICS.map((m) => ({ value: m.key, label: m.label }))
// Options are taken from the fleet state (useFleetState), which the screen passes in
const hostOptions = (fleet) => fleet.rows.value.map((r) => ({ value: r.id, label: r.host.online ? r.id : t('overview.catalog.hostOffline', { host: r.id }) }))
const projectOptions = (fleet) => fleet.projects.value.map((p) => ({ value: p.id, label: p.name }))
const anyProject = (fleet) => [{ value: 'all', label: t('overview.catalog.allProjects') }, ...projectOptions(fleet)]
/** The most CPU-loaded ones: the ones to start with */
const busiest = (fleet, n) => [...fleet.online.value].sort((a, b) => (b.cpu ?? -1) - (a.cpu ?? -1)).slice(0, n).map((r) => r.id)
const firstHost = (fleet) => busiest(fleet, 1)[0] ?? ''

// A function, not a list: the page list itself imports "Overview" and is not ready yet at this point
export const links = () => [
  { value: '/hosts', label: t('overview.catalog.links.hosts') },
  { value: '/containers', label: t('overview.catalog.links.containers') },
  { value: '/metrics', label: t('overview.catalog.links.metrics') },
  { value: '/logs', label: t('overview.catalog.links.logs') },
  { value: '/dashboards', label: t('overview.catalog.links.dashboards') },
  { value: '/alerts', label: t('overview.catalog.links.alerts') },
  { value: '/notifications', label: t('overview.catalog.links.notifications') },
  // Saved in people's layouts: the address stays the old one, the router leads from it to the settings
  { value: '/sources', label: t('overview.catalog.links.sources') },
  ...(pages.ai ? [{ value: '/ai', label: 'Kazami AI' }] : []),
  { value: '/settings', label: t('overview.catalog.links.settings') },
]

/**
 * fields are the widget settings:
 *   select (options), segmented (options), hosts (up to max), links, text, textarea
 * single: there can be only one of these on the Overview
 * defaults(fleet), options(fleet): initial values and options for this fleet
 * title(options, fleet): the card title in the editor and the catalog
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
    defaults: (fleet) => ({ host: firstHost(fleet), metric: 'cpu' }),
    title: (o) => `${metricInfo(o.metric).label} · ${o.host}`,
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
    defaults: (fleet) => ({ metric: 'cpu', hosts: busiest(fleet, 3) }),
    title: (o) => t('overview.catalog.titles.metricChart', { metric: metricInfo(o.metric).label }),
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
      { key: 'project', label: t('overview.catalog.fields.project'), type: 'select', options: anyProject },
      { key: 'count', label: t('overview.catalog.fields.count'), type: 'segmented', options: () => [3, 5, 8].map((n) => ({ value: n, label: String(n) })) },
    ],
    defaults: () => ({ metric: 'cpu', project: 'all', count: 5 }),
    title: (o) => t('overview.catalog.titles.topHosts', { metric: metricInfo(o.metric).label }),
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
      { key: 'project', label: t('overview.catalog.fields.project'), type: 'select', options: anyProject },
    ],
    defaults: () => ({ metric: 'cpu', project: 'all' }),
    title: (o) => t('overview.catalog.titles.hostMap', { metric: metricInfo(o.metric).label }),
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
    defaults: (fleet) => ({ host: firstHost(fleet) }),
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
    defaults: (fleet) => ({ project: fleet.projects.value[0]?.id ?? '' }),
    title: (o, fleet) => fleet.projectById(o.project)?.name ?? t('overview.catalog.widgets.project.name'),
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
      { key: 'host', label: t('overview.catalog.fields.host'), type: 'select', options: (fleet) => [{ value: '', label: t('overview.catalog.allHosts') }, ...hostOptions(fleet)] },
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

/** Widget instance title: "CPU · web-01" instead of the generic "Host metric" */
export function widgetTitle(w, fleet) {
  const info = widgetInfo(w.type)
  return info?.title ? info.title(w.options ?? {}, fleet) : info?.name ?? w.type
}

