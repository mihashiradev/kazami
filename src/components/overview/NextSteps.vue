<script setup>
import { computed, onMounted } from 'vue'
import { ArrowUpRight, BellRing, Check, DatabaseBackup, KeyRound, Mail, Server, Sparkles, X } from 'lucide-vue-next'
import { useNextSteps } from '@backend/nextSteps'
import { orgPref } from '@backend/prefs'
import UiButton from '@/components/ui/UiButton.vue'
import { usePreference } from '@/composables/usePreference'
import { t } from '@/i18n'

// What else to set up: what the wizard does not ask at startup. Disappears when all is done or hidden
const props = defineProps({ hosts: { type: Number, required: true } })
const { on, canEdit, load } = useNextSteps()
const hidden = usePreference(orgPref('nextStepsHidden'), false)

const ALL = [
  { id: 'hosts', icon: Server, to: '/hosts?add=1' },
  { id: 'channel', icon: BellRing, to: '/notifications' },
  { id: 'mail', icon: Mail, to: '/settings' },
  { id: 'backups', icon: DatabaseBackup, to: '/settings/data' },
  { id: 'sso', icon: KeyRound, to: '/settings/sso' },
  { id: 'ai', icon: Sparkles, to: '/settings/ai' },
]
const steps = computed(() => {
  const done = { ...on, hosts: props.hosts > 1 }
  return ALL.filter((s) => s.id in done).map((s) => ({ ...s, done: done[s.id] }))
})
const doneCount = computed(() => steps.value.filter((s) => s.done).length)
const shown = computed(() => canEdit.value && !hidden.value && 'mail' in on && doneCount.value < steps.value.length)

onMounted(() => canEdit.value && !hidden.value && load())
</script>

<template>
  <section v-if="shown" class="next" :aria-label="t('overview.next.title')">
    <header class="next__head">
      <h2>{{ t('overview.next.title') }}</h2>
      <span class="next__count tnum">{{ t('overview.next.count', { n: doneCount, total: steps.length }) }}</span>
      <UiButton variant="quiet" size="sm" class="next__hide" @click="hidden = true"><X />{{ t('overview.next.hide') }}</UiButton>
    </header>
    <ul class="next__list">
      <li v-for="s in steps" :key="s.id">
        <RouterLink :to="s.to" class="next__item" :class="{ 'is-done': s.done }">
          <span class="next__icon"><Check v-if="s.done" :size="15" :stroke-width="2.6" /><component :is="s.icon" v-else :size="15" /></span>
          <span class="next__text">
            <b>{{ t(`overview.next.${s.id}.title`) }}</b>
            <small>{{ s.done ? t('overview.next.done') : t(`overview.next.${s.id}.text`) }}</small>
          </span>
          <ArrowUpRight :size="14" class="next__go" aria-hidden="true" />
        </RouterLink>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.next {
  margin-bottom: 24px;
  padding: 18px 20px 20px;
  border-radius: 20px;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.next__head {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
}

.next__head h2 {
  font-size: 15px;
  font-weight: 500;
}

.next__count {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.next__hide {
  margin-left: auto;
}

.next__list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 8px;
}

.next__item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  height: 100%;
  padding: 12px;
  border-radius: 14px;
  background: var(--surface-card-mist);
  transition: background 0.15s;
}

.next__item:hover {
  background: var(--hover-bg);
}

.next__icon {
  display: grid;
  flex: none;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 9px;
  background: var(--color-paper-white);
}

.next__text {
  flex: 1;
  min-width: 0;
}

.next__text b {
  display: block;
  font-size: 13.5px;
  font-weight: 500;
}

.next__text small {
  font-size: 12.5px;
  line-height: 1.4;
  color: var(--color-slate-gray);
}

.next__item.is-done .next__icon {
  color: var(--status-ok);
}

.next__item.is-done b {
  color: var(--color-slate-gray);
}

.next__go {
  flex: none;
  margin-top: 2px;
  color: var(--color-ash-gray);
}

@media (max-width: 639.98px) {
  .next {
    padding: 14px;
  }

  .next__item {
    align-items: center;
    padding: 8px 12px;
  }

  .next__text small {
    display: none;
  }
}
</style>
