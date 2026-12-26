<script setup>
import { computed, ref, watch } from 'vue'
import { Pencil, Trash2, X } from 'lucide-vue-next'
import { useLogPatterns } from '@backend/logPatterns'
import UiButton from '@/components/ui/UiButton.vue'
import UiModal from '@/components/ui/UiModal.vue'
import { useAction } from '@/composables/useAction'
import { nameLabel } from '@/lib/logFields'
import { PART_NAME, TAKEN, partsOf, patternFrom, patternProblem } from '@/lib/logPattern'
import { readyPattern } from '@/lib/types'
import { t } from '@/i18n'

// Field pattern: parts of a line are selected with the mouse (or by tapping a word) and named, the pattern text
// is assembled by itself. The line markup is always taken from the pattern text, so it can be edited by hand too.
const open = defineModel('open', { type: Boolean, default: false })
const props = defineProps({
  line: { type: Object, required: true },
  samples: { type: Array, default: () => [] }, // neighboring lines of the same source
  patterns: { type: Array, default: () => [] }, // patterns of this source
})
const emit = defineEmits(['saved'])
const { save, remove } = useLogPatterns()
const action = useAction()

const editing = ref(null) // id of the pattern being edited
const text = ref('')
const pick = ref(null) // selected but not named yet: { from, to, name }
function start(pattern = null) {
  editing.value = pattern?.id ?? null
  text.value = pattern?.pattern ?? ''
  pick.value = null
  action.clear()
}
watch(open, (v) => v && start(), { immediate: true })
watch(text, action.clear)

const msg = computed(() => props.line.msg)
const ready = computed(() => {
  const found = !text.value && readyPattern(msg.value)
  return found && !props.patterns.some((p) => p.pattern === found.pattern) ? found : null
})
const others = computed(() => [...new Set(props.samples.map((l) => l.msg))].filter((m) => m !== msg.value).slice(0, 50))
const marks = computed(() => (text.value ? partsOf(text.value, msg.value) : null) ?? [])

// The line in pieces: plain text, named parts and what is selected now
const segments = computed(() => {
  const out = []
  let at = 0
  const list = [...marks.value.map((m) => ({ ...m, kind: 'mark' })), ...(pick.value ? [{ ...pick.value, kind: 'pick' }] : [])].sort((a, b) => a.from - b.from)
  for (const m of list) {
    if (m.from > at) out.push({ at, text: msg.value.slice(at, m.from) })
    out.push({ ...m, at: m.from, text: msg.value.slice(m.from, m.to) })
    at = m.to
  }
  if (at < msg.value.length) out.push({ at, text: msg.value.slice(at) })
  return out
})

