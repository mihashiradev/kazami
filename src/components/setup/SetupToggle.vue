<script setup>
// A switch card for an optional part of a step: icon, title, explanation and a toggle.
// locked — always on (for example, password sign-in), for information only.
const model = defineModel({ type: Boolean, default: false })
defineProps({
  icon: { type: [Object, Function], required: true },
  title: { type: String, required: true },
  text: { type: String, default: '' },
  locked: { type: String, default: '' }, // a label instead of the toggle
})
</script>

<template>
  <component
    :is="locked ? 'div' : 'button'"
    :type="locked ? undefined : 'button'"
    class="stoggle"
    :class="{ 'is-on': model || locked, 'is-locked': locked }"
    :aria-pressed="locked ? undefined : model"
    @click="!locked && (model = !model)"
  >
    <span class="stoggle__icon"><component :is="icon" :size="18" /></span>
    <span class="stoggle__text">
      <b>{{ title }}</b>
      <small v-if="text">{{ text }}</small>
    </span>
    <span v-if="locked" class="stoggle__locked">{{ locked }}</span>
    <span v-else class="k-switch" :aria-pressed="model"><i /></span>
  </component>
</template>

<style scoped>
.stoggle {
  display: flex;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 14px 16px;
  border-radius: 16px;
  text-align: left;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.2s, background 0.2s;
}

button.stoggle:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.stoggle.is-on:not(.is-locked) {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.stoggle__icon {
  display: grid;
  flex: none;
  place-items: center;
  width: 38px;
  height: 38px;
  border-radius: 12px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
  transition: color 0.25s, background 0.25s, transform 0.35s cubic-bezier(0.3, 1.5, 0.5, 1);
}

.stoggle.is-on .stoggle__icon {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

button.stoggle.is-on .stoggle__icon {
  transform: rotate(-8deg) scale(1.05);
}

.stoggle__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.stoggle__text b {
  font-size: 14px;
  font-weight: 500;
}

.stoggle__text small {
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.stoggle__locked {
  flex: none;
  font-size: 12px;
  color: var(--color-ash-gray);
}
</style>
