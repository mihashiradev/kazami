<script setup>
import { computed } from 'vue'
import { Lock } from 'lucide-vue-next'
import { STEPS, useSetup } from '@/composables/useSetup'
import { ENV, INSTANCE } from '@/data/instance'
import { PROVIDERS } from '@/data/s3'
import { modelBy } from '@/data/llm'
import { t } from '@/i18n'

// Setup summary: what is already set. Rows of steps not reached yet are pale;
// a new value is briefly highlighted.
const { draft } = useSetup()
const reached = (id) => draft.reached >= STEPS.indexOf(id)

const SSO_NAMES = { keycloak: 'Keycloak', okta: 'Okta', entra: 'Entra ID', google: 'Google', authentik: 'authentik', other: 'OIDC' }
const days = (n) => t('settings.daysShort', { n })

const rows = computed(() => {
  const d = draft
  const off = t('setup.summary.off')
  return [
    { id: 'address', label: t('setup.summary.address'), value: INSTANCE.publicUrl.replace(/^https?:\/\//, ''), sub: ENV.url, env: true },
    { id: 'key', label: t('setup.summary.key'), value: `AES-256 · ${INSTANCE.secretKey.fingerprint}`, sub: ENV.key, env: true },
    { id: 'org', step: 'org', typed: true, label: t('setup.summary.org'), value: d.org.name.trim(), sub: d.org.slug && `${d.org.slug} · ${d.org.timezone}` },
    { id: 'owner', step: 'owner', typed: true, label: t('setup.summary.owner'), value: d.owner.name.trim(), sub: d.owner.email.trim() },
    {
      id: 'signin',
      step: 'signin',
      label: t('setup.summary.signin'),
      value: d.signin.sso ? t('setup.summary.passwordSso', { provider: SSO_NAMES[d.signin.provider] }) : t('setup.summary.passwordOnly'),
      sub: d.signin.sso && d.signin.domains.length ? d.signin.domains.join(', ') : '',
    },
    { id: 'mail', step: 'mail', label: t('setup.summary.mail'), value: d.mail.enabled ? d.mail.host : off, typed: d.mail.enabled, sub: d.mail.enabled && d.mail.from, off: !d.mail.enabled },
    {
      id: 'retention',
      step: 'data',
      label: t('setup.summary.retention'),
      value: t('setup.summary.retentionValue', { m: days(d.data.retention.metrics), l: days(d.data.retention.logs) }),
    },
    { id: 'starters', step: 'data', label: t('setup.summary.starters'), value: d.data.starters ? t('setup.summary.startersOn') : off, off: !d.data.starters },
    {
      id: 'backups',
      step: 'data',
      label: t('setup.summary.backups'),
      value: d.data.backups ? PROVIDERS.find((p) => p.id === d.data.storage.provider)?.name : off,
      sub: d.data.backups && d.data.storage[d.data.storage.provider].bucket,
      off: !d.data.backups,
    },
    { id: 'ai', step: 'ai', label: t('setup.summary.ai'), value: d.ai.enabled ? modelBy(d.ai.provider, d.ai.model)?.name ?? d.ai.model : off, off: !d.ai.enabled },
  ].map((r) => {
    const pending = r.step && !reached(r.step)
    // Text fields are not redrawn on every letter, only when a row gets filled or turns on
    const key = pending ? 'pending' : r.typed ? (r.value ? 'set' : 'empty') : r.value
    return { ...r, pending, key }
  })
})
</script>

<template>
  <section class="sum">
    <h2>{{ t('setup.summary.title') }}</h2>
    <ul class="sum__list">
      <li v-for="(r, i) in rows" :key="r.id" class="sum__row" :class="{ 'is-pending': r.pending, 'is-off': r.off, 'is-env': r.env }" :style="{ '--i': i }">
        <span class="sum__label">{{ r.label }}</span>
        <span class="sum__value">
          <Transition name="sum-val" mode="out-in">
            <span :key="r.key" class="sum__main">{{ r.pending ? t('setup.summary.later') : r.value || '—' }}</span>
          </Transition>
          <small v-if="!r.pending && r.sub" class="sum__sub">
            <Lock v-if="r.env" :size="11" />{{ r.sub }}<template v-if="r.env"> · {{ t('setup.summary.fromEnv') }}</template>
          </small>
        </span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.sum {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.sum h2 {
  font-family: Georgia, ui-serif, serif;
  font-size: 22px;
  font-weight: 400;
  letter-spacing: -0.3px;
}

.sum__list {
  display: flex;
  flex-direction: column;
}

.sum__row {
  display: grid;
  grid-template-columns: minmax(84px, 0.6fr) minmax(0, 1.4fr);
  gap: 12px;
  padding: 11px 0;
  border-top: 1px solid rgb(0 0 0 / 0.06);
  animation: sum-in 0.5s var(--ease-out) both;
  animation-delay: calc(var(--i) * 0.04s + 0.15s);
}

.sum__row:first-child {
  border-top: 0;
}

@keyframes sum-in {
  from {
    opacity: 0;
    transform: translateY(6px);
  }
}

.sum__label {
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.sum__value {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.sum__main {
  overflow: hidden;
  font-size: 13.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
  transition: color 0.3s;
}

.sum__sub {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-ash-gray);
}

.sum__row.is-pending .sum__main,
.sum__row.is-off .sum__main {
  color: var(--color-ash-gray);
}

.sum__row.is-pending .sum__main {
  font-style: italic;
}

/* A new value: slides in and is briefly highlighted */
.sum-val-enter-active {
  transition: opacity 0.25s, transform 0.3s var(--ease-out);
  animation: sum-flash 1s var(--ease-out);
}

.sum-val-leave-active {
  transition: opacity 0.12s;
}

.sum-val-enter-from {
  opacity: 0;
  transform: translateX(6px);
}

.sum-val-leave-to {
  opacity: 0;
}

@keyframes sum-flash {
  0%,
  30% {
    background: color-mix(in srgb, var(--series-1) 22%, transparent);
  }
}

.sum__main {
  border-radius: 4px;
}
</style>
