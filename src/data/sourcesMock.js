import { t } from '@/i18n'
import { only } from '@/data/amountMock'
export { KINDS, METRIC_TYPES } from '@/lib/sources'

// Details about telemetry sources: what they send, with which resource
// attributes and how many series. The base list is SOURCES in mock.js; here is
// what the hub learns about a source as it receives data.


const f = (name, type, series, help, labels = [], heavy = null) => ({ name, type, series, help, labels, heavy })

// A source polled by an agent: via — on which hosts
const byAgent = (via, version, url, families, more = {}) => ({
  kind: 'scrape', interval: 15, version, firstSeen: '2026-12-02', via,
  scrape: { url, timeout: 10, durationMs: 34, lastError: null, ...more },
  resource: { job: version.split(/[_ ]/)[0], ...(!more.container && { instance: via.join(', ') }) },
  families,
})

// Details by source id
export const SOURCE_DETAILS = {
  'postgres-db-01': byAgent(['db-01'], 'postgres_exporter 0.21.1', 'postgres://127.0.0.1:5432', [
    f('pg_stat_activity_count', 'gauge', 84, t('sources.help.pgActivity'), ['datname', 'state', 'usename']),
    f('pg_stat_database_xact_commit', 'counter', 6, t('sources.help.pgCommits'), ['datname']),
    f('pg_stat_database_blks_hit', 'counter', 6, t('sources.help.pgHits'), ['datname']),
    f('pg_database_size_bytes', 'gauge', 6, t('sources.help.pgSize'), ['datname']),
    f('pg_locks_count', 'gauge', 54, t('sources.help.pgLocks'), ['datname', 'mode']),
  ], { type: 'postgres', auth: 'basic', username: 'kazami', hasSecret: true }),
  'redis-cache-01': byAgent(['cache-01'], 'redis_exporter 1.100.0', 'redis://127.0.0.1:6379', [
    f('redis_memory_used_bytes', 'gauge', 1, t('sources.help.redisMemory')),
    f('redis_commands_processed_total', 'counter', 1, t('sources.help.redisCommands')),
    f('redis_keyspace_hits_total', 'counter', 1, t('sources.help.redisHits')),
    f('redis_evicted_keys_total', 'counter', 1, t('sources.help.redisEvicted')),
  ], { type: 'redis', auth: 'basic', username: 'kazami', hasSecret: true }),
  'nginx-prod': byAgent(['web-01', 'web-02', 'api-01', 'worker-01'], 'nginx stub_status', 'http://nginx:8089/kazami_status', [
    f('nginx_http_requests_total', 'counter', 4, t('sources.help.nginxRequests')),
    f('nginx_connections_active', 'gauge', 4, t('sources.help.nginxActive')),
    f('nginx_connections_waiting', 'gauge', 4, t('sources.help.nginxActive')),
    f('nginx_connections_accepted', 'counter', 4, t('sources.help.nginxActive')),
  ], { type: 'nginx', container: 'proxy/nginx' }),
  'mysql-web-02': byAgent(['web-02'], 'mysqld_exporter 0.21.0', 'mysql://127.0.0.1:3306', [
    f('mysql_global_status_threads_connected', 'gauge', 1, t('sources.help.mysqlThreads')),
    f('mysql_global_status_queries', 'counter', 1, t('sources.help.mysqlQueries')),
    f('mysql_global_status_slow_queries', 'counter', 1, t('sources.help.mysqlSlow')),
    f('mysql_global_status_innodb_buffer_pool_reads', 'counter', 1, t('sources.help.mysqlPool')),
  ], { type: 'mysql', auth: 'basic', username: 'kazami', hasSecret: true }),
  // Caddy serves metrics itself: container labels asked for it to be polled
  'caddy-edge': byAgent(['edge-fra-1'], 'caddy 2.8', 'http://caddy:2019/metrics', [
    f('caddy_http_requests_total', 'counter', 18, t('sources.help.nginxRequests'), ['server', 'code']),
    f('caddy_http_request_duration_seconds', 'histogram', 96, t('sources.help.nginxDuration'), ['server', 'le']),
  ], { container: 'edge/caddy', labeled: true }),
  'otel-gateway': {
    kind: 'otlp',
    transport: 'gRPC',
    interval: 10,
    version: 'otelcol-contrib 0.104.0',
    firstSeen: '2026-08-14',
    token: 'tk-prod',
    logs: { services: ['checkout', 'payments', 'auth'], linesPerSec: 48 },
    traces: { services: ['checkout', 'payments', 'auth'], spansPerSec: 36 },
    resource: {
      'service.namespace': 'shop',
      'deployment.environment': 'production',
      'host.name': 'otel-gateway',
      'telemetry.sdk.language': 'go',
    },
    families: [
      f('http_server_request_duration_seconds', 'histogram', 1840, t('sources.help.httpDuration'), ['service', 'method', 'route', 'status_code', 'le']),
      f('rpc_server_duration_milliseconds', 'histogram', 1320, t('sources.help.grpcDuration'), ['service', 'rpc_method', 'rpc_grpc_status_code', 'le']),
      f('http_server_active_requests', 'gauge', 96, t('sources.help.activeRequests'), ['service', 'method']),
      f('db_client_connections_usage', 'gauge', 64, t('sources.help.dbPool'), ['service', 'pool_name', 'state']),
      f('process_runtime_go_goroutines', 'gauge', 38, t('sources.help.goroutines'), ['service']),
    ],
  },
  'prom-federate': {
    kind: 'scrape',
    interval: 30,
    version: 'Prometheus 2.53.1',
    firstSeen: '2026-07-02',
    scrape: { url: 'http://10.0.1.31:9090/federate', timeout: 10, durationMs: 840, lastError: null, params: 'match[]={job=~"cadvisor|node"}' },
    resource: { job: 'federate', instance: '10.0.1.31:9090' },
    families: [
      f('container_cpu_usage_seconds_total', 'counter', 1260, t('sources.help.containerCpuCadvisor'), ['name', 'image', 'cpu']),
      f('container_memory_working_set_bytes', 'gauge', 630, t('sources.help.containerMemoryCadvisor'), ['name', 'image']),
      f('node_cpu_seconds_total', 'counter', 512, t('sources.help.nodeCpu'), ['instance', 'cpu', 'mode']),
      f('node_filesystem_avail_bytes', 'gauge', 72, t('sources.help.fsAvail'), ['instance', 'device', 'mountpoint']),
      f('node_load1', 'gauge', 8, t('sources.help.load1'), ['instance']),
    ],
  },
  blackbox: {
    kind: 'scrape',
    interval: 30,
    version: 'blackbox_exporter 0.25.0',
    firstSeen: '2026-07-02',
    scrape: { url: 'http://10.0.1.32:9115/probe', timeout: 10, durationMs: 1260, lastError: null, params: `module=http_2xx · ${t('sources.mock.targets', 24)}` },
    resource: { job: 'blackbox', instance: '10.0.1.32:9115' },
    families: [
      f('probe_success', 'gauge', 24, t('sources.help.probeSuccess'), ['target']),
      f('probe_duration_seconds', 'gauge', 24, t('sources.help.probeDuration'), ['target']),
      f('probe_http_status_code', 'gauge', 24, t('sources.help.probeStatus'), ['target']),
      f('probe_ssl_earliest_cert_expiry', 'gauge', 18, t('sources.help.certExpiry'), ['target']),
      f('probe_dns_lookup_time_seconds', 'gauge', 24, t('sources.help.dnsLookup'), ['target']),
    ],
  },
  'otel-stage': {
    kind: 'otlp',
    transport: 'HTTP',
    interval: 15,
    version: 'otelcol-contrib 0.104.0',
    firstSeen: '2026-09-21',
    token: 'tk-stage',
    resource: { 'deployment.environment': 'staging', 'host.name': 'stg-app-01', 'service.namespace': 'shop' },
    families: [
      f('http_server_request_duration_seconds', 'histogram', 620, t('sources.help.httpDuration'), ['service', 'method', 'route', 'status_code', 'le']),
      f('http_server_active_requests', 'gauge', 32, t('sources.help.activeRequests'), ['service', 'method']),
      f('db_client_connections_usage', 'gauge', 24, t('sources.help.dbPool'), ['service', 'pool_name', 'state']),
    ],
  },
  'edge-vector': {
    kind: 'otlp',
    transport: 'HTTP',
    interval: 10,
    version: 'Vector 0.39.0',
    firstSeen: '2026-10-05',
    token: 'tk-edge',
    logs: { services: ['edge-router'], linesPerSec: 14 },
    resource: { 'host.name': 'edge-fra-1', 'service.name': 'edge-router', 'cloud.region': 'eu-central' },
    families: [],
  },
  'otel-collector-10-0-3-14': {
    kind: 'otlp',
    transport: 'gRPC',
    interval: 10,
    version: 'otelcol 0.102.1',
    firstSeen: '2026-12-18',
    token: 'tk-shared',
    resource: {
      'deployment.environment': 'dev',
      'service.namespace': 'payments',
      'host.name': 'pay-dev-01',
      'team': 'payments',
    },
    families: [
      f(
        'http_server_request_duration_seconds',
        'histogram',
        18400,
        t('sources.help.httpDuration'),
        ['service', 'method', 'route', 'status_code', 'user_id', 'le'],
        { user_id: 460 },
      ),
      f('payments_processed_total', 'counter', 36, t('sources.help.payments'), ['provider', 'status']),
      f('http_server_active_requests', 'gauge', 12, t('sources.help.activeRequests'), ['service', 'method']),
      f('process_runtime_jvm_memory_usage_bytes', 'gauge', 24, t('sources.help.jvmMemory'), ['service', 'pool']),
    ],
  },
  'node-exporter-192-168-1-40': {
    kind: 'scrape',
    interval: 15,
    version: 'node_exporter 1.8.2',
    firstSeen: '2026-12-19',
    scrape: { url: 'http://192.168.1.40:9100/metrics', timeout: 10, durationMs: 96, lastError: null },
    resource: { job: 'node', instance: '192.168.1.40:9100' },
    families: [
      f('node_cpu_seconds_total', 'counter', 64, t('sources.help.nodeCpu'), ['cpu', 'mode']),
      f('node_filesystem_avail_bytes', 'gauge', 9, t('sources.help.fsAvail'), ['device', 'mountpoint', 'fstype']),
      f('node_memory_MemAvailable_bytes', 'gauge', 1, t('sources.help.memAvailable')),
      f('node_network_receive_bytes_total', 'counter', 6, t('sources.help.netReceive'), ['device']),
      f('node_disk_io_time_seconds_total', 'counter', 4, t('sources.help.diskIo'), ['device']),
      f('node_load1', 'gauge', 1, t('sources.help.load1')),
    ],
  },
  'syslog-office': {
    kind: 'syslog',
    transport: 'UDP 514',
    interval: null,
    version: 'MikroTik RouterOS 7.15',
    firstSeen: '2026-11-02',
    logs: { services: ['office-router'], linesPerSec: 3 },
    resource: { hostname: 'office-gw', facility: 'daemon', appname: 'routeros' },
    families: [],
  },
  'alloy-lab': {
    kind: 'remote_write',
    transport: 'HTTP',
    interval: 30,
    version: 'Grafana Alloy 1.3.0',
    firstSeen: '2026-10-28',
    token: 'tk-stage',
    resource: { job: 'integrations/cadvisor', instance: 'lab-01' },
    families: [
      f('container_cpu_usage_seconds_total', 'counter', 340, t('sources.help.containerCpu'), ['name', 'image']),
      f('container_memory_working_set_bytes', 'gauge', 170, t('sources.help.containerMemory'), ['name', 'image']),
      f('node_filesystem_avail_bytes', 'gauge', 12, t('sources.help.fsAvail'), ['instance', 'mountpoint']),
    ],
  },
}

