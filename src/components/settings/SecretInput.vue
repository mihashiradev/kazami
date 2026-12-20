<script setup>
import { ref } from 'vue'
import { Eye, EyeOff } from 'lucide-vue-next'
import { t } from '@/i18n'

// A field for a secret: hidden by default, can be shown. The value is not kept
// in the interface: the handler takes it and passes it to the hub.
const model = defineModel({ type: String, default: '' })
defineProps({
  placeholder: { type: String, default: '' },
  invalid: { type: Boolean, default: false },
  autocomplete: { type: String, default: 'off' }, // for passwords: current-password / new-password
  mono: { type: Boolean, default: true },
})
const emit = defineEmits(['enter'])
const shown = ref(false)
</script>

<template>
  <span class="secret" :class="{ 'is-invalid': invalid }">
    <input
      v-model="model"
      :class="['k-input', { 'is-mono': mono }]"
      :type="shown ? 'text' : 'password'"
      :placeholder="placeholder"
      :autocomplete="autocomplete"
      spellcheck="false"
      @keydown.enter="emit('enter')"
    />
    <button type="button" class="secret__eye" :title="shown ? t('settings.secret.hide') : t('settings.secret.show')" @click="shown = !shown">
      <EyeOff v-if="shown" :size="15" />
      <Eye v-else :size="15" />
    </button>
  </span>
</template>

<style scoped>
.secret {
  position: relative;
  display: block;
  min-width: 0;
}

.secret .k-input {
  padding-right: 38px;
}

.secret.is-invalid .k-input {
  box-shadow: inset 0 0 0 1.5px var(--status-crit);
}

.secret__eye {
  position: absolute;
  top: 50%;
  right: 6px;
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  color: var(--color-slate-gray);
  transform: translateY(-50%);
}

.secret__eye:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}
</style>
