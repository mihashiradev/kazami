<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Check, KeyRound, Route, Trash2, UserPlus } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import InviteResults from '@/components/settings/InviteResults.vue'
import { useProjectUsage, useProjects } from '@backend/projects'
import { useAction } from '@/composables/useAction'
import { RETENTION, ROLES, TINTS, roleLabel } from '@/lib/projectOptions'
import { avatarColor, initials } from '@/lib/people'
import { num } from '@/lib/format'
import { t } from '@/i18n'
import { liveTint } from '@/lib/tint'

// Project settings: passport, team and roles, data retention, danger zone.
const props = defineProps({
  project: { type: Object, required: true },
  summary: { type: Object, default: null },
})

const router = useRouter()
const pr = useProjects()
const id = computed(() => props.project.id)
const canEdit = computed(() => pr.canEdit(props.project))
const owns = computed(() => pr.owns(props.project)) // appoint owners and delete the project
const usage = useProjectUsage(() => props.project.id) // null while there is no data on the hub

// ——— General: a draft, saved with a button ———
const draft = ref(null)
const resetDraft = () =>
  (draft.value = { name: props.project.name, letter: props.project.letter, tint: props.project.tint, description: props.project.description ?? '' })
watch(id, resetDraft, { immediate: true })
const dirty = computed(
  () =>
    draft.value.name !== props.project.name ||
    draft.value.letter !== props.project.letter ||
    draft.value.tint !== props.project.tint ||
    draft.value.description !== (props.project.description ?? ''),
)
const nameError = computed(() => (draft.value.name.trim() ? '' : t('projects.settings.nameEmpty')))
const saved = ref(false)
const saving = useAction()
async function save() {
  if (nameError.value) return
  const d = draft.value
  const patch = {
    name: d.name.trim(),
    letter: (d.letter.trim() || d.name.trim()[0]).toUpperCase(),
    tint: d.tint,
    description: d.description.trim(),
  }
  if (!(await saving.run(() => pr.update(props.project, patch)))) return
  // props are not updated yet: take the draft from what was saved
  draft.value = { ...patch }
  saved.value = true
  setTimeout(() => (saved.value = false), 1800)
}

// ——— Team ———
const members = computed(() =>
  props.project.members.map((m) => ({ ...m, initials: initials(m.name), color: avatarColor(m.email), lastOwner: pr.isLastOwner(props.project, m) })),
)
const roleOptions = computed(() => ROLES.filter((r) => r.value !== 'owner' || owns.value).map((r) => ({ value: r.value, label: r.label })))
const manages = (m) => canEdit.value && !m.lastOwner && (m.role !== 'owner' || owns.value)
const team = useAction()
const attempt = ref(0) // a refusal returns the list to the previous role
async function setRole(m, role) {
  if (!(await team.run(() => pr.setRole(props.project, m, role)))) attempt.value++
}
const inviteEmail = ref('')
const inviteRole = ref('editor')
const inviteError = ref('')
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const link = ref(null) // an invitation that did not go out by email: the link is handed over manually
async function invite() {
  const email = inviteEmail.value.trim().toLowerCase()
  if (!EMAIL.test(email)) return (inviteError.value = t('projects.settings.emailTypo'))
  if (props.project.members.some((m) => m.email === email)) return (inviteError.value = t('projects.settings.alreadyMember'))
  const sent = await team.run(() => pr.invite(props.project, { email, role: inviteRole.value }))
  if (!sent) return
  link.value = sent.url ? sent : null
  inviteEmail.value = ''
  inviteError.value = ''
}
watch(inviteEmail, () => (inviteError.value = ''))
const lastSeen = (m) => {
  if (m.invited) return t('projects.team.invited')
  if (m.lastMin == null) return ''
  if (m.lastMin < 5) return t('projects.settings.seenNow')
  if (m.lastMin < 60) return t('projects.settings.seenMin', { n: m.lastMin })
  if (m.lastMin < 1440) return t('projects.settings.seenH', { n: Math.round(m.lastMin / 60) })
  return t('projects.settings.seenD', { n: Math.round(m.lastMin / 1440) })
}

