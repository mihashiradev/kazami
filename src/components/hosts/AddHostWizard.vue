<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ArrowLeft, ArrowRight, Check, Container, FileCode2, Radio, Waypoints, X } from 'lucide-vue-next'
import { useAddHost } from '@backend/hosts'
import UiModal from '@/components/ui/UiModal.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import UiStepper from '@/components/ui/UiStepper.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import UiTag from '@/components/ui/UiTag.vue'
import { useAction } from '@/composables/useAction'
import { channelType } from '@/lib/channels'
import { foldersOf } from '@/lib/hostLogs'
import { WATCH_AFTER, WATCH_AFTER_DEFAULT, composeValue, shellValue, watchEnv, watchErrors, watchFilled } from '@/lib/hubWatch'
import { duration } from '@/lib/format'
import { locale, t } from '@/i18n'

const open = defineModel('open', { type: Boolean, default: false })
// project is the default project (the wizard was opened from a project page)
const props = defineProps({ project: { type: String, default: null } })

const api = useAddHost()
const HUB = api.hub

const STEPS = [t('hosts.wizard.stepMethod'), t('hosts.wizard.stepParams'), t('hosts.wizard.stepInstall'), t('hosts.wizard.stepCheck')]
const METHODS = [
  {
    id: 'run',
    icon: Container,
    title: 'docker run',
    text: t('hosts.wizard.runText'),
  },
  {
    id: 'compose',
    icon: FileCode2,
    title: 'Docker Compose',
    text: t('hosts.wizard.composeText'),
  },
  {
    id: 'otlp',
    icon: Waypoints,
    title: t('hosts.wizard.otlpTitle'),
    text: t('hosts.wizard.otlpText'),
  },
]

const step = ref(0)
const dir = ref(1)
const method = ref('run')
const name = ref('')
const picked = ref() // the project the person chose; null means no project
const tagsText = ref('')
const foldersText = ref('')
const protocol = ref('grpc')
const smart = ref(false) // the agent needs extra permissions, so only on request
const nvidia = ref(false)
const actions = ref(false) // the right to manage containers can be given only here, on the machine itself
// Hub watchdog: this agent writes to people itself if the hub goes down
const watching = ref(false)
const watchPicked = ref([]) // hub channel ids
const watchOwn = ref(false)
const own = ref({})
const watchAfter = ref(WATCH_AFTER_DEFAULT)
const given = ref(null) // { value, for }: channels with secrets, as one word for the command
const otlpView = ref('env')
const key = ref(null) // { id, token, for }; for: the parameters it was issued for
const token = computed(() => key.value?.token ?? '')
const issuing = useAction()
const check = ref('idle') // idle | waiting | seen | ok
const seenName = ref('') // the name under which the hub showed the host
const slow = ref(false)

const isOtlp = computed(() => method.value === 'otlp')
const tags = computed(() =>
  [...new Set(tagsText.value.split(/[,\s]+/).map((s) => s.trim()).filter(Boolean))].slice(0, 8),
)

// Name: Latin letters, digits, dots and hyphens, as in a hostname
const nameError = computed(() => {
  const v = name.value.trim()
  if (!v) return ''
  if (!/^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$/i.test(v)) return t('hosts.wizard.nameInvalid')
  if (!isOtlp.value && api.taken(v)) return t('hosts.wizard.nameTaken')
  return ''
})
const nameValue = computed(() => name.value.trim() || (isOtlp.value ? 'my-service' : 'my-host'))

// ─── Hub watchdog ───
const watchOn = computed(() => !isOtlp.value && watching.value)
const watchChannels = computed(() => api.watchChannels.value.map((c) => ({ ...c, look: channelType(c.type) })))
const watchIds = computed(() => (watchOn.value ? watchChannels.value.filter((c) => watchPicked.value.includes(c.id)).map((c) => c.id) : []))
// There are no ready channels, so only your own address is left
const ownOn = computed(() => watchOn.value && (watchOwn.value || !watchChannels.value.length))
const ownErrors = computed(() => watchErrors(own.value))
const watchReady = computed(() => !watchOn.value || (ownOn.value ? watchFilled(own.value) : watchIds.value.length > 0))
const watchVars = computed(() =>
  watchOn.value ? watchEnv({ given: watchIds.value.length ? given.value?.value : '', own: ownOn.value ? own.value : null, after: watchAfter.value, locale }) : [],
)
const pickChannel = (id) => (watchPicked.value = watchPicked.value.includes(id) ? watchPicked.value.filter((x) => x !== id) : [...watchPicked.value, id])
const OWN_TYPES = [
  { value: 'telegram', label: 'Telegram' },
  { value: 'webhook', label: 'Webhook' },
]
const AFTER = WATCH_AFTER.map((n) => ({ value: n, label: duration(n) }))

