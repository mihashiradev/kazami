<script setup>
import { computed, nextTick, ref } from 'vue'
import { Braces, Plus, TriangleAlert } from 'lucide-vue-next'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCodeBlock from '@/components/ui/UiCodeBlock.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useSettings } from '@/composables/useSettings'
import { timeAgo } from '@/lib/format'
import { localeTag, t } from '@/i18n'

// API tokens for automation: Terraform, CI, scripts.
// Not to be confused with data ingest keys, those live in "Sources".
const st = useSettings()
const tokens = computed(() => st.state.apiTokens)

const SCOPES = {
  read: { label: t('settings.api.scopeRead'), tone: 'muted', hint: t('settings.api.scopeReadHint') },
  write: { label: t('settings.api.scopeWrite'), tone: 'warn', hint: t('settings.api.scopeWriteHint') },
  admin: { label: t('settings.api.scopeAdmin'), tone: 'crit', hint: t('settings.api.scopeAdminHint') },
}
const scopeOptions = Object.entries(SCOPES).map(([value, s]) => ({ value, label: s.label }))
const expiryOptions = [
  { value: 30, label: t('settings.api.days', 30) },
  { value: 90, label: t('settings.api.days', 90) },
  { value: 365, label: t('settings.api.year') },
  { value: 0, label: t('settings.api.noExpiry') },
]

const creating = ref(false)
const name = ref('')
const scope = ref('read')
const days = ref(90)
const created = ref(null)
const nameInput = ref(null)
async function start() {
  creating.value = true
  created.value = null
  name.value = ''
  scope.value = 'read'
  days.value = 90
  await nextTick()
  nameInput.value?.focus()
}
function create() {
  if (!name.value.trim()) return
  created.value = st.createToken({ name: name.value, scope: scope.value, days: days.value })
  creating.value = false
}

const DAY = 86400000
const date = (ms) => new Date(ms).toLocaleDateString(localeTag(), { day: 'numeric', month: 'short', year: 'numeric' })
const expiry = (tok) => {
  if (!tok.expiresAt) return { text: t('settings.api.neverExpires'), tone: 'warn' }
  const d = Math.ceil((tok.expiresAt - Date.now()) / DAY)
  if (d <= 0) return { text: t('settings.api.expired'), tone: 'crit' }
  if (d <= 14) return { text: t('settings.api.expiresIn', { n: d }), tone: 'warn' }
  return { text: t('settings.api.until', { date: date(tok.expiresAt) }), tone: '' }
}
const used = (tok) => (tok.lastUsedMin == null ? t('settings.api.notUsed') : t('settings.api.used', { ago: timeAgo(Math.max(1, tok.lastUsedMin)) }))
const confirmRevoke = ref(null)
function revoke(tok) {
  if (confirmRevoke.value !== tok.id) return (confirmRevoke.value = tok.id)
  st.revokeToken(tok)
  confirmRevoke.value = null
}

const apiBase = computed(() => `${st.state.org.publicUrl.replace(/\/$/, '')}/api/v1`)
const example = computed(
  () => `curl -H "Authorization: Bearer $KAZAMI_TOKEN" \\
  "${apiBase.value}/query?query=host_cpu_usage_percent{project=\\"prod\\"}"`,
)
</script>