// ——— Retention ———
const AS_ORG = 0
const retentionOptions = [
  { value: AS_ORG, label: t('projects.settings.asOrg') },
  ...RETENTION.map((d) => ({ value: d, label: t('projects.settings.days', { n: d }) })),
]
const storing = useAction()
const retention = computed({
  get: () => props.project.retentionDays ?? AS_ORG,
  set: (v) => storing.run(() => pr.update(props.project, { retentionDays: v || null })),
})
const days = computed(() => retention.value || usage.value?.orgDays)
// Volume estimate: series of agents and external sources × points per day × ~1.4 bytes per point after compression
const series = computed(() => usage.value?.series ?? 0)
const volume = (days) => (series.value * 8640 * days * 1.4) / 1e9
const volumeText = (days) => {
  const gb = volume(days)
  return gb >= 1000 ? t('projects.settings.tb', { n: num(gb / 1000, 1) }) : t('format.gb', { n: num(gb, gb >= 10 ? 0 : 1) })
}

// ——— Danger zone ———
const canRemove = computed(() => pr.canRemove(props.project))
const removing = useAction()
const confirmText = ref('')
const confirming = ref(false)
const confirmInput = ref(null)
async function startRemove() {
  confirming.value = true
  await nextTick()
  confirmInput.value?.focus()
}
async function remove() {
  const name = confirmText.value.trim()
  if (name !== props.project.name) return
  if (await removing.run(() => pr.remove(props.project, name))) router.push('/projects')
}
</script>