const canNext = computed(
  () => !issuing.busy.value && (step.value === 1 ? !!name.value.trim() && !nameError.value && (isOtlp.value || !foldersError.value) && watchReady.value && project.value !== undefined : true),
)

/** Channels with secrets are requested only before showing the command: every issue goes to the audit log */
async function takeChannels() {
  const wanted = watchIds.value.join()
  if (!wanted || given.value?.for === wanted) return true
  return issuing.run(async () => {
    given.value = { value: await api.giveChannels(watchIds.value), for: wanted }
  })
}

/** The key is issued before showing the command, and again if the parameters changed */
async function issueKey() {
  const params = { source: isOtlp.value, name: name.value.trim(), project: project.value }
  const wanted = JSON.stringify(params)
  if (key.value?.for === wanted) return true
  const old = key.value
  return issuing.run(async () => {
    key.value = { ...(await api.createKey(params)), for: wanted }
    if (old) api.discardKey(old.id).catch(() => {}) // an extra key is visible in "Sources"
  })
}

function go(to) {
  dir.value = to > step.value ? 1 : -1
  step.value = to
}

async function next() {
  if (!canNext.value) return
  if (step.value === 1 && !((await takeChannels()) && (await issueKey()))) return
  if (step.value === 2) startCheck()
  go(step.value + 1)
}

const SLOW_MS = 60_000
let waiting
let timer
function stopCheck() {
  waiting?.abort()
  clearTimeout(timer)
}
async function startCheck() {
  stopCheck()
  const { signal } = (waiting = new AbortController())
  check.value = 'waiting'
  seenName.value = ''
  slow.value = false
  timer = setTimeout(() => (slow.value = true), SLOW_MS)
  const ok = await api.waitFor(key.value.id, {
    source: isOtlp.value,
    signal,
    seen(host) {
      seenName.value = host
      check.value = 'seen'
    },
  })
  if (!ok || signal.aborted) return
  clearTimeout(timer)
  check.value = 'ok'
}

function reset() {
  stopCheck()
  step.value = 0
  method.value = 'run'
  name.value = ''
  picked.value = undefined
  tagsText.value = ''
  foldersText.value = ''
  smart.value = nvidia.value = actions.value = false
  watching.value = watchOwn.value = false
  watchPicked.value = []
  own.value = { type: 'telegram', token: '', chat: '', url: '' }
  watchAfter.value = WATCH_AFTER_DEFAULT
  given.value = null
  protocol.value = api.grpcTls ? 'grpc' : 'http'
  check.value = 'idle'
  key.value = null
  issuing.error.value = ''
  api.load().catch(() => {}) // taken names
}

watch(open, (v) => (v ? reset() : stopCheck()), { immediate: true })
onBeforeUnmount(stopCheck)

const folders = computed(() => foldersOf(foldersText.value))
const foldersError = computed(() => (folders.value.bad ? t('hosts.wizard.foldersBad', { path: folders.value.bad }) : ''))

// ─── Texts to copy ───
const foldersEnv = computed(() => folders.value.list.join(','))
const tagsEnv = computed(() => tags.value.join(','))

// SATA disks, NVMe disks and ZFS: read, but not write
const DISK_RULES = ['b 8:* r', 'b 259:* r', 'c 10:249 r']

const runCmd = computed(() =>
  [
    'docker run -d --name kazami-agent \\',
    '  --restart unless-stopped \\',
    '  --pid host --network host \\',
    '  --read-only --cap-drop ALL --cap-add DAC_READ_SEARCH \\',
    ...(smart.value ? ['  --cap-add SYS_RAWIO --cap-add SYS_ADMIN \\', ...DISK_RULES.map((r) => `  --device-cgroup-rule '${r}' \\`), '  -e KAZAMI_SMART=true \\'] : []),
    ...(nvidia.value ? ['  --gpus all \\'] : []),
    ...(actions.value ? ['  -e KAZAMI_ACTIONS=true \\'] : []),
    ...(foldersEnv.value ? [`  -e KAZAMI_LOGS_ALLOW=${foldersEnv.value} \\`] : []),
    ...watchVars.value.map(([k, v]) => `  -e ${k}=${shellValue(v)} \\`),
    '  -v /:/host:ro \\',
    '  -v /var/run/docker.sock:/var/run/docker.sock:ro \\',
    '  -v kazami-agent:/var/lib/kazami-agent \\',
    `  -e KAZAMI_HUB=${HUB.value.url} \\`,
    `  -e KAZAMI_TOKEN=${token.value} \\`,
    ...(HUB.value.pin ? [`  -e KAZAMI_HUB_PIN=${HUB.value.pin} \\`] : []),
    `  -e KAZAMI_HOSTNAME=${nameValue.value} \\`,
    ...(tags.value.length ? [`  -e KAZAMI_TAGS=${tagsEnv.value} \\`] : []),
    `  ${HUB.value.agentImage}`,
  ].join('\n'),
)

