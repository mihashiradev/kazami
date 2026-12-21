// LLM providers for Kazami AI and the models the hub can use.
// In a real hub the model list comes from the provider; this one is for the demo.
// quality — how well the model copes with investigating incidents:
// writing PromQL, matching metrics with logs, drawing conclusions without making things up.
import { t } from '@/i18n'

export const PROVIDERS = [
  { id: 'anthropic', name: 'Anthropic', hint: t('llm.providers.anthropic'), keyPrefix: 'sk-ant-', keyPlaceholder: 'sk-ant-…' },
  { id: 'openai', name: 'OpenAI', hint: t('llm.providers.openai'), keyPrefix: 'sk-', keyPlaceholder: 'sk-…' },
  { id: 'google', name: 'Google', hint: t('llm.providers.google'), keyPrefix: 'AIza', keyPlaceholder: 'AIza…' },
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

const SLOWER = t('llm.speed.slower')
const FAST = t('llm.speed.fast')
const VERY_FAST = t('llm.speed.veryFast')
const GPU = t('llm.speed.gpu')
const OWN = t('llm.ownHardware')

export const MODELS = [
  { provider: 'anthropic', id: 'claude-opus-5-5', name: 'Claude Opus 5.5', quality: 'high', speed: SLOWER, cost: '$$$' },
  { provider: 'anthropic', id: 'claude-sonnet-5-5', name: 'Claude Sonnet 5.5', quality: 'high', speed: FAST, cost: '$$', recommended: true },
  { provider: 'anthropic', id: 'claude-haiku-5-5', name: 'Claude Haiku 5.5', quality: 'mid', speed: VERY_FAST, cost: '$', fast: true },
  { provider: 'openai', id: 'gpt-5', name: 'GPT-5', quality: 'high', speed: SLOWER, cost: '$$$' },
  { provider: 'openai', id: 'gpt-5-mini', name: 'GPT-5 mini', quality: 'mid', speed: FAST, cost: '$', fast: true },
  { provider: 'google', id: 'gemini-2.5-pro', name: 'Gemini 2.5 Pro', quality: 'high', speed: SLOWER, cost: '$$' },
  { provider: 'google', id: 'gemini-2.5-flash', name: 'Gemini 2.5 Flash', quality: 'mid', speed: VERY_FAST, cost: '$', fast: true },
  { provider: 'local', id: 'qwen3:32b', name: 'Qwen3 32B', quality: 'mid', speed: GPU, cost: OWN },
  { provider: 'local', id: 'llama3.1:70b', name: 'Llama 3.1 70B', quality: 'mid', speed: GPU, cost: OWN },
  { provider: 'local', id: 'llama3.1:8b', name: 'Llama 3.1 8B', quality: 'low', speed: GPU, cost: OWN, fast: true },
]
export const modelBy = (provider, id) => MODELS.find((m) => m.provider === provider && m.id === id) ?? null
