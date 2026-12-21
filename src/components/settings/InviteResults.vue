<script setup>
import { computed } from 'vue'
import { Check, CircleAlert } from 'lucide-vue-next'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import { t } from '@/i18n'

// The result of the invites. If an email was not sent (mail is not set up or the server refused),
// the link is shown once, to be passed on by hand.
const props = defineProps({
  items: { type: Array, required: true }, // { email, sent, url, error }
})
const sent = computed(() => props.items.filter((i) => i.sent))
const manual = computed(() => props.items.filter((i) => !i.sent))
</script>

<template>
  <div class="invres">
    <p v-if="sent.length" class="invres__ok"><Check :size="18" />{{ t('settings.invite.sent', sent.length) }}</p>
    <template v-if="manual.length">
      <p class="invres__warn"><CircleAlert :size="16" />{{ t('settings.invite.byHand') }}</p>
      <ul>
        <li v-for="i in manual" :key="i.id">
          <b>{{ i.email }}</b>
          <span class="invres__link"><code>{{ i.url }}</code><UiCopyButton :text="i.url" compact /></span>
          <small v-if="i.error">{{ t('settings.invite.notSent', { error: i.error }) }}</small>
        </li>
      </ul>
    </template>
    <small>{{ t('settings.invite.sentNote') }}</small>
  </div>
</template>

<style scoped>
.invres {
  display: flex;
  flex-direction: column;
  gap: 12px;
  font-size: 14px;
  line-height: 1.5;
}

.invres p {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.invres svg {
  flex: none;
  margin-top: 2px;
}

.invres__ok svg {
  color: var(--status-ok);
}

.invres__warn svg {
  color: var(--status-warn);
}

.invres ul {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.invres li {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  padding: 10px 12px;
  border-radius: 12px;
  background: var(--color-mist-gray);
}

.invres b {
  font-weight: 500;
}

.invres__link {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.invres code {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.invres small {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}
</style>
