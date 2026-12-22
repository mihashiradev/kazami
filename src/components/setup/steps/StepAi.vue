<script setup>
import { computed, watch } from 'vue'
import { Info, Sparkles, TriangleAlert } from 'lucide-vue-next'
import SetupField from '@/components/setup/SetupField.vue'
import SetupTest from '@/components/setup/SetupTest.vue'
import SetupToggle from '@/components/setup/SetupToggle.vue'
import SecretInput from '@/components/settings/SecretInput.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import { useSetup } from '@/composables/useSetup'
import { MODELS, PROVIDERS, QUALITY } from '@/data/llm'
import { t } from '@/i18n'

// Kazami AI: LLM provider, key and model. Can be skipped and connected later.
const setup = useSetup()
const { draft, secrets, err } = setup
const ai = draft.ai

const provider = computed(() => PROVIDERS.find((p) => p.id === ai.provider))
const local = computed(() => ai.provider === 'local')
const models = computed(() => (local.value ? ai.models : MODELS.filter((m) => m.provider === ai.provider)))
// On provider change, its recommended model. The check will name the models of your own server
watch(
  () => ai.provider,
  () => local.value || (ai.model = models.value.find((m) => m.recommended).id),
)
</script>

<template>
  <section class="su-step">
    <header class="su-head">
      <h1>{{ t('setup.ai.title') }}</h1>
      <p class="su-lead">{{ t('setup.ai.lead') }}</p>
    </header>

    <SetupToggle v-model="ai.enabled" :icon="Sparkles" :title="t('setup.ai.enabled')" text="Anthropic · OpenAI · Google · Ollama" />

    <UiAutoHeight>
      <Transition name="su-reveal" mode="out-in">
        <div v-if="ai.enabled" key="on" class="su-card">
          <SetupField :label="t('setup.ai.provider')" tag="div" :hint="provider.hint">
            <div class="providers" role="radiogroup" :aria-label="t('setup.ai.provider')">
              <button
                v-for="p in PROVIDERS"
                :key="p.id"
                type="button"
                role="radio"
                class="su-chip"
                :class="{ 'is-on': ai.provider === p.id }"
                :aria-checked="ai.provider === p.id"
                @click="ai.provider = p.id"
              >
                {{ p.name }}
              </button>
            </div>
          </SetupField>

          <div class="su-grid">
            <SetupField v-if="provider.baseUrl" :label="t('setup.ai.baseUrl')" :error="err('baseUrl')" wide>
              <input v-model.trim="ai.baseUrl" class="k-input is-mono" placeholder="http://ollama:11434" spellcheck="false" autocomplete="off" />
            </SetupField>
            <SetupField :label="t('setup.ai.key')" :error="err('key')" :optional="provider.baseUrl ? t('setup.optional') : ''" wide>
              <SecretInput v-model="secrets.aiKey" :placeholder="provider.keyPlaceholder" :invalid="!!err('key')" />
            </SetupField>
          </div>

          <SetupField :label="t('setup.ai.model')" tag="div" :error="err('model')">
            <p v-if="!models.length" class="su-note"><Info :size="15" />{{ t('setup.ai.localModels') }}</p>
            <div v-else class="models" role="radiogroup" :aria-label="t('setup.ai.model')">
              <button
                v-for="m in models"
                :key="m.id"
                type="button"
                role="radio"
                class="model"
                :class="{ 'is-on': ai.model === m.id }"
                :aria-checked="ai.model === m.id"
                @click="ai.model = m.id"
              >
                <b>{{ m.name }}</b>
                <UiBadge :tone="QUALITY[m.quality].tone">{{ QUALITY[m.quality].label }}</UiBadge>
                <small>{{ m.speed }} · {{ m.cost }}</small>
              </button>
            </div>
          </SetupField>

          <p class="su-warn"><TriangleAlert :size="15" />{{ t('setup.ai.warn') }}</p>

          <SetupTest :result="ai.test" :label="local ? t('setup.ai.testLocal') : t('setup.ai.test')" :running="t('setup.ai.testing')" :ok="local ? t('setup.ai.testLocalOk') : t('setup.ai.testOk')" @test="setup.test()" />
        </div>
        <p v-else key="off" class="su-note"><Info :size="15" />{{ t('setup.ai.off') }}</p>
      </Transition>
    </UiAutoHeight>
  </section>
</template>

<style scoped>
.providers {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.models {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 8px;
}

.model {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 4px 8px;
  padding: 12px 14px;
  border-radius: 14px;
  text-align: left;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.2s, transform 0.2s var(--ease-out);
}

.model:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.model:active {
  transform: scale(0.98);
}

.model.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.model b {
  font-size: 13.5px;
  font-weight: 500;
}

.model small {
  grid-column: 1 / -1;
  font-size: 12px;
  color: var(--color-slate-gray);
}
</style>