const composeYaml = computed(() =>
  [
    'services:',
    '  kazami-agent:',
    `    image: ${HUB.value.agentImage}`,
    '    container_name: kazami-agent',
    '    restart: unless-stopped',
    '    pid: host',
    '    network_mode: host',
    '    read_only: true',
    '    cap_drop: [ALL]',
    `    cap_add: [DAC_READ_SEARCH${smart.value ? ', SYS_RAWIO, SYS_ADMIN' : ''}]`,
    ...(smart.value ? ['    device_cgroup_rules:', ...DISK_RULES.map((r) => `      - '${r}'`)] : []),
    ...(nvidia.value
      ? ['    deploy:', '      resources:', '        reservations:', '          devices: [{ driver: nvidia, count: all, capabilities: [gpu] }]']
      : []),
    '    volumes:',
    '      - /:/host:ro',
    '      - /var/run/docker.sock:/var/run/docker.sock:ro',
    '      - kazami-agent:/var/lib/kazami-agent',
    '    environment:',
    `      KAZAMI_HUB: ${HUB.value.url}`,
    `      KAZAMI_TOKEN: ${token.value}`,
    ...(HUB.value.pin ? [`      KAZAMI_HUB_PIN: ${HUB.value.pin}`] : []),
    `      KAZAMI_HOSTNAME: ${nameValue.value}`,
    ...(tags.value.length ? [`      KAZAMI_TAGS: ${tagsEnv.value}`] : []),
    ...(smart.value ? ['      KAZAMI_SMART: "true"'] : []),
    ...(actions.value ? ['      KAZAMI_ACTIONS: "true"'] : []),
    ...(foldersEnv.value ? [`      KAZAMI_LOGS_ALLOW: ${foldersEnv.value}`] : []),
    ...watchVars.value.map(([k, v]) => `      ${k}: ${composeValue(v)}`),
    '',
    'volumes:',
    '  kazami-agent:',
  ].join('\n'),
)

const endpoint = computed(() => (protocol.value === 'grpc' ? HUB.value.otlpGrpc : HUB.value.otlpHttp))
const resourceAttrs = computed(() =>
  // in OTEL_RESOURCE_ATTRIBUTES a comma separates attributes, so tags are separated by semicolons
  [`service.name=${nameValue.value}`, ...(tags.value.length ? [`kazami.tags=${tags.value.join(';')}`] : [])].join(','),
)

const otlpFields = computed(() => [
  { key: 'Endpoint', value: endpoint.value },
  { key: t('hosts.wizard.protocol'), value: protocol.value === 'grpc' ? 'grpc' : 'http/protobuf' },
  { key: t('hosts.wizard.header'), value: `Authorization: Bearer ${token.value}` },
  { key: t('hosts.wizard.attributes'), value: resourceAttrs.value },
])

// The hub signed its certificate itself: programs need its file, the fingerprint is enough for the agent
const ownCert = computed(() => !!HUB.value.pin && protocol.value !== 'grpc')

const otlpEnv = computed(() =>
  [
    `OTEL_EXPORTER_OTLP_ENDPOINT=${protocol.value === 'grpc' ? `${api.grpcTls ? 'https' : 'http'}://${HUB.value.otlpGrpc}` : HUB.value.otlpHttp}`,
    `OTEL_EXPORTER_OTLP_PROTOCOL=${protocol.value === 'grpc' ? 'grpc' : 'http/protobuf'}`,
    `OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20${token.value}`,
    `OTEL_RESOURCE_ATTRIBUTES=${resourceAttrs.value}`,
    ...(ownCert.value ? ['OTEL_EXPORTER_OTLP_CERTIFICATE=/etc/kazami/hub.crt'] : []),
  ].join('\n'),
)

const collectorYaml = computed(() =>
  [
    t('hosts.wizard.collectorComment'),
    'exporters:',
    `  ${protocol.value === 'grpc' ? 'otlp' : 'otlphttp'}/kazami:`,
    `    endpoint: ${endpoint.value}`,
    ...(protocol.value === 'grpc' && !api.grpcTls ? ['    tls:', '      insecure: true'] : []),
    ...(ownCert.value ? ['    tls:', '      ca_file: /etc/kazami/hub.crt'] : []),
    '    headers:',
    `      Authorization: Bearer ${token.value}`,
    '',
    'service:',
    '  pipelines:',
    '    metrics:',
    `      exporters: [${protocol.value === 'grpc' ? 'otlp' : 'otlphttp'}/kazami]`,
  ].join('\n'),
)

