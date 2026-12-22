<script setup>
import UiCard from '@/components/ui/UiCard.vue'
import UiCardHeader from '@/components/ui/UiCardHeader.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiLinkMore from '@/components/ui/UiLinkMore.vue'
import { computed } from 'vue'
import { useAlerting } from '@backend/alerting'
import { channelType } from '@/lib/channels'
import { stamp } from '@/lib/time'
import { t } from '@/i18n'

// Channels from the notification settings: the enabled ones, with the status of the last send
const al = useAlerting()
const list = computed(() =>
  al.state.channels
    .filter((c) => c.enabled)
    .map((c) => {
      const st = al.channelStatus.value[c.id]
      const ok = st?.last?.status !== 'error'
      return { id: c.id, name: c.name, target: channelType(c.type).target(c.config), ok, error: st?.last?.error, last: st?.last?.ts }
    }),
)
const ok = computed(() => list.value.filter((c) => c.ok).length)
</script>

<template>
  <UiCard class="channels" :aria-label="t('widgets.channels.title')">
    <UiCardHeader :title="t('widgets.channels.title')">
      <span v-if="list.length" class="tnum">{{ ok }} / {{ list.length }}</span>
    </UiCardHeader>
    <p v-if="!al.seesNotify.value || !list.length" class="channels__none">{{ al.seesNotify.value ? t('widgets.channels.none') : t('widgets.channels.noAccess') }}</p>
    <ul v-else class="channels__list">
      <li v-for="c in list" :key="c.id">
        <RouterLink :to="{ path: '/notifications', query: { channel: c.id } }" class="channel">
          <UiStatusDot :status="c.ok ? 'ok' : 'crit'" :label="c.ok ? t('widgets.channels.delivering') : t('widgets.channels.error')" />
          <span class="channel__name">{{ c.name }} <small>{{ c.target }}</small></span>
          <span class="channel__meta" :class="{ 'is-error': !c.ok }">{{ c.ok ? (c.last ? stamp(c.last) : t('widgets.channels.ready')) : c.error }}</span>
        </RouterLink>
      </li>
    </ul>
    <UiLinkMore v-if="al.seesNotify.value" to="/notifications" class="channels__more">{{ list.length ? t('widgets.channels.sendTest') : t('widgets.channels.add') }}</UiLinkMore>
  </UiCard>
</template>

<style scoped>
.channels {
  gap: 10px;
}

.channel {
  display: flex;
  align-items: center;
  gap: 9px;
  min-height: 34px;
  font-size: 13.5px;
}

li + li .channel {
  border-top: 1px solid var(--t-line);
}

.channel__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.channel__name small {
  margin-left: 4px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.channel__meta {
  flex: none;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.channel__meta.is-error {
  color: var(--status-crit);
}

.channel:hover .channel__name {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.channels__more {
  margin-top: auto;
}

.channels__none {
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}
</style>
