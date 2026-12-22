import {
  Activity,
  Bell,
  Boxes,
  ChartColumnBig,
  ChartSpline,
  Cloud,
  Container,
  Cpu,
  Database,
  Flame,
  Globe,
  HardDrive,
  LayoutDashboard,
  MemoryStick,
  Network,
  Rocket,
  ScrollText,
  Send,
  Server,
  ShieldCheck,
  Users,
  Workflow,
  Zap,
} from 'lucide-vue-next'
import { t } from '@/i18n'

// How a dashboard looks: icons and colors to choose from

export const DASH_ICONS = {
  dashboard: LayoutDashboard,
  activity: Activity,
  server: Server,
  database: Database,
  container: Container,
  boxes: Boxes,
  cpu: Cpu,
  memory: MemoryStick,
  disk: HardDrive,
  network: Network,
  globe: Globe,
  cloud: Cloud,
  workflow: Workflow,
  logs: ScrollText,
  bell: Bell,
  chart: ChartSpline,
  bars: ChartColumnBig,
  rocket: Rocket,
  shield: ShieldCheck,
  flame: Flame,
  zap: Zap,
  users: Users,
  send: Send,
}

// Colors from the app palette: chart series, statuses, project tones
export const DASH_COLORS = [
  { key: 'ink', value: 'var(--ink-badge)', label: t('dashboards.color.ink') },
  { key: 'navy', value: 'var(--series-1)', label: t('dashboards.color.navy') },
  { key: 'blue', value: '#4f8fe6', label: t('dashboards.color.blue') },
  { key: 'teal', value: '#3a9fb5', label: t('dashboards.color.teal') },
  { key: 'green', value: '#5a9a6b', label: t('dashboards.color.green') },
  { key: 'mint', value: '#5cb87a', label: t('dashboards.color.mint') },
  { key: 'purple', value: '#a596ee', label: t('dashboards.color.purple') },
  { key: 'violet', value: 'var(--chart-violet)', label: t('dashboards.color.violet') },
  { key: 'orange', value: '#e0905f', label: t('dashboards.color.orange') },
  { key: 'amber', value: '#d4892a', label: t('dashboards.color.amber') },
  { key: 'red', value: '#cc4a36', label: t('dashboards.color.red') },
  { key: 'gray', value: '#8b8e96', label: t('dashboards.color.gray') },
]
export const colorValue = (key) => DASH_COLORS.find((c) => c.key === key)?.value ?? DASH_COLORS[0].value

let seq = 0
export const uid = (p = 'w') => `${p}${Date.now().toString(36)}${(++seq).toString(36)}${Math.random().toString(36).slice(2, 5)}`