<template>
  <div class="ptab pset">
    <!-- General -->
    <section class="pset__card pset__general-card">
      <header class="pset__head">
        <h2>{{ t('projects.settings.general') }}</h2>
        <p>{{ t('projects.settings.generalHint') }}</p>
      </header>

      <fieldset class="pset__general pset__plain" :disabled="!canEdit">
        <div class="pset__preview tint-live" :style="liveTint(draft.tint)">
          <UiLetterBadge :letter="draft.letter || draft.name" :tint="draft.tint" size="lg" />
          <span>{{ draft.name || t('projects.settings.untitled') }}</span>
        </div>

        <div class="pset__fields">
          <div class="pset__row">
            <label class="k-field pset__name">
              <span>{{ t('projects.form.name') }}</span>
              <input v-model="draft.name" class="k-input" maxlength="40" />
              <small v-if="nameError || saving.fields.value.name" class="pset__err">{{ nameError || saving.fields.value.name }}</small>
            </label>
            <label class="k-field pset__letter">
              <span>{{ t('projects.settings.letter') }}</span>
              <input v-model="draft.letter" class="k-input" maxlength="1" />
            </label>
          </div>
          <div class="k-field">
            <span>{{ t('projects.form.color') }}</span>
            <div class="pset__tints">
              <button
                v-for="tn in TINTS"
                :key="tn.value"
                type="button"
                class="pset__tint"
                :class="[`tint-${tn.value}`, { 'is-on': draft.tint === tn.value }]"
                :aria-pressed="draft.tint === tn.value"
                :title="tn.label"
                @click="draft.tint = tn.value"
              >
                <Check v-if="draft.tint === tn.value" :size="14" />
              </button>
            </div>
          </div>
          <label class="k-field">
            <span>{{ t('projects.form.description') }}</span>
            <textarea v-model="draft.description" class="k-input" rows="2" maxlength="200" :placeholder="t('projects.form.descriptionPlaceholder')" />
          </label>
          <p v-if="saving.error.value && !saving.fields.value.name" class="pset__err" role="alert">{{ saving.error.value }}</p>
          <div v-if="canEdit" class="pset__actions">
            <UiButton variant="primary" size="sm" :disabled="saving.busy.value || !dirty || !!nameError" @click="save">{{ t('common.save') }}</UiButton>
            <UiButton v-if="dirty" variant="ghost" size="sm" @click="resetDraft">{{ t('common.undo') }}</UiButton>
            <Transition name="fade">
              <span v-if="saved" class="pset__saved"><Check :size="14" />{{ t('projects.settings.saved') }}</span>
            </Transition>
          </div>
        </div>
      </fieldset>
    </section>

    <!-- Team -->
    <section id="members" class="pset__card pset__team">
      <header class="pset__head">
        <h2>{{ t('projects.team.title') }}</h2>
        <p class="tnum">
          {{ t('projects.settings.teamCount', members.length) }}
        </p>
      </header>

      <ul class="team">
        <li v-for="m in members" :key="m.email" class="team__row" :class="{ 'is-invited': m.invited }">
          <span class="team__av" :style="{ background: m.invited ? undefined : m.color }">{{ m.initials }}</span>
          <span class="team__who">
            <b>{{ m.name }}</b>
            <small>{{ m.email }}<template v-if="lastSeen(m)"> · {{ lastSeen(m) }}</template></small>
          </span>
          <span v-if="!manages(m)" class="team__role" :title="m.lastOwner ? t('projects.settings.lastOwnerRole') : ''">{{ roleLabel(m.role) }}</span>
          <UiSelect
            v-else
            :key="attempt"
            :model-value="m.role"
            :options="roleOptions"
            size="sm"
            class="team__select"
            :disabled="team.busy.value"
            @update:model-value="(v) => setRole(m, v)"
          />
          <UiButton
            v-if="canEdit"
            variant="quiet"
            size="sm"
            icon-only
            :disabled="team.busy.value || !manages(m)"
            :title="m.lastOwner ? t('projects.settings.lastOwnerRemove') : m.invited ? t('projects.settings.cancelInvite') : t('projects.settings.removeMember')"
            @click="team.run(() => pr.removeMember(project, m))"
          >
            <Trash2 />
          </UiButton>
        </li>
      </ul>

      <div v-if="canEdit" class="invite">
        <label class="k-field invite__email">
          <span>{{ t('projects.settings.inviteLabel') }}</span>
          <input v-model="inviteEmail" class="k-input" type="email" :placeholder="t('projects.settings.emailPlaceholder')" @keydown.enter="invite" />
          <small v-if="inviteError" class="pset__err">{{ inviteError }}</small>
        </label>
        <UiSelect v-model="inviteRole" :options="roleOptions" class="invite__role" />
        <UiButton variant="ghost" :disabled="team.busy.value" @click="invite"><UserPlus />{{ t('projects.settings.invite') }}</UiButton>
      </div>

      <p v-if="team.error.value" class="pset__err" role="alert">{{ team.error.value }}</p>
      <InviteResults v-if="link" :items="[link]" />

      <dl class="roles">
        <template v-for="r in ROLES" :key="r.value">
          <dt>{{ r.label }}</dt>
          <dd>{{ r.hint }}</dd>
        </template>
      </dl>
    </section>

    <!-- Retention -->
    <section class="pset__card pset__storage">
      <header class="pset__head">
        <h2>{{ t('projects.settings.storage') }}</h2>
        <p>{{ t('projects.settings.storageHint') }}</p>
      </header>
      <fieldset class="pset__plain" :disabled="!canEdit || storing.busy.value">
        <UiSegmented v-model="retention" :options="retentionOptions" size="sm" :label="t('projects.settings.retention')" />
      </fieldset>
      <p v-if="storing.error.value" class="pset__err" role="alert">{{ storing.error.value }}</p>
      <div v-if="series" class="volume">
        <div class="volume__bars" aria-hidden="true">
          <span
            v-for="d in RETENTION"
            :key="d"
            :class="{ 'is-on': d === days }"
            :style="{ height: `${Math.max(6, (volume(d) / volume(RETENTION.at(-1))) * 100)}%` }"
          />
        </div>
        <p class="tnum">
          ≈ <b>{{ volumeText(days) }}</b> {{ t('projects.settings.volumeOnDisk', { n: num(series, 0) }, series) }}
          <template v-if="days >= 90">{{ t('projects.settings.downsampleHint') }}</template>
        </p>
      </div>
      <p v-else class="volume__none">{{ t('projects.settings.volumeNone') }}</p>
    </section>

    <!-- Related -->
    <section v-if="usage" class="pset__links">
      <RouterLink :to="`/projects/${project.id}/sources`" class="plink">
        <KeyRound :size="18" />
        <span>
          <b>{{ t('projects.sources.keysTitle') }}</b>
          <small class="tnum">{{ usage.keys ? t('projects.settings.activeKeys', usage.keys) : t('projects.settings.noOwnKeys') }}</small>
        </span>
      </RouterLink>
      <RouterLink to="/notifications?tab=routes" class="plink">
        <Route :size="18" />
        <span>
          <b>{{ t('projects.settings.routesTitle') }}</b>
          <small class="tnum">{{ usage.routes ? t('projects.settings.routesCount', usage.routes) : t('projects.settings.generalRoutes') }}</small>
        </span>
      </RouterLink>
    </section>

    <!-- Danger zone -->
    <section v-if="owns" class="pset__card pset__danger">
      <header class="pset__head">
        <h2>{{ t('projects.settings.deleteTitle') }}</h2>
        <p v-if="canRemove">{{ t('projects.settings.deleteEmpty') }}</p>
        <p v-else>
          {{ t('projects.settings.deleteBlocked', summary?.hosts ?? 0) }}
        </p>
      </header>
      <div v-if="canRemove" class="danger">
        <template v-if="confirming">
          <label class="k-field danger__field">
            <span>{{ t('projects.settings.confirmLabel', { name: project.name }) }}</span>
            <input ref="confirmInput" v-model="confirmText" class="k-input" @keydown.enter="remove" />
          </label>
          <UiButton variant="primary" class="danger__btn" :disabled="removing.busy.value || confirmText.trim() !== project.name" @click="remove">{{ t('projects.settings.deleteForever') }}</UiButton>
          <UiButton variant="ghost" @click="(confirming = false), (confirmText = '')">{{ t('common.cancel') }}</UiButton>
        </template>
        <UiButton v-else variant="ghost" class="danger__start" @click="startRemove"><Trash2 />{{ t('projects.settings.deleteProject') }}</UiButton>
      </div>
      <p v-if="removing.error.value" class="pset__err" role="alert">{{ removing.error.value }}</p>
    </section>
  </div>
