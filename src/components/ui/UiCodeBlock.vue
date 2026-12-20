<script setup>
import { computed } from 'vue'
import UiCopyButton from './UiCopyButton.vue'
import { highlight } from '@/lib/code'

// A code block with highlighting and copying. lang: shell | yaml | env
const props = defineProps({
  code: { type: String, required: true },
  lang: { type: String, default: 'shell' },
  title: { type: String, default: '' },
})

const html = computed(() => highlight(props.code, props.lang))
</script>

<template>
  <figure class="ui-code">
    <figcaption class="ui-code__bar">
      <span class="ui-code__title">{{ title || lang }}</span>
      <UiCopyButton :text="code" />
    </figcaption>
    <!-- html is escaped in highlight() -->
    <pre class="ui-code__pre"><code v-html="html" /></pre>
  </figure>
</template>

<style scoped>
.ui-code {
  margin: 0;
  overflow: hidden;
  border-radius: 14px;
  color: #e9eaee;
  background: var(--color-ink-black);
}

.ui-code__bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 8px 8px 16px;
  border-bottom: 1px solid rgb(255 255 255 / 0.08);
}

.ui-code__title {
  font-size: 12px;
  color: #9a9ca3;
}

.ui-code__pre {
  margin: 0;
  padding: 14px 16px 16px;
  overflow-x: auto;
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.65;
  white-space: pre;
}

.ui-code__pre :deep(.c-flag) {
  color: #8cb4ef;
}

.ui-code__pre :deep(.c-key) {
  color: #f2b48b;
}

.ui-code__pre :deep(.c-cmd) {
  color: #8fd3a5;
}

.ui-code__pre :deep(.c-dim) {
  color: #6c6f78;
}
</style>
