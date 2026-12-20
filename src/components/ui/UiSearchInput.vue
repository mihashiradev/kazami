<script setup>
import { computed, ref, useAttrs } from 'vue'
import { Search, X } from 'lucide-vue-next'
import { t } from '@/i18n'

// class and style go to the wrapper (for layout), other attributes to the input itself
defineOptions({ inheritAttrs: false })
const attrs = useAttrs()
const inputAttrs = computed(() => {
  const { class: _c, style: _s, ...rest } = attrs
  return rest
})

const model = defineModel({ type: String, default: '' })
defineProps({
  placeholder: { type: String, default: () => t('common.search') },
  size: { type: String, default: 'md' },
})

const input = ref(null)

function clear() {
  model.value = ''
  input.value?.focus()
}

defineExpose({ focus: () => input.value?.focus() })
</script>

<template>
  <label class="ui-search" :class="[`ui-search--${size}`, attrs.class]" :style="attrs.style">
    <Search class="ui-search__icon" aria-hidden="true" />
    <input
      ref="input"
      v-model="model"
      type="text"
      class="ui-search__input"
      :placeholder="placeholder"
      autocomplete="off"
      spellcheck="false"
      v-bind="inputAttrs"
    />
    <Transition name="ui-search-clear">
      <button v-if="model" type="button" class="ui-search__clear" :aria-label="t('ui.clear')" @click="clear">
        <X />
      </button>
    </Transition>
    <slot name="end" />
  </label>
</template>

<style scoped>
.ui-search {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: text;
}

.ui-search--sm {
  height: 34px;
  padding: 0 8px 0 10px;
  border-radius: 10px;
  background: var(--surface-card-mist);
}

.ui-search--lg {
  height: 56px;
  padding: 0 16px 0 18px;
  gap: 12px;
}

.ui-search__icon {
  width: 16px;
  height: 16px;
  flex: none;
  stroke-width: 1.7;
  color: var(--color-slate-gray);
}

.ui-search--lg .ui-search__icon {
  width: 19px;
  height: 19px;
}

.ui-search__input {
  flex: 1;
  min-width: 0;
  height: 100%;
  border: 0;
  outline: 0;
  background: transparent;
  font-size: 13.5px;
}

.ui-search--lg .ui-search__input {
  font-size: 16.5px;
}

.ui-search__input::placeholder {
  color: var(--color-smoke-gray);
}

.ui-search__clear {
  width: 22px;
  height: 22px;
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 50%;
  color: var(--color-slate-gray);
  background: var(--hover-bg);
}

.ui-search__clear svg {
  width: 13px;
  height: 13px;
}

.ui-search-clear-enter-active,
.ui-search-clear-leave-active {
  transition: opacity 0.15s, transform 0.15s;
}

.ui-search-clear-enter-from,
.ui-search-clear-leave-to {
  opacity: 0;
  transform: scale(0.6);
}
</style>
