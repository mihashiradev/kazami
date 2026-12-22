<script setup>
// A label: a tag of a source, host and so on. The key:value form highlights the key.
const props = defineProps({ tag: { type: String, required: true } })
const [key, value] = props.tag.includes(':') ? props.tag.split(/:(.*)/) : [null, props.tag]
</script>

<template>
  <span class="ui-tag"><span v-if="key" class="ui-tag__key">{{ key }}:</span>{{ value }}</span>
</template>

<style scoped>
.ui-tag {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 7px;
  border-radius: 6px;
  font-size: 11px;
  white-space: nowrap;
  color: var(--color-ink-soft, #3a3c42);
  background: rgb(var(--tone) / 0.05);
  box-shadow: inset 0 0 0 1px rgb(var(--tone) / 0.04);
}

.ui-tag__key {
  color: var(--color-ash-gray);
}
</style>
