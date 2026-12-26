<script setup>
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useWidgetOptions } from '@backend/dashboards'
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

const choices = (v) => [{ value: 'all', label: t('common.all') }, ...options[v.source].value]
const values = computed(() => {
  const out = {}
  for (const v of props.variables) {
    const chosen = (props.local ? picked.value[v.name] : route.query[`var-${v.name}`]) ?? v.default ?? 'all'
    if (!chosen && !options.ready.value) return null
    out[v.name] = chosen || (options[v.source].value[0]?.value ?? 'all')
  }
  return out
})
watch(values, (v) => (vars.value = v), { immediate: true })
const choose = (name, value) => (props.local ? (picked.value = { ...picked.value, [name]: value }) : router.replace({ query: { ...route.query, [`var-${name}`]: value } }))
// A value from a link may no longer be in the list, so we show it as is
const listOf = (v) => {
  const list = choices(v)
  const now = vars.value?.[v.name]
  return !now || list.some((o) => o.value === now) ? list : [...list, { value: now, label: now }]
}
</script>

<template>
  <div class="vars">
    <label v-for="v in variables" :key="v.name" class="vars__one">
      <span>{{ v.label || v.name }}</span>
      <UiSelect :model-value="vars?.[v.name] ?? ''" :options="listOf(v)" size="sm" @update:model-value="choose(v.name, $event)" />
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
}
</style>
