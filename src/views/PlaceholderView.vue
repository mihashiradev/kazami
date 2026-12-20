<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { projectById } from '@/lib/fleet'
import { t } from '@/i18n'

const route = useRoute()

const title = computed(() => {
  const p = route.params
  if (route.path.startsWith('/projects/')) return projectById(p.id)?.name ?? t('nav.page.project')
  if (p.host && p.name) return `${p.name} · ${p.host}`
  if (p.id) return `${route.meta.title} ${p.id}`
  return route.meta.title
})
</script>

<template>
  <PageTopBar :title="title" />
  <div class="placeholder">
    <h1>{{ title }}</h1>
    <p>{{ t('layout.placeholder.text') }}</p>
    <UiButton as="RouterLink" to="/" variant="primary" size="lg">{{ t('layout.placeholder.back') }}</UiButton>
  </div>
</template>

<style scoped>
.placeholder {
  max-width: 600px;
  padding: 64px 48px;
}

h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: clamp(32px, 6vw, 44px);
  font-weight: 400;
  letter-spacing: -0.66px;
  line-height: 1.2;
  overflow-wrap: anywhere;
}

p {
  margin: 12px 0 28px;
  font-size: 16px;
  color: var(--color-slate-gray);
}

@media (max-width: 639.98px) {
  .placeholder {
    padding: 40px 20px;
  }
}
</style>
