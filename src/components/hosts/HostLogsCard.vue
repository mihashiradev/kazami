<script setup>
import { computed } from 'vue'
import LinksCard from '@/components/aside/LinksCard.vue'
import { fileState } from '@/lib/hostLogs'
import { t } from '@/i18n'

// Which logs the host collects: every row leads to "Logs", next to it you see whether the file is readable
const props = defineProps({
  host: { type: String, required: true },
  logs: { type: Object, required: true }, // logSettings from @backend/hostPage
})
defineEmits(['edit'])

const items = computed(() => [
  ...['containers', 'system'].map((key) => ({
    id: key, name: t(`hosts.logs.${key}`), dot: props.logs[key] && props.logs.online ? 'ok' : 'off', note: t(props.logs[key] ? 'hosts.logs.on' : 'hosts.logs.off'),
    to: { path: '/logs', query: { type: key === 'system' ? 'system' : 'container', host: props.host } },
  })),
  ...props.logs.files.map((f) => {
    const { dot, text } = fileState(f, props.logs)
    return { id: f.path, name: f.name, title: f.path, dot, note: text, to: { path: '/logs', query: { type: 'file', host: props.host, name: f.name } } }
  }),
])
</script>

<template>
  <LinksCard :title="t('hosts.logs.title')" :items="items">
    <template v-if="logs.canEdit" #action>
      <button type="button" class="acard__act" @click="$emit('edit')">{{ t('hosts.logs.setup') }}</button>
    </template>
  </LinksCard>
</template>

<style scoped>
.acard__act {
  font-size: 13px;
  color: var(--color-slate-gray);
}

.acard__act:hover {
  color: var(--color-ink-black);
}
</style>
