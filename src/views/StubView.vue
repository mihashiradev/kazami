<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import { useAuth } from '@/composables/useAuth'
import { t } from '@/i18n'

// A section that does not work with the hub yet. Inside settings there is already a header
const route = useRoute()
const auth = useAuth()
const inside = computed(() => !!route.meta.section)
const links = computed(() => [
  ...(auth.allowed('alerts') ? [{ to: '/alerts', label: t('nav.alerts') }] : []),
  ...(auth.allowed('hosts') ? [{ to: '/hosts', label: t('nav.hosts') }, { to: '/containers', label: t('nav.containers') }] : []),
  ...(auth.allowed('telemetry') ? [{ to: '/metrics', label: t('nav.metrics') }, { to: '/logs', label: t('nav.logs') }] : []),
  ...(auth.allowed('sources') ? [{ to: '/settings/sources', label: t('nav.sources') }] : []),
  ...(auth.org.value ? [{ to: '/projects', label: t('nav.page.projects') }] : []),
  ...(auth.allowed('users') ? [{ to: '/settings/users', label: t('nav.page.users') }] : []),
  { to: '/profile', label: t('hub.stub.profile') },
  ...(auth.allowed('org') ? [{ to: '/settings/api', label: t('hub.stub.api') }, { to: '/settings/security', label: t('hub.stub.security') }] : []),
])
</script>

<template>
  <PageTopBar v-if="!inside" :title="route.meta.title" />
  <div class="stub" :class="{ 'is-inside': inside }">
    <component :is="inside ? 'h2' : 'h1'">{{ route.meta.title }}</component>
    <p><b>{{ t('hub.stub.title') }}</b></p>
    <p>{{ t('hub.stub.text') }}</p>
    <ul>
      <li v-for="l in links" :key="l.to"><RouterLink :to="l.to">{{ l.label }}</RouterLink></li>
    </ul>
  </div>
</template>

<style scoped>
.stub {
  max-width: 600px;
  padding: 64px 48px;
}

.stub.is-inside {
  padding: 8px 0;
}

h1,
h2 {
  margin-bottom: 12px;
  font-family: Georgia, ui-serif, serif;
  font-size: clamp(32px, 6vw, 44px);
  font-weight: 400;
  letter-spacing: -0.66px;
  line-height: 1.2;
}

h2 {
  font-size: 28px;
}

p {
  margin-bottom: 6px;
  font-size: 15px;
  line-height: 1.55;
  color: var(--color-slate-gray);
}

b {
  font-weight: 500;
  color: var(--color-ink-black);
}

ul {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
  padding: 0;
  margin-top: 14px;
  list-style: none;
  font-size: 14px;
}

a {
  color: var(--color-ink-black);
  text-decoration: underline;
  text-underline-offset: 3px;
}

@media (max-width: 639.98px) {
  .stub {
    padding: 40px 20px;
  }
}
</style>
