<script setup>
import { computed } from 'vue'
import { ArrowUpRight } from 'lucide-vue-next'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import { links as allLinks } from '@/lib/overview/catalog'
import { t } from '@/i18n'

const LINKS = allLinks()

// Quick links to sections
const props = defineProps({ options: { type: Object, required: true } })
const links = computed(() => LINKS.filter((l) => (props.options.links ?? []).includes(l.value)))
</script>

<template>
  <UiCard class="qlinks" :aria-label="t('overview.catalog.widgets.links.name')">
    <UiCardHeader :title="t('overview.catalog.widgets.links.name')" />
    <div class="qlinks__grid">
      <RouterLink v-for="l in links" :key="l.value" :to="l.value" class="qlink">
        {{ l.label }}
        <ArrowUpRight :size="15" />
      </RouterLink>
    </div>
    <p v-if="!links.length" class="qlinks__empty">{{ t('overview.w.links.empty') }}</p>
  </UiCard>
</template>

<style scoped>
.qlinks {
  gap: 12px;
}

.qlinks__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
  gap: 6px;
}

.qlink {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 42px;
  padding: 0 12px 0 14px;
  border-radius: 12px;
  font-size: 13.5px;
  background: var(--color-paper-white);
  transition: box-shadow 0.15s;
}

.qlink svg {
  color: var(--color-ash-gray);
  transition: transform 0.15s, color 0.15s;
}

.qlink:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.qlink:hover svg {
  color: var(--color-ink-black);
  transform: translate(1px, -1px);
}

.qlinks__empty {
  font-size: 13px;
  color: var(--color-slate-gray);
}
</style>
