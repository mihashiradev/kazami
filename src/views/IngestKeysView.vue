<script setup>
import { computed, ref } from 'vue'
import { KeyRound } from 'lucide-vue-next'
import { useIngestKeys } from '@backend/ingestKeys'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import IngestExamples from '@/components/sources/IngestExamples.vue'
import IngestKeyList from '@/components/sources/IngestKeyList.vue'
import TokenModal from '@/components/sources/TokenModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { useLoad } from '@/composables/useAction'
import { t } from '@/i18n'

// "Sources" while the hub has only ingest keys. The source list will be added next to them as a tab
const keys = useIngestKeys()
const { ready, failed } = useLoad(keys.load)
const active = computed(() => keys.keys.value.filter((k) => !k.revoked).length)
const canCreate = computed(() => keys.everywhere.value || keys.projects.value.length > 0)
const creating = ref(false)
</script>

<template>
  <PageTopBar :title="t('sources.title')">
    <UiButton v-if="canCreate" variant="primary" size="sm" @click="creating = true">
      <KeyRound />
      <span class="hide-sm">{{ t('sources.tokens.new') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="ikeys">
    <header>
      <h1>{{ t('sources.title') }}</h1>
      <p>{{ t('sources.tokens.intro') }}</p>
    </header>

    <UiSegmented model-value="tokens" :options="[{ value: 'tokens', label: t('sources.list.tabTokens', { n: active }) }]" size="sm" :label="t('sources.section')" />

    <p v-if="failed" class="ikeys__err" role="alert">{{ failed }}</p>
    <template v-else-if="ready">
      <IngestKeyList :api="keys" />
      <section class="ikeys__how">
        <h2>{{ t('sources.tokens.howTitle') }}</h2>
        <p>{{ t('sources.tokens.howText') }}</p>
        <IngestExamples />
      </section>
    </template>
  </div>

  <TokenModal v-model:open="creating" :api="keys" />
</template>

<style scoped>
.ikeys {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 20px;
  padding: 32px clamp(28px, 3vw, 56px) 64px;
}

.ikeys > .ui-seg {
  align-self: flex-start;
}

.ikeys h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.ikeys header p,
.ikeys__how p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.ikeys__how {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-width: 760px;
}

.ikeys__how h2 {
  font-size: 16px;
  font-weight: 500;
}

.ikeys__err {
  font-size: 13px;
  color: var(--status-crit);
}

@media (max-width: 639.98px) {
  .ikeys {
    padding: 18px 14px 40px;
  }
}
</style>
