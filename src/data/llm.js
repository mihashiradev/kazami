// LLM providers for Kazami AI and the models the hub can use.
// llmModels.json is built from the hub's catalog: KAZAMI_UPDATE=1 go test ./internal/llm
// quality — how well the model copes with investigating incidents:
// writing PromQL, matching metrics with logs, drawing conclusions without making things up.
import CATALOG from './llmModels.json'
import { num } from '@/lib/format'
import { t } from '@/i18n'

export const PROVIDERS = [
  { id: 'anthropic', name: 'Anthropic', hint: t('llm.providers.anthropic'), keyPrefix: 'sk-ant-', keyPlaceholder: 'sk-ant-…' },
  { id: 'openai', name: 'OpenAI', hint: t('llm.providers.openai'), keyPrefix: 'sk-', keyPlaceholder: 'sk-…' },
  { id: 'google', name: 'Google', hint: t('llm.providers.google'), keyPrefix: '', keyPlaceholder: t('llm.providers.key') },
  {
    id: 'local',
    name: t('llm.providers.localName'),
    hint: t('llm.providers.local'),
    keyPrefix: '',
    keyPlaceholder: t('llm.providers.keyOptional'),
    baseUrl: true,
  },
]
export const providerById = (id) => PROVIDERS.find((p) => p.id === id)

/** Key format check; the real one is done by the hub with a request to the provider */
export function keyError(providerId, key) {
  const p = providerById(providerId)
  const k = key.trim()
  if (!k) return providerId === 'local' ? null : t('settings.ai.keyEmpty')
  if (/\s/.test(k)) return t('settings.ai.keySpaces')
  if (p.keyPrefix && !k.startsWith(p.keyPrefix)) return t('settings.ai.keyPrefix', { provider: p.name, prefix: p.keyPrefix })
  if (k.length < 20) return t('settings.ai.keyShort')
  return null
}

const quality = (key, tone) => ({ label: t(`llm.quality.${key}.label`), tone, text: t(`llm.quality.${key}.text`) })
export const QUALITY = {
  high: quality('high', 'ok'),
  mid: quality('mid', 'warn'),
  low: quality('low', 'crit'),
}

const usd = (v) => `$${num(v, Number.isInteger(v) ? 0 : 2)}`

/** A model from the hub's catalog with labels: speed and price of a million tokens */
export const modelView = (m) => ({
  ...m,
  speed: t(`llm.speed.${m.speed}`),
  cost: m.provider === 'local' ? t('llm.ownHardware') : t('llm.price', { input: usd(m.inputUsd), output: usd(m.outputUsd) }),
})
/** Models of cloud providers. Only your own server knows its models */
export const MODELS = CATALOG.map(modelView)
export const modelBy = (provider, id) => MODELS.find((m) => m.provider === provider && m.id === id) ?? null
export const modelName = (provider, id) => modelBy(provider, id)?.name ?? id
/** Names by id: the model that answered may have changed since */
export const modelNames = Object.fromEntries(MODELS.map((m) => [m.id, m.name]))
