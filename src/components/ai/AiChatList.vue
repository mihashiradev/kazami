<script setup>
import { nextTick, ref } from 'vue'
import { Check, Pencil, Trash2 } from 'lucide-vue-next'
import { useAction } from '@/composables/useAction'
import { agoText } from '@/lib/format'
import { t } from '@/i18n'

// Past chats: open, rename, delete (a second click confirms)
const TITLE_MAX = 60
const props = defineProps({
  chats: { type: Array, required: true },
  current: { type: String, default: '' },
  rename: { type: Function, required: true },
  remove: { type: Function, required: true },
})
const emit = defineEmits(['open'])
const { error, run } = useAction()

const editing = ref('')
const title = ref('')
const input = ref([])
async function edit(c) {
  editing.value = c.id
  title.value = c.title
  await nextTick()
  input.value[0]?.select()
}
function save(c) {
  if (editing.value !== c.id) return
  editing.value = ''
  const next = title.value.trim()
  if (next && next !== c.title) run(() => props.rename(c.id, next))
}

const sure = ref('')
function del(c) {
  if (sure.value !== c.id) return (sure.value = c.id)
  sure.value = ''
  run(() => props.remove(c.id))
}
</script>

<template>
  <p class="chats__label">{{ t('ai.view.chats') }}</p>
  <p v-if="error" class="chats__note is-err" role="alert">{{ error }}</p>
  <p v-if="!chats.length" class="chats__note">{{ t('ai.view.noChats') }}</p>
  <ul class="chats" @mouseleave="sure = ''">
    <li v-for="c in chats" :key="c.id" class="chat" :class="{ 'is-current': c.id === current }">
      <input
        v-if="editing === c.id"
        ref="input"
        v-model="title"
        class="chat__input"
        :maxlength="TITLE_MAX"
        :aria-label="t('ai.view.rename')"
        @keydown.enter="save(c)"
        @keydown.esc.stop="editing = ''"
        @blur="save(c)"
      />
      <template v-else>
        <RouterLink :to="`/ai/${c.id}`" class="chat__link" @click="emit('open')">
          <span>{{ c.title || t('ai.newChat') }}</span>
          <small>{{ agoText(c.updatedAt) }}</small>
          <Check v-if="c.id === current" :size="14" aria-hidden="true" />
        </RouterLink>
        <button type="button" class="chat__act" :title="t('ai.view.rename')" :aria-label="t('ai.view.rename')" @click="edit(c)"><Pencil :size="13" /></button>
        <button type="button" class="chat__act" :class="{ 'is-sure': sure === c.id }" :title="t('common.delete')" :aria-label="t('common.delete')" @click="del(c)">
          <template v-if="sure === c.id">{{ t('ai.view.sure') }}</template>
          <Trash2 v-else :size="13" />
        </button>
      </template>
    </li>
  </ul>
</template>

<style scoped>
.chats__label,
.chats__note {
  padding: 6px 10px 4px;
  font-size: 11.5px;
  color: var(--color-ash-gray);
}

.chats__note {
  font-size: 12.5px;
}

.chats__note.is-err {
  color: var(--status-crit);
}

.chats {
  max-height: 320px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}

.chat {
  display: flex;
  align-items: center;
  gap: 2px;
  height: 34px;
  padding-right: 4px;
  border-radius: 8px;
  font-size: 13px;
  transition: background 0.12s;
}

.chat:hover,
.chat:focus-within,
.chat.is-current {
  background: var(--hover-bg);
}

.chat__link {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 8px;
  min-width: 0;
  height: 100%;
  padding: 0 6px 0 10px;
}

.chat__link span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.chat__link small {
  font-size: 11.5px;
  white-space: nowrap;
  color: var(--color-ash-gray);
}

.chat__link svg {
  flex: none;
}

.chat__act {
  display: none;
  place-items: center;
  flex: none;
  min-width: 24px;
  height: 24px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--color-slate-gray);
}

.chat:hover .chat__act,
.chat:focus-within .chat__act {
  display: grid;
}

.chat__act:hover {
  color: var(--color-ink-black);
  background: rgb(var(--tone) / 0.06);
}

.chat__act.is-sure {
  padding: 0 8px;
  color: var(--status-crit);
}

.chat__input {
  width: 100%;
  height: 100%;
  padding: 0 10px;
  border: 0;
  outline: none;
  font: inherit;
  background: transparent;
}

/* Without a mouse there is no hover: actions are always visible */
@media (hover: none) {
  .chat__act {
    display: grid;
  }
}
</style>
