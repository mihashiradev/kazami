<script setup>
import { watch, onBeforeUnmount } from 'vue'
import { useHotkey } from '@/composables/useHotkey'

const open = defineModel('open', { type: Boolean, default: false })
defineProps({
  label: { type: String, default: '' },
  width: { type: Number, default: 640 },
  maxHeight: { type: Number, default: 560 },
})

const close = () => (open.value = false)
useHotkey((e) => e.key === 'Escape' && open.value, close)

watch(open, (v) => document.documentElement.classList.toggle('is-scroll-locked', v))
onBeforeUnmount(() => document.documentElement.classList.remove('is-scroll-locked'))
</script>

<template>
  <Teleport to="body">
    <Transition name="ui-modal">
      <div v-if="open" class="ui-modal" @pointerdown.self="close">
        <div class="ui-modal__panel" role="dialog" aria-modal="true" :aria-label="label" :style="{ maxWidth: `${width}px`, '--modal-max-h': `${maxHeight}px` }">
          <slot :close="close" />
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.ui-modal {
  position: fixed;
  inset: 0;
  z-index: 100;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding: min(14vh, 120px) 16px 16px;
  background: rgb(23 25 28 / 0.18);
  backdrop-filter: blur(3px);
}

.ui-modal__panel {
  width: 100%;
  max-height: min(var(--modal-max-h, 560px), calc(100dvh - 120px));
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border-radius: var(--radius-elevatedcards);
  background: var(--color-paper-white);
  box-shadow: var(--shadow-subtle-2);
}

.ui-modal-enter-active,
.ui-modal-leave-active {
  transition: opacity 0.2s ease;
}

.ui-modal-enter-active .ui-modal__panel {
  transition: transform 0.26s var(--ease-out), opacity 0.2s ease;
}

.ui-modal-leave-active .ui-modal__panel {
  transition: transform 0.16s ease, opacity 0.16s ease;
}

.ui-modal-enter-from,
.ui-modal-leave-to {
  opacity: 0;
}

.ui-modal-enter-from .ui-modal__panel,
.ui-modal-leave-to .ui-modal__panel {
  opacity: 0;
  transform: translateY(-10px) scale(0.98);
}

@media (max-width: 639.98px) {
  .ui-modal {
    padding: 12px 10px;
  }
  .ui-modal__panel {
    max-height: calc(100dvh - 24px);
  }
}
</style>
