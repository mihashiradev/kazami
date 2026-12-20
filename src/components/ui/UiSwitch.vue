<script setup>
// An on/off switch with the shared .k-switch style; the label is in the slot
const model = defineModel({ type: Boolean, default: false })
defineProps({ disabled: { type: Boolean, default: false } })
</script>

<template>
  <button type="button" class="k-switch" :aria-pressed="model" :disabled="disabled" @click="model = !model">
    <i />
    <slot />
  </button>
</template>

<style scoped>
.k-switch:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
