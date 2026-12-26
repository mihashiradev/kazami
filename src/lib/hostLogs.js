// Logs from host files: a name from the path, masks, hints and the state of each file
import { TYPES } from '@/lib/types'
import { t } from '@/i18n'

// Folders that do not tell whose logs these are
const COMMON = new Set(['var', 'log', 'logs', 'srv', 'opt', 'home', 'data', 'app', 'current', 'shared', 'usr', 'local', 'lib', 'tmp'])
const masked = (part) => /[*?]/.test(part)

/** A source name from the path: the nearest telling folder, otherwise the file name */
export function logName(path) {
  const parts = path.trim().split('/').filter(Boolean)
  const file = parts.pop() ?? ''
  const folder = parts.reverse().find((p) => !COMMON.has(p.toLowerCase()) && !masked(p))
  return folder ?? file.replace(/[*?]/g, '').replace(/\.(log|txt|out|err)$/i, '').replace(/^[.\-_]+|[.\-_]+$/g, '')
}

/** The program whose lines we can read, by the folder of its logs */
export function logType(path) {
  const parts = path.split('/')
  return Object.values(TYPES).find((x) => x.logs.patterns.length && parts.slice(0, -1).some((p) => p === x.id || p === x.logs.folder.split('/').pop())) ?? null
}

/** Whether a file matches the mask. As in the agent, the asterisk does not cross into neighboring folders */
export const covers = (mask, path) =>
  new RegExp(`^${mask.trim().replace(/[.+^${}()|[\]\\]/g, '\\$&').replaceAll('*', '[^/]*').replaceAll('?', '[^/]')}$`).test(path)

/** Whether the agent is allowed to read this path */
export const allowed = (path, folders) => folders.some((f) => path.trim().startsWith(f === '/' ? f : `${f}/`))
export const folderOf = (path) => path.trim().split('/').slice(0, -1).filter((p, i, all) => !all.slice(0, i + 1).some(masked)).join('/') || '/'

/** What to suggest: found files not in the list yet. Several files of one folder as one mask */
export function suggestions(found, files) {
  const free = found.filter((p) => !files.some((f) => covers(f.path, p)))
  const byFolder = Map.groupBy(free, (p) => p.slice(0, p.lastIndexOf('/')))
  return [...byFolder].flatMap(([folder, list]) => {
    const logs = list.filter((p) => p.endsWith('.log'))
    const together = logs.length > 1 && !COMMON.has(folder.split('/').pop())
    return [...(together ? [{ path: `${folder}/*.log`, n: logs.length }] : []), ...list.filter((p) => !together || !logs.includes(p)).map((path) => ({ path, n: 1 }))]
  })
}

/** The state of one list row: { dot, text } */
export function fileState({ path }, { access, online }) {
  const s = access.status.find((x) => x.path === path)
  if (access.state === '') return { dot: 'off', text: t('hosts.logs.code.old') }
  if (access.state === 'off') return { dot: 'crit', text: t('hosts.logs.code.off') }
  if (!online) return { dot: 'off', text: t('hosts.logs.code.silent') }
  if (!s) return { dot: 'off', text: t('hosts.logs.code.waiting') }
  if (!s.code) return { dot: 'ok', text: t('hosts.logs.code.ok', s.files) }
  return { dot: ['none', 'too_many', 'behind'].includes(s.code) ? 'warn' : 'crit', text: t(`hosts.logs.code.${s.code}`) }
}

/** Folders from the wizard field: { list, bad } */
export function foldersOf(text) {
  const all = [...new Set(text.split(/[,\s]+/).filter(Boolean).map((p) => p.replace(/(?<=.)\/+$/, '')))]
  return { list: all, bad: all.find((p) => !/^(\/[\w.@+-]+)+$/.test(p) || p.split('/').some((x) => x === '..' || x === '.')) ?? '' }
}
