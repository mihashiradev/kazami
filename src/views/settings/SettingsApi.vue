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
import { apiExample, useApiTokens } from '@backend/settings'
import { MCP_CLIENTS } from '@/lib/mcp'
import { INSTANCE } from '@/data/instance'
import { timeAgo } from '@/lib/format'
import { localeTag, t } from '@/i18n'

// API tokens for automation: Terraform, CI, scripts.
// Not to be confused with data ingest keys, those live in "Sources".
const api = useApiTokens()
const tokens = api.tokens
const ready = ref(false)
const error = ref('')
async function run(action) {
  error.value = ''
  try {
    return await action()
  } catch (e) {
    error.value = e.text ?? String(e)
  }
}
run(api.load).then(() => (ready.value = true))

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
const busy = ref(false)
async function create() {
  if (!name.value.trim() || busy.value) return
  busy.value = true
  const made = await run(() => api.create({ name: name.value.trim(), scope: scope.value, days: days.value }))
  busy.value = false
  if (!made) return
  created.value = made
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
const used = (tok) =>
  tok.lastUsedAt == null ? t('settings.api.notUsed') : t('settings.api.used', { ago: timeAgo(Math.max(1, Math.round((Date.now() - tok.lastUsedAt) / 60000))) })
const confirmRevoke = ref(null)
function revoke(tok) {
  if (confirmRevoke.value !== tok.id) return (confirmRevoke.value = tok.id)
  run(() => api.revoke(tok))
  confirmRevoke.value = null
}

const hub = computed(() => INSTANCE.publicUrl.replace(/\/$/, ''))
const how = computed(() => apiExample(`${hub.value}/api/v1`))

// AI assistants over MCP
const mcpUrl = computed(() => `${hub.value}/mcp`)
const clientOptions = MCP_CLIENTS.map((c) => ({ value: c.id, label: c.label }))
const client = ref(MCP_CLIENTS[0].id)
const mcp = computed(() => MCP_CLIENTS.find((c) => c.id === client.value))
</script>

<template>
  <div class="spage">
    <SettingsSection :title="t('settings.nav.api')" class="is-full">
      <template #description>
        <i18n-t keypath="settings.api.description">
          <template #link><RouterLink to="/settings/sources?tab=tokens" class="api__link">{{ t('settings.api.sourcesLink') }}</RouterLink></template>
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
            <UiButton variant="primary" size="sm" :disabled="!name.trim() || busy" @click="create">{{ t('common.create') }}</UiButton>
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

      <p v-if="error" class="spage__err" role="alert">{{ error }}</p>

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
      <p v-else-if="ready && !error" class="spage__muted">{{ t('settings.api.none') }}</p>
    </SettingsSection>

    <SettingsSection class="is-full" :title="t('settings.api.howTitle')" :description="how.description">
      <UiCodeBlock :code="how.code" lang="shell" :title="how.title" />
    </SettingsSection>

    <SettingsSection class="is-full" :title="t('settings.api.mcpTitle')" :description="t('settings.api.mcpDescription', { url: mcpUrl, scope: SCOPES.read.label })">
      <UiSegmented v-model="client" class="mcp__client" :options="clientOptions" size="sm" :label="t('settings.api.mcpClient')" />
      <UiCodeBlock :code="mcp.code(mcpUrl)" :lang="mcp.file ? 'json' : 'shell'" :title="mcp.file ? t('settings.api.mcpFile', { file: mcp.file }) : t('settings.api.mcpTerminal')" />
      <i18n-t keypath="settings.api.mcpData" tag="p" class="spage__muted">
        <template #link><RouterLink to="/settings/ai" class="api__link">Kazami AI</RouterLink></template>
      </i18n-t>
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

.mcp__client {
  align-self: flex-start;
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
  color: var(--warn-deep);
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
  color: var(--warn-mid);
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
