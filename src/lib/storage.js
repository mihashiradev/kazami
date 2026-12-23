// Disks, RAID arrays and ZFS pools: rows of the table on the host page
import { duration, num } from '@/lib/format'
import { t } from '@/i18n'

const TONES = { ok: 'ok', degraded: 'warn', failed: 'crit', unknown: 'muted' }
const MEDIA = { hdd: 'HDD', ssd: 'SSD', nvme: 'NVMe' }
const KINDS = { raid: 'RAID', zfs: 'ZFS' }

/** What an array is busy with, what it is missing and what errors a disk has counted */
function notesOf(s) {
  return [
    ...(s.missingDisks ? [t('hosts.storage.missing', { n: s.missingDisks })] : []),
    ...(s.syncPercent == null ? [] : [t('hosts.storage.sync', { v: num(s.syncPercent) })]),
    ...Object.entries(s.errors)
      .filter(([, n]) => n > 0)
      .map(([kind, n]) => t(`hosts.storage.error.${kind}`, { n: num(n) })),
  ]
}

/** @param {object} s a record from GET /hosts/{id}/storage */
export function storageRow(s) {
  const failing = s.health === 'failed' && s.kind === 'disk'
  return {
    id: s.device,
    name: s.device,
    about: [MEDIA[s.media] ?? KINDS[s.kind], s.model].filter(Boolean).join(' · '),
    serial: s.serial,
    tone: TONES[s.health],
    label: t(`hosts.storage.health.${failing ? 'failing' : s.health}`),
    notes: notesOf(s),
    temp: s.celsius == null ? '—' : `${num(s.celsius)} °C`,
    hot: s.celsius >= (s.media === 'hdd' ? 55 : 70),
    wear: s.wearPercent == null ? null : Math.round(s.wearPercent),
    worked: s.powerOnSeconds == null ? '—' : duration(s.powerOnSeconds / 60),
  }
}
