// Detailed host series for its page. Built from the base telemetry series
// (cpu, mem, disk, net, load, temp), so they update together with them.
// When a hub is connected, the function is replaced with a request for detailed metrics.
import { noiseAt } from './random'
import { GPUS } from '@/data/hardwareMock'
import { t } from '@/i18n'

const map = (values, fn) => values.map((v, i) => (v == null ? null : fn(v, i)))
const round = (v, d = 2) => Math.round(v * 10 ** d) / 10 ** d

function ema(values, alpha) {
  let acc = null
  return values.map((v) => {
    if (v == null) return null
    acc = acc == null ? v : acc + (v - acc) * alpha
    return round(acc)
  })
}

/** Splits total into noisy shares so that the sum of the parts stays equal to total */
function split(values, key, shares) {
  const parts = shares.map(() => [])
  values.forEach((total, i) => {
    if (total == null) return parts.forEach((p) => p.push(null))
    const w = shares.map((s, k) => Math.max(0.001, s * (1 + noiseAt(`${key}${k}`, i) * 0.5)))
    const sum = w.reduce((a, b) => a + b, 0)
    parts.forEach((p, k) => p.push(round((total * w[k]) / sum)))
  })
  return parts
}

/**
 * Host sections and charts.
 * Each chart: { id, title, unit, decimals, stacked?, max?, threshold?, series: [{ name, values }] }
 */
