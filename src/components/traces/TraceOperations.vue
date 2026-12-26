<script setup>
import { computed, ref } from 'vue'
import { ArrowDown, ArrowUp } from 'lucide-vue-next'
import { num } from '@/lib/format'
import { kindLabel, spanText } from '@/lib/traces'
import { t } from '@/i18n'

// The same requests grouped by operation: what is called more often, what is slower and where the errors are
const props = defineProps({
  items: { type: Array, required: true }, // [{ service, name, kind, count, errors, p50Ns, p95Ns }]
  colors: { type: Map, required: true },
})
const emit = defineEmits(['pick'])

const COLUMNS = [
  { key: 'name', label: t('traces.ops.name') },
  { key: 'count', label: t('traces.ops.count') },
  { key: 'share', label: t('traces.ops.errors') },
  { key: 'p50Ns', label: 'p50' },
  { key: 'p95Ns', label: 'p95' },
]
const sort = ref({ key: 'count', asc: false })
const by = (key) => (sort.value = { key, asc: sort.value.key === key ? !sort.value.asc : key === 'name' })
const rows = computed(() => {
  const { key, asc } = sort.value
  const list = props.items.map((o) => ({ ...o, share: (o.errors / o.count) * 100 }))
  return list.sort((a, b) => (key === 'name' ? a.name.localeCompare(b.name, 'en', { numeric: true }) : a[key] - b[key]) * (asc ? 1 : -1))
})
const slowest = computed(() => Math.max(1, ...props.items.map((o) => o.p95Ns)))
const shareText = (o) => (o.errors ? `${num(o.share, o.share < 10 ? 1 : 0)}%` : '—')
</script>

<template>
  <div class="ops">
    <table>
      <thead>
        <tr>
          <th v-for="c in COLUMNS" :key="c.key" :aria-sort="sort.key === c.key ? (sort.asc ? 'ascending' : 'descending') : 'none'">
            <button type="button" @click="by(c.key)">{{ c.label }}<component :is="sort.asc ? ArrowUp : ArrowDown" v-if="sort.key === c.key" :size="12" aria-hidden="true" /></button>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="o in rows" :key="`${o.project}/${o.service}/${o.kind}/${o.name}`">
          <td>
            <button type="button" class="ops__name" @click="emit('pick', o)">
              <i :style="{ background: colors.get(o.service) }" aria-hidden="true" /><b>{{ o.name }}</b><small>{{ o.service }}<template v-if="o.kind && o.kind !== 'server'"> · {{ kindLabel(o.kind) }}</template></small>
            </button>
          </td>
          <td class="tnum">{{ num(o.count) }}</td>
          <td class="tnum" :class="{ 'is-bad': o.errors }">{{ shareText(o) }}</td>
          <td class="tnum">{{ spanText(o.p50Ns) }}</td>
          <td class="tnum"><span class="ops__p95"><i :style="{ width: `${(o.p95Ns / slowest) * 100}%` }" aria-hidden="true" />{{ spanText(o.p95Ns) }}</span></td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.ops {
  overflow-x: auto;
  padding: 0 6px 8px;
}

table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

th {
  padding: 4px 10px 8px;
  font-size: 11.5px;
  font-weight: 400;
  text-align: right;
  white-space: nowrap;
  color: var(--color-slate-gray);
}

th:first-child {
  text-align: left;
}

th button {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

th button:hover {
  color: var(--color-ink-black);
}

td {
  height: 38px;
  padding: 0 10px;
  text-align: right;
  white-space: nowrap;
}

td:first-child {
  width: 60%;
  max-width: 0;
  border-radius: 10px 0 0 10px;
}

td:last-child {
  width: 22%;
  border-radius: 0 10px 10px 0;
}

tbody tr:hover td {
  background: var(--active-bg);
}

.is-bad {
  color: var(--crit-text);
}

.ops__name {
  display: flex;
  align-items: baseline;
  gap: 8px;
  width: 100%;
  text-align: left;
}

.ops__name i {
  flex: none;
  align-self: center;
  width: 8px;
  height: 8px;
  border-radius: 3px;
}

.ops__name b {
  overflow: hidden;
  font-weight: 500;
  text-overflow: ellipsis;
}

.ops__name small {
  flex: none;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.ops__p95 {
  position: relative;
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 10px;
}

.ops__p95 i {
  order: -1;
  max-width: calc(100% - 74px);
  height: 6px;
  margin-right: auto;
  border-radius: 3px;
  background: var(--neutral);
}

@container (max-width: 640px) {
  td:nth-child(4),
  th:nth-child(4),
  .ops__p95 i {
    display: none;
  }

  td:last-child {
    width: auto;
  }

  td,
  th {
    padding-inline: 7px;
  }

  .ops__name small {
    display: none;
  }
}
</style>
