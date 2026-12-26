<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { Plus, X } from 'lucide-vue-next'
import { useLogPatterns } from '@backend/logPatterns'
import UiButton from '@/components/ui/UiButton.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction } from '@/composables/useAction'
import { allowed, fileState, folderOf, logName, logType, suggestions } from '@/lib/hostLogs'
import { t } from '@/i18n'

// Which logs to collect from the host: containers, the system journal and files
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  host: { type: String, required: true },
  logs: { type: Object, required: true }, // logSettings from @backend/hostPage
})
const MAX = 20
const SHORT = 5

const { list: patterns, canEdit, save: savePattern } = useLogPatterns()
const { busy, error, fields, run, clear } = useAction()

const form = ref({ containers: true, system: true })
const rows = ref([])
const all = ref(false)
const box = ref(null)
let last = 0
// We fill in the name ourselves until it is edited by hand
const rowOf = ({ path, name }) => ({ id: ++last, path, name: name ?? logName(path), own: name != null, parse: true })

watch(open, (v) => {
  if (!v) return
  clear()
  all.value = false
  form.value = { containers: props.logs.containers, system: props.logs.system }
  rows.value = props.logs.files.map(rowOf)
})

const access = computed(() => props.logs.access)
const readable = computed(() => access.value.state === 'on')
const offers = computed(() => (rows.value.length < MAX ? suggestions(access.value.found, rows.value) : []))
const shown = computed(() => (all.value ? offers.value : offers.value.slice(0, SHORT)))

async function add(path = '') {
  rows.value.push(rowOf({ path }))
  clear()
  await nextTick()
  if (!path) [...box.value.querySelectorAll('.hl__path')].at(-1)?.focus()
}
function drop(i) {
  rows.value.splice(i, 1)
  clear()
}
function onPath(r) {
  if (!r.own) r.name = logName(r.path)
}

/** Ready patterns of the program that this source does not have yet */
function missing(r) {
  const project = props.logs.project ?? ''
  const type = canEdit(props.logs.project) && logType(r.path)
  if (!type || !r.name.trim()) return null
  const have = patterns.value.filter((p) => p.type === 'file' && p.name === r.name.trim() && (p.project ?? '') === project).map((p) => p.pattern)
  const list = type.logs.patterns.map((p) => p.pattern).filter((p) => !have.includes(p))
  return list.length ? { label: type.label, list } : null
}
const saved = (r) => props.logs.files.some((f) => f.path === r.path.trim())
const closed = (r) => readable.value && r.path.trim().startsWith('/') && !allowed(r.path, access.value.folders)
const allowLine = (r) => `KAZAMI_LOGS_ALLOW=${[...access.value.folders.filter((f) => f !== '/var/log'), folderOf(r.path)].join(',')}`

async function submit() {
  rows.value = rows.value.filter((r) => r.path.trim() || (r.own && r.name.trim()))
  const done = await run(async () => {
    const files = rows.value.map((r) => ({ path: r.path.trim(), name: r.name.trim() }))
    await props.logs.save({ ...form.value, files })
    for (const r of rows.value) {
      for (const pattern of (r.parse && missing(r)?.list) || []) await savePattern({ project: props.logs.project, type: 'file', name: r.name.trim(), pattern })
    }
  })
  if (done) open.value = false
}
const general = computed(() => error.value && !Object.keys(fields.value).some((k) => /^files\.\d+\./.test(k)))
</script>

