<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Check, ChevronsUpDown, LayoutGrid, Settings2 } from 'lucide-vue-next'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import { useProjectScope } from '@/composables/useProjectScope'
import { t } from '@/i18n'

// The project is chosen once, here: it applies to the lists of all pages
const route = useRoute()
const router = useRouter()
const { projects, project, pick } = useProjectScope()
const open = ref(false)

function choose(id) {
  pick(id)
  open.value = false
  // The overview and the project page are about a specific project and must be switched; other pages filter themselves
  if (route.path === '/' || route.path.startsWith('/projects')) router.push(id ? `/projects/${id}` : '/')
}
</script>

<template>
  <UiPopover v-model:open="open" :width="236" class="scope">
    <template #trigger="{ toggle }">
      <button type="button" class="scope__trigger" :class="{ 'is-open': open }" aria-haspopup="dialog" :aria-expanded="open" :title="t('layout.sidebar.scope')" @click="toggle">
        <UiLetterBadge v-if="project" :letter="project.letter" :tint="project.tint" size="xs" />
        <LayoutGrid v-else class="scope__icon" />
        <span class="scope__name">{{ project?.name ?? t('nav.allProjects') }}</span>
        <ChevronsUpDown class="scope__chev" />
      </button>
    </template>

    <ul class="scope__list" role="listbox" :aria-label="t('layout.sidebar.scope')">
      <li>
        <button type="button" role="option" class="scope__item" :aria-selected="!project" @click="choose(null)">
          <LayoutGrid class="scope__icon" />
          <span class="scope__name">{{ t('nav.allProjects') }}</span>
          <Check v-if="!project" class="scope__check" />
        </button>
      </li>
      <li v-for="p in projects" :key="p.id">
        <button type="button" role="option" class="scope__item" :aria-selected="p.id === project?.id" @click="choose(p.id)">
          <UiLetterBadge :letter="p.letter" :tint="p.tint" size="xs" />
          <span class="scope__name">{{ p.name }}</span>
          <Check v-if="p.id === project?.id" class="scope__check" />
        </button>
      </li>
    </ul>
    <div class="scope__sep" />
    <RouterLink to="/projects" class="scope__item" @click="open = false">
      <Settings2 class="scope__icon" />
      <span class="scope__name">{{ t('layout.sidebar.manageProjects') }}</span>
    </RouterLink>
  </UiPopover>
</template>

<style scoped>
.scope {
  margin: 6px 12px 0;
}

.scope__trigger,
.scope__item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border-radius: 9px;
  font-size: 13.5px;
  text-align: left;
  color: var(--color-ink-black);
  transition: background 0.15s;
}

.scope__trigger {
  border: 1px solid var(--border-hairline);
  background: var(--color-paper-white);
}

.scope__trigger:hover,
.scope__trigger.is-open,
.scope__item:hover,
.scope__item[aria-selected='true'] {
  background: var(--hover-bg);
}

.scope__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.scope__icon,
.scope__check {
  width: 16px;
  height: 16px;
  flex: none;
  stroke-width: 1.6;
}

.scope__icon {
  color: var(--color-ink-mid);
}

.scope__chev {
  width: 13px;
  height: 13px;
  flex: none;
  color: var(--color-slate-gray);
}

.scope__list {
  max-height: 300px;
  overflow-y: auto;
}

.scope__sep {
  height: 1px;
  margin: 6px 0;
  background: var(--border-hairline);
}

@media (max-width: 1023.98px) {
  .scope__trigger,
  .scope__item {
    height: 40px;
    font-size: 15px;
  }
}
</style>
