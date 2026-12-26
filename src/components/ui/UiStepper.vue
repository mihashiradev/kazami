<script setup>
import { Check } from 'lucide-vue-next'

// Wizard steps: passed ones are ticked, the progress line fills smoothly
defineProps({
  steps: { type: Array, required: true }, // ['Method', 'Host', …]
  current: { type: Number, required: true },
})
</script>

<template>
  <ol class="ui-stepper" :style="{ '--progress': Math.min(1, current / Math.max(1, steps.length - 1)), '--n': steps.length }">
    <span class="ui-stepper__track" aria-hidden="true"><span class="ui-stepper__fill" /></span>
    <li
      v-for="(s, i) in steps"
      :key="s"
      class="ui-stepper__step"
      :class="{ 'is-done': i < current, 'is-current': i === current }"
      :aria-current="i === current ? 'step' : undefined"
    >
      <span class="ui-stepper__dot">
        <Transition name="ui-step" mode="out-in">
          <Check v-if="i < current" key="ok" :size="13" :stroke-width="2.5" />
          <span v-else key="n" class="tnum">{{ i + 1 }}</span>
        </Transition>
      </span>
      <span class="ui-stepper__label">{{ s }}</span>
    </li>
  </ol>
</template>

<style scoped>
.ui-stepper {
  position: relative;
  display: grid;
  margin: 0;
  padding: 0;
  grid-auto-columns: 1fr;
  grid-auto-flow: column;
}

/* The line goes from the center of the first dot to the center of the last */
.ui-stepper__track {
  position: absolute;
  top: 12px;
  left: calc(100% / var(--n, 4) / 2);
  right: calc(100% / var(--n, 4) / 2);
  height: 2px;
  border-radius: 2px;
  background: var(--line);
}

.ui-stepper__fill {
  display: block;
  height: 100%;
  width: calc(var(--progress) * 100%);
  border-radius: inherit;
  background: var(--color-ink-black);
  transition: width 0.45s var(--ease-out);
}

.ui-stepper__step {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.ui-stepper__dot {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  font-size: 12px;
  color: var(--color-slate-gray);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1.5px var(--line-strong);
  transition: background 0.3s, color 0.3s, box-shadow 0.3s;
}

.is-current .ui-stepper__dot {
  color: var(--color-ink-black);
  box-shadow: inset 0 0 0 2px var(--color-ink-black);
}

.is-done .ui-stepper__dot {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  box-shadow: none;
}

.ui-stepper__label {
  max-width: 100%;
  font-size: 12px;
  color: var(--color-ash-gray);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: color 0.3s;
}

.is-current .ui-stepper__label,
.is-done .ui-stepper__label {
  color: var(--color-ink-black);
}

.ui-step-enter-active,
.ui-step-leave-active {
  transition: opacity 0.12s, transform 0.2s var(--ease-out);
}

.ui-step-enter-from {
  opacity: 0;
  transform: scale(0.5);
}

.ui-step-leave-to {
  opacity: 0;
}

@media (max-width: 480px) {
  .ui-stepper__step:not(.is-current) .ui-stepper__label {
    visibility: hidden;
  }
}
</style>
