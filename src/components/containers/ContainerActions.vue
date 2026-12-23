<script setup>
import { computed, ref, watch } from 'vue'
import { Play, RotateCw, Square } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import { useAction } from '@/composables/useAction'
import { t } from '@/i18n'

// Start, stop and restart of a container. Stop and restart take a second click:
// at that moment the container is answering someone.
const props = defineProps({
  c: { type: Object, required: true }, // a container row from @backend/hostPage
  act: { type: Function, required: true }, // (start | stop | restart) => Promise
})

const ICONS = { start: Play, restart: RotateCw, stop: Square }
const kinds = computed(() => (props.c.paused || ['running', 'restarting'].includes(props.c.status) ? ['restart', 'stop'] : ['start']))
const sure = ref('')
const going = ref('')
const done = ref('')
const { busy, error, run, clear } = useAction()

let timer
function ask(kind) {
  sure.value = kind
  clearTimeout(timer)
  timer = setTimeout(() => (sure.value = ''), 5000)
}
async function click(kind) {
  done.value = ''
  clear()
  if (kind !== 'start' && sure.value !== kind) return ask(kind)
  sure.value = ''
  going.value = kind
  if (await run(() => props.act(kind))) done.value = kind
  going.value = ''
}
// The new state has arrived, so the "done" label is no longer needed
watch(() => [props.c.id, props.c.status, props.c.startedMin === 0], () => (done.value = sure.value = ''))
</script>

<template>
  <div class="ctr-act">
    <div class="ctr-act__row" role="group" :aria-label="t('containers.control.title')">
      <UiButton v-for="kind in kinds" :key="kind" size="sm" :variant="sure === kind ? 'primary' : 'ghost'" :disabled="busy" @click="click(kind)">
        <component :is="ICONS[kind]" :class="{ 'is-going': going === kind && kind === 'restart' }" />
        {{ t(`containers.control.${going === kind ? 'going' : sure === kind ? 'sure' : 'do'}.${kind}`) }}
      </UiButton>
    </div>
    <p v-if="error" class="ctr-act__note is-error" role="alert">{{ error }}</p>
    <p v-else-if="done" class="ctr-act__note" role="status">{{ t(`containers.control.done.${done}`) }}</p>
  </div>
</template>

<style scoped>
.ctr-act {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 6px;
}

.ctr-act__row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.ctr-act__note {
  max-width: 420px;
  font-size: 12.5px;
  line-height: 1.45;
  text-align: right;
  color: var(--color-slate-gray);
}

.ctr-act__note.is-error {
  color: var(--status-crit);
}

.is-going {
  animation: ctr-act-turn 1s linear infinite;
}

@keyframes ctr-act-turn {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .is-going {
    animation: none;
  }
}

@media (max-width: 639.98px) {
  .ctr-act {
    align-items: flex-start;
  }

  .ctr-act__note {
    text-align: left;
  }
}
</style>
