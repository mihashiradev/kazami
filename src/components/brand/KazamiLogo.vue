<script setup>
import { computed } from 'vue'
import { MARK, ROW_BOX, STACKED_BOX, WORD_ROW, WORD_STACKED } from './logo'

// Kazami logo. The color is currentColor, the size is set by height via CSS (the width adjusts).
// mark is the symbol only; row is the symbol and wordmark in a line; stacked is the wordmark under the symbol.
const props = defineProps({
  variant: { type: String, default: 'mark' },
  title: { type: String, default: 'Kazami' },
})

const box = computed(() => (props.variant === 'row' ? ROW_BOX : props.variant === 'stacked' ? STACKED_BOX : [520, 520]))
const word = computed(() => (props.variant === 'row' ? WORD_ROW : props.variant === 'stacked' ? WORD_STACKED : ''))
</script>

<template>
  <svg class="kazami-logo" :viewBox="`0 0 ${box[0]} ${box[1]}`" role="img" :aria-label="title" fill="currentColor">
    <path :d="MARK" />
    <path v-if="word" :d="word" fill-rule="evenodd" />
  </svg>
</template>

<style scoped>
.kazami-logo {
  display: block;
  flex: none;
  width: auto;
  height: 1em;
}
</style>
