<script setup>
import { ref } from 'vue'
import { KeyRound, Trash2, TriangleAlert } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import { useAction } from '@/composables/useAction'
import { num, agoText } from '@/lib/format'
import { richText } from '@/lib/sources'
import { localeTag, t } from '@/i18n'

// Ingest keys: who each was issued to, when data last arrived, revoking and deleting
const props = defineProps({ api: { type: Object, required: true } }) // useIngestKeys()

const confirming = ref(null)
const act = useAction()
async function revoke(key) {
  if (await act.run(() => props.api.revoke(key))) confirming.value = null
}

const date = (ms) => new Date(ms).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric' })
const used = (key) => {
  if (key.revoked) return t('sources.tokens.revoked')
  return key.lastUsedAt == null ? t('sources.tokens.neverUsed') : t('sources.tokens.lastUsed', { when: agoText(key.lastUsedAt) })
}
const rejectedText = ({ points, reason, at }) =>
  t('sources.tokens.rejected', { n: num(points, 0), reason: t(`sources.tokens.reasons.${reason}`), when: agoText(at) }, points)
</script>

<template>
  <div class="keys">
    <p class="keys__hint">
      <template v-for="(part, i) in richText('sources.tokens.header', { header: 'Authorization: Bearer' })" :key="i"><code v-if="part.code">{{ part.code }}</code><template v-else>{{ part.text }}</template></template>
      {{ api.hint }}
    </p>
    <p v-if="act.error.value" class="keys__err" role="alert">{{ act.error.value }}</p>
    <ul v-if="api.keys.value.length" class="keys__list">
      <li v-for="k in api.keys.value" :key="k.id" class="key" :class="{ 'is-revoked': k.revoked }">
        <KeyRound :size="16" class="key__icon" />
        <div class="key__main">
          <b>{{ k.name }}</b>
          <small class="tnum">
            <template v-if="k.kind === 'agent'">{{ t('sources.tokens.agent') }} · </template><code>{{ k.prefix }}…</code> · {{ t('sources.tokens.created', { date: date(k.createdAt) }) }} · {{ used(k) }}
          </small>
          <small v-if="k.rejected && !k.revoked" class="key__rejected"><TriangleAlert :size="12" />{{ rejectedText(k.rejected) }}</small>
        </div>
        <span class="key__project">
          <template v-if="api.projectOf(k)">
            <UiLetterBadge :letter="api.projectOf(k).letter" :tint="api.projectOf(k).tint" size="xs" />
            {{ api.projectOf(k).name }}
          </template>
          <span v-else class="key__none">{{ t('sources.tokens.noProject') }}</span>
        </span>
        <span class="key__users">
          <template v-if="k.sources">
            <RouterLink v-for="s in k.sources" :key="s.id" :to="`/settings/sources/${s.id}`" class="k-chip">{{ s.name }}</RouterLink>
            <small v-if="!k.sources.length">{{ t('sources.tokens.unused') }}</small>
          </template>
        </span>
        <span v-if="api.canEdit(k)" class="key__actions">
          <template v-if="!k.revoked">
            <UiButton v-if="confirming !== k.id" variant="quiet" size="sm" @click="confirming = k.id">{{ t('sources.tokens.revoke') }}</UiButton>
            <UiButton v-else variant="primary" size="sm" :disabled="act.busy.value" @click="revoke(k)">
              {{ k.sources?.length ? t('sources.tokens.revokeConfirm', k.sources.length) : t('sources.tokens.revokeSure') }}
            </UiButton>
          </template>
          <UiButton v-else variant="quiet" size="sm" :title="t('common.delete')" icon-only :disabled="act.busy.value" @click="act.run(() => api.remove(k))"><Trash2 /></UiButton>
        </span>
      </li>
    </ul>
    <p v-else class="keys__empty">{{ t('sources.tokens.empty') }}</p>
  </div>
</template>

<style scoped>
.keys__hint {
  margin-bottom: 12px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.keys__err {
  margin-bottom: 12px;
  font-size: 13px;
  color: var(--status-crit);
}

.keys__empty {
  padding: 32px 16px;
  border-radius: 16px;
  font-size: 13px;
  text-align: center;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
}

code {
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12px;
}

.keys__list {
  margin: 0;
  padding: 0;
  list-style: none;
  border-radius: 16px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
}

.key {
  display: grid;
  grid-template-columns: auto minmax(200px, 1.6fr) minmax(110px, 0.8fr) minmax(0, 1.4fr) auto;
  gap: 14px;
  align-items: center;
  padding: 14px 16px;
}

.key + .key {
  border-top: 1px solid var(--border-hairline);
}

.key.is-revoked .key__main,
.key.is-revoked .key__project,
.key.is-revoked .key__users {
  opacity: 0.5;
}

.key__icon {
  color: var(--color-slate-gray);
}

.key__main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.key__main b {
  font-size: 13.5px;
  font-weight: 500;
  overflow-wrap: anywhere;
}

.key__main small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.key__main .key__rejected {
  display: flex;
  align-items: center;
  gap: 5px;
  color: var(--warn-mid);
}

.key__rejected svg {
  flex: none;
}

.key__project {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}

.key__none {
  font-size: 12px;
  color: var(--warn-mid);
}

.key__users {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.key__users .k-chip {
  text-decoration: none;
}

.key__users small {
  font-size: 12px;
  color: var(--color-ash-gray);
}

@container (max-width: 1100px) {
  .key {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .key__project,
  .key__users {
    grid-column: 2;
  }

  .key__users:empty {
    display: none;
  }

  .key__actions {
    grid-row: 1;
    grid-column: 3;
  }
}
</style>
