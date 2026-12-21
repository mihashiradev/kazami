<script setup>
import { computed, ref } from 'vue'
import { endpoints, signals } from '@backend/ingestKeys'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import { alloyConfig, collectorConfig, prometheusConfig } from '@/lib/ingestConfig'
import { t } from '@/i18n'

// Setup of Prometheus, Alloy and OpenTelemetry Collector for sending to this hub
const props = defineProps({ token: { type: String, default: '' } })

const examples = computed(() => {
  const token = props.token || `<${t('sources.wizard.tokenPlain')}>`
  const { remoteWrite, otlpHttp } = endpoints.value
  return [
    prometheusConfig({ url: remoteWrite, token }),
    alloyConfig({ url: remoteWrite, token }),
    collectorConfig({ endpoint: otlpHttp, token, signals }),
  ]
})
const key = ref('prometheus')
const example = computed(() => examples.value.find((e) => e.key === key.value))
const options = computed(() => examples.value.map((e) => ({ value: e.key, label: e.label })))
</script>

<template>
  <div class="iex">
    <UiSegmented v-model="key" :options="options" size="sm" :label="t('sources.tokens.programs')" />
    <UiCodeBlock :code="example.code" :lang="example.lang" :title="example.title" />
  </div>
</template>

<style scoped>
.iex {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.iex > :last-child {
  width: 100%;
}
</style>
