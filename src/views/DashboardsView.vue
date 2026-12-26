<script setup>
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Download, FileUp, LayoutDashboard, Plus, Star, X } from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiAddTile from '@/components/ui/UiAddTile.vue'
import UiCardGrid from '@/components/ui/UiCardGrid.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiNothing from '@/components/ui/UiNothing.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import DashboardForm from '@/components/dashboards/DashboardForm.vue'
import DashboardImport from '@/components/dashboards/DashboardImport.vue'
import { useDashboards } from '@backend/dashboards'
import { useProjects } from '@backend/projects'
import { useProjectScope } from '@/composables/useProjectScope'
import { saveDashboards } from '@/lib/dashboards/file'
import { DASH_ICONS, colorValue } from '@/lib/dashboards/look'
import { typeInfo } from '@/lib/dashboards/widgets'
import { normalize, timeAgo } from '@/lib/format'
import { t } from '@/i18n'

// Dashboard list: favorites on top, search by name and tags.
const router = useRouter()
const { list: every, ready, failed, canCreate, scopes, create, setFavorite, exportFile, importFile, sample } = useDashboards()
const { projects } = useProjects()
const { inScope } = useProjectScope()
// Shared dashboards show any project, so they are always visible
const list = computed(() => every.value.filter((d) => !d.project || inScope(d.project)))
const projectName = (id) => projects.value.find((p) => p.id === id)?.name ?? ''

const query = ref('')
const scope = ref('all')
const tag = ref(null)
const formOpen = ref(false)

const allTags = computed(() => [...new Set(list.value.flatMap((d) => d.tags))].sort())
const favCount = computed(() => list.value.filter((d) => d.favorite).length)

const shown = computed(() => {
  const tokens = normalize(query.value.trim()).split(/\s+/).filter(Boolean)
  return list.value
    .filter((d) => scope.value === 'all' || d.favorite)
    .filter((d) => !tag.value || d.tags.includes(tag.value))
    .filter((d) => {
      const hay = normalize(`${d.title} ${d.description} ${d.tags.join(' ')} ${projectName(d.project)}`)
      return tokens.every((tok) => hay.includes(tok))
    })
    .sort((a, b) => Number(b.favorite) - Number(a.favorite) || b.updatedAt - a.updatedAt)
})

// Widget types on the dashboard as small icons, to show what is inside
const kinds = (d) => [...new Set(d.types)].slice(0, 6).map((type) => typeInfo(type))
const ago = (ms) => timeAgo(Math.round((Date.now() - ms) / 60000))

const notice = ref('')
function reset() {
  query.value = ''
  scope.value = 'all'
  tag.value = null
}
const said = (e) => (notice.value = e.text ?? String(e))
const star = (d) => setFavorite(d.id, !d.favorite).then(() => (notice.value = ''), said)

// ——— Files ———
const importer = ref(null)
const importOpen = ref(false)
const imported = ref(0) // how many dashboards have just come from a file
const download = () => exportFile().then(saveDashboards, said)
function arrived(ids) {
  if (ids.length === 1) return router.push(`/dashboards/${ids[0]}`)
  reset()
  imported.value = ids.length
}

async function save(fields) {
  const id = await create(fields)
  router.push({ path: `/dashboards/${id}`, query: { edit: '1' } })
}
</script>