<template>
  <UiModal v-model:open="open" :width="680" :max-height="780" :label="t('hosts.logs.modal', { host })">
    <form class="hl" @submit.prevent="submit">
      <header class="hl__head">
        <div>
          <h2>{{ t('hosts.logs.modal', { host }) }}</h2>
          <p>{{ t('hosts.logs.subtitle') }}</p>
        </div>
        <button type="button" class="hl__icon" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div ref="box" class="hl__body">
        <section class="hl__main">
          <div>
            <UiSwitch v-model="form.containers">{{ t('hosts.logs.containers') }}</UiSwitch>
            <p>{{ t('hosts.logs.containersHint') }}</p>
          </div>
          <div>
            <UiSwitch v-model="form.system">{{ t('hosts.logs.system') }}</UiSwitch>
            <p>{{ t('hosts.logs.systemHint') }}</p>
          </div>
        </section>

        <section class="hl__files">
          <header>
            <h3>{{ t('hosts.logs.files') }}</h3>
            <p v-if="access.state === ''" class="hl__warn">{{ t(logs.online ? 'hosts.logs.oldAgent' : 'hosts.logs.oldSilent') }}</p>
            <p v-else-if="access.state === 'off'" class="hl__warn">{{ t('hosts.logs.forbidden') }}</p>
            <p v-else>{{ t('hosts.logs.filesHint') }}</p>
          </header>

          <ul v-if="rows.length" class="hl__rows">
            <li v-for="(r, i) in rows" :key="r.id">
              <div class="hl__row">
                <input v-model="r.path" class="k-input is-mono hl__path" :class="{ 'is-bad': fields[`files.${i}.path`] }" maxlength="300" spellcheck="false" autocomplete="off" :placeholder="'/var/log/nginx/*.log'" :aria-label="t('hosts.logs.path')" @input="onPath(r)" />
                <input v-model="r.name" class="k-input" :class="{ 'is-bad': fields[`files.${i}.name`] }" maxlength="100" spellcheck="false" autocomplete="off" :placeholder="t('hosts.logs.name')" :aria-label="t('hosts.logs.nameOf')" @input="r.own = true" />
                <button type="button" class="hl__icon" :aria-label="t('hosts.logs.drop', { path: r.path })" :title="t('hosts.logs.dropShort')" @click="drop(i)"><X :size="15" /></button>
              </div>
              <p v-if="fields[`files.${i}.path`] || fields[`files.${i}.name`]" class="hl__err" role="alert">{{ fields[`files.${i}.path`] || fields[`files.${i}.name`] }}</p>
              <div v-else-if="closed(r)" class="hl__closed">
                <span>{{ t('hosts.logs.closed') }}</span>
                <span class="hl__env"><code>{{ allowLine(r) }}</code><UiCopyButton :text="allowLine(r)" compact :label="t('hosts.copyField', { name: 'KAZAMI_LOGS_ALLOW' })" /></span>
              </div>
              <p v-else-if="saved(r)" class="hl__state"><UiStatusDot :status="fileState(r, logs).dot" />{{ fileState(r, logs).text }}</p>
              <UiSwitch v-if="missing(r)" v-model="r.parse">{{ t('hosts.logs.parse', { type: missing(r).label }) }}</UiSwitch>
            </li>
          </ul>

          <UiButton v-if="rows.length < MAX" size="sm" class="hl__add" @click="add()"><Plus />{{ t('hosts.logs.add') }}</UiButton>
          <p v-else>{{ t('hosts.logs.max', { n: MAX }) }}</p>

          <div v-if="offers.length" class="hl__found">
            <h4>{{ t('hosts.logs.found') }}</h4>
            <ul>
              <li v-for="o in shown" :key="o.path">
                <button type="button" @click="add(o.path)">
                  <Plus :size="14" /><code>{{ o.path }}</code><small v-if="o.n > 1">{{ t('hosts.logs.filesN', o.n) }}</small>
                </button>
              </li>
            </ul>
            <button v-if="offers.length > shown.length" type="button" class="hl__more" @click="all = true">{{ t('charts.timeline.more', { n: offers.length - shown.length }) }}</button>
          </div>
        </section>
        <p v-if="general" class="hl__err" role="alert">{{ error }}</p>
      </div>

      <footer class="hl__foot">
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" type="submit" :disabled="busy">{{ t('common.save') }}</UiButton>
      </footer>
    </form>
  </UiModal>
</template>

<style scoped>
.hl {
  display: flex;
  flex-direction: column;
  min-height: 0;
  max-height: inherit;
}

.hl__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.hl__head h2 {
  font-size: 17px;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.hl p {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.hl__head p {
  margin-top: 4px;
}

.hl__icon {
  display: grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.hl__icon:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.hl__body {
  display: flex;
  flex-direction: column;
  gap: 22px;
  overflow-y: auto;
  padding: 20px 24px;
}

.hl__main {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 16px 28px;
}

.hl__main p {
  margin-top: 5px;
}

.hl__files {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.hl h3 {
  margin-bottom: 4px;
  font-size: 14px;
  font-weight: 500;
}

.hl h4 {
  margin-bottom: 4px;
  font-size: 12.5px;
  font-weight: 400;
  color: var(--color-slate-gray);
}

.hl ul {
  padding: 0;
  margin: 0;
  list-style: none;
}

.hl__rows {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.hl__rows li {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 7px;
}

.hl__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 170px 32px;
  gap: 8px;
  align-items: center;
  width: 100%;
}

.k-input.is-bad {
  box-shadow: inset 0 0 0 1.5px var(--status-crit);
}

.hl .hl__state {
  display: flex;
  align-items: center;
  gap: 8px;
}

.hl .hl__err {
  color: var(--status-crit);
}

.hl .hl__warn {
  padding: 10px 14px;
  margin-top: 8px;
  border-radius: 12px;
  color: var(--warn-text);
  background: color-mix(in srgb, var(--status-warn) 11%, transparent);
}

.hl__closed {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  padding: 10px 14px;
  border-radius: 12px;
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--warn-text);
  background: color-mix(in srgb, var(--status-warn) 11%, transparent);
}

.hl__env {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.hl code {
  min-width: 0;
  font-size: 12px;
  overflow-wrap: anywhere;
}

.hl__add {
  align-self: flex-start;
}

.hl__found li button {
  display: flex;
  align-items: center;
  gap: 8px;
  width: calc(100% + 20px);
  min-height: 32px;
  padding: 4px 10px;
  margin: 0 -10px;
  border-radius: 8px;
  text-align: left;
  color: var(--color-slate-gray);
}

.hl__found li button:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.hl__found code {
  color: var(--color-ink-black);
}

.hl__found svg {
  flex: none;
}

.hl__found small {
  flex: none;
  font-size: 12px;
}

.hl__more {
  margin-top: 6px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.hl__more:hover {
  color: var(--color-ink-black);
}

.hl__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 24px 18px;
  border-top: 1px solid var(--border-hairline);
}

@media (max-width: 639.98px) {
  .hl__head,
  .hl__body,
  .hl__foot {
    padding-inline: 16px;
  }

  .hl__row {
    grid-template-columns: minmax(0, 1fr) 32px;
  }

  .hl__path {
    grid-column: 1 / -1;
  }
}
</style>
