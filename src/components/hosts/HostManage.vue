<script setup>
import { ref, watch } from 'vue'
import { Check, ScrollText, Settings2, Trash2 } from 'lucide-vue-next'
import UiButton from '@/components/ui/UiButton.vue'
import UiLetterBadge from '@/components/ui/UiLetterBadge.vue'
import UiPopover from '@/components/ui/UiPopover.vue'
import { useAction } from '@/composables/useAction'
import { t } from '@/i18n'

// Host management: move to another project, choose logs, remove from Kazami
const props = defineProps({
  api: { type: Object, required: true }, // { projects, move, remove } from @backend/hostPage
  project: { type: String, default: null },
})
const emit = defineEmits(['removed', 'logs'])

const open = ref(false)
const sure = ref(false)
const act = useAction()
watch(open, () => {
  sure.value = false
  act.error.value = ''
})
async function move(p) {
  if (p.id !== props.project && (await act.run(() => props.api.move(p.id)))) open.value = false
}
function logs() {
  open.value = false
  emit('logs')
}
async function remove() {
  if (!sure.value) return void (sure.value = true)
  if (await act.run(props.api.remove)) emit('removed')
}
</script>

<template>
  <UiPopover v-model:open="open" :width="300" align="end">
    <template #trigger="{ toggle }">
      <UiButton size="sm" variant="ghost" :aria-expanded="open" @click="toggle"><Settings2 /><span class="hide-sm">{{ t('hosts.host.manage') }}</span></UiButton>
    </template>
    <div class="hmanage">
      <h3>{{ t('hosts.host.moveTitle') }}</h3>
      <ul>
        <li v-for="p in api.projects" :key="p.id ?? '-'">
          <button type="button" :aria-pressed="p.id === project" :disabled="act.busy.value" @click="move(p)">
            <UiLetterBadge :letter="p.letter" :tint="p.tint" size="xs" />{{ p.name }}
            <Check v-if="p.id === project" :size="14" />
          </button>
        </li>
      </ul>
      <p>{{ t('hosts.host.moveNote') }}</p>
      <hr />
      <UiButton size="sm" variant="quiet" class="hmanage__act" @click="logs"><ScrollText />{{ t('hosts.logs.open') }}</UiButton>
      <hr />
      <p v-if="sure">{{ t('hosts.simple.removeNote') }}</p>
      <UiButton size="sm" :variant="sure ? 'primary' : 'quiet'" :disabled="act.busy.value" class="hmanage__act" @click="remove">
        <Trash2 />{{ t(sure ? 'hosts.simple.removeSure' : 'hosts.simple.remove') }}
      </UiButton>
      <p v-if="act.error.value" class="hmanage__err" role="alert">{{ act.error.value }}</p>
    </div>
  </UiPopover>
</template>

<style scoped>
.hmanage {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px;
}

.hmanage h3 {
  padding: 0 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--color-slate-gray);
}

.hmanage ul {
  max-height: 240px;
  padding: 0;
  margin: 0;
  overflow-y: auto;
  list-style: none;
}

.hmanage li button {
  display: flex;
  gap: 8px;
  align-items: center;
  width: 100%;
  height: 32px;
  padding: 0 6px;
  font-size: 13px;
  text-align: left;
  border-radius: 8px;
}

.hmanage li button:hover {
  background: var(--hover-bg);
}

.hmanage li svg {
  margin-left: auto;
}

.hmanage p {
  padding: 0 6px;
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.hmanage hr {
  width: 100%;
  margin: 2px 0;
  border: 0;
  border-top: 1px solid var(--border-hairline);
}

.hmanage__act {
  align-self: flex-start;
}

.hmanage .hmanage__err {
  color: var(--status-crit);
}
</style>