export function hostSections(host, base) {
  const k = host.id
  const { cpu, mem, disk, net, load, temp } = base
  const isDb = host.tags?.includes('postgres')
  const isEdge = host.project === 'edge'

  const [user, system, iowait, steal] = split(cpu, `${k}cpu`, [0.63, 0.24, isDb ? 0.16 : 0.07, isEdge ? 0.05 : 0.01])

  const used = map(mem, (v) => round((host.ramGb * v) / 100))
  const cache = map(mem, (v, i) => round((host.ramGb - (host.ramGb * v) / 100) * (0.55 + noiseAt(`${k}cache`, i) * 0.08)))
  const buffers = map(mem, (_, i) => round(host.ramGb * (0.015 + noiseAt(`${k}buf`, i) * 0.004)))
  const swapTotal = Math.min(8, Math.max(0.5, host.ramGb / 4))
  const swap = map(mem, (v, i) => round(swapTotal * (v > 75 ? 0.34 : 0.04) * (1 + noiseAt(`${k}swap`, i) * 0.3)))

  const ioScale = isDb ? 42 : isEdge ? 2.5 : 7
  const cpuRatio = (v) => v / (host.base.cpu || 1)
  const read = map(cpu, (v, i) => round(ioScale * (0.35 + cpuRatio(v) * 0.5) * (1 + noiseAt(`${k}rd`, i) * 0.6)))
  const write = map(cpu, (v, i) => round(ioScale * 0.7 * (0.3 + cpuRatio(v) * 0.5) * (1 + noiseAt(`${k}wr`, i) * 0.6)))

  const netIn = map(net, (v, i) => round(v * 0.58 * (1 + noiseAt(`${k}in`, i) * 0.2), 1))
  const netOut = map(net, (v, i) => round(v * 0.42 * (1 + noiseAt(`${k}out`, i) * 0.2), 1))
  const established = map(net, (v, i) => Math.round((v * 2.1 + 40) * (1 + noiseAt(`${k}est`, i) * 0.12)))
  const timeWait = map(established, (v, i) => Math.round(v * (0.28 + noiseAt(`${k}tw`, i) * 0.1)))

  const running = map(cpu, (v, i) => round(Math.max(1, (v / 100) * host.cores * 0.7 * (1 + noiseAt(`${k}run`, i) * 0.4)), 0))
  const blocked = map(iowait, (v, i) => round(Math.max(0, v * 0.35 * (1 + noiseAt(`${k}blk`, i))), 0))

  const gpu = GPUS[k]
  const gpuLoad = map(cpu, (v, i) => round(Math.min(100, cpuRatio(v) * 58 * (1 + noiseAt(`${k}gpu`, i) * 0.4)), 0))
  const one = (values) => [{ name: gpu.name, values }]

  return [
    {
      id: 'cpu',
      title: t('hosts.detail.cpu'),
      charts: [
        {
          id: 'cpu-usage',
          title: t('hosts.detail.cpuUsage'),
          unit: '%',
          decimals: 1,
          stacked: true,
          max: 100,
          threshold: { value: 90, label: t('hosts.detail.threshold', { v: '90 %' }) },
          series: [
            { name: 'user', values: user },
            { name: 'system', values: system },
            { name: 'iowait', values: iowait },
            { name: 'steal', values: steal },
          ],
        },
        {
          id: 'cpu-load',
          title: 'Load average',
          unit: '',
          decimals: 2,
          threshold: { value: host.cores, label: t('hosts.detail.cores', host.cores) },
          series: [
            { name: t('format.min', { n: 1 }), values: load },
            { name: t('format.min', { n: 5 }), values: ema(load, 0.35) },
            { name: t('format.min', { n: 15 }), values: ema(load, 0.15) },
          ],
        },
      ],
    },
    {
      id: 'mem',
      title: t('hosts.chart.memory'),
      charts: [
        {
          id: 'mem-usage',
          title: t('hosts.detail.ram'),
          unit: t('hosts.unit.gb'),
          decimals: 1,
          stacked: true,
          max: host.ramGb,
          series: [
            { name: t('hosts.detail.memApps'), values: used },
            { name: t('hosts.detail.memCache'), values: cache },
            { name: t('hosts.detail.memBuffers'), values: buffers },
          ],
        },
        {
          id: 'mem-swap',
          title: `Swap`,
          unit: t('hosts.unit.gb'),
          decimals: 2,
          max: swapTotal,
          series: [{ name: t('hosts.detail.used'), values: swap }],
        },
      ],
    },
    {
      id: 'disk',
      title: t('hosts.chart.disk'),
      charts: [
        {
          id: 'disk-space',
          title: t('hosts.detail.diskSpace'),
          unit: '%',
          decimals: 1,
          max: 100,
          threshold: { value: 90, label: t('hosts.detail.threshold', { v: '90 %' }) },
          series: [
            { name: '/', values: disk },
            { name: '/var/lib/docker', values: map(disk, (v, i) => round(Math.min(99, v * 0.78 + 6 + noiseAt(`${k}dock`, i)), 1)) },
            { name: '/boot', values: map(disk, (_, i) => round(31 + noiseAt(`${k}boot`, i) * 0.4, 1)) },
          ],
        },
        {
          id: 'disk-io',
          title: t('hosts.detail.diskIo'),
          unit: t('hosts.unit.mbps'),
          decimals: 1,
          series: [
            { name: t('hosts.chart.read'), values: read },
            { name: t('hosts.chart.write'), values: write },
          ],
        },
      ],
    },
    {
      id: 'net',
      title: t('hosts.chart.network'),
      charts: [
        {
          id: 'net-traffic',
          title: t('hosts.detail.traffic', { iface: 'eth0' }),
          unit: t('hosts.unit.mbit'),
          decimals: 0,
          series: [
            { name: t('hosts.detail.netIn'), values: netIn },
            { name: t('hosts.detail.netOut'), values: netOut },
          ],
        },
        {
          id: 'net-tcp',
          title: t('hosts.detail.tcp'),
          unit: '',
          decimals: 0,
          series: [
            { name: 'established', values: established },
            { name: 'time_wait', values: timeWait },
          ],
        },
      ],
    },
    ...(gpu
      ? [
          {
            id: 'gpu',
            title: t('hosts.detail.gpu'),
            charts: [
              { id: 'gpu-usage', title: t('hosts.detail.gpuUsage'), unit: '%', decimals: 0, max: 100, series: one(gpuLoad) },
              { id: 'gpu-mem', title: t('hosts.detail.gpuMem'), unit: t('hosts.unit.gb'), decimals: 1, series: one(map(gpuLoad, (v) => round(gpu.memGb * (0.3 + v / 250), 1))) },
              { id: 'gpu-temp', title: t('hosts.host.temp'), unit: '°C', decimals: 0, series: one(map(gpuLoad, (v) => round(38 + v * 0.35, 0))) },
              { id: 'gpu-power', title: t('hosts.detail.gpuPower'), unit: t('hosts.unit.watt'), decimals: 0, series: one(map(gpuLoad, (v) => round(gpu.watts * (0.18 + v * 0.007), 0))) },
            ],
          },
        ]
      : []),
    {
      id: 'system',
      title: t('hosts.detail.system'),
      charts: [
        {
          id: 'temp',
          title: t('hosts.detail.temp'),
          unit: '°C',
          decimals: 0,
          max: 100,
          threshold: { value: 80, label: t('hosts.detail.threshold', { v: '80 °C' }) },
          series: [{ name: 'package', values: temp }],
        },
        {
          id: 'procs',
          title: t('hosts.detail.procs'),
          unit: '',
          decimals: 0,
          series: [
            { name: t('hosts.detail.procsRunning'), values: running },
            { name: t('hosts.detail.procsBlocked'), values: blocked },
          ],
        },
      ],
    },
  ]
}
