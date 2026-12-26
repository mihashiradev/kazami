<script setup>
import { ref } from 'vue'
import { ExternalLink, Lock, PanelTop, Plus } from 'lucide-vue-next'
import { checksOn, useStatusPages } from '@backend/checks'
import ChecksOff from '@/components/checks/ChecksOff.vue'
import StatusPageEditor from '@/components/checks/StatusPageEditor.vue'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiAddTile from '@/components/ui/UiAddTile.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiCardGrid from '@/components/ui/UiCardGrid.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import UiEmpty from '@/components/ui/UiEmpty.vue'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import { t } from '@/i18n'

// Public status pages: which ones exist, what is on them and at which address
const { ready, failed, pages, checks, canRead, canChange, save, remove } = useStatusPages()
const editing = ref(false)
const page = ref(null)
function edit(p) {
  page.value = p
  editing.value = true
}
const SHORT = 5
const dotOf = (id) => checks.value.find((c) => c.id === id)?.dot ?? 'off'
const urlOf = (p) => `${window.location.origin}/status/${p.slug}`
</script>

<template>
  <PageTopBar :title="t('checks.pages.title')">
    <UiButton v-if="checksOn && canChange && pages.length" variant="primary" size="sm" :aria-label="t('checks.pages.add')" @click="edit(null)"><Plus /><span class="hide-sm">{{ t('checks.pages.add') }}</span></UiButton>
  </PageTopBar>

  <div class="sps">
    <header>
      <h1>{{ t('checks.pages.title') }}</h1>
      <p>{{ t('checks.pages.intro') }}</p>
      <p v-if="canRead && !canChange">{{ t('checks.pages.readOnly') }}</p>
    </header>
    <p v-if="failed" class="sps__failed" role="alert">{{ failed }}</p>
    <ChecksOff v-if="!checksOn" />
    <UiEmpty v-else-if="!canRead" :icon="Lock" :text="t('checks.pages.noAccess')" />
    <UiEmpty v-else-if="ready && !pages.length" :icon="PanelTop" :title="t('checks.pages.noneTitle')" :text="t(checks.length ? 'checks.pages.none' : 'checks.pages.noChecks')">
      <UiButton v-if="!checks.length" as="RouterLink" to="/checks" variant="primary">{{ t('checks.pages.toChecks') }}</UiButton>
      <UiButton v-else-if="canChange" variant="primary" @click="edit(null)"><Plus />{{ t('checks.pages.add') }}</UiButton>
    </UiEmpty>
    <UiCardGrid v-else-if="pages.length" :count="pages.length" :min="340">
      <article v-for="p in pages" :key="p.id" class="spc">
        <header>
          <h2>{{ p.title }}</h2>
          <UiBadge :tone="p.enabled ? 'ok' : 'muted'">{{ t(p.enabled ? 'checks.pages.open' : 'checks.pages.hidden') }}</UiBadge>
        </header>
        <p class="spc__url"><span>/status/{{ p.slug }}</span><UiCopyButton :text="urlOf(p)" compact :label="t('checks.pages.form.slug')" /></p>
        <ul v-if="p.checks.length">
          <li v-for="c in p.checks.slice(0, SHORT)" :key="c.id"><UiStatusDot :status="dotOf(c.id)" /><RouterLink :to="`/checks/${c.id}`">{{ c.name }}</RouterLink></li>
          <li v-if="p.checks.length > SHORT" class="spc__more">{{ t('checks.pages.more', { n: p.checks.length - SHORT }) }}</li>
        </ul>
        <p v-else class="spc__none">{{ t('checks.pages.empty') }}</p>
        <footer>
          <UiButton v-if="p.enabled" as="a" :href="`/status/${p.slug}`" target="_blank" rel="noopener" variant="ghost" size="sm"><ExternalLink />{{ t('checks.pages.view') }}</UiButton>
          <UiButton v-if="canChange" variant="ghost" size="sm" @click="edit(p)">{{ t('checks.pages.edit') }}</UiButton>
        </footer>
      </article>
      <template v-if="canChange" #tail><UiAddTile :title="t('checks.pages.add')" :text="t('checks.pages.addText')" @add="edit(null)" /></template>
    </UiCardGrid>
    <StatusPageEditor v-model:open="editing" :page="page" :checks="checks" :save="save" :remove="remove" />
  </div>
</template>

<style scoped>
.sps {
  padding: 32px clamp(28px, 3vw, 56px) 80px;
}

.sps > header {
  margin-bottom: 20px;
}

.sps h1 {
  font-size: 24px;
  font-weight: 500;
  letter-spacing: -0.4px;
}

.sps > header p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.sps__failed {
  margin-bottom: 14px;
  color: var(--crit-text);
}

.spc {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  padding: 18px 20px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
}

.spc header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.spc h2 {
  min-width: 0;
  overflow: hidden;
  font-size: 16px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.spc__url {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: -8px;
  font-size: 13px;
  color: var(--color-slate-gray);
}

.spc ul {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 13px;
}

.spc li {
  display: flex;
  align-items: center;
  gap: 9px;
}

.spc li a:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.spc__more,
.spc__none {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.spc__more {
  padding-left: 17px;
}

.spc footer {
  display: flex;
  gap: 8px;
  margin-top: auto;
  padding-top: 6px;
}

@media (max-width: 1023.98px) {
  .sps {
    padding: 24px 28px 64px;
  }
}

@media (max-width: 639.98px) {
  .sps {
    padding: 18px 14px 56px;
  }
}
</style>