<template>
  <div class="spage">
    <SettingsSection :title="t('settings.nav.api')" class="is-full">
      <template #description>
        <i18n-t keypath="settings.api.description">
          <template #link><RouterLink to="/sources?tab=tokens" class="api__link">{{ t('settings.api.sourcesLink') }}</RouterLink></template>
        </i18n-t>
      </template>
      <template #actions>
        <UiButton v-if="!creating" variant="primary" size="sm" @click="start"><Plus />{{ t('settings.api.newToken') }}</UiButton>
      </template>

      <Transition name="drop">
        <div v-if="creating" class="newtok">
          <label class="k-field">
            <span>{{ t('settings.api.purpose') }}</span>
            <input ref="nameInput" v-model="name" class="k-input" :placeholder="t('settings.api.purposePlaceholder')" maxlength="48" @keydown.enter="create" />
          </label>
          <div class="k-field">
            <span>{{ t('settings.api.scope') }}</span>
            <UiSegmented v-model="scope" :options="scopeOptions" size="sm" :label="t('settings.api.scopeAria')" />
            <small>{{ SCOPES[scope].hint }}</small>
          </div>
          <label class="k-field newtok__exp">
            <span>{{ t('settings.api.expiry') }}</span>
            <UiSelect v-model="days" :options="expiryOptions" />
          </label>
          <div class="newtok__actions">
            <UiButton variant="primary" size="sm" :disabled="!name.trim()" @click="create">{{ t('common.create') }}</UiButton>
            <UiButton variant="quiet" size="sm" @click="creating = false">{{ t('common.cancel') }}</UiButton>
          </div>
        </div>
      </Transition>

      <Transition name="drop">
        <div v-if="created" class="fresh">
          <p><TriangleAlert :size="15" />{{ t('settings.api.copyNow', { name: created.token.name }) }}</p>
          <div class="fresh__secret">
            <code>{{ created.secret }}</code>
            <UiCopyButton :text="created.secret" />
          </div>
          <UiButton variant="ghost" size="sm" @click="created = null">{{ t('settings.api.savedIt') }}</UiButton>
        </div>
      </Transition>

      <ul v-if="tokens.length" class="spage__list">
        <li v-for="tok in tokens" :key="tok.id" class="tok">
          <Braces :size="16" class="tok__icon" />
          <div class="tok__main">
            <b>{{ tok.name }} <UiBadge :tone="SCOPES[tok.scope].tone">{{ SCOPES[tok.scope].label }}</UiBadge></b>
            <small class="tnum">
              <code>{{ tok.prefix }}…</code> · {{ tok.createdBy }}, {{ date(tok.createdAt) }} · {{ used(tok) }}
            </small>
          </div>
          <span class="tok__exp tnum" :class="expiry(tok).tone && `is-${expiry(tok).tone}`">{{ expiry(tok).text }}</span>
          <UiButton :variant="confirmRevoke === tok.id ? 'primary' : 'quiet'" size="sm" @click="revoke(tok)">
            {{ confirmRevoke === tok.id ? t('settings.api.confirmRevoke') : t('settings.api.revoke') }}
          </UiButton>
        </li>
      </ul>
      <p v-else class="spage__muted">{{ t('settings.api.none') }}</p>
    </SettingsSection>

    <SettingsSection class="is-full" :title="t('settings.api.howTitle')" :description="t('settings.api.howDescription', { url: apiBase })">
      <UiCodeBlock :code="example" lang="shell" :title="t('settings.api.example')" />
    </SettingsSection>
  </div>
</template>

<style scoped src="./page.css"></style>
<style scoped>
.api__link {
  color: var(--color-ink-black);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.newtok {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 14px 16px;
  padding: 16px;
  border-radius: 14px;
  background: var(--color-paper-white);
}

.newtok .k-input {
  background: var(--surface-card-mist) !important;
}

.newtok > .k-field:first-child {
  flex: 1 1 220px;
}

.newtok > .k-field:nth-child(2) {
  flex: none;
  max-width: 100%;
}

.newtok__exp {
  flex: 0 1 150px;
}

.newtok__actions {
  display: flex;
  flex-basis: 100%;
  gap: 6px;
}

.fresh {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
  padding: 16px;
  border-radius: 14px;
  background: color-mix(in srgb, var(--status-warn) 12%, var(--color-paper-white));
}

.fresh p {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: #6b4513;
}

.fresh__secret {
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: 100%;
  padding: 6px 6px 6px 12px;
  border-radius: 10px;
  background: var(--color-paper-white);
}

.fresh__secret code {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.drop-enter-active,
.drop-leave-active {
  transition: opacity 0.2s, transform 0.25s var(--ease-out);
}

.drop-enter-from,
.drop-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

.tok {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  align-items: center;
  gap: 14px;
  padding: 12px 10px 12px 16px;
}

.tok__icon {
  color: var(--color-slate-gray);
}

.tok__main {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.tok__main b {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 500;
}

.tok__main small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

.tok__exp {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.tok__exp.is-warn {
  color: #a8691a;
}

.tok__exp.is-crit {
  color: var(--status-crit);
}

@container (max-width: 760px) {
  .tok {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .tok__exp {
    grid-column: 2;
    grid-row: 2;
  }
}
</style>
