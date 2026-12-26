<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { BellRing, Check, FileText, KeyRound, LoaderCircle, Network, Radio, TriangleAlert, Webhook, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiStepper from '@/components/ui/UiStepper.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import ScrapeFields from './ScrapeFields.vue'
import { useSources } from '@backend/sources'
import { tracesOn } from '@backend/traces'
import { useAction } from '@/composables/useAction'
import { KINDS, richText, scrapeError, seriesCount } from '@/lib/sources'
import { alloyConfig, collectorConfig, prometheusConfig } from '@/lib/ingestConfig'
import { emptyScrape, scrapeBody, scrapeName, scrapeValid, urlValid } from '@/lib/exporters'
import { t } from '@/i18n'

// The connection wizard: method → setup with a ready config → waiting for the first data.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({ initialKind: { type: String, default: null }, target: { type: Object, default: null } })

const router = useRouter()
const src = useSources()
const keys = src.keys
const { busy, error, fields, run, clear } = useAction()
const HUB = computed(() => src.endpoints.value)
const PROJECTS = computed(() => src.targets.value)
let abort = null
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
const scrape = ref(emptyScrape())
const made = ref(null) // the source is already created: an edit changes it rather than creating a second one
let timer = null

function reset() {
  abort?.abort()
  clear()
  keys.load().catch(() => {})
  step.value = props.initialKind ? 1 : 0
  form.value = {
    kind: props.initialKind ?? 'otlp',
    project: (PROJECTS.value.find((p) => p.id === props.target?.project) ?? PROJECTS.value[0])?.id ?? null,
    tokenId: null,
    transport: 'grpc',
    snippet: 'collector',
    name: '',
    port: 'udp',
    senders: '',
  }
  scrape.value = emptyScrape(props.target ?? {})
  made.value = null
  scrapeCheck.value = null
  waiting.value = false
  arrived.value = null
  secret.value = ''
  pickToken()
}
onBeforeUnmount(() => (clearTimeout(timer), abort?.abort()))

// ——— Ingest key ———
const tokens = computed(() => keys.keys.value.filter((tk) => !tk.revoked && tk.kind !== 'agent' && tk.project === form.value?.project))
function pickToken() {
  if (!form.value) return
  form.value.tokenId = tokens.value[0]?.id ?? null
  secret.value = ''
}
watch(() => form.value?.project, pickToken)
const tokenOptions = computed(() => [...tokens.value.map((tk) => ({ value: tk.id, label: `${tk.name} · ${tk.prefix}…` })), { value: 'new', label: t('sources.wizard.newTokenOption') }])
watch(
  () => form.value?.tokenId,
  async (id) => {
    if (id !== 'new') return
    const p = PROJECTS.value.find((x) => x.id === form.value.project)
    const made = await run(() => keys.create({ name: `${p.name} — ${KINDS[form.value.kind].short}`.slice(0, 60), project: p.id }))
    if (!made) return void (form.value.tokenId = tokens.value[0]?.id ?? null)
    secret.value = made
    form.value.tokenId = tokens.value[0]?.id ?? null // the new key comes first in the list
  },
)
// The whole key is visible only right after it is created; otherwise a placeholder
const tokenText = computed(() => {
  if (secret.value) return secret.value
  const tk = keys.keys.value.find((x) => x.id === form.value?.tokenId)
  return tk ? `${tk.prefix}…` : `<${t('sources.view.tokenPlaceholder')}>`
})
const tokenPlain = computed(() => secret.value || `<${t('sources.wizard.tokenPlain')}>`)

// ——— Configs ———
const grpc = computed(() => form.value?.transport === 'grpc')
const snippets = computed(() => {
  const f = form.value
  if (!f) return []
  if (f.kind === 'otlp') {
    return [
      collectorConfig({ endpoint: grpc.value ? HUB.value.otlpGrpc : HUB.value.otlpHttp, token: tokenPlain.value, signals: ['metrics', 'logs', ...(tracesOn.value ? ['traces'] : [])], grpc: grpc.value }),
      {
        key: 'sdk',
        label: 'SDK',
        lang: 'env',
        title: t('sources.wizard.envVars'),
        code: [
          `OTEL_EXPORTER_OTLP_ENDPOINT=${grpc.value ? `http://${HUB.value.otlpGrpc}` : HUB.value.otlpHttp}`,
          `OTEL_EXPORTER_OTLP_PROTOCOL=${grpc.value ? 'grpc' : 'http/protobuf'}`,
          `OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20${tokenPlain.value}`,
          // Traces are off on the hub, but the SDK sends them by default
          ...(tracesOn.value ? [] : ['OTEL_TRACES_EXPORTER=none']),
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
          `      uri: ${HUB.value.otlpHttp}/v1/logs`,
          '      encoding: { codec: json }',
          '      headers:',
          `        Authorization: Bearer ${tokenPlain.value}`,
        ].join('\n'),
      },
    ]
  }
  if (f.kind === 'remote_write') {
    const to = { url: HUB.value.remoteWrite, token: tokenPlain.value }
    return [prometheusConfig(to), alloyConfig(to)]
  }
  if (f.kind === 'syslog') {
    const [host, port = '514'] = (HUB.value.syslog || `${HUB.value.url.replace(/^https?:\/\//, '')}:514`).split(/:(?=\d+$)/)
    const at = f.port === 'udp' ? '@' : '@@'
    return [
      { key: 'rsyslog', label: 'rsyslog', lang: 'shell', title: '/etc/rsyslog.d/kazami.conf', code: `*.* ${at}${host}:${port};RSYSLOG_SyslogProtocol23Format` },
      { key: 'mikrotik', label: 'MikroTik', lang: 'shell', title: 'RouterOS', code: `/system logging action add name=kazami target=remote remote=${host} remote-port=${port}\n/system logging add action=kazami topics=info,warning,error` },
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
const byHost = computed(() => form.value?.kind === 'scrape' && scrape.value.by === 'host')
async function runScrapeCheck() {
  scrapeCheck.value = 'running'
  const f = form.value
  const res = await src.checkTarget({ project: f.project, name: f.name.trim() || undefined, scrape: scrapeBody(scrape.value) }).catch((e) => ({ ok: false, error: e.text ?? String(e) }))
  scrapeCheck.value = { ok: res.ok, ms: res.durationMs, metrics: res.metrics, series: res.samples, error: res.error }
}
watch(scrape, () => ((scrapeCheck.value = null), clear()), { deep: true })

const canNext = computed(() => {
  const f = form.value
  if (!f) return false
  if (step.value === 0) return !!f.kind
  if (f.kind === 'scrape') return f.project && scrapeValid(scrape.value) && (byHost.value || scrapeCheck.value?.ok)
  if (f.kind === 'syslog') return f.project && f.name.trim() && f.senders.trim()
  return f.project && f.tokenId && f.tokenId !== 'new'
})

// ——— Waiting for data ———
async function next() {
  if (step.value === 0) return (step.value = 1)
  const f = form.value
  clear()
  arrived.value = null
  const since = Date.now()
  abort?.abort()
  const { signal } = (abort = new AbortController())
  if (f.kind === 'scrape' || f.kind === 'syslog') {
    const name = f.name.trim() || scrapeName(scrape.value)
    const body = f.kind === 'scrape'
      ? { kind: 'scrape', name, project: f.project, scrape: scrapeBody(scrape.value) }
      : { kind: 'syslog', name, project: f.project, senders: f.senders.split(/[\s,;]+/).filter(Boolean) }
    const again = !!made.value
    const created = await run(async () => {
      if (!again) return src.addSource(body)
      await src.update(made.value.id, { name, project: f.project, scrape: body.scrape })
      return made.value
    })
    if (!created) return
    made.value = created
    step.value = 2
    waiting.value = true
    if (byHost.value) {
      arrived.value = await src.waitScrape(created.id, { signal, skip: again ? 1 : 0 })
    } else if (f.kind === 'scrape') {
      await src.scrapeNow(created.id).catch(() => null)
      await src.reload()
      arrived.value = src.byId(created.id) ?? created
    } else {
      arrived.value = await src.waitFor({ source: created.id, signal })
    }
  } else {
    step.value = 2
    waiting.value = true
    const key = keys.keys.value.find((k) => k.id === f.tokenId)
    arrived.value = await src.waitFor({ kind: f.kind, key: f.tokenId, keyObj: key, project: f.project, since, signal })
  }
  if (!signal.aborted) waiting.value = false
}
// Opens right away when you come by the ?add=1 link: by this point everything the reset needs is already declared
watch(open, (v) => v && reset(), { immediate: true })

// The agent could not read the target: show why and let the user fix it
const refused = computed(() => (byHost.value && arrived.value ? scrapeError(arrived.value.scrape) : ''))

const arrivedSeries = computed(() => (arrived.value ? (arrived.value.families?.reduce((a, x) => a + x.series, 0) || arrived.value.series || 0) : 0))
function openSource() {
  open.value = false
  router.push(`/settings/sources/${arrived.value.id}`)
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
            <ScrapeFields v-model:form="scrape" :fields="fields">
              <label class="k-field">
                <span>{{ t('sources.wizard.name') }}</span>
                <input v-model="form.name" class="k-input" :placeholder="scrapeValid(scrape) ? scrapeName(scrape) : t('sources.wizard.namePlaceholder')" />
              </label>
            </ScrapeFields>
            <div v-if="!byHost" class="setup__check">
              <UiButton variant="ghost" size="sm" :disabled="!scrapeValid(scrape) || scrapeCheck === 'running'" @click="runScrapeCheck">
                <LoaderCircle v-if="scrapeCheck === 'running'" class="spin" />
                {{ scrapeCheck === 'running' ? t('sources.wizard.checking') : t('sources.wizard.check') }}
              </UiButton>
              <span v-if="scrapeCheck?.ok" class="is-ok tnum">200 OK · {{ t('sources.units.ms', { n: scrapeCheck.ms }) }} · {{ t('sources.metricsCount', scrapeCheck.metrics) }}, {{ seriesCount(scrapeCheck.series) }}</span>
              <span v-else-if="scrapeCheck && scrapeCheck !== 'running'" class="is-err">{{ scrapeCheck.error }}</span>
              <span v-else-if="scrape.url && !urlValid(scrape.url)" class="is-err">{{ t('sources.wizard.urlInvalid') }}</span>
              <span v-else class="setup__muted">{{ t('sources.wizard.checkHint') }}</span>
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
            <label class="k-field">
              <span>{{ t('sources.wizard.senders') }}</span>
              <input v-model="form.senders" class="k-input is-mono" placeholder="10.0.4.12, 10.0.5.0/24" spellcheck="false" />
            </label>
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
            <p v-if="byHost">{{ t('sources.scrape.waitingAgent') }}</p>
            <p v-else-if="form.kind !== 'scrape'">{{ t('sources.wizard.waitingHint') }}</p>
          </template>
          <template v-else-if="refused">
            <span class="wait__bad"><TriangleAlert :size="22" /></span>
            <h3>{{ t('sources.scrape.refused') }}</h3>
            <p>{{ refused }}</p>
          </template>
          <template v-else-if="arrived">
            <span class="wait__ok"><Check :size="24" /></span>
            <h3>{{ t('sources.wizard.arrived') }}</h3>
            <p class="tnum">
              <b>{{ arrived.name }}</b> · {{ arrived.addr }} ·
              <template v-if="arrivedSeries">{{ seriesCount(arrivedSeries) }}</template>
              <template v-else>{{ t('sources.signal.logs') }}</template>
              · {{ t('sources.wizard.inProject', { name: src.projectById(arrived.project)?.name ?? arrived.project }) }}
            </p>
          </template>
        </div>
      </div>

      <footer class="wiz__foot">
        <p v-if="error" class="wiz__err" role="alert">{{ error }}</p>
        <UiButton v-if="step === 1 && !made" variant="quiet" @click="step = 0">{{ t('common.back') }}</UiButton>
        <span class="wiz__spacer" />
        <template v-if="step < 2">
          <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
          <UiButton variant="primary" :disabled="!canNext || busy" @click="next">{{ step === 0 ? t('common.next') : form.kind === 'scrape' ? t('sources.wizard.connectBtn') : t('sources.wizard.applied') }}</UiButton>
        </template>
        <template v-else>
          <UiButton variant="ghost" @click="open = false">{{ arrived && !refused ? t('common.done') : t('common.close') }}</UiButton>
          <UiButton v-if="refused" variant="primary" @click="step = 1">{{ t('sources.scrape.fix') }}</UiButton>
          <UiButton v-else-if="arrived" variant="primary" @click="openSource">{{ t('sources.wizard.openSource') }}</UiButton>
        </template>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.wiz__err {
  flex: 1;
  align-self: center;
  font-size: 12.5px;
  color: var(--status-crit);
}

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
.wait__bad,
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

.wait__bad {
  color: var(--status-crit);
  background: color-mix(in srgb, var(--status-crit) 12%, transparent);
}

.wait__ok {
  color: #fff;
  background: var(--status-ok);
}

@keyframes pulse {
  50% {
    box-shadow: 0 0 0 12px rgb(var(--tone) / 0.04);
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
