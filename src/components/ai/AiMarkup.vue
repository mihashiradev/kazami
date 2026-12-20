<script setup>
import { computed } from 'vue'

// Minimal markup in answers: **bold** and `code`. No v-html, only text nodes.
const props = defineProps({ text: { type: String, required: true } })

const parts = computed(() => {
  const out = []
  const re = /\*\*([^*]+)\*\*|`([^`]+)`/g
  let last = 0
  let m
  while ((m = re.exec(props.text))) {
    if (m.index > last) out.push({ text: props.text.slice(last, m.index) })
    out.push(m[1] != null ? { text: m[1], bold: true } : { text: m[2], code: true })
    last = re.lastIndex
  }
  if (last < props.text.length) out.push({ text: props.text.slice(last) })
  return out
})
</script>

<template>
  <template v-for="(p, i) in parts" :key="i">
    <strong v-if="p.bold">{{ p.text }}</strong>
    <code v-else-if="p.code" class="ai-code">{{ p.text }}</code>
    <template v-else>{{ p.text }}</template>
  </template>
</template>

<style scoped>
strong {
  font-weight: 600;
}

.ai-code {
  padding: 1px 5px;
  border-radius: 5px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 0.88em;
  background: var(--surface-card-mist);
}
</style>
