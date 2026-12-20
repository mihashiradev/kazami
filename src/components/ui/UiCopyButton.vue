<script setup>
import { ref } from 'vue'
import { Check, Copy } from 'lucide-vue-next'
import { copyText } from '@/lib/code'
import { t } from '@/i18n'

const props = defineProps({
  text: { type: String, required: true },
  label: { type: String, default: () => t('common.copy') },
  compact: { type: Boolean, default: false },
})

const done = ref(false)
let timer
async function copy() {
  if (!(await copyText(props.text))) return
  done.value = true
  clearTimeout(timer)
  timer = setTimeout(() => (done.value = false), 1600)
}
</script>

<template>
  <button
    type="button"
    class="ui-copy"
    :class="{ 'is-done': done, 'is-compact': compact }"
    :aria-label="done ? t('common.copied') : label"
    :title="done ? t('common.copied') : label"
    @click="copy"
  >
    <Transition name="ui-copy" mode="out-in">
      <Check v-if="done" key="ok" :size="14" />
      <Copy v-else key="copy" :size="14" />
    </Transition>
    <span v-if="!compact">{{ done ? t('common.copied') : label }}</span>
  </button>
</template>

<style scoped>
.ui-copy {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12.5px;
  color: inherit;
  background: rgb(255 255 255 / 0.08);
  box-shadow: inset 0 0 0 1px rgb(255 255 255 / 0.14);
  transition: background 0.15s, color 0.15s;
}

.ui-copy:hover {
  background: rgb(255 255 255 / 0.16);
}

.ui-copy.is-compact {
  width: 28px;
  padding: 0;
  justify-content: center;
}

.ui-copy.is-done {
  color: #8fd3a5;
}

.ui-copy-enter-active,
.ui-copy-leave-active {
  transition: opacity 0.12s, transform 0.18s var(--ease-out);
}

.ui-copy-enter-from {
  opacity: 0;
  transform: scale(0.6);
}

.ui-copy-leave-to {
  opacity: 0;
}
</style>
