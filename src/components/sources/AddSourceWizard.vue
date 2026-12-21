<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { BellRing, Check, FileText, KeyRound, LoaderCircle, Network, Radio, Webhook, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiStepper from '@/components/ui/UiStepper.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import { HUB, PROJECTS } from '@/data/mock'
import { KINDS, SOURCE_DETAILS } from '@/data/sourcesMock'
import { uid, useSources } from '@/composables/useSources'
import { hash, seeded } from '@/lib/random'
import { richText, seriesCount } from '@/lib/sources'
import { t } from '@/i18n'

// The connection wizard: method → setup with a ready config → waiting for the first data.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ initialKind: { type: String, default: null } })

const router = useRouter()
const src = useSources()

const STEPS = [t('sources.wizard.stepKind'), t('sources.wizard.stepSetup'), t('sources.wizard.stepCheck')]
const signals = (...keys) => keys.map((k) => t(`sources.signal.${k}`)).join(', ')
const CARDS = [
  { kind: 'otlp', icon: Radio, title: 'OTLP', text: t('sources.wizard.cardOtlp'), signals: signals('metrics', 'logs') },
  { kind: 'scrape', icon: Network, title: t('sources.wizard.scrapeTitle'), text: t('sources.wizard.cardScrape'), signals: signals('metrics') },
  { kind: 'remote_write', icon: Webhook, title: 'remote_write', text: t('sources.wizard.cardRemoteWrite'), signals: signals('metrics') },
  { kind: 'syslog', icon: FileText, title: 'Syslog', text: t('sources.wizard.cardSyslog'), signals: signals('logs') },
]

const step = ref(0)
const form = ref(null)
const scrapeCheck = ref(null) // null | 'running' | { ok, ... }
const waiting = ref(false)
const arrived = ref(null)
const secret = ref('')
let timer = null

function reset() {
  step.value = props.initialKind ? 1 : 0
  form.value = {
    kind: props.initialKind ?? 'otlp',
    project: 'prod',
    tokenId: null,
    transport: 'grpc',
    snippet: 'collector',
    name: '',
    url: '',
    interval: 30,
    port: 'udp',
  }
  scrapeCheck.value = null
  waiting.value = false
  arrived.value = null
  secret.value = ''
  pickToken()
}
watch(open, (v) => v && reset(), { immediate: true })
onBeforeUnmount(() => clearTimeout(timer))

// ——— Ingest key ———
const tokens = computed(() => src.state.tokens.filter((tk) => !tk.revoked && tk.project === form.value?.project))
function pickToken() {
  if (!form.value) return
  form.value.tokenId = tokens.value[0]?.id ?? null
  secret.value = ''
}
watch(() => form.value?.project, pickToken)
const tokenOptions = computed(() => [...tokens.value.map((tk) => ({ value: tk.id, label: `${tk.name} · ${tk.prefix}…` })), { value: 'new', label: t('sources.wizard.newTokenOption') }])
watch(
  () => form.value?.tokenId,
  (id) => {
    if (id !== 'new') return
    const p = PROJECTS.find((x) => x.id === form.value.project)
    const { token, secret: s } = src.createToken({ name: `${p.name} — ${KINDS[form.value.kind].short}`, project: p.id })
    form.value.tokenId = token.id
    secret.value = s
  },
)
// The whole key is visible only right after it is created; otherwise a placeholder
const tokenText = computed(() => {
  if (secret.value) return secret.value
  const tk = src.state.tokens.find((x) => x.id === form.value?.tokenId)
  return tk ? `${tk.prefix}…` : `<${t('sources.view.tokenPlaceholder')}>`
})
const tokenPlain = computed(() => secret.value || `<${t('sources.wizard.tokenPlain')}>`)

// ——— Configs ———
const grpc = computed(() => form.value?.transport === 'grpc')
const snippets = computed(() => {
  const f = form.value
  if (!f) return []
  const exp = grpc.value ? 'otlp/kazami' : 'otlphttp/kazami'
  if (f.kind === 'otlp') {
    return [
      {
        key: 'collector',
        label: 'Collector',
        lang: 'yaml',
        title: 'otel-collector.yaml',
        code: [
          'exporters:',
          `  ${exp}:`,
          `    endpoint: ${grpc.value ? HUB.otlpGrpc : HUB.otlpHttp}`,
          '    headers:',
          `      Authorization: Bearer ${tokenPlain.value}`,
          '',
          'service:',
          '  pipelines:',
          '    metrics: { exporters: [' + exp + '] }',
          '    logs: { exporters: [' + exp + '] }',
        ].join('\n'),
      },
      {
        key: 'sdk',
        label: 'SDK',
        lang: 'env',
        title: t('sources.wizard.envVars'),
        code: [
          `OTEL_EXPORTER_OTLP_ENDPOINT=${grpc.value ? `https://${HUB.otlpGrpc}` : HUB.otlpHttp}`,
          `OTEL_EXPORTER_OTLP_PROTOCOL=${grpc.value ? 'grpc' : 'http/protobuf'}`,
          `OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20${tokenPlain.value}`,
          // The hub does not accept traces, but the SDK sends them by default
          'OTEL_TRACES_EXPORTER=none',
          'OTEL_RESOURCE_ATTRIBUTES=service.name=my-service,deployment.environment=' + f.project,
        ].join('\n'),
      },
      {
        key: 'vector',
        label: 'Vector',
        lang: 'yaml',
        title: 'vector.yaml',
        code: [
          'sinks:',
          '  kazami:',
          '    type: opentelemetry',
          '    inputs: [my_logs]',
          '    protocol:',
          '      type: http',
          `      uri: ${HUB.otlpHttp}/v1/logs`,
          '      encoding: { codec: json }',
          '      headers:',
          `        Authorization: Bearer ${tokenPlain.value}`,
        ].join('\n'),
      },
    ]
  }
  if (f.kind === 'remote_write') {
    return [
      {
        key: 'prometheus',
        label: 'Prometheus',
        lang: 'yaml',
        title: 'prometheus.yml',
        code: ['remote_write:', `  - url: ${HUB.url}/api/v1/write`, '    authorization:', `      credentials: ${tokenPlain.value}`].join('\n'),
      },
      {
        key: 'alloy',
        label: 'Grafana Alloy',
        lang: 'yaml',
        title: 'config.alloy',
        code: [
          'prometheus.remote_write "kazami" {',
          '  endpoint {',
          `    url = "${HUB.url}/api/v1/write"`,
          `    bearer_token = "${tokenPlain.value}"`,
          '  }',
          '}',
        ].join('\n'),
      },
    ]
  }
  if (f.kind === 'syslog') {
    const host = HUB.url.replace(/^https?:\/\//, '')
    const at = f.port === 'udp' ? '@' : '@@'
    return [
      { key: 'rsyslog', label: 'rsyslog', lang: 'shell', title: '/etc/rsyslog.d/kazami.conf', code: `*.* ${at}${host}:514;RSYSLOG_SyslogProtocol23Format` },
      { key: 'mikrotik', label: 'MikroTik', lang: 'shell', title: 'RouterOS', code: `/system logging action add name=kazami target=remote remote=${host} remote-port=514\n/system logging add action=kazami topics=info,warning,error` },
    ]
  }
  return []
})
const snippet = computed(() => snippets.value.find((s) => s.key === form.value?.snippet) ?? snippets.value[0])
watch(
  () => form.value?.kind,
  () => {
    if (form.value) form.value.snippet = snippets.value[0]?.key
  },
)

// ——— Scraping /metrics ———
const urlValid = computed(() => /^https?:\/\/[^\s/]+(:\d+)?(\/\S*)?$/.test(form.value?.url ?? ''))
function runScrapeCheck() {
  scrapeCheck.value = 'running'
  clearTimeout(timer)
  timer = setTimeout(() => {
    const h = hash(form.value.url)
    // Demo: port 9999 "does not respond", the rest respond
    if (/:9999\b/.test(form.value.url)) {
      scrapeCheck.value = { ok: false, error: 'dial tcp: connect: connection refused' }
      return
    }
    const r = seeded(h)
    scrapeCheck.value = { ok: true, ms: 40 + Math.round(r() * 300), metrics: 24 + Math.round(r() * 60), series: 180 + Math.round(r() * 1400) }
  }, 900)
}
watch(() => form.value?.url, () => (scrapeCheck.value = null))

const canNext = computed(() => {
  const f = form.value
  if (!f) return false
  if (step.value === 0) return !!f.kind
  if (f.kind === 'scrape') return scrapeCheck.value?.ok && f.project
  if (f.kind === 'syslog') return f.project && f.name.trim()
  return f.project && f.tokenId && f.tokenId !== 'new'
})

// ——— Waiting for data ———
const TEMPLATE = { otlp: 'otel-stage', scrape: 'node-exporter-192-168-1-40', remote_write: 'k3s-home', syslog: 'syslog-office' }
function next() {
  if (step.value === 0) return (step.value = 1)
  step.value = 2
  waiting.value = true
  arrived.value = null
  clearTimeout(timer)
  const f = form.value
  timer = setTimeout(
    () => {
      const tpl = SOURCE_DETAILS[TEMPLATE[f.kind]]
      const r = seeded(`${f.kind}${f.url}${Date.now()}`)
      const addr = f.kind === 'scrape' ? f.url.replace(/^https?:\/\//, '').split('/')[0] : `10.0.${4 + Math.floor(r() * 4)}.${10 + Math.floor(r() * 200)}`
      const name =
        f.kind === 'scrape'
          ? f.name.trim() || addr.split(':')[0]
          : f.kind === 'syslog'
            ? f.name.trim()
            : f.kind === 'otlp'
              ? 'otel-collector'
              : 'prometheus'
      const families = f.kind === 'scrape' && scrapeCheck.value?.ok ? tpl.families.map((x) => ({ ...x, series: Math.max(1, Math.round((x.series * scrapeCheck.value.series) / 85)) })) : tpl.families
      const source = {
        id: uid('src-'),
        name,
        protocol: f.kind === 'syslog' ? 'syslog' : f.kind === 'otlp' ? 'otlp' : 'prometheus',
        addr,
        project: f.project,
        // Values are as in mock.js; signalLabel gives the label
        signals: f.kind === 'otlp' ? ['metrics', 'logs'] : f.kind === 'syslog' ? ['logs'] : ['metrics'],
        lastMin: 0,
        tags: [],
        kind: f.kind,
        transport: f.kind === 'otlp' ? (grpc.value ? 'gRPC' : 'HTTP') : f.kind === 'syslog' ? (f.port === 'udp' ? 'UDP 514' : 'TCP 514') : 'HTTP',
        interval: f.kind === 'scrape' ? f.interval : f.kind === 'syslog' ? null : tpl.interval,
        version: f.kind === 'otlp' ? 'otelcol-contrib 0.104.0' : tpl.version,
        firstSeen: new Date().toISOString().slice(0, 10),
        token: f.kind === 'scrape' || f.kind === 'syslog' ? null : f.tokenId,
        logs: f.kind === 'otlp' ? { services: [], linesPerSec: 6 } : f.kind === 'syslog' ? { services: [], linesPerSec: 2 } : undefined,
        scrape: f.kind === 'scrape' ? { url: f.url, timeout: 10, durationMs: scrapeCheck.value.ms, lastError: null } : undefined,
        resource: f.kind === 'scrape' ? { job: name, instance: addr } : { ...tpl.resource, 'host.name': name },
        families,
      }
      src.addSource(source)
      arrived.value = source
      waiting.value = false
    },
    f.kind === 'scrape' ? 1200 : 2600,
  )
}
const arrivedSeries = computed(() => (arrived.value ? arrived.value.families.reduce((a, x) => a + x.series, 0) : 0))
function openSource() {
  open.value = false
  router.push(`/sources/${arrived.value.id}`)
}
</script>

<template>
  <UiModal v-model:open="open" :width="760" :max-height="820" :label="t('sources.connect')">
    <div v-if="form" class="wiz">
      <header class="wiz__head">
        <h2>{{ t('sources.connect') }}</h2>
        <button type="button" class="wiz__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>
      <div class="wiz__stepper"><UiStepper :steps="STEPS" :current="step" /></div>

      <div class="wiz__body">
        <!-- 1. Method -->
        <div v-if="step === 0" class="kinds">
          <button v-for="c in CARDS" :key="c.kind" type="button" class="kinds__card" :class="{ 'is-on': form.kind === c.kind }" @click="form.kind = c.kind" @dblclick="next">
            <i><component :is="c.icon" :size="18" /></i>
            <strong>{{ c.title }}</strong>
            <span>{{ c.text }}</span>
            <small>{{ KINDS[c.kind].mode === 'push' ? t('sources.wizard.pushMode') : t('sources.wizard.pullMode') }} · {{ c.signals }}</small>
          </button>
          <p class="kinds__note">
            {{ t('sources.wizard.dockerNote') }}
            <RouterLink to="/hosts?add=1" @click="open = false">{{ t('sources.wizard.addHost') }}</RouterLink>
          </p>
        </div>

        <!-- 2. Setup -->
        <div v-else-if="step === 1" class="setup">
          <div class="k-field">
            <span>{{ t('sources.wizard.projectLabel') }}</span>
            <div class="setup__projects">
              <button v-for="p in PROJECTS" :key="p.id" type="button" :class="{ 'is-on': form.project === p.id }" @click="form.project = p.id">
                <UiLetterBadge :letter="p.letter" :tint="p.tint" size="sm" />{{ p.name }}
              </button>
            </div>
          </div>

          <template v-if="form.kind === 'otlp' || form.kind === 'remote_write'">
            <div class="setup__row">
              <label class="k-field">
                <span>{{ t('sources.wizard.tokenLabel') }}</span>
                <UiSelect v-model="form.tokenId" :options="tokenOptions" />
              </label>
              <div v-if="form.kind === 'otlp'" class="k-field">
                <span>{{ t('sources.wizard.protocol') }}</span>
                <UiSegmented
                  v-model="form.transport"
                  :options="[
                    { value: 'grpc', label: 'gRPC · 4317' },
                    { value: 'http', label: 'HTTP · 4318' },
                  ]"
                  size="sm"
                  :label="t('sources.wizard.protocol')"
                />
              </div>
            </div>
            <div v-if="secret" class="setup__secret">
              <KeyRound :size="16" />
              <div>
                <b>{{ t('sources.wizard.newSecret') }}</b>
                <code>{{ secret }}</code>
              </div>
              <UiCopyButton :text="secret" />
            </div>
            <p v-else class="setup__hint">
              <template v-for="(part, i) in richText('sources.wizard.tokenIssued', { prefix: tokenText })" :key="i"><code v-if="part.code">{{ part.code }}</code><template v-else>{{ part.text }}</template></template>
            </p>
          </template>

          <template v-else-if="form.kind === 'scrape'">
            <div class="setup__row">
              <label class="k-field setup__grow">
                <span>{{ t('sources.wizard.metricsUrl') }}</span>
                <input v-model="form.url" class="k-input is-mono" placeholder="http://10.0.2.15:9100/metrics" spellcheck="false" />
              </label>
              <label class="k-field">
                <span>{{ t('sources.wizard.name') }}</span>
                <input v-model="form.name" class="k-input" :placeholder="t('sources.wizard.namePlaceholder')" />
              </label>
            </div>
            <div class="setup__row">
              <div class="k-field setup__fit">
                <span>{{ t('sources.wizard.scrapeEvery') }}</span>
                <UiSegmented
                  v-model="form.interval"
                  :options="[
                    { value: 15, label: t('sources.units.sec', { n: 15 }) },
                    { value: 30, label: t('sources.units.sec', { n: 30 }) },
                    { value: 60, label: t('format.min', { n: 1 }) },
                  ]"
                  size="sm"
                  :label="t('sources.wizard.interval')"
                />
              </div>
              <div class="setup__check">
                <UiButton variant="ghost" size="sm" :disabled="!urlValid || scrapeCheck === 'running'" @click="runScrapeCheck">
                  <LoaderCircle v-if="scrapeCheck === 'running'" class="spin" />
                  {{ scrapeCheck === 'running' ? t('sources.wizard.checking') : t('sources.wizard.check') }}
                </UiButton>
                <span v-if="scrapeCheck?.ok" class="is-ok tnum">200 OK · {{ t('sources.units.ms', { n: scrapeCheck.ms }) }} · {{ t('sources.metricsCount', scrapeCheck.metrics) }}, {{ seriesCount(scrapeCheck.series) }}</span>
                <span v-else-if="scrapeCheck && scrapeCheck !== 'running'" class="is-err">{{ scrapeCheck.error }}</span>
                <span v-else-if="!urlValid && form.url" class="is-err">{{ t('sources.wizard.urlInvalid') }}</span>
                <span v-else class="setup__muted">{{ t('sources.wizard.checkHint') }}</span>
              </div>
            </div>
          </template>

          <template v-else-if="form.kind === 'syslog'">
            <div class="setup__row">
              <label class="k-field setup__grow">
                <span>{{ t('sources.wizard.deviceName') }}</span>
                <input v-model="form.name" class="k-input" :placeholder="t('sources.wizard.devicePlaceholder')" />
              </label>
              <div class="k-field">
                <span>{{ t('sources.wizard.hubPort') }}</span>
                <UiSegmented
                  v-model="form.port"
                  :options="[
                    { value: 'udp', label: 'UDP 514' },
                    { value: 'tcp', label: 'TCP 514' },
                  ]"
                  size="sm"
                  :label="t('sources.wizard.port')"
                />
              </div>
            </div>
            <p class="setup__hint">{{ t('sources.wizard.syslogHint') }}</p>
          </template>

          <div v-if="snippets.length" class="setup__snippet">
            <UiSegmented v-if="snippets.length > 1" v-model="form.snippet" :options="snippets.map((s) => ({ value: s.key, label: s.label }))" size="sm" :label="t('sources.wizard.config')" />
            <UiCodeBlock :code="snippet.code" :lang="snippet.lang" :title="snippet.title" />
          </div>
        </div>

        <!-- 3. Check -->
        <div v-else class="wait">
          <template v-if="waiting">
            <span class="wait__pulse"><BellRing :size="22" /></span>
            <h3>{{ form.kind === 'scrape' ? t('sources.wizard.firstScrape') : t('sources.wizard.waiting') }}</h3>
            <p v-if="form.kind !== 'scrape'">{{ t('sources.wizard.waitingHint') }}</p>
          </template>
          <template v-else-if="arrived">
            <span class="wait__ok"><Check :size="24" /></span>
            <h3>{{ t('sources.wizard.arrived') }}</h3>
            <p class="tnum">
              <b>{{ arrived.name }}</b> · {{ arrived.addr }} ·
              <template v-if="arrivedSeries">{{ seriesCount(arrivedSeries) }}</template>
              <template v-else>{{ t('sources.signal.logs') }}</template>
              · {{ t('sources.wizard.inProject', { name: PROJECTS.find((p) => p.id === arrived.project).name }) }}
            </p>
          </template>
        </div>
      </div>

      <footer class="wiz__foot">
        <UiButton v-if="step === 1" variant="quiet" @click="step = 0">{{ t('common.back') }}</UiButton>
        <span class="wiz__spacer" />
        <template v-if="step < 2">
          <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
          <UiButton variant="primary" :disabled="!canNext" @click="next">{{ step === 0 ? t('common.next') : form.kind === 'scrape' ? t('sources.wizard.connectBtn') : t('sources.wizard.applied') }}</UiButton>
        </template>
        <template v-else>
          <UiButton variant="ghost" @click="open = false">{{ arrived ? t('common.done') : t('common.close') }}</UiButton>
          <UiButton v-if="arrived" variant="primary" @click="openSource">{{ t('sources.wizard.openSource') }}</UiButton>
        </template>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.wiz {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.wiz__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 6px 24px;
}

