<script setup>
import { computed } from 'vue'
import { ExternalLink } from 'lucide-vue-next'
import { useTelegram } from '@backend/telegram'
import SettingRow from '@/components/settings/SettingRow.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiSwitch from '@/components/ui/UiSwitch.vue'
import { useAction, useLoad } from '@/composables/useAction'
import { t } from '@/i18n'

// Personal Telegram notifications. A bot cannot write first, so the chat is linked:
// open the bot by the link and press Start. Each organization has its own bot.
const on = defineModel({ type: Boolean, default: false })
const { links, waiting, load, start, cancel, unlink } = useTelegram()
const { failed } = useLoad(load)
const { busy, error, run } = useAction()

const linked = computed(() => links.value.some((l) => l.linked))
const stateOf = (l) =>
  l.linked ? (l.username ? t('profile.notify.tgLinked', { name: `@${l.username}` }) : t('profile.notify.tgLinkedNoName')) : l.ready ? t('profile.notify.tgNotLinked') : t('profile.notify.tgNoBot')

async function link(l) {
  if (await run(() => start(l.org))) if (links.value.find((x) => x.org === l.org)?.linked) on.value = true
}
</script>

<template>
  <SettingRow :label="t('profile.notify.telegram')" :hint="linked ? '' : t('profile.notify.telegramNone')">
    <UiSwitch v-model="on" :disabled="!linked && !on" />
  </SettingRow>
  <ul v-if="links.length" class="tglinks">
    <li v-for="l in links" :key="l.org">
      <span class="tglinks__text">
        <b>{{ l.orgName }}</b>
        <small>{{ stateOf(l) }}</small>
      </span>
      <template v-if="waiting?.org === l.org">
        <UiButton as="a" :href="waiting.url" target="_blank" rel="noopener noreferrer" variant="primary" size="sm"><ExternalLink />{{ t('profile.notify.tgOpen') }}</UiButton>
        <UiButton variant="quiet" size="sm" @click="cancel">{{ t('common.cancel') }}</UiButton>
        <small class="tglinks__wait">{{ t('profile.notify.tgWait') }}</small>
      </template>
      <UiButton v-else-if="l.linked" variant="quiet" size="sm" :disabled="busy" @click="run(() => unlink(l.org))">{{ t('profile.notify.tgUnlink') }}</UiButton>
      <UiButton v-else-if="l.ready" variant="ghost" size="sm" :disabled="busy" @click="link(l)">{{ t('profile.notify.tgLink') }}</UiButton>
    </li>
  </ul>
  <p v-if="error || failed" class="tglinks__err" role="alert">{{ error || failed }}</p>
</template>

<style scoped>
.tglinks {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0 0 12px;
  padding: 12px 14px;
  list-style: none;
  border-radius: 12px;
  background: var(--color-fog-white);
}

.tglinks li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.tglinks__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 160px;
  font-size: 13px;
}

.tglinks b {
  font-weight: 500;
}

.tglinks small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.tglinks__wait {
  flex-basis: 100%;
}

.tglinks__err {
  margin-bottom: 10px;
  font-size: 12.5px;
  color: var(--status-crit);
}
</style>
