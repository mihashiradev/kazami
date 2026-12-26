// Dashboard file: exporting to disk and reading what the person chose
import { saveFile } from '@/lib/logCount'
import { normalize } from '@/lib/format'

/** There is no more than this: the hub accepts up to 1 MB, and with indents the file is several times larger */
export const FILE_MAX = 8 * 1024 * 1024

const day = () => {
  const d = new Date()
  return [d.getFullYear(), d.getMonth() + 1, d.getDate()].map((n) => String(n).padStart(2, '0')).join('-')
}
/** «Postgres · db-01» → postgres-db-01 */
const nameOf = (title) => normalize(title).replace(/[^\p{L}\p{N}]+/gu, '-').replace(/^-+|-+$/g, '').slice(0, 60)

/** With indents: such a file is handy to keep in Git and see what changed in it */
export function saveDashboards(file, title = '') {
  saveFile(`${(title && nameOf(title)) || `dashboards-${day()}`}.kazami.json`, 'application/json', `${JSON.stringify(file, null, 2)}\n`)
}

/** Text → file content; null — it is not JSON */
export function readDashboards(text) {
  try {
    const file = JSON.parse(text.replace(/^\ufeff/, ''))
    return file && typeof file === 'object' && !Array.isArray(file) ? file : null
  } catch {
    return null
  }
}
