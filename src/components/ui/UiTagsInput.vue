<script setup>
import { ref } from 'vue'
import { X } from 'lucide-vue-next'
import { t } from '@/i18n'

// Tag input: Enter or comma adds, Backspace in an empty field removes the last one.
const model = defineModel({ type: Array, required: true })
defineProps({ placeholder: { type: String, default: () => t('ui.tagsPlaceholder') } })

const draft = ref('')
function add() {
  for (const p of draft.value.split(',').map((s) => s.trim()).filter(Boolean)) if (!model.value.includes(p)) model.value.push(p)
  draft.value = ''
}
function onKey(e) {
  if (e.key === 'Enter' || e.key === ',') {
    e.preventDefault()
    add()
  } else if (e.key === 'Backspace' && !draft.value) model.value.pop()
}
</script>

<template>
  <div class="ui-tags">
    <span v-for="tag in model" :key="tag" class="ui-tags__tag">
      {{ tag }}<button type="button" :aria-label="t('ui.removeTag', { tag })" @click="model.splice(model.indexOf(tag), 1)"><X :size="11" /></button>
    </span>
    <input v-model="draft" :placeholder="placeholder" @keydown="onKey" @blur="add" />
  </div>
</template>

<style scoped>
.ui-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  min-height: 34px;
  padding: 4px 6px;
  border-radius: 10px;
  background: var(--surface-card-mist);
}

.ui-tags:focus-within {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.ui-tags input {
  flex: 1;
  min-width: 90px;
  height: 26px;
  padding: 0 6px;
  border: 0;
  outline: none;
  font: inherit;
  font-size: 13px;
  background: transparent;
}

.ui-tags__tag {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 24px;
  padding: 0 4px 0 8px;
  border-radius: 7px;
  font-size: 12px;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.ui-tags__tag button {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  border-radius: 4px;
  color: var(--color-ash-gray);
}

.ui-tags__tag button:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}
</style>