const projectOptions = computed(() => [
  ...api.projects(isOtlp.value).map((p) => ({ value: p.id, label: p.name })),
  ...(api.everywhere(isOtlp.value) ? [{ value: null, label: t('hosts.wizard.noProject') }] : []),
])
// Until the person has chosen, the page's project or the first in the list
const project = computed({
  get() {
    const find = (id) => projectOptions.value.find((o) => o.value === id)
    return (find(picked.value) ?? find(props.project ?? undefined) ?? projectOptions.value[0])?.value
  },
  set: (id) => (picked.value = id),
})
const protocolOptions = computed(() => [
  ...(HUB.value.otlpGrpc ? [{ value: 'grpc', label: api.grpcTls ? 'gRPC · 4317' : `gRPC · ${HUB.value.otlpGrpc.split(':').pop()}` }] : []),
  { value: 'http', label: api.grpcTls ? 'HTTP · 4318' : 'HTTP' },
])
const otlpViewOptions = [
  { value: 'env', label: t('hosts.wizard.sdkEnv') },
  { value: 'collector', label: 'Collector' },
]

const nextLabel = computed(() => (step.value === 2 ? t('hosts.wizard.ranCommand') : t('common.next')))
const projectLabel = computed(() => projectOptions.value.find((p) => p.value === project.value)?.label)
const methodTitle = computed(() => METHODS.find((m) => m.id === method.value).title)
</script>

