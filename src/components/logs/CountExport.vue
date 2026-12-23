<script setup>
import { Download } from 'lucide-vue-next'
import UiPopover from '@/components/ui/UiPopover.vue'
import { csvOf, jsonOf, saveFile } from '@/lib/logCount'
import { t } from '@/i18n'

// Export of a count: everything counted, without rounding
const props = defineProps({
  answer: { type: Object, required: true },
  query: { type: String, default: '' },
  projectName: { type: Function, required: true },
})
const name = (ext) => `logs-${props.answer.from.slice(0, 16).replace(/[-:]/g, '').replace('T', '-')}.${ext}`
const saveCsv = () => saveFile(name('csv'), 'text/csv;charset=utf-8', csvOf(props.answer, props.projectName))
const saveJson = () => saveFile(name('json'), 'application/json', jsonOf(props.answer, props.query, props.projectName))
</script>

<template>
  <UiPopover :width="120" align="end" class="cexp">
    <template #trigger="{ toggle, open }">
      <button type="button" class="cexp__btn" :title="t('logs.export')" :aria-label="t('logs.export')" :aria-expanded="open" aria-haspopup="dialog" @click="toggle"><Download :size="15" /></button>
    </template>
    <template #default="{ close }">
      <button type="button" class="cexp__file" @click="(saveCsv(), close())">CSV</button>
      <button type="button" class="cexp__file" @click="(saveJson(), close())">JSON</button>
    </template>
  </UiPopover>
</template>

<style scoped>
.cexp {
  margin-left: auto;
}

.cexp__btn {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  color: var(--color-slate-gray);
}

.cexp__btn:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.cexp__file {
  display: block;
  width: 100%;
  padding: 7px 10px;
  border-radius: 8px;
  font-size: 13px;
  text-align: left;
  color: var(--color-ink-black);
}

.cexp__file:hover {
  background: var(--hover-bg);
}
</style>
