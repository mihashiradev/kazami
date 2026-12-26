<script setup>
import AsideCard from './AsideCard.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import { t } from '@/i18n'

// Parameters as "name: value" pairs
defineProps({ facts: { type: Array, required: true } }) // [{ key, value, mono, copy, to }]
</script>

<template>
  <AsideCard :title="t('containers.page.details')">
    <dl>
      <div v-for="f in facts" :key="f.key">
        <dt>{{ f.key }}</dt>
        <dd :class="{ mono: f.mono }">
          <RouterLink v-if="f.to" :to="f.to">{{ f.value }}</RouterLink>
          <span v-else>{{ f.value }}</span>
          <UiCopyButton v-if="f.copy" :text="f.value" compact class="facts__copy" :label="t('hosts.copyField', { name: f.key })" />
        </dd>
      </div>
    </dl>
  </AsideCard>
</template>

<style scoped>
dl {
  margin: 0 0 -4px;
}

dl > div {
  display: grid;
  grid-template-columns: minmax(96px, 0.6fr) minmax(0, 1fr);
  gap: 10px;
  align-items: baseline;
  padding: 6px 0;
  font-size: 13px;
}

dl > div + div {
  border-top: 1px solid var(--line);
}

dt {
  color: var(--color-slate-gray);
}

dd {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  overflow-wrap: anywhere;
}

.mono span {
  min-width: 0;
  font-family: ui-monospace, 'SF Mono', 'Cascadia Code', Menlo, Consolas, monospace;
  font-size: 12px;
}

dd a {
  text-decoration: underline;
  text-decoration-color: var(--color-smoke-gray);
  text-underline-offset: 3px;
}

dd a:hover {
  text-decoration-color: currentColor;
}

/* A button does not make the row taller than its neighbours */
.facts__copy {
  flex: none;
  margin: -4px 0 -4px auto;
  color: var(--color-ash-gray);
  background: transparent;
  box-shadow: none;
}

.facts__copy:hover {
  color: var(--color-ink-black);
}
</style>
