// Demo: server GPUs and disks. Virtual machines have none, so not every server has them
const DAY = 86400

const disk = (device, media, model, serial, celsius, days, more = {}) => ({
  device, kind: 'disk', health: 'ok', media, model, serial, celsius, wearPercent: null, powerOnSeconds: days * DAY, errors: {}, missingDisks: null, syncPercent: null, ...more,
})
const group = (device, kind, more = {}) => ({
  device, kind, health: 'ok', media: '', model: '', serial: '', celsius: null, wearPercent: null, powerOnSeconds: null, errors: {}, missingDisks: null, syncPercent: null, ...more,
})

/** The composition is as in the response of GET /hosts/{id}/storage */
export const STORAGE = {
  'db-01': [
    group('tank', 'zfs', { errors: { read: 0, write: 0, checksum: 0 } }),
    disk('nvme0n1', 'nvme', 'SAMSUNG MZQL2960HCJR', 'S64FNE0R512044', 41, 611, { wearPercent: 23, errors: { media: 0 } }),
    disk('nvme1n1', 'nvme', 'SAMSUNG MZQL2960HCJR', 'S64FNE0R512067', 43, 611, { wearPercent: 24, errors: { media: 0 } }),
  ],
  'worker-01': [disk('nvme0n1', 'nvme', 'KINGSTON SKC3000S1024G', '50026B7685C1', 52, 290, { wearPercent: 61, errors: { media: 0 } })],
  'stg-db-01': [
    group('md0', 'raid', { missingDisks: 0, syncPercent: 38 }),
    disk('sda', 'hdd', 'WDC WD4003FFBX-68MU3N0', 'V1G8N3PG', 38, 1420, { errors: { reallocated: 0, pending: 8, uncorrectable: 0 } }),
    disk('sdb', 'hdd', 'WDC WD4003FFBX-68MU3N0', 'V1G8N7YH', 37, 1420, { errors: { reallocated: 0, pending: 0, uncorrectable: 0 } }),
  ],
}

export const GPUS = {
  'worker-01': { name: 'NVIDIA RTX 4000 SFF Ada', memGb: 20, watts: 70 },
}
