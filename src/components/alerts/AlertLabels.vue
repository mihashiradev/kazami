<script setup>
import { computed } from 'vue'

// Labels of an alert instance as chips. Internal ones are hidden: alertname and severity are already visible
// in the row, and only programs need the ids.
const props = defineProps({
  labels: { type: Object, required: true },
  hide: { type: Array, default: () => ['alertname', 'severity', 'channel_id', 'rule_id'] },
  limit: { type: Number, default: 6 },
})
const ORDER = ['host', 'container', 'service', 'mount', 'project', 'code', 'team']
const list = computed(() =>
  Object.entries(props.labels)
    .filter(([k, v]) => !props.hide.includes(k) && v !== '')
    .sort(([a], [b]) => (ORDER.indexOf(a) + 1 || 99) - (ORDER.indexOf(b) + 1 || 99)),
)
</script>

<template>
  <span class="alabels">
    <span v-for="[k, v] in list.slice(0, limit)" :key="k" class="k-chip" :title="`${k}=${v}`"><b>{{ k }}=</b>{{ v }}</span>
    <span v-if="list.length > limit" class="k-chip">+{{ list.length - limit }}</span>
  </span>
</template>

<style scoped>
.alabels {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
}
</style>