<template>
  <UiModal v-model:open="open" :label="t('hosts.wizard.label')" :width="760" :max-height="760">
    <div class="wizard">
      <header class="wizard__head">
        <div>
          <h2>{{ isOtlp ? t('hosts.wizard.newSource') : t('hosts.wizard.newHost') }}</h2>
          <p>{{ t('hosts.wizard.stepOf', { n: step + 1, total: STEPS.length }) }}</p>
        </div>
        <UiButton variant="quiet" size="sm" icon-only :aria-label="t('common.close')" @click="open = false">
          <X />
        </UiButton>
      </header>

      <UiStepper :steps="STEPS" :current="check === 'ok' ? STEPS.length : step" class="wizard__stepper" />

      <div class="wizard__body">
        <UiAutoHeight>
          <Transition :name="dir > 0 ? 'wiz-fwd' : 'wiz-back'" mode="out-in">
            <!-- 1. Method -->
            <section v-if="step === 0" key="0" class="wizard__step">
              <h3>{{ t('hosts.wizard.howConnect') }}</h3>
              <div class="methods" role="radiogroup" :aria-label="t('hosts.wizard.methodAria')">
                <button
                  v-for="m in METHODS"
                  :key="m.id"
                  type="button"
                  role="radio"
                  class="method"
                  :class="{ 'is-active': method === m.id }"
                  :aria-checked="method === m.id"
                  @click="method = m.id"
                  @dblclick="next"
                >
                  <span class="method__icon"><component :is="m.icon" :size="18" /></span>
                  <span class="method__title">{{ m.title }}</span>
                  <span class="method__text">{{ m.text }}</span>
                  <span class="method__check"><Check :size="12" :stroke-width="3" /></span>
                </button>
              </div>
            </section>

            <!-- 2. Parameters -->
            <section v-else-if="step === 1" key="1" class="wizard__step">
              <h3>{{ isOtlp ? t('hosts.wizard.describeSource') : t('hosts.wizard.describeHost') }}</h3>
              <label class="field">
                <span class="field__label">{{ isOtlp ? t('hosts.wizard.serviceName') : t('hosts.wizard.hostName') }}</span>
                <span class="field__box" :class="{ 'is-error': nameError }">
                  <input
                    v-model="name"
                    class="field__input"
                    :placeholder="isOtlp ? 'payments-api' : 'web-03'"
                    autocomplete="off"
                    spellcheck="false"
                    @keydown.enter="next"
                  />
                </span>
                <span class="field__hint" :class="{ 'is-error': nameError }">
                  {{ nameError || (isOtlp ? t('hosts.wizard.hintSource') : t('hosts.wizard.hintHost')) }}
                </span>
              </label>

              <div class="field">
                <span class="field__label">{{ t('hosts.wizard.project') }}</span>
                <UiSegmented v-model="project" :options="projectOptions" :label="t('hosts.wizard.project')" />
                <span v-if="project === null" class="field__hint">{{ t('hosts.wizard.noProjectHint') }}</span>
              </div>

              <div v-if="isOtlp" class="field">
                <span class="field__label">{{ t('hosts.wizard.protocol') }}</span>
                <UiSegmented v-model="protocol" :options="protocolOptions" :label="t('hosts.wizard.protocolAria')" />
              </div>

              <label v-if="!isOtlp || api.sourceTags" class="field">
                <span class="field__label">{{ t('hosts.wizard.tags') }} <em>{{ t('hosts.wizard.optional') }}</em></span>
                <span class="field__box">
                  <input
                    v-model="tagsText"
                    class="field__input"
                    placeholder="nginx, eu-central, team:payments"
                    autocomplete="off"
                    spellcheck="false"
                  />
                </span>
                <TransitionGroup v-if="tags.length" tag="span" name="tag-pop" class="field__tags">
                  <UiTag v-for="tg in tags" :key="tg" :tag="tg" />
                </TransitionGroup>
              </label>
              <div v-if="!isOtlp" class="field">
                <span class="field__label">{{ t('hosts.wizard.hardware') }} <em>{{ t('hosts.wizard.optional') }}</em></span>
                <div class="hardware">
                  <UiSwitch v-model="smart">{{ t('hosts.wizard.smart') }}</UiSwitch>
                  <span v-if="smart" class="field__hint">{{ t('hosts.wizard.smartHint') }}</span>
                  <UiSwitch v-model="nvidia">{{ t('hosts.wizard.nvidia') }}</UiSwitch>
                  <span v-if="nvidia" class="field__hint">{{ t('hosts.wizard.nvidiaHint') }}</span>
                </div>
              </div>
              <div v-if="!isOtlp" class="field">
                <span class="field__label">{{ t('hosts.wizard.containers') }} <em>{{ t('hosts.wizard.optional') }}</em></span>
                <div class="hardware">
                  <UiSwitch v-model="actions">{{ t('hosts.wizard.actions') }}</UiSwitch>
                  <span v-if="actions" class="field__hint">{{ t('hosts.wizard.actionsHint') }}</span>
                </div>
              </div>
              <label v-if="!isOtlp" class="field">
                <span class="field__label">{{ t('hosts.wizard.folders') }} <em>{{ t('hosts.wizard.optional') }}</em></span>
                <span class="field__box">
                  <input v-model="foldersText" class="field__input" placeholder="/srv/shop/logs, /opt/app/logs" autocomplete="off" spellcheck="false" />
                </span>
                <span class="field__hint" :class="{ 'is-error': foldersError }">{{ foldersError || t('hosts.wizard.foldersHint') }}</span>
              </label>
              <div v-if="!isOtlp" class="field">
                <span class="field__label">{{ t('hosts.wizard.watch') }} <em>{{ t('hosts.wizard.optional') }}</em></span>
                <div class="hardware">
                  <UiSwitch v-model="watching">{{ t('hosts.wizard.watchOn') }}</UiSwitch>
                  <span class="field__hint">{{ t('hosts.wizard.watchHint') }}</span>
                </div>
                <div v-if="watching" class="watch">
                  <div v-if="watchChannels.length" class="watch__list" role="group" :aria-label="t('hosts.wizard.watchChannels')">
                    <button
                      v-for="c in watchChannels"
                      :key="c.id"
                      type="button"
                      role="checkbox"
                      class="watch__item"
                      :class="{ 'is-on': watchPicked.includes(c.id) }"
                      :aria-checked="watchPicked.includes(c.id)"
                      @click="pickChannel(c.id)"
                    >
                      <span class="watch__box"><Check :size="11" :stroke-width="3" /></span>
                      <component :is="c.look.icon" :size="15" :style="{ color: c.look.color }" />
                      <b>{{ c.name }}</b>
                      <small>{{ c.look.label }}</small>
                    </button>
                    <button type="button" role="checkbox" class="watch__item" :class="{ 'is-on': watchOwn }" :aria-checked="watchOwn" @click="watchOwn = !watchOwn">
                      <span class="watch__box"><Check :size="11" :stroke-width="3" /></span>
                      <b>{{ t('hosts.wizard.watchOwn') }}</b>
                    </button>
                  </div>
                  <template v-if="ownOn">
                    <UiSegmented v-model="own.type" :options="OWN_TYPES" size="sm" :label="t('hosts.wizard.watchOwn')" />
                    <template v-if="own.type === 'telegram'">
                      <label class="field">
                        <span class="field__label">{{ t('notifications.field.botToken') }}</span>
                        <span class="field__box" :class="{ 'is-error': ownErrors.token }">
                          <input v-model="own.token" class="field__input" placeholder="123456:ABC-DEF…" autocomplete="off" spellcheck="false" />
                        </span>
                        <span v-if="ownErrors.token" class="field__hint is-error">{{ t('hosts.wizard.watchBadToken') }}</span>
                      </label>
                      <label class="field">
                        <span class="field__label">{{ t('notifications.field.chat') }}</span>
                        <span class="field__box" :class="{ 'is-error': ownErrors.chat }">
                          <input v-model="own.chat" class="field__input" placeholder="-1001234567890" autocomplete="off" spellcheck="false" />
                        </span>
                        <span v-if="ownErrors.chat" class="field__hint is-error">{{ t('hosts.wizard.watchBadChat') }}</span>
                      </label>
                    </template>
                    <label v-else class="field">
                      <span class="field__label">URL</span>
                      <span class="field__box" :class="{ 'is-error': ownErrors.url }">
                        <input v-model="own.url" class="field__input" placeholder="https://example.com/alerts" autocomplete="off" spellcheck="false" />
                      </span>
                      <span v-if="ownErrors.url" class="field__hint is-error">{{ t('hosts.wizard.watchBadUrl') }}</span>
                    </label>
                  </template>
                  <div class="field">
                    <span class="field__label">{{ t('hosts.wizard.watchAfter') }}</span>
                    <UiSegmented v-model="watchAfter" :options="AFTER" size="sm" :label="t('hosts.wizard.watchAfter')" />
                  </div>
                  <span class="field__hint">{{ t('hosts.wizard.watchSecret') }}</span>
                </div>
              </div>
              <p v-if="issuing.error.value" class="field__hint is-error" role="alert">{{ issuing.error.value }}</p>
            </section>

            <!-- 3. Installation -->
            <section v-else-if="step === 2" key="2" class="wizard__step">
              <h3>{{ isOtlp ? t('hosts.wizard.setupSource') : t('hosts.wizard.runAgent') }}</h3>

              <template v-if="method === 'run'">
                <i18n-t keypath="hosts.wizard.runLead" tag="p" class="wizard__lead">
                  <template #host><b>{{ nameValue }}</b></template>
                </i18n-t>
                <UiCodeBlock :code="runCmd" lang="shell" title="bash" one-line />
              </template>

              <template v-else-if="method === 'compose'">
                <i18n-t keypath="hosts.wizard.composeLead" tag="p" class="wizard__lead">
                  <template #file><code>docker-compose.yml</code></template>
                  <template #cmd><code>docker compose up -d</code></template>
                </i18n-t>
                <UiCodeBlock :code="composeYaml" lang="yaml" title="docker-compose.yml" />
              </template>

              <template v-else>
                <p class="wizard__lead">{{ t('hosts.wizard.otlpLead') }}</p>
                <dl class="otlp">
                  <div v-for="f in otlpFields" :key="f.key" class="otlp__row">
                    <dt>{{ f.key }}</dt>
                    <dd class="tnum">{{ f.value }}</dd>
                    <UiCopyButton :text="f.value" compact class="otlp__copy" :label="t('hosts.copyField', { name: f.key })" />
                  </div>
                </dl>
                <UiSegmented v-model="otlpView" :options="otlpViewOptions" size="sm" :label="t('hosts.wizard.format')" />
                <UiCodeBlock
                  v-if="otlpView === 'env'"
                  :code="otlpEnv"
                  lang="env"
                  title=".env"
                />
                <UiCodeBlock v-else :code="collectorYaml" lang="yaml" title="otel-collector.yaml" />
                <i18n-t v-if="ownCert" keypath="hosts.wizard.ownCert" tag="p" class="wizard__lead">
                  <template #file><code>hub.crt</code></template>
                  <template #path><code>/var/lib/kazami/certs/hub.crt</code></template>
                </i18n-t>
              </template>

              <template v-if="watchOn">
                <p class="wizard__lead wizard__lead--watch">{{ t('hosts.wizard.watchTest') }}</p>
                <UiCodeBlock code="docker exec kazami-agent kazami-agent watch-test" lang="shell" title="bash" />
              </template>

              <p class="wizard__note">
                <Radio :size="14" />
                <span v-if="project === null">{{ t('hosts.wizard.tokenNoteNoProject') }}</span>
                <i18n-t v-else keypath="hosts.wizard.tokenNote" tag="span">
                  <template #project><b>{{ projectLabel }}</b></template>
                </i18n-t>
              </p>
            </section>

            <!-- 4. Check -->
            <section v-else key="3" class="wizard__step wizard__step--check">
              <Transition name="check" mode="out-in">
                <div v-if="check !== 'ok'" key="wait" class="check">
                  <span class="check__pulse" aria-hidden="true"><Radio :size="22" /></span>
                  <h3>{{ check === 'seen' ? t('hosts.wizard.seen', { name: seenName }) : t('hosts.wizard.waiting') }}</h3>
                  <p v-if="check === 'seen'">{{ t('hosts.wizard.seenSub') }}</p>
                  <i18n-t v-else keypath="hosts.wizard.waitingSub" tag="p">
                    <template #method>{{ methodTitle }}</template>
                    <template #name><b>{{ nameValue }}</b></template>
                  </i18n-t>
                  <i18n-t v-if="slow && !isOtlp" keypath="hosts.wizard.slow" tag="p" class="check__slow">
                    <template #cmd><code>docker logs kazami-agent</code></template>
                  </i18n-t>
                </div>
                <div v-else key="ok" class="check is-ok">
                  <span class="check__done" aria-hidden="true"><Check :size="24" :stroke-width="2.5" /></span>
                  <h3>{{ t('hosts.wizard.connected', { name: seenName || nameValue }) }}</h3>
                  <p>{{ isOtlp ? t('hosts.wizard.connectedOtlp') : t('hosts.wizard.connectedHost') }}</p>
                </div>
              </Transition>
            </section>
          </Transition>
        </UiAutoHeight>
      </div>

      <footer class="wizard__foot">
        <UiButton v-if="step > 0 && step < 3" variant="quiet" @click="go(step - 1)">
          <ArrowLeft />
          {{ t('common.back') }}
        </UiButton>
        <UiButton v-else-if="step === 3 && check !== 'ok'" variant="quiet" @click="go(2)">
          <ArrowLeft />
          {{ t('hosts.wizard.toCommand') }}
        </UiButton>
        <span class="wizard__spacer" />
        <template v-if="step < 3">
          <UiButton variant="primary" :disabled="!canNext" @click="next">
            {{ nextLabel }}
            <ArrowRight />
          </UiButton>
        </template>
        <template v-else>
          <UiButton v-if="check === 'ok'" variant="ghost" @click="reset">{{ t('hosts.wizard.addMore') }}</UiButton>
          <UiButton variant="primary" :disabled="check !== 'ok'" @click="open = false">{{ t('common.done') }}</UiButton>
        </template>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.wizard {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

/* Appearance: the header, steps and content slide in one after another */
.wizard > * {
  animation: wiz-in 0.42s var(--ease-out) both;
}

.wizard > :nth-child(2) {
  animation-delay: 0.05s;
}

.wizard > :nth-child(3) {
  animation-delay: 0.1s;
}

.wizard > :nth-child(4) {
  animation-delay: 0.14s;
}

@keyframes wiz-in {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
}

.wizard__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 22px 22px 0 28px;
}

