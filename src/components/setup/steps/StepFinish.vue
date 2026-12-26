<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowRight, Boxes, Check, CircleAlert, LoaderCircle, Rocket, Server } from 'lucide-vue-next'
import KazamiMarkDraw from '@/components/brand/KazamiMarkDraw.vue'
import SetupSummary from '@/components/setup/SetupSummary.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { useSetup } from '@/composables/useSetup'
import { INSTANCE } from '@/data/instance'
import { pages } from '@backend/pages'
import { t } from '@/i18n'

// Launch: a summary, then the hub applies the settings one by one, and the owner signs in to Kazami
const emit = defineEmits(['phase'])
const setup = useSetup()
const { draft, doneTasks, failure, ownerName } = setup
const router = useRouter()

const phase = ref('review') // review | applying | done

const labelOf = (id) =>
  t(`setup.finish.tasks.${id}`, { name: draft.org.name.trim(), email: draft.owner.email.trim() })
const doneCount = computed(() => setup.tasks.filter((id) => doneTasks.has(id)).length)
const progress = computed(() => doneCount.value / setup.tasks.length)
const canAddHost = !!pages.hosts
// The agent next to the hub is already running: the first host will appear by itself
const doneText = !canAddHost ? 'doneTextPlain' : INSTANCE.localAgent ? 'doneTextAgent' : 'doneText'

async function start() {
  phase.value = 'applying'
  emit('phase', 'applying')
  phase.value = (await setup.apply()) ? 'done' : 'review'
  emit('phase', phase.value)
}

function leave(path) {
  setup.clear()
  router.replace(path)
}
</script>

<template>
  <section class="su-step finish">
    <Transition name="su-swap" mode="out-in">
      <!-- Summary and launch -->
      <div v-if="phase !== 'done'" key="run" class="su-step">
        <header class="su-head">
          <h1>{{ t('setup.finish.title') }}</h1>
          <p class="su-lead">{{ t('setup.finish.lead') }}</p>
        </header>

        <div class="su-card su-only-narrow"><SetupSummary /></div>

        <div class="su-card">
          <div class="bar" :style="{ '--p': progress }"><i /></div>
          <ol class="tasks">
            <li v-for="(task, i) in setup.tasks" :key="task" class="task" :class="{ 'is-done': i < doneCount, 'is-run': phase === 'applying' && i === doneCount }">
              <span class="task__dot">
                <Transition name="task" mode="out-in">
                  <Check v-if="i < doneCount" key="ok" :size="13" :stroke-width="3" />
                  <LoaderCircle v-else-if="phase === 'applying' && i === doneCount" key="run" :size="13" class="task__spin" />
                  <span v-else key="n" class="tnum">{{ i + 1 }}</span>
                </Transition>
              </span>
              <span class="task__label">{{ labelOf(task) }}</span>
            </li>
          </ol>
          <p v-if="failure" class="su-warn" role="alert"><CircleAlert :size="15" />{{ failure }}</p>
          <UiButton variant="primary" class="finish__go" :disabled="phase === 'applying'" @click="start">
            <LoaderCircle v-if="phase === 'applying'" class="task__spin" />
            <Rocket v-else />
            {{ phase === 'applying' ? t('setup.finish.applying') : t('setup.finish.apply') }}
          </UiButton>
        </div>
      </div>

      <!-- Done -->
      <div v-else key="done" class="done">
        <span class="done__mark">
          <span class="done__ring" aria-hidden="true" />
          <span class="done__ring is-late" aria-hidden="true" />
          <KazamiMarkDraw :delay="0.05" />
        </span>
        <h1>{{ t('setup.finish.doneTitle') }}</h1>
        <p class="su-lead">{{ t(`setup.finish.${doneText}`, { name: ownerName }) }}</p>
        <div class="done__actions">
          <UiButton v-if="canAddHost && !INSTANCE.localAgent" variant="primary" @click="leave({ path: '/hosts', query: { add: '1' } })"><Server />{{ t('setup.finish.addHost') }}</UiButton>
          <UiButton v-if="draft.clusters" variant="ghost" @click="leave({ path: '/clusters', query: { add: '1' } })"><Boxes />{{ t('clusters.connect.action') }}</UiButton>
          <UiButton :variant="canAddHost && !INSTANCE.localAgent ? 'ghost' : 'primary'" @click="leave('/')">{{ t('setup.finish.openOverview') }}<ArrowRight /></UiButton>
        </div>
      </div>
    </Transition>
  </section>
</template>

<style scoped>
.bar {
  height: 4px;
  overflow: hidden;
  border-radius: 9999px;
  background: var(--line);
}

.bar i {
  display: block;
  width: 100%;
  height: 100%;
  border-radius: inherit;
  background: var(--color-ink-black);
  transform: scaleX(var(--p));
  transform-origin: left;
  transition: transform 0.45s var(--ease-out);
}

.tasks {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.task {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 7px 0;
  font-size: 14px;
  color: var(--color-slate-gray);
  transition: color 0.3s;
}

.task.is-run,
.task.is-done {
  color: var(--color-ink-black);
}

.task__dot {
  display: grid;
  flex: none;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  font-size: 11.5px;
  color: var(--color-slate-gray);
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1.5px var(--line-strong);
  transition: background 0.3s, color 0.3s, box-shadow 0.3s;
}

.task.is-run .task__dot {
  color: var(--color-ink-black);
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.task.is-done .task__dot {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
  box-shadow: none;
  animation: task-pop 0.4s cubic-bezier(0.3, 1.6, 0.5, 1);
}

@keyframes task-pop {
  from {
    transform: scale(0.6);
  }
}

.task__spin {
  animation: su-spin 0.9s linear infinite;
}

.task-enter-active {
  transition: opacity 0.15s, transform 0.25s cubic-bezier(0.3, 1.5, 0.5, 1);
}

.task-leave-active {
  transition: opacity 0.08s;
}

.task-enter-from {
  opacity: 0;
  transform: scale(0.5);
}

.task-leave-to {
  opacity: 0;
}

.finish__go {
  align-self: flex-start;
  height: 42px;
  padding: 0 22px;
}

/* ——— Done ——— */
.done {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 14px;
  padding-top: 4vh;
}

.done__mark {
  position: relative;
  display: grid;
  place-items: center;
  margin-bottom: 12px;
  font-size: 88px;
  color: var(--color-ink-black);
}

/* Circles spread out from the logo, like a signal from the new hub */
.done__ring {
  position: absolute;
  inset: -6px;
  border-radius: 34%;
  box-shadow: 0 0 0 1.5px var(--color-ink-black);
  opacity: 0;
  animation: ring 2.4s var(--ease-out) 0.9s infinite;
}

.done__ring.is-late {
  animation-delay: 2.1s;
}

@keyframes ring {
  0% {
    opacity: 0.35;
    transform: scale(1);
  }

  100% {
    opacity: 0;
    transform: scale(1.9);
  }
}

.done h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: clamp(34px, 4vw, 48px);
  font-weight: 400;
  letter-spacing: -0.6px;
  animation: su-rise 0.6s var(--ease-out) 0.7s both;
}

.done .su-lead {
  animation: su-rise 0.6s var(--ease-out) 0.85s both;
}

.done__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 8px;
  animation: su-rise 0.6s var(--ease-out) 1s both;
}

.done__actions :deep(.ui-btn) {
  height: 42px;
  padding: 0 20px;
}

@media (prefers-reduced-motion: reduce) {
  .done__ring {
    display: none;
  }
}
</style>
