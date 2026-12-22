<script setup>
import { nextTick, ref, watch } from 'vue'
import { CircleAlert, CircleCheck, LoaderCircle, PlugZap } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'

// Connection check: a button and a result that smoothly appears below it.
// result — { state: running | ok | fail, error? } or null
const props = defineProps({
  result: { type: Object, default: null },
  label: { type: String, required: true },
  running: { type: String, required: true },
  ok: { type: String, required: true },
  hint: { type: String, default: '' },
})
defineEmits(['test'])

// The result may end up under the pinned bottom of the page, so we scroll to it
const root = ref(null)
watch(
  () => props.result?.state,
  (s) => s && s !== 'running' && nextTick(() => setTimeout(() => root.value?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 260)),
)
</script>

<template>
  <div ref="root" class="stest">
    <div class="stest__row">
      <UiButton variant="ghost" size="sm" :disabled="result?.state === 'running'" @click="$emit('test')">
        <LoaderCircle v-if="result?.state === 'running'" class="stest__spin" />
        <PlugZap v-else />
        {{ result?.state === 'running' ? running : label }}
      </UiButton>
      <span v-if="hint" class="stest__hint">{{ hint }}</span>
    </div>
    <Transition name="stest">
      <p v-if="result && result.state !== 'running'" :key="result.state" class="stest__res" :class="`is-${result.state}`" role="status">
        <CircleCheck v-if="result.state === 'ok'" :size="16" />
        <CircleAlert v-else :size="16" />
        <span>{{ result.state === 'ok' ? ok : result.error }}</span>
      </p>
    </Transition>
  </div>
</template>

<style scoped>
.stest {
  display: flex;
  flex-direction: column;
  gap: 10px;
  grid-column: 1 / -1;
}

.stest__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
}

.stest__hint {
  font-size: 12.5px;
  color: var(--color-ash-gray);
}

.stest__spin {
  animation: stest-spin 0.9s linear infinite;
}

@keyframes stest-spin {
  to {
    transform: rotate(360deg);
  }
}

.stest__res {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.45;
}

.stest__res svg {
  flex: none;
  margin-top: 1px;
}

.stest__res.is-ok {
  color: var(--green-ink);
  background: color-mix(in srgb, var(--status-ok) 12%, transparent);
}

.stest__res.is-ok svg {
  animation: stest-pop 0.45s cubic-bezier(0.3, 1.6, 0.5, 1);
}

.stest__res.is-fail {
  color: var(--crit-deep);
  background: color-mix(in srgb, var(--status-crit) 10%, transparent);
  animation: stest-shake 0.4s var(--ease-out);
}

@keyframes stest-pop {
  from {
    transform: scale(0.3);
  }
}

@keyframes stest-shake {
  30% {
    transform: translateX(-4px);
  }

  60% {
    transform: translateX(3px);
  }
}

.stest-enter-active {
  transition: opacity 0.25s, transform 0.3s var(--ease-out);
}

.stest-leave-active {
  transition: opacity 0.12s;
}

.stest-enter-from {
  opacity: 0;
  transform: translateY(-6px);
}

.stest-leave-to {
  opacity: 0;
}
</style>