.wizard__head h2 {
  font-family: Georgia, ui-serif, serif;
  font-size: 24px;
  font-weight: 400;
  letter-spacing: -0.3px;
}

.wizard__head p {
  margin-top: 2px;
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

.wizard__stepper {
  margin: 22px 28px 4px;
}

.wizard__body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.wizard__step {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 22px 28px 26px;
}

.wizard__step h3 {
  font-size: 16px;
  font-weight: 500;
}

.wizard__lead {
  margin-top: -8px;
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.wizard__lead--watch {
  margin-top: 0;
}

.wizard__lead code {
  padding: 1px 5px;
  border-radius: 5px;
  font-size: 12.5px;
  background: rgb(var(--tone) / 0.05);
}

.wizard__lead b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.wizard__note {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.wizard__note svg {
  flex: none;
  margin-top: 2px;
}

.wizard__note b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.wizard__foot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 14px 22px 18px;
  border-top: 1px solid var(--line);
}

.wizard__spacer {
  flex: 1;
}

/* Transition between steps: forward from right to left, back the other way */
.wiz-fwd-enter-active,
.wiz-fwd-leave-active,
.wiz-back-enter-active,
.wiz-back-leave-active {
  transition: opacity 0.2s ease, transform 0.28s var(--ease-out);
}

.wiz-fwd-leave-active,
.wiz-back-leave-active {
  transition-duration: 0.14s;
}

.wiz-fwd-enter-from,
.wiz-back-leave-to {
  opacity: 0;
  transform: translateX(28px);
}

.wiz-fwd-leave-to,
.wiz-back-enter-from {
  opacity: 0;
  transform: translateX(-28px);
}

/* ─── Methods ─── */
.methods {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 10px;
}

.method {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 16px;
  border-radius: 16px;
  text-align: left;
  background: var(--surface-card-mist);
  box-shadow: inset 0 0 0 1px transparent;
  transition: background 0.2s, box-shadow 0.2s, transform 0.2s var(--ease-out);
}

.method:hover {
  background: var(--line-soft);
}

.method:active {
  transform: scale(0.985);
}

.method.is-active {
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black), var(--shadow-subtle);
}

.method__icon {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  margin-bottom: 6px;
  border-radius: 10px;
  color: var(--color-ink-black);
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle);
}

