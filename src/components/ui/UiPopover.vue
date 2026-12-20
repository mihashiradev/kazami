<script setup>
import { ref } from 'vue'
import { useClickOutside } from '@/composables/useClickOutside'
import { useHotkey } from '@/composables/useHotkey'

const open = defineModel('open', { type: Boolean, default: false })
defineProps({
  width: { type: [Number, String], default: 260 },
  align: { type: String, default: 'start' },
  side: { type: String, default: 'bottom' }, // bottom | top — which way to open
})

const root = ref(null)
const toggle = () => (open.value = !open.value)
const close = () => (open.value = false)

useClickOutside([root], close)
useHotkey((e) => e.key === 'Escape' && open.value, close)
</script>

<template>
  <div ref="root" class="ui-popover">
    <slot name="trigger" :open="open" :toggle="toggle" />
    <Transition name="ui-pop">
      <div
        v-if="open"
        class="ui-popover__panel"
        :class="[`is-${align}`, `is-${side}`]"
        :style="{ width: typeof width === 'number' ? `${width}px` : width }"
        role="dialog"
      >
        <slot :close="close" />
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.ui-popover {
  position: relative;
  min-width: 0;
}

.ui-popover__panel {
  position: absolute;
  top: calc(100% + 6px);
  z-index: 40;
  max-width: calc(100vw - 24px);
  padding: 6px;
  border-radius: 14px;
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle-2);
  transform-origin: top left;
}

.is-top {
  top: auto;
  bottom: calc(100% + 6px);
  transform-origin: bottom left;
}

.is-start { left: 0; }
.is-end { right: 0; transform-origin: top right; }

.ui-pop-enter-active {
  transition: opacity 0.16s ease, transform 0.2s var(--ease-out);
}

.ui-pop-leave-active {
  transition: opacity 0.12s ease, transform 0.12s ease;
}

.ui-pop-enter-from,
.ui-pop-leave-to {
  opacity: 0;
  transform: translateY(-4px) scale(0.97);
}

.ui-pop-enter-from.is-top,
.ui-pop-leave-to.is-top {
  transform: translateY(4px) scale(0.97);
}
</style>
