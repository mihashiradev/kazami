<script setup>
import { computed, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useLabelValues, useWidgetOptions } from '@backend/dashboards'
import { usesVariable } from '@/lib/dashboards/widgets'
import { t } from '@/i18n'

// Dashboard variables are lists above the widgets. The choice lives in the address: ?var-host=db-01.
// An empty default value means the first in the list. Until the list is loaded there are no values (null).
// local: the choice stays here: in the preview there is no need to change the page address.
const props = defineProps({ variables: { type: Array, required: true }, local: { type: Boolean, default: false } })
const vars = defineModel({ type: Object, default: null })
const route = useRoute()
const router = useRouter()
const picked = ref({})
const options = useWidgetOptions(props.variables.map((v) => v.source))

// Label values depend on the variables to the left: change the cluster and the node list is different
const questions = shallowRef([])
const labels = useLabelValues(() => questions.value)
const plan = computed(() => {
  const out = {}
  const lists = {}
  const asked = []
  let ready = true
  for (const [i, v] of props.variables.entries()) {
    if (v.source === 'label') {
      const above = props.variables.slice(0, i).filter((x) => usesVariable(v.match, x.name))
      if (above.some((x) => !(x.name in out))) {
        ready = false
        continue
      }
      const question = { label: v.labelName, match: v.match ?? '', vars: Object.fromEntries(above.map((x) => [x.name, out[x.name]])) }
      asked.push(question)
      lists[v.name] = labels.of(question)?.map((value) => ({ value, label: value }))
    } else {
      lists[v.name] = options.ready.value ? options[v.source].value : undefined
    }
    const chosen = (props.local ? picked.value[v.name] : route.query[`var-${v.name}`]) ?? v.default ?? 'all'
    if (chosen || lists[v.name]) out[v.name] = chosen || (lists[v.name][0]?.value ?? 'all')
    else ready = false
  }
  return { out, lists, asked, ready }
})
watch(() => plan.value.asked, (v) => (questions.value = v), { immediate: true })
const text = computed(() => (plan.value.ready ? JSON.stringify(plan.value.out) : ''))
watch(text, (v) => (vars.value = v ? JSON.parse(v) : null), { immediate: true })

/** A choice on the left resets what depends on it */
function choose(name, value) {
  const stale = new Set([name])
  for (const v of props.variables) if (v.source === 'label' && [...stale].some((x) => usesVariable(v.match, x))) stale.add(v.name)
  stale.delete(name)
  const clear = (all, key) => Object.fromEntries(Object.entries(all).filter(([k]) => ![...stale].some((x) => k === key(x))))
  if (props.local) picked.value = { ...clear(picked.value, (x) => x), [name]: value }
  else router.replace({ query: { ...clear(route.query, (x) => `var-${x}`), [`var-${name}`]: value } })
}
// A value from a link may no longer be in the list, so we show it as is
function listOf(v) {
  const list = [{ value: 'all', label: t('common.all') }, ...(plan.value.lists[v.name] ?? [])]
  const now = plan.value.out[v.name]
  return !now || list.some((o) => o.value === now) ? list : [...list, { value: now, label: now }]
}
</script>

<template>
  <div class="vars">
    <label v-for="v in variables" :key="v.name" class="vars__one">
      <span>{{ v.label || v.name }}</span>
      <UiSelect :model-value="plan.out[v.name] ?? ''" :options="listOf(v)" size="sm" @update:model-value="choose(v.name, $event)" />
    </label>
  </div>
</template>

<style scoped>
.vars {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 16px;
  margin-bottom: 16px;
}

.vars__one {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.vars__one :deep(select) {
  min-width: 150px;
  max-width: 260px;
}
</style>