.method__title {
  font-size: 14px;
  font-weight: 500;
}

.method__text {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.method__check {
  position: absolute;
  top: 12px;
  right: 12px;
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border-radius: 50%;
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  opacity: 0;
  transform: scale(0.4);
  transition: opacity 0.15s, transform 0.25s var(--ease-out);
}

.method.is-active .method__check {
  opacity: 1;
  transform: none;
}

/* ─── Fields ─── */
.field {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.field > .ui-seg,
.wizard__step > .ui-seg {
  align-self: flex-start;
  max-width: 100%;
}

.field__label {
  font-size: 13px;
  font-weight: 500;
}

.field__label em {
  margin-left: 4px;
  font-style: normal;
  font-weight: 400;
  color: var(--color-ash-gray);
}

.field__box {
  display: flex;
  align-items: center;
  height: 42px;
  padding: 0 12px;
  border-radius: 12px;
  border: 1px solid var(--border-hairline, var(--line));
  transition: border-color 0.15s, box-shadow 0.15s;
}

.field__box:focus-within {
  border-color: var(--color-ink-black);
}

.field__box.is-error {
  border-color: var(--status-crit);
}

.field__input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: transparent;
  font-size: 14px;
}

.hardware {
  display: grid;
  gap: 10px;
  justify-items: start;
}

.watch {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin-top: 10px;
  padding: 14px;
  border-radius: 12px;
  background: var(--surface-card-mist);
}

.watch__list {
  display: grid;
  gap: 2px;
}

.watch__item {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 34px;
  padding: 4px 8px;
  border-radius: 8px;
  font-size: 13.5px;
  text-align: left;
}

.watch__item:hover {
  background: var(--hover-bg);
}

.watch__item b {
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.watch__item small {
  flex: none;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.watch__box {
  display: grid;
  flex: none;
  place-items: center;
  width: 17px;
  height: 17px;
  border: 1px solid var(--color-ash-gray);
  border-radius: 5px;
  color: transparent;
}

.watch__item.is-on .watch__box {
  border-color: var(--color-ink-black);
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

.field__hint {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.field__hint.is-error {
  color: var(--status-crit);
}

.field__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.tag-pop-enter-active {
  transition: opacity 0.15s, transform 0.25s var(--ease-out);
}

.tag-pop-enter-from {
  opacity: 0;
  transform: scale(0.8);
}

/* ─── OTLP ─── */
.otlp {
  overflow: hidden;
  border-radius: 14px;
  background: var(--surface-card-mist);
}

.otlp__row {
  display: grid;
  grid-template-columns: 96px 1fr auto;
  align-items: center;
  gap: 12px;
  padding: 8px 8px 8px 16px;
}

.otlp__row + .otlp__row {
  border-top: 1px solid var(--line);
}

.otlp__row dt {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.otlp__row dd {
  min-width: 0;
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 12.5px;
  overflow-wrap: anywhere;
}

.otlp__copy {
  color: var(--color-slate-gray);
  background: transparent;
  box-shadow: none;
}

.otlp__copy:hover {
  color: var(--color-ink-black);
  background: rgb(var(--tone) / 0.05);
}

.otlp__copy.is-done {
  color: var(--status-ok);
}

/* ─── Check ─── */
.wizard__step--check {
  align-items: center;
  padding-block: 40px 44px;
}

.check {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  max-width: 420px;
  text-align: center;
}

.check p {
  font-size: 13.5px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.check b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.check__slow {
  padding: 10px 14px;
  margin-top: 6px;
  border-radius: 12px;
  background: var(--surface-card-mist);
}

.check__pulse,
.check__done {
  position: relative;
  display: grid;
  place-items: center;
  width: 60px;
  height: 60px;
  margin-bottom: 10px;
  border-radius: 50%;
}

.check__pulse {
  color: var(--blue-ink, var(--series-1));
  background: var(--blue-bg, #e9f1fc);
}

.check__pulse::before,
.check__pulse::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: 50%;
  border: 1.5px solid currentColor;
  animation: pulse-ring 1.8s var(--ease-out) infinite;
}

.check__pulse::after {
  animation-delay: 0.9s;
}

@keyframes pulse-ring {
  from {
    opacity: 0.5;
    transform: scale(1);
  }
  to {
    opacity: 0;
    transform: scale(1.7);
  }
}

.check__done {
  color: var(--color-paper-white);
  background: var(--status-ok);
  animation: pop 0.45s var(--ease-out);
}

@keyframes pop {
  from {
    transform: scale(0.4);
  }
  60% {
    transform: scale(1.08);
  }
}

.check-enter-active,
.check-leave-active {
  transition: opacity 0.2s, transform 0.3s var(--ease-out);
}

.check-enter-from,
.check-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

@media (max-width: 639.98px) {
  .methods {
    grid-template-columns: 1fr;
  }

  .method {
    display: grid;
    grid-template-columns: auto 1fr;
    column-gap: 12px;
    padding: 14px;
  }

  .method__icon {
    grid-row: span 2;
    margin: 0;
  }

  .wizard__head,
  .wizard__step {
    padding-inline: 18px;
  }

  .wizard__stepper {
    margin-inline: 12px;
  }

  .otlp__row {
    grid-template-columns: 1fr auto;
  }

  .otlp__row dt {
    grid-column: 1 / -1;
    margin-bottom: -6px;
  }
}
</style>
