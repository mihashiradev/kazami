<script setup>
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { Link2 } from 'lucide-vue-next'
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiTag from '@/components/ui/UiTag.vue'
import UiAutoHeight from '@/components/ui/UiAutoHeight.vue'
import { useSources } from '@backend/sources'
import { useProjects } from '@backend/projects'
import { timeAgo } from '@/lib/format'
import { signalLabel } from '@/lib/sources'
import { t } from '@/i18n'

// Unknown sources matter more than the rest, so the card opens on them.
// When there are no unknown ones, it shows all sources.
const PROTOCOL = { otlp: 'OTLP', scrape: 'Prometheus', remote_write: 'remote_write', syslog: 'Syslog' }
const LIMIT = 4

const store = useSources()
const { projects } = useProjects()
const projectById = (id) => projects.value.find((p) => p.id === id)
const all = computed(() => store.sources.value.filter((s) => s.status !== 'paused' && s.status !== 'revoked'))
const unknown = computed(() => all.value.filter((s) => !s.project))
const hasUnknown = computed(() => unknown.value.length > 0)
const picked = ref('unknown')
const mode = computed({ get: () => (hasUnknown.value ? picked.value : 'all'), set: (v) => (picked.value = v) })
const modeOptions = computed(() => [
  { value: 'unknown', label: t('widgets.sources.unknownN', { n: unknown.value.length }) },
  { value: 'all', label: t('widgets.sources.allN', { n: all.value.length }) },
])

const isStale = (s) => s.status === 'stale'
const statusOf = (s) => (isStale(s) ? 'crit' : s.project ? 'ok' : 'warn')
// On top is what needs action: silent ones, then unknown ones
const rank = (s) => (isStale(s) ? 0 : s.project ? 2 : 1)

const list = computed(() => {
  const src = mode.value === 'unknown' ? unknown.value : all.value
  return [...src].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name))
})
const shown = computed(() => list.value.slice(0, LIMIT))
const hidden = computed(() => list.value.length - shown.value.length)

const title = computed(() => (mode.value === 'unknown' ? t('widgets.sources.unknownTitle') : t('nav.sources')))
const moreLink = computed(() => (mode.value === 'unknown' ? '/settings/sources?state=unknown' : '/settings/sources'))
const moreText = computed(() =>
  hidden.value > 0 ? t('widgets.sources.more', { n: hidden.value }) : mode.value === 'unknown' ? t('widgets.sources.allUnknown') : t('widgets.sources.allSources'),
)
</script>

<template>
  <UiCard class="sources" :aria-label="t('widgets.sources.label')">
    <UiCardHeader>
      <template #title>
        <Transition name="src-title" mode="out-in">
          <span :key="title">{{ title }}</span>
        </Transition>
      </template>
      <UiSegmented v-if="hasUnknown" v-model="mode" :options="modeOptions" size="sm" :label="t('widgets.sources.which')" />
    </UiCardHeader>

    <UiAutoHeight>
      <Transition name="src-swap" mode="out-in">
        <div :key="mode" class="sources__body">
          <p v-if="mode === 'unknown'" class="sources__why">
            {{ t('widgets.sources.why') }}
          </p>

          <p v-if="!shown.length" class="sources__why">{{ t('widgets.sources.none') }}</p>
          <ul v-else class="sources__list">
            <li v-for="s in shown" :key="s.id" class="sources__item">
              <UiStatusDot :status="statusOf(s)" class="sources__dot" />

              <div class="sources__info">
                <div class="sources__name">
                  {{ s.name }}
                  <span class="sources__proto">{{ PROTOCOL[s.kind] }}</span>
                </div>

                <div class="sources__meta sources__meta--wrap">
                  <template v-if="projectById(s.project)">
                    <UiLetterBadge :letter="projectById(s.project).letter" :tint="projectById(s.project).tint" size="xs" />
                    {{ projectById(s.project).name }} ·
                  </template>
                  <span v-else-if="!s.project && mode === 'all'" class="sources__noproject">{{ t('widgets.sources.noProject') }} ·</span>
                  <span class="tnum">{{ s.addr }}</span>
                </div>

                <div class="sources__meta" :class="{ 'is-stale': isStale(s) }">
                  {{ s.signals.map(signalLabel).join(', ') }} ·
                  {{ isStale(s) ? t('widgets.sources.stale', { n: s.lastMin }) : timeAgo(s.lastMin) }}
                </div>

                <div v-if="s.tags.length" class="sources__tags">
                  <UiTag v-for="tag in s.tags" :key="tag" :tag="tag" />
                </div>
              </div>

              <UiButton
                v-if="!s.project"
                :as="RouterLink"
                :to="`/settings/sources/${s.id}`"
                variant="ghost"
                size="sm"
                class="sources__bind"
              >
                <Link2 :size="14" aria-hidden="true" />
                {{ t('widgets.sources.bind') }}
              </UiButton>
            </li>
          </ul>
        </div>
      </Transition>
    </UiAutoHeight>

    <UiLinkMore :to="moreLink" class="sources__more">{{ moreText }}</UiLinkMore>
  </UiCard>
</template>

<style scoped>
.sources {
  container-type: inline-size;
  gap: 12px;
}

.sources__why {
  margin-bottom: 4px;
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.sources__item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 0;
}

.sources__item + .sources__item {
  border-top: 1px solid var(--t-line, var(--line));
}

.sources__dot {
  margin-top: 6px;
}

.sources__info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.sources__name {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  font-weight: 500;
}

.sources__proto {
  padding: 0 6px;
  border-radius: 9999px;
  font-size: 10.5px;
  font-weight: 450;
  line-height: 16px;
  color: var(--color-slate-gray);
  background: rgb(var(--tone) / 0.06);
}

.sources__meta {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  font-size: 12px;
  color: var(--color-ash-gray);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sources__meta--wrap {
  flex-wrap: wrap;
  white-space: normal;
}

.sources__meta.is-stale {
  color: var(--status-crit);
}

.sources__noproject {
  color: var(--status-warn);
}

.sources__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 4px;
}

.sources__bind {
  flex: none;
  gap: 5px;
  margin-top: 2px;
}

.sources__more {
  margin-top: auto;
}

.src-title-enter-active,
.src-title-leave-active,
.src-swap-enter-active,
.src-swap-leave-active {
  transition: opacity 0.16s ease, transform 0.22s var(--ease-out);
}

.src-title-enter-from,
.src-swap-enter-from {
  opacity: 0;
  transform: translateY(4px);
}

.src-title-leave-to,
.src-swap-leave-to {
  opacity: 0;
}

/* Narrow card: the button moves below the source description */
@container (max-width: 300px) {
  .sources__item {
    flex-wrap: wrap;
  }
  .sources__bind {
    margin-left: 17px;
  }
}
</style>
