<script setup>
import { computed } from 'vue'
import AiMarkup from '@/components/ai/AiMarkup.vue'
import { t } from '@/i18n'

// Text: headings (#), lists (-), paragraphs; within lines **bold** and `code`.
const props = defineProps({ options: { type: Object, default: () => ({}) } })

const blocks = computed(() => {
  const out = []
  for (const raw of (props.options.text ?? '').split('\n')) {
    const line = raw.trimEnd()
    if (!line.trim()) {
      out.push({ type: 'gap' })
    } else if (/^#{1,3}\s/.test(line)) {
      out.push({ type: 'h', text: line.replace(/^#+\s/, '') })
    } else if (/^[-*]\s/.test(line)) {
      const last = out.at(-1)
      if (last?.type === 'ul') last.items.push(line.slice(2))
      else out.push({ type: 'ul', items: [line.slice(2)] })
    } else {
      out.push({ type: 'p', text: line })
    }
  }
  return out
})
</script>

<template>
  <div class="wtext">
    <template v-for="(b, i) in blocks" :key="i">
      <h4 v-if="b.type === 'h'"><AiMarkup :text="b.text" /></h4>
      <ul v-else-if="b.type === 'ul'">
        <li v-for="(it, k) in b.items" :key="k"><AiMarkup :text="it" /></li>
      </ul>
      <p v-else-if="b.type === 'p'"><AiMarkup :text="b.text" /></p>
      <div v-else class="wtext__gap" />
    </template>
    <p v-if="!blocks.length" class="wtext__empty">{{ t('dashboards.w.textEmpty') }}</p>
  </div>
</template>

<style scoped>
.wtext {
  height: 100%;
  overflow-y: auto;
  font-size: 13px;
  line-height: 1.55;
}

h4 {
  margin: 0 0 4px;
  font-size: 14px;
  font-weight: 500;
}

ul {
  margin: 0;
  padding-left: 18px;
  list-style: disc;
}

li::marker {
  color: var(--color-smoke-gray);
}

.wtext__gap {
  height: 8px;
}

.wtext__empty {
  color: var(--color-ash-gray);
}
</style>
