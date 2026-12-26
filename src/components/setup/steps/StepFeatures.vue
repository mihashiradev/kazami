<script setup>
import { Boxes, HeartPulse, Workflow } from 'lucide-vue-next'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useSetup } from '@/composables/useSetup'
import { t } from '@/i18n'

// Features that not everyone needs: what each gives and costs. All are already selected, so the step takes one button
const { draft } = useSetup()
const FEATURES = [
  { id: 'traces', icon: Workflow },
  { id: 'checks', icon: HeartPulse },
  { id: 'clusters', icon: Boxes },
]
</script>

<template>
  <section class="su-step">
    <header class="su-head">
      <h1>{{ t('setup.features.title') }}</h1>
      <p class="su-lead">{{ t('setup.features.lead') }}</p>
    </header>

    <div class="su-grid">
      <article v-for="f in FEATURES" :key="f.id" class="su-card feat" :class="{ 'is-off': !draft[f.id] }">
        <header>
          <span class="feat__icon"><component :is="f.icon" :size="18" :stroke-width="1.8" /></span>
          <UiSwitch v-model="draft[f.id]" :aria-label="t(`setup.features.${f.id}.name`)" />
        </header>
        <h2>{{ t(`setup.features.${f.id}.name`) }}</h2>
        <p>{{ t(`setup.features.${f.id}.gives`) }}</p>
        <p class="feat__cost">{{ t(`setup.features.${f.id}.costs`) }}</p>
      </article>
    </div>
  </section>
</template>

<style scoped>
.feat {
  gap: 8px;
}

.feat header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

.feat__icon {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  border-radius: 12px;
  background: var(--surface-card-mist);
  transition: opacity 0.2s;
}

.feat p {
  font-size: 13.5px;
  line-height: 1.5;
}

/* The price is at the bottom of the card: in neighbouring cards it is on one line */
.feat .feat__cost {
  margin-top: auto;
  padding-top: 6px;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.feat.is-off .feat__icon,
.feat.is-off p {
  opacity: 0.55;
}
</style>
