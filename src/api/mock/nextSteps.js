import { computed, reactive } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { useSettings } from '@/composables/useSettings'
import { useAlerting } from './alerting'

// The same as in hub/nextSteps.js, on demo data
export function useNextSteps() {
  const { state: s } = useSettings()
  const { channels } = useAlerting()
  const auth = useAuth()
  const on = reactive({
    channel: computed(() => channels.value.length > 0),
    mail: computed(() => s.mail.enabled),
    sso: computed(() => s.sso.enabled),
    ai: computed(() => s.ai.enabled),
    backups: computed(() => s.data.backups.enabled),
  })
  return { on, canEdit: computed(() => auth.allowed('org', 'write')), load: async () => {} }
}
