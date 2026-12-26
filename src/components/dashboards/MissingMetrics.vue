<script setup>
import { computed, ref } from 'vue'
import { byWriter } from '@/lib/dashboards/grafanaNotes'
import { t } from '@/i18n'

// Metrics from the file that are not here yet, and who usually writes them
const props = defineProps({ names: { type: Array, required: true } })
const SHOWN = 6
const groups = computed(() => byWriter(props.names))
const open = ref({})
const shown = (g) => (open.value[g.prefix] || g.names.length <= SHOWN + 1 ? g.names : g.names.slice(0, SHOWN))
</script>

<template>
  <div v-for="g in groups" :key="g.prefix" class="mm">
    <p v-if="g.writer">
      <b>{{ g.prefix }}*</b> — {{ t('dashboards.transfer.writer', { name: g.writer }) }}
      <template v-if="g.own">{{ t('dashboards.transfer.writerOwn', { own: g.own }) }}</template>
    </p>
    <p v-else-if="groups.length > 1">{{ t('dashboards.transfer.writerOther') }}</p>
    <div class="mm__chips">
      <code v-for="name in shown(g)" :key="name" :title="name">{{ name }}</code>
      <button v-if="shown(g).length < g.names.length" type="button" @click="open[g.prefix] = true">{{ t('dashboards.transfer.more', { n: g.names.length - SHOWN }) }}</button>
    </div>
  </div>
</template>

<style scoped>
.mm {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.mm + .mm {
  margin-top: 6px;
}

.mm p {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.mm b {
  font-weight: 500;
  color: var(--color-ink-black);
}

.mm__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.mm code,
.mm button {
  max-width: 100%;
  padding: 3px 8px;
  border-radius: 7px;
  font-size: 11.5px;
  background: var(--surface-card-mist);
}

.mm code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mm button {
  color: var(--color-slate-gray);
}

.mm button:hover {
  color: var(--color-ink-black);
  background: var(--active-bg);
}
</style>