// Sources that are not in the base list in mock.js
export const EXTRA_SOURCES = only([
  { id: 'syslog-office', name: 'office-gw', protocol: 'syslog', addr: '192.168.1.1', project: 'edge', signals: ['logs'], lastMin: 0, tags: ['office', 'mikrotik'] },
  { id: 'alloy-lab', name: 'alloy-lab', protocol: 'prometheus', addr: '10.1.0.40', project: 'stage', signals: ['metrics'], lastMin: 0, tags: ['alloy', 'lab'] },
  { id: 'caddy-edge', name: 'caddy', protocol: 'prometheus', addr: 'caddy:2019', project: 'edge', signals: ['metrics'], lastMin: 0, tags: ['caddy'] },
  // Databases, caches and web servers are polled by the agent on their host
  { id: 'postgres-db-01', name: 'postgres', protocol: 'prometheus', addr: '127.0.0.1:5432', project: 'prod', signals: ['metrics'], lastMin: 0, tags: ['postgres'] },
  { id: 'redis-cache-01', name: 'redis', protocol: 'prometheus', addr: '127.0.0.1:6379', project: 'prod', signals: ['metrics'], lastMin: 0, tags: ['redis'] },
  { id: 'nginx-prod', name: 'nginx', protocol: 'prometheus', addr: '127.0.0.1:8080/stub_status', project: 'prod', signals: ['metrics'], lastMin: 0, tags: ['nginx'] },
  { id: 'mysql-web-02', name: 'wordpress-db', protocol: 'prometheus', addr: '127.0.0.1:3306', project: 'prod', signals: ['metrics'], lastMin: 0, tags: ['mysql'] },
], { partial: ['postgres-db-01'], min: [], empty: [] })

// Ingest keys. A source that comes with a project key is assigned to it at once;
// with the shared key it goes to "Unknown".
export const SEED_TOKENS = only([
  { id: 'tk-prod', name: t('sources.mock.tokenProd'), project: 'prod', prefix: 'kz_ing_7Hq2', createdAt: '2026-08-14', lastUsedMin: 0 },
  { id: 'tk-stage', name: t('sources.mock.tokenStage'), project: 'stage', prefix: 'kz_ing_Lm4x', createdAt: '2026-09-21', lastUsedMin: 0 },
  { id: 'tk-edge', name: 'Edge — Vector', project: 'edge', prefix: 'kz_ing_q9Rf', createdAt: '2026-10-05', lastUsedMin: 26 },
  { id: 'tk-shared', name: t('sources.mock.tokenShared'), project: null, prefix: 'kz_ing_Zc81', createdAt: '2026-06-30', lastUsedMin: 1 },
  { id: 'tk-old', name: t('sources.mock.tokenOld'), project: 'prod', prefix: 'kz_ing_b3Pw', createdAt: '2026-03-11', lastUsedMin: 60 * 24 * 41 },
], { partial: ['tk-prod', 'tk-shared'], min: ['tk-prod'], empty: [] })