</template>

<style scoped src="./tab.css"></style>
<style scoped>
.pset {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-template-areas: 'general' 'team' 'storage' 'links' 'danger';
  align-items: start;
  gap: 12px;
}

.pset > * {
  align-self: start;
}

.pset__general-card { grid-area: general; }
.pset__team { grid-area: team; }
.pset__storage { grid-area: storage; }
.pset__links { grid-area: links; }
.pset__danger { grid-area: danger; }

/* Wide screen: the team is a separate column on the right */
@container (min-width: 1080px) {
  .pset {
    grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr);
    grid-template-areas: 'general team' 'storage team' 'links team' 'danger team';
    grid-template-rows: auto auto auto 1fr;
  }
}

.pset__card {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 22px 24px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  scroll-margin-top: 130px;
}

.pset__head h2 {
  font-size: 16px;
  font-weight: 500;
}

.pset__head p {
  margin-top: 3px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.pset .k-input {
  background: var(--color-paper-white);
}

.pset__err {
  color: var(--status-crit) !important;
}

/* ——— General ——— */
.pset__general {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  gap: 24px;
  align-items: start;
}

.pset__preview {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: flex-end;
  gap: 12px;
  min-height: 132px;
  padding: 18px;
  border-radius: 18px;
  font-family: Georgia, ui-serif, serif;
  font-size: 21px;
  color: var(--color-ink-black);
  background: var(--t-bg, var(--color-paper-white));
  overflow-wrap: anywhere;
  transition: background 0.35s;
}

.pset__fields {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.pset__row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 72px;
  gap: 12px;
}

.pset__letter .k-input {
  text-align: center;
  text-transform: uppercase;
}

.pset__tints {
  display: flex;
  gap: 8px;
}

.pset__tint {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 50%;
  color: #fff;
  background: var(--t-badge);
  box-shadow: 0 0 0 2px var(--surface-card-mist);
  transition: box-shadow 0.2s, transform 0.2s var(--ease-out);
}

.pset__tint:hover {
  transform: scale(1.08);
}

.pset__tint.is-on {
  box-shadow: 0 0 0 2px var(--surface-card-mist), 0 0 0 4px var(--t-badge);
}

.pset__actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.pset__saved {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 13px;
  color: var(--status-ok);
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.25s;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

/* ——— Team ——— */
.team {
  display: flex;
  flex-direction: column;
  margin: -4px -10px 0;
}

.team__row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) 170px auto;
  align-items: center;
  gap: 12px;
  padding: 8px 10px;
  border-radius: 12px;
  transition: background 0.15s;
}

