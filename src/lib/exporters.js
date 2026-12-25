// Known Prometheus exporters: by container image, the port on which they serve /metrics.
const PORTS = [
  [/node[-_]exporter/, 9100],
  [/postgres[-_]exporter/, 9187],
  [/redis[-_]exporter/, 9121],
  [/mysqld[-_]exporter/, 9104],
  [/nginx.*[-_]exporter/, 9113],
  [/mongodb[-_]exporter/, 9216],
  [/kafka[-_]exporter/, 9308],
  [/elasticsearch[-_]exporter/, 9114],
  [/memcached[-_]exporter/, 9150],
  [/cadvisor/, 8080],
]

/** The exporter port by image, or null if the image is unknown */
export const exporterPort = (image) => PORTS.find(([re]) => re.test(image.toLowerCase().split('@')[0]))?.[1] ?? null

/** How the hub names a target: "project/service" if the container is part of a service, otherwise the container name */
export const groupOf = (name, project, service) => (service ? `${project}/${service}` : name)
/** Short target name: the service or the container */
export const shortGroup = (group) => group.slice(group.lastIndexOf('/') + 1)

/** How to show a target: a Swarm service without a stack has no project */
export const groupText = (group) => group.split('/').filter(Boolean).join(' / ')

/** Containers the agent scrapes: identical containers of a service are one target */
export function scrapeContainers(list) {
  const out = new Map()
  for (const c of list) {
    const key = `${c.host} ${c.group}`
    if (!out.has(key)) out.set(key, { ...c, key, name: shortGroup(c.group), known: exporterPort(c.image) })
  }
  return [...out.values()].sort((a, b) => !a.known - !b.known || a.group.localeCompare(b.group))
}

// The agent measures the host and containers itself: there is no point offering another source for that
const OWN = /node[-_]exporter|cadvisor/

/** Exporters nobody scrapes yet: hosts are those where the agent can do it */
export const foundExporters = (containers, hosts, sources) =>
  containers.filter((c) => c.known && !OWN.test(c.image) && hosts.some((h) => h.name === c.host && !h.reason) && !sources.some((s) => s.via?.includes(c.host) && s.scrape?.container === c.group))

// ——— The "what is scraped and by whom" form ———
export const emptyScrape = (at = {}) => ({
  by: at.host ? 'host' : 'hub', host: at.host ?? '', what: 'container', container: at.group ?? '', port: at.known ?? '', path: '/metrics', scheme: 'http:',
  url: '', interval: 30, timeout: undefined, auth: 'none', username: '', secret: '',
})

export function scrapeFormOf(s) {
  const x = s.scrape
  const u = new URL(x.url)
  const box = !!x.container
  return {
    ...emptyScrape(), by: s.via ? 'host' : 'hub', host: s.via?.[0] ?? '', what: box || !s.via ? 'container' : 'address', container: x.container ?? '',
    port: box ? Number(u.port || (u.protocol === 'https:' ? 443 : 80)) : '', path: box ? u.pathname + u.search : '/metrics', scheme: u.protocol,
    url: box ? '' : x.url, interval: s.interval, timeout: x.timeout, auth: x.auth ?? 'none', username: x.username ?? '', secret: '',
  }
}

const inBox = (f) => f.by === 'host' && f.what === 'container'
export const urlValid = (url) => /^https?:\/\/[^\s/]+(:\d+)?(\/\S*)?$/.test(url.trim())
export const scrapeValid = (f) => {
  if (f.by === 'host' && !f.host) return false
  return inBox(f) ? !!f.container && f.port >= 1 && f.port <= 65535 : urlValid(f.url)
}
/** The request body for the hub. The hub reads an empty password as "keep the old one" */
export const scrapeBody = (f) => ({
  url: inBox(f) ? `${f.scheme}//${shortGroup(f.container)}:${f.port}/${f.path.trim().replace(/^\/+/, '')}` : f.url.trim(),
  intervalS: f.interval,
  ...(f.timeout && { timeoutS: Math.min(f.timeout, f.interval) }),
  ...(f.by === 'host' && { host: f.host, ...(inBox(f) && { container: f.container }) }),
  auth: f.auth,
  ...(f.auth === 'basic' && { username: f.username }),
  ...(f.auth !== 'none' && f.secret && { secret: f.secret }),
})
/** The default name */
export const scrapeName = (f) => (inBox(f) ? shortGroup(f.container) : f.url.replace(/^https?:\/\//, '').split(/[/:]/)[0])