// ——— Selection ———
const box = ref(null)
const nameInput = ref(null)
const EDGE = /[\s"'`[\](){}<>|,;=]/
function offsetOf(node, offset) {
  const el = (node.nodeType === 3 ? node.parentElement : node).closest?.('[data-at]')
  return el && box.value.contains(el) ? Number(el.dataset.at) + (node.nodeType === 3 ? offset : 0) : null
}
function onSelect() {
  const sel = window.getSelection()
  if (!sel.rangeCount || !box.value) return
  const range = sel.getRangeAt(0)
  let from = offsetOf(range.startContainer, range.startOffset)
  let to = offsetOf(range.endContainer, range.endOffset)
  if (from == null || to == null) return
  const line = msg.value
  if (from === to) {
    // Just a click: we take the whole word
    if (from >= line.length || EDGE.test(line[from])) return
    while (from > 0 && !EDGE.test(line[from - 1])) from--
    while (to < line.length && !EDGE.test(line[to])) to++
  }
  while (from < to && /\s/.test(line[from])) from++
  while (to > from && /\s/.test(line[to - 1])) to--
  if (from >= to || marks.value.some((m) => m.from < to && m.to > from)) return
  sel.removeAllRanges()
  pick.value = { from, to, name: guess(line.slice(from, to), line.slice(0, from)) }
  requestAnimationFrame(() => nameInput.value?.select())
}
/** A name by the kind of value: it is usually the one kept */
function guess(value, before) {
  const key = /([\p{L}_][\p{L}\p{N}_.-]*)["']?[=:]\s*["']?$/u.exec(before)?.[1]
  const name =
    key ? key
    : /^\d{1,3}(\.\d{1,3}){3}$/.test(value) || /^[\da-f]*:[\da-f:]+$/i.test(value) ? 'ip'
    : /^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)$/.test(value) ? 'method'
    : value.startsWith('/') ? 'path'
    : /^[1-5]\d\d$/.test(value) ? 'status'
    : /^\d+(\.\d+)?(ns|us|µs|ms|s)$/.test(value) ? 'duration'
    : 'field'
  if (free(name)) return name
  let n = 2
  while (!free(`${name}${n}`)) n++
  return `${name}${n}`
}
const free = (name) => !TAKEN.includes(name.toLowerCase()) && !marks.value.some((m) => m.name === name)
const nameProblem = computed(() => {
  if (!pick.value) return ''
  if (!PART_NAME.test(pick.value.name)) return t('logs.pattern.badName')
  return free(pick.value.name) ? '' : t('logs.pattern.err.name')
})
function add() {
  if (nameProblem.value) return
  text.value = patternFrom(msg.value, [...marks.value, pick.value], others.value)
  pick.value = null
}
const drop = (name) => (text.value = patternFrom(msg.value, marks.value.filter((m) => m.name !== name), others.value))

// ——— What you get ———
const preview = computed(() => {
  if (!text.value) return null
  const list = [msg.value, ...others.value].map((m) => ({ msg: m, parts: partsOf(text.value, m) }))
  const fit = list.filter((l) => l.parts)
  return { fit: fit.length, all: list.length, rows: fit.slice(0, 6), fields: [...new Set(fit.flatMap((l) => l.parts.map((p) => p.name)))] }
})
const problem = computed(() => (text.value && patternProblem(text.value) ? t(`logs.pattern.err.${patternProblem(text.value)}`) : ''))
const noFit = computed(() => !!text.value && !problem.value && !preview.value.fit)

async function submit() {
  const { src } = props.line
  const done = await action.run(() => save({ id: editing.value, project: src.projectId ?? src.project?.id ?? null, type: src.type, name: src.name, pattern: text.value }))
  if (!done) return
  emit('saved')
  open.value = false
}
async function removeOne(p) {
  if (!(await action.run(() => remove(p.id)))) return
  if (editing.value === p.id) start()
  emit('saved')
}
</script>

<template>
  <UiModal v-model:open="open" :width="820" :max-height="780" :label="t('logs.pattern.title')">
    <form class="pat" @submit.prevent="submit">
      <header class="pat__head">
        <div>
          <h2>{{ t('logs.pattern.title') }}</h2>
          <p>{{ t('logs.pattern.source', { name: nameLabel(line.src.name) }) }}</p>
        </div>
        <button type="button" class="pat__icon" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div class="pat__body">
        <ul v-if="patterns.length" class="pat__list">
          <li v-for="p in patterns" :key="p.id" :class="{ 'is-on': editing === p.id }">
            <code>{{ p.pattern }}</code>
            <template v-if="p.canEdit">
              <button type="button" class="pat__icon" :aria-label="t('logs.pattern.edit')" :title="t('logs.pattern.edit')" @click="start(p)"><Pencil :size="14" /></button>
              <button type="button" class="pat__icon" :aria-label="t('logs.pattern.remove')" :title="t('logs.pattern.remove')" @click="removeOne(p)"><Trash2 :size="14" /></button>
            </template>
          </li>
        </ul>

        <div class="k-field">
          <span>{{ t('logs.pattern.select') }}</span>
          <pre ref="box" class="pat__line" @pointerup="onSelect"><template v-for="s in segments" :key="s.at"><button v-if="s.kind === 'mark'" type="button" class="pat__mark" :title="t('logs.pattern.drop')" @pointerup.stop @click="drop(s.name)">{{ s.text }}<small>{{ s.name }}</small></button><mark v-else-if="s.kind === 'pick'">{{ s.text }}</mark><span v-else :data-at="s.at">{{ s.text }}</span></template></pre>
        </div>

        <p v-if="ready && !pick" class="pat__ready">
          {{ t('logs.pattern.ready', { type: ready.label }) }}
          <UiButton size="sm" @click="text = ready.pattern">{{ t('logs.pattern.useReady') }}</UiButton>
        </p>

        <div v-if="pick" class="pat__name">
          <label class="k-field">
            <span>{{ t('logs.pattern.partName') }}</span>
            <input ref="nameInput" v-model.trim="pick.name" class="k-input is-mono" maxlength="100" spellcheck="false" autocomplete="off" @keydown.enter.prevent="add" @keydown.esc.stop="pick = null" />
          </label>
          <UiButton size="sm" variant="primary" :disabled="!!nameProblem" @click="add">{{ t('logs.pattern.add') }}</UiButton>
          <UiButton size="sm" @click="pick = null">{{ t('common.cancel') }}</UiButton>
          <p v-if="nameProblem" class="pat__error">{{ nameProblem }}</p>
        </div>

        <label class="k-field">
          <span>{{ t('logs.pattern.text') }} <small>— {{ t('logs.pattern.textHint') }}</small></span>
          <input v-model="text" class="k-input is-mono" maxlength="1000" spellcheck="false" autocomplete="off" placeholder="&lt;ip&gt; - &quot;&lt;method&gt; &lt;path&gt;&quot; &lt;status&gt;" />
        </label>
        <p v-if="action.fields.value.pattern || action.error.value || problem" class="pat__error" role="alert">{{ action.fields.value.pattern || action.error.value || problem }}</p>
        <p v-else-if="noFit" class="pat__error">{{ t('logs.pattern.noFit') }}</p>

        <div v-if="preview?.fit && !problem" class="pat__preview">
          <p>{{ t('logs.pattern.fits', { n: preview.fit, all: preview.all }) }}</p>
          <div class="pat__scroll">
            <table>
              <thead>
                <tr><th v-for="f in preview.fields" :key="f">{{ f }}</th></tr>
              </thead>
              <tbody>
                <tr v-for="r in preview.rows" :key="r.msg">
                  <td v-for="f in preview.fields" :key="f">{{ r.parts.find((p) => p.name === f)?.value }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <footer class="pat__foot">
        <p>{{ t('logs.pattern.old') }}</p>
        <UiButton @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="primary" type="submit" :disabled="!text || !!problem || !!pick || action.busy.value">{{ t('common.save') }}</UiButton>
      </footer>
    </form>
  </UiModal>
</template>

<style scoped>
.pat {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.pat__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 18px 20px 10px 24px;
}

.pat__head h2 {
  font-size: 17px;
  font-weight: 500;
}

.pat__head p {
  margin-top: 2px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.pat__icon {
  flex: none;
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  color: var(--color-slate-gray);
}

.pat__icon:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.pat__body {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-height: 0;
  padding: 6px 24px 18px;
  overflow-y: auto;
}

.pat__ready {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.pat__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.pat__list li {
  display: flex;
  align-items: center;
  gap: 2px;
  min-height: 34px;
  border-top: 1px solid var(--line-soft);
}

.pat__list li:last-child {
  border-bottom: 1px solid var(--line-soft);
}

.pat__list code {
  flex: 1;
  overflow: hidden;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pat__list .is-on code {
  font-weight: 600;
}

.pat code,
.pat__line,
.pat td {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
}

.pat__line {
  margin: 0;
  padding: 12px 14px;
  border-radius: 10px;
  font-size: 12.5px;
  line-height: 2;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  background: var(--surface-card-mist);
  cursor: text;
  user-select: text;
}

.pat__mark {
  display: inline;
  padding: 2px 5px;
  border-radius: 5px;
  font: inherit;
  text-align: left;
  color: var(--blue-ink);
  background: var(--blue-bg);
  box-shadow: inset 0 0 0 1px var(--blue-line);
}

.pat__mark small {
  margin-left: 6px;
  font-family: var(--font-ui);
  font-size: 11px;
  color: var(--blue-mid);
}

.pat__mark:hover {
  text-decoration: line-through;
}

.pat__line mark {
  padding: 2px 0;
  color: inherit;
  background: var(--mark-bg);
}

.pat__name {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 8px;
}

.pat__name .k-field {
  flex: 0 1 240px;
}

.pat__name .pat__error {
  flex-basis: 100%;
}

.pat__error {
  font-size: 12.5px;
  color: var(--status-crit);
}

.pat__preview p {
  margin-bottom: 6px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.pat__scroll {
  overflow-x: auto;
}

.pat table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.pat th {
  padding: 0 14px 4px 0;
  font-size: 11.5px;
  font-weight: 400;
  text-align: left;
  color: var(--color-ash-gray);
}

.pat td {
  max-width: 260px;
  height: 28px;
  padding: 0 14px 0 0;
  overflow: hidden;
  border-top: 1px solid var(--line-soft);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pat__foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 24px 18px;
}

.pat__foot p {
  flex: 1 1 260px;
  font-size: 12px;
  color: var(--color-slate-gray);
}
</style>
