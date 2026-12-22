<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { Check, LoaderCircle, UserPlus, X } from 'lucide-vue-next'
import UiModal from '@/components/ui/UiModal.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import InviteResults from './InviteResults.vue'
import { useMembers } from '@backend/members'
import { useProjects } from '@backend/projects'
import { useAction } from '@/composables/useAction'
import { useAuth } from '@/composables/useAuth'
import { t } from '@/i18n'

// Invite to the organization: several addresses at once, a role and projects.
// A person joins the projects with the same role (it can be changed in the project settings).
const open = defineModel('open', { type: Boolean, default: false })
const st = useMembers()
const pr = useProjects()
const auth = useAuth()
const { busy, error, run } = useAction()

const text = ref('')
const role = ref('editor')
const projects = ref([])
const area = ref(null)
const done = ref(null)

watch(open, async (v) => {
  if (!v) return
  text.value = ''
  role.value = 'editor'
  projects.value = []
  done.value = null
  error.value = ''
  await nextTick()
  area.value?.focus()
})

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const emails = computed(() => [...new Set(text.value.split(/[\s,;]+/).map((s) => s.trim().toLowerCase()).filter(Boolean))])
const bad = computed(() => emails.value.filter((e) => !EMAIL.test(e)))
const existing = computed(() => emails.value.filter((e) => st.state.users.some((u) => u.email === e)))
const fresh = computed(() => emails.value.filter((e) => EMAIL.test(e) && !existing.value.includes(e)))
const domainWarn = computed(() => {
  const domains = st.state.sso.enabled ? st.state.sso.domains : []
  return domains.length ? fresh.value.filter((e) => !domains.includes(e.split('@')[1])) : []
})

const toggleProject = (id) => {
  const i = projects.value.indexOf(id)
  i >= 0 ? projects.value.splice(i, 1) : projects.value.push(id)
}
async function send() {
  if (!fresh.value.length) return
  done.value = (await run(() => st.invite({ emails: fresh.value, role: role.value, projects: projects.value }))) ?? null
}
</script>

<template>
  <UiModal v-model:open="open" :width="560" :label="t('settings.invite.aria')">
    <div class="inv">
      <header class="inv__head">
        <h2><UserPlus :size="18" />{{ t('settings.invite.title', { org: auth.org.value?.name }) }}</h2>
        <button type="button" class="inv__x" :aria-label="t('common.close')" @click="open = false"><X :size="18" /></button>
      </header>

      <div v-if="!done" class="inv__body">
        <label class="k-field">
          <span>{{ t('settings.invite.emails') }}</span>
          <textarea ref="area" v-model="text" class="k-input" rows="3" :placeholder="t('settings.invite.emailsPlaceholder')" />
          <small v-if="bad.length" class="inv__err">{{ t('settings.invite.bad', { list: bad.join(', ') }) }}</small>
          <small v-if="existing.length">{{ t('settings.invite.existing', { list: existing.join(', ') }) }}</small>
          <small v-if="domainWarn.length" class="inv__warn">
            {{ t('settings.invite.domainWarn', { domains: st.state.sso.domains.join(', '), list: domainWarn.join(', ') }) }}
          </small>
        </label>

        <div class="k-field">
          <span>{{ t('settings.invite.role') }}</span>
          <div class="inv__roles">
            <button
              v-for="r in st.state.roles.filter((x) => x.id !== 'owner')"
              :key="r.id"
              type="button"
              :class="{ 'is-on': role === r.id }"
              @click="role = r.id"
            >
              <b>{{ r.name }}</b>
              <small>{{ r.description }}</small>
            </button>
          </div>
        </div>

        <div v-if="pr.projects.value.length" class="k-field">
          <span>{{ t('settings.invite.projects') }}</span>
          <div class="inv__projects">
            <button v-for="p in pr.projects.value" :key="p.id" type="button" :class="{ 'is-on': projects.includes(p.id) }" @click="toggleProject(p.id)">
              <UiLetterBadge :letter="p.letter" :tint="p.tint" size="sm" />{{ p.name }}
              <Check v-if="projects.includes(p.id)" :size="14" class="inv__check" />
            </button>
          </div>
        </div>
        <p v-if="error" class="inv__err" role="alert">{{ error }}</p>
      </div>

      <div v-else class="inv__body"><InviteResults :items="done" /></div>

      <footer class="inv__foot">
        <template v-if="!done">
          <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
          <UiButton variant="primary" :disabled="busy || !fresh.length || bad.length > 0" @click="send">
            <LoaderCircle v-if="busy" class="is-spin" />
            {{ fresh.length > 1 ? t('settings.invite.sendN', { n: fresh.length }) : t('settings.invite.send') }}
          </UiButton>
        </template>
        <UiButton v-else variant="primary" @click="open = false">{{ t('common.done') }}</UiButton>
      </footer>
    </div>
  </UiModal>
</template>

<style scoped>
.inv__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px 14px 24px;
  border-bottom: 1px solid var(--border-hairline);
}

.inv__head h2 {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 17px;
  font-weight: 500;
}

.inv__x {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--color-slate-gray);
}

.inv__x:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.inv__body {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 20px 24px;
}

.inv__err {
  color: var(--status-crit) !important;
}

.inv__warn {
  color: var(--warn-mid) !important;
}

.inv__roles {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
}

.inv__roles button {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 10px 12px;
  border-radius: 12px;
  text-align: left;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.inv__roles button.is-on,
.inv__projects button.is-on {
  box-shadow: inset 0 0 0 1.5px var(--color-ink-black);
}

.inv__roles b {
  font-size: 13px;
  font-weight: 500;
}

.inv__roles small {
  font-size: 11.5px;
  line-height: 1.4;
  color: var(--color-slate-gray);
}

.inv__projects {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.inv__projects button {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 12px 0 8px;
  border-radius: 10px;
  font-size: 13px;
  background: var(--surface-card-mist);
  transition: box-shadow 0.15s;
}

.inv__check {
  color: var(--status-ok);
}

.inv__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 24px 20px;
}

@media (max-width: 520px) {
  .inv__roles {
    grid-template-columns: minmax(0, 1fr);
  }
}

.is-spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