<template>
  <PageTopBar :title="t('dashboards.title')">
    <UiButton v-if="canCreate" variant="ghost" size="sm" :aria-label="t('dashboards.transfer.import')" @click="importer.start()">
      <FileUp />
      <span class="hide-sm">{{ t('dashboards.transfer.import') }}</span>
    </UiButton>
    <UiButton v-if="canCreate" variant="primary" size="sm" @click="formOpen = true">
      <Plus />
      <span class="hide-sm">{{ t('dashboards.newTitle') }}</span>
    </UiButton>
  </PageTopBar>

  <div class="dlist">
    <header class="dlist__head">
      <h1>{{ t('dashboards.title') }}</h1>
      <p v-if="list.length" class="tnum">
        {{ t('dashboards.list.count', list.length) }} · {{ t('dashboards.list.favCount', { n: favCount }) }}
      </p>
    </header>

    <div v-if="list.length" class="dlist__toolbar">
      <UiSearchInput v-model="query" :placeholder="t('dashboards.list.searchPh')" class="dlist__search" />
      <UiSegmented
        v-model="scope"
        :options="[
          { value: 'all', label: t('common.all') },
          { value: 'fav', label: t('dashboards.list.favorites', { n: favCount }) },
        ]"
        size="sm"
        :label="t('dashboards.list.show')"
      />
      <UiButton class="dlist__all" variant="ghost" size="sm" @click="download"><Download />{{ t('dashboards.transfer.exportAll') }}</UiButton>
    </div>

    <div v-if="allTags.length" class="dlist__tags">
      <button type="button" :class="{ 'is-on': !tag }" @click="tag = null">{{ t('dashboards.list.allTags') }}</button>
      <button v-for="tg in allTags" :key="tg" type="button" :class="{ 'is-on': tag === tg }" @click="tag = tag === tg ? null : tg"># {{ tg }}</button>
    </div>

    <p v-if="failed || notice" class="dlist__error" role="alert">{{ failed || notice }}</p>
    <p v-if="imported" class="dlist__said" role="status">
      {{ t('dashboards.transfer.done', imported) }}
      <button type="button" :aria-label="t('common.close')" @click="imported = 0"><X :size="14" /></button>
    </p>

    <UiCardGrid v-if="shown.length" :count="shown.length" :min="280">
      <RouterLink v-for="d in shown" :key="d.id" :to="`/dashboards/${d.id}`" class="dcard">
        <header class="dcard__head">
          <span class="dcard__badge" :style="{ background: colorValue(d.color) }">
            <component :is="DASH_ICONS[d.icon] ?? LayoutDashboard" :size="17" />
          </span>
          <h2>{{ d.title }}</h2>
          <button
            type="button"
            class="dcard__star"
            :class="{ 'is-on': d.favorite }"
            :aria-pressed="d.favorite"
            :title="d.favorite ? t('dashboards.unfavorite') : t('dashboards.favorite')"
            @click.prevent.stop="star(d)"
          >
            <Star :size="16" />
          </button>
        </header>
        <p class="dcard__desc">{{ d.description || t('dashboards.list.noDescription') }}</p>
        <div v-if="d.tags.length || projectName(d.project)" class="dcard__tags">
          <span v-if="projectName(d.project)" class="is-project">{{ projectName(d.project) }}</span>
          <span v-for="tg in d.tags" :key="tg"># {{ tg }}</span>
        </div>
        <footer class="dcard__foot">
          <span class="dcard__kinds">
            <component :is="k.icon" v-for="k in kinds(d)" :key="k.type" :size="13" :title="k.label" />
          </span>
          <span class="tnum">{{ t('dashboards.list.widgets', d.types.length) }} · {{ ago(d.updatedAt) }}</span>
        </footer>
      </RouterLink>
      <template v-if="canCreate" #tail><UiAddTile :title="t('dashboards.newTitle')" :text="t('dashboards.list.noneText')" @add="formOpen = true" /></template>
    </UiCardGrid>
    <UiNothing v-else-if="list.length" :text="t('dashboards.list.nothing')" @reset="reset" />
    <UiEmpty v-else-if="ready" :icon="LayoutDashboard" :title="t('dashboards.list.none')" :text="t('dashboards.list.noneText')">
      <UiButton v-if="canCreate" variant="primary" @click="formOpen = true"><Plus />{{ t('dashboards.form.create') }}</UiButton>
      <UiButton v-if="canCreate" variant="ghost" @click="importer.start()"><FileUp />{{ t('dashboards.transfer.fromFile') }}</UiButton>
    </UiEmpty>
  </div>

  <DashboardForm v-model:open="formOpen" :all-tags="allTags" :scopes="scopes" :save="save" />
  <DashboardImport ref="importer" v-model:open="importOpen" :scopes="scopes" :send="importFile" :sample="sample" @done="arrived" />
</template>

<style scoped>
.dlist {
  container-type: inline-size;
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.dlist__head {
  margin-bottom: 20px;
}

.dlist__head h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.dlist__head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.dlist__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 12px;
  margin-bottom: 12px;
}

.dlist__search {
  flex: 1 1 240px;
  max-width: 360px;
}

.dlist__all {
  margin-left: auto;
}

.dlist__said {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
  padding: 9px 10px 9px 14px;
  border-radius: 12px;
  font-size: 13px;
  color: var(--blue-ink);
  background: var(--blue-bg);
}

.dlist__said button {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
}

.dlist__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 20px;
}

.dlist__tags button {
  height: 26px;
  padding: 0 10px;
  border-radius: 9999px;
  font-size: 12px;
  color: var(--color-slate-gray);
  background: var(--surface-card-mist);
  transition: background 0.15s, color 0.15s;
}

.dlist__tags button:hover {
  color: var(--color-ink-black);
}

.dlist__tags button.is-on {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

.dcard {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px 16px 14px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  transition: background 0.2s, box-shadow 0.25s, transform 0.25s var(--ease-out);
}

.dcard:hover {
  background: var(--color-paper-white);
  box-shadow: var(--shadow-float);
  transform: translateY(-2px);
}

.dcard__head {
  display: flex;
  align-items: center;
  gap: 10px;
}

.dcard__badge {
  display: grid;
  place-items: center;
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: #fff;
}

.dcard__head h2 {
  flex: 1;
  min-width: 0;
  font-size: 15px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dcard__star {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  color: var(--color-smoke-gray);
  transition: color 0.15s, background 0.15s, transform 0.2s var(--ease-out);
}

.dcard__star:hover {
  color: #d4892a;
  background: var(--hover-bg);
}

.dcard__star.is-on {
  color: #e0a43a;
}

.dcard__star.is-on svg {
  fill: currentColor;
}

.dcard__star:active {
  transform: scale(0.85);
}

.dcard__desc {
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.dcard__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.dlist__error {
  font-size: 13px;
  color: var(--status-crit);
}

.dcard__tags .is-project {
  font-weight: 500;
  color: var(--color-ink-black);
}

.dcard__tags span {
  padding: 1px 7px;
  border-radius: 6px;
  font-size: 11.5px;
  color: var(--color-ink-soft);
  background: rgb(var(--tone) / 0.05);
}

.dcard__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
  padding-top: 10px;
  border-top: 1px solid var(--line);
  font-size: 12px;
  color: var(--color-slate-gray);
}

.dcard__kinds {
  display: flex;
  gap: 6px;
  color: var(--color-ash-gray);
}

@media (max-width: 1023.98px) {
  .dlist {
    padding: 24px 28px 64px;
  }
}

@media (max-width: 639.98px) {
  .dlist {
    padding: 18px 14px 56px;
  }
}
</style>