.team__row:hover {
  background: var(--color-paper-white);
}

.team__av {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 50%;
  font-size: 12px;
  font-weight: 500;
  color: #fff;
  background: var(--color-smoke-gray);
}

.team__row.is-invited .team__av {
  color: var(--color-slate-gray);
  background: transparent;
  box-shadow: inset 0 0 0 1.5px var(--color-smoke-gray);
  border: 0;
}

.team__who {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.team__who b {
  font-size: 13.5px;
  font-weight: 500;
}

.team__who small {
  overflow: hidden;
  font-size: 12px;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-slate-gray);
}

.team__role {
  padding-left: 12px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.invite {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 10px;
  padding-top: 14px;
  border-top: 1px solid var(--border-hairline);
}

.invite__email {
  flex: 1 1 240px;
}

.invite__role {
  width: 170px;
}

.roles {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 4px 16px;
  font-size: 12.5px;
}

.roles dt {
  color: var(--color-ink-black);
}

.roles dd {
  color: var(--color-slate-gray);
}

/* ——— Retention ——— */
.volume {
  display: flex;
  align-items: flex-end;
  gap: 16px;
}

.volume__bars {
  display: flex;
  align-items: flex-end;
  gap: 4px;
  flex: none;
  height: 44px;
}

.volume__bars span {
  width: 10px;
  border-radius: 3px;
  background: var(--color-smoke-gray);
  opacity: 0.5;
  transition: background 0.2s, opacity 0.2s, height 0.3s var(--ease-out);
}

.volume__bars span.is-on {
  background: var(--color-ink-black);
  opacity: 1;
}

.volume p {
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.volume__none {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.volume b {
  font-weight: 500;
  color: var(--color-ink-black);
}

/* ——— Related ——— */
.pset__links {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.plink {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 20px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  transition: background 0.2s, box-shadow 0.25s;
}

.plink:hover {
  background: var(--color-paper-white);
  box-shadow: var(--shadow-float);
}

.plink svg {
  flex: none;
  color: var(--color-slate-gray);
}

.plink span {
  display: flex;
  flex-direction: column;
}

.plink b {
  font-size: 13.5px;
  font-weight: 500;
}

.plink small {
  font-size: 12px;
  color: var(--color-slate-gray);
}

/* ——— Danger zone ——— */
.pset__danger {
  background: transparent;
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--status-crit) 30%, transparent);
}

.danger {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 10px;
}

.danger__field {
  flex: 1 1 260px;
}

.danger__start {
  color: var(--status-crit);
}

.danger__btn {
  background: var(--status-crit);
}

@container (max-width: 640px) {
  .pset__card {
    padding: 18px;
  }

  .pset__general {
    grid-template-columns: minmax(0, 1fr);
  }

  .pset__preview {
    min-height: 0;
    flex-direction: row;
    align-items: center;
  }

  .team__row {
    grid-template-columns: auto minmax(0, 1fr) auto;
  }

  .team__select,
  .team__role {
    grid-column: 2;
    grid-row: 2;
    justify-self: start;
  }

  .team__role {
    padding-left: 0;
  }

  .team__select {
    margin-left: -10px;
  }

  .invite__role {
    width: auto;
    flex: 1;
  }

  .pset__links {
    grid-template-columns: minmax(0, 1fr);
  }
}

.pset__plain {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}
</style>