.wiz__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.wiz__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.wiz__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.wiz__stepper {
  padding: 8px 24px 16px;
  border-bottom: 1px solid var(--border-hairline);
}

.wiz__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 20px 24px 24px;
}

/* ——— Method ——— */
.kinds {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.kinds__card {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 16px;
  border-radius: 16px;
  text-align: left;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s, background 0.15s;
}

.kinds__card:hover {
  background: var(--active-bg);
}

.kinds__card.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.kinds__card i {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  margin-bottom: 4px;
  border-radius: 10px;
  color: var(--color-ink-black);
  background: var(--color-paper-white);
}

.kinds__card strong {
  font-size: 14.5px;
  font-weight: 500;
}

.kinds__card span {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-ink-soft);
}

.kinds__card small {
  margin-top: 4px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.kinds__note {
  grid-column: 1 / -1;
  margin-top: 4px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.kinds__note a {
  color: var(--color-ink-black);
}

/* ——— Setup ——— */
.setup {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.setup__projects {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
}

.setup__projects button {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 10px;
  border-radius: 11px;
  font-size: 13.5px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.setup__projects button.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.setup__row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 14px;
}

.setup__row > .k-field {
  flex: 1 1 200px;
}

.setup__row > .setup__fit {
  flex: 0 0 auto;
}

.setup__row > .setup__grow {
  flex: 2 1 280px;
}

.setup__check {
  display: flex;
  flex: 2 1 300px;
  align-items: center;
  gap: 10px;
  min-height: 34px;
  font-size: 12.5px;
}

.setup__muted {
  color: var(--color-ash-gray);
}

.is-ok {
  color: var(--status-ok);
}

.is-err {
  color: var(--status-crit);
}

.setup__hint {
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.setup__hint code,
.setup__secret code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.setup__secret {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 12px;
  background: color-mix(in srgb, var(--status-warn) 12%, transparent);
}

.setup__secret div {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  font-size: 12.5px;
}

.setup__secret b {
  font-weight: 500;
}

.setup__secret code {
  overflow-wrap: anywhere;
}

.setup__snippet {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}

.setup__snippet > :last-child {
  align-self: stretch;
}

.spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

/* ——— Check ——— */
.wait {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 40px 20px 30px;
  text-align: center;
}

.wait h3 {
  margin-top: 6px;
  font-size: 17px;
  font-weight: 500;
}

.wait p {
  max-width: 440px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.wait p b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.wait__pulse,
.wait__ok {
  display: grid;
  place-items: center;
  width: 56px;
  height: 56px;
  border-radius: 50%;
}

.wait__pulse {
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
  animation: pulse 1.4s ease-in-out infinite;
}

.wait__ok {
  color: #fff;
  background: var(--status-ok);
}

@keyframes pulse {
  50% {
    box-shadow: 0 0 0 12px rgb(0 0 0 / 0.04);
  }
}

.wiz__foot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border-hairline);
}

.wiz__spacer {
  flex: 1;
}

@media (max-width: 599.98px) {
  .kinds,
  .setup__projects {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
