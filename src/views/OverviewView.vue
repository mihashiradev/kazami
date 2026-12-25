<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Check, LoaderCircle, PenLine, Plus, Server, Sun, Sunrise, Moon, TriangleAlert } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import { Controls } from '@backend/controls'
import { prefsFailed } from '@backend/prefs'
import { useFleetState } from '@/composables/useFleetState'
import OverviewClassic from '@/components/overview/OverviewClassic.vue'
import OverviewSimple from '@/components/overview/OverviewSimple.vue'
import OverviewCustom from '@/components/overview/OverviewCustom.vue'
import NextSteps from '@/components/overview/NextSteps.vue'
import { useOverview } from '@/composables/useOverview'
import { useProjectScope } from '@/composables/useProjectScope'
import { useAuth } from '@/composables/useAuth'
import { waitingFirstHost } from '@/composables/useSetup'
import { t } from '@/i18n'

const ov = useOverview()
const { ready, failed, rows, canAdd } = useFleetState()
const auth = useAuth()
// Right after the wizard the agent next to the hub is about to send the first data. If it is silent, the usual empty page
const waiting = computed(() => waitingFirstHost.value && !rows.value.length)
if (waitingFirstHost.value) {
  const timer = setTimeout(() => (waitingFirstHost.value = false), 90_000)
  onBeforeUnmount(() => clearTimeout(timer))
}
const firstName = computed(() => (auth.user.value?.name ?? '').split(' ')[0])

const greeting = computed(() => {
  const h = new Date().getHours()
  if (h >= 5 && h < 12) return { text: t('overview.greeting.morning'), icon: Sunrise, tone: 'sun' }
  if (h >= 12 && h < 18) return { text: t('overview.greeting.day'), icon: Sun, tone: 'sun' }
  if (h >= 18 && h < 23) return { text: t('overview.greeting.evening'), icon: Moon, tone: 'moon' }
  return { text: t('overview.greeting.night'), icon: Moon, tone: 'moon' }
})

// The view is chosen in Settings → General
const mode = computed(() => ov.state.mode)

// Only the custom view has a setup mode. From settings one can go straight into it: /?edit=1
const route = useRoute()
const router = useRouter()
// A project is selected: show its overview. This does not affect editing the general overview (/?edit=1)
const { project } = useProjectScope()
if (!route.query.edit) watch(project, (p) => p && router.replace(`/projects/${p.id}`), { immediate: true })
const editing = ref(mode.value === 'custom' && route.query.edit === '1')
if (route.query.edit) router.replace({ query: {} })
watch(mode, (m) => m !== 'custom' && (editing.value = false))
</script>

<template>
  <PageTopBar :title="t('overview.title')">
    <Controls v-if="mode !== 'simple'" class="hide-sm" />
    <Controls show="refresh" :class="{ 'only-sm': mode !== 'simple' }" />
    <UiButton v-if="mode === 'custom'" :variant="editing ? 'primary' : 'ghost'" :aria-label="editing ? t('common.done') : t('overview.customizeAria')" @click="editing = !editing">
      <Check v-if="editing" />
      <PenLine v-else />
      <span class="hide-sm">{{ editing ? t('common.done') : t('overview.customize') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="page">
    <header class="page__head">
      <h1 class="greeting">
        {{ greeting.text }}<template v-if="firstName">, {{ firstName }}</template>
        <component :is="greeting.icon" class="greeting__icon" :class="`is-${greeting.tone}`" />
      </h1>
      <div v-if="mode !== 'simple'" class="page__tools only-sm">
        <Controls show="period" />
      </div>
    </header>

    <p v-if="prefsFailed" class="ov-note" role="alert">{{ t('overview.notSaved', { error: prefsFailed }) }}</p>

    <NextSteps v-if="ready && !waiting" :key="auth.org.value?.id" :hosts="rows.length" />

    <UiEmpty v-if="!ready && failed" role="alert" :icon="TriangleAlert" :title="t('overview.failed')" :text="failed" />
    <div v-else-if="!ready" class="ov-wait" aria-busy="true" />
    <UiEmpty v-else-if="waiting && mode !== 'custom'" aria-live="polite" spin :icon="LoaderCircle" :title="t('overview.waiting.title')" :text="t('overview.waiting.text')" />
    <UiEmpty v-else-if="!rows.length && mode !== 'custom'" :icon="Server" :title="t('overview.empty.title')" :text="t('overview.empty.text')">
      <UiButton v-if="canAdd" as="RouterLink" to="/hosts?add=1" variant="primary"><Plus />{{ t('hosts.list.add') }}</UiButton>
    </UiEmpty>
    <Transition v-else name="mode" mode="out-in">
      <OverviewClassic v-if="mode === 'classic'" key="classic" />
      <OverviewSimple v-else-if="mode === 'simple'" key="simple" />
      <OverviewCustom v-else key="custom" v-model:editing="editing" />
    </Transition>
  </div>
</template>

<style scoped>
.page {
  width: 100%;
  padding: 36px clamp(28px, 3vw, 56px) 80px;
}

.page__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px 24px;
  margin-bottom: 28px;
}

.page__tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  max-width: 100%;
}

.greeting {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.greeting__icon {
  width: 22px;
  height: 22px;
  flex: none;
  stroke-width: 1.8;
}

.greeting__icon.is-sun { color: #e9a23b; }
.greeting__icon.is-moon { color: var(--blue-muted); }

.mode-enter-active,
.mode-leave-active {
  transition: opacity 0.18s, transform 0.22s var(--ease-out);
}

.mode-enter-from {
  opacity: 0;
  transform: translateY(6px);
}

.mode-leave-to {
  opacity: 0;
}

@media (max-width: 1023.98px) {
  .page {
    padding: 28px 28px 64px;
  }
}

@media (max-width: 639.98px) {
  .page {
    padding: 20px 14px 56px;
  }
  .greeting {
    font-size: 21px;
  }
  .page__head {
    flex-direction: column;
    align-items: flex-start;
    margin-bottom: 20px;
  }
}

.ov-note {
  font-size: 13px;
  color: var(--status-crit);
}

.ov-wait {
  min-height: 60vh;
}
</style>
