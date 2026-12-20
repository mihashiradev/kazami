<script setup>
import { computed } from 'vue'
import { avatarColor, initials } from '@/lib/people'

// Team avatars in a stack: initials on a colored circle, the extra ones as "+N"
const props = defineProps({
  members: { type: Array, required: true },
  max: { type: Number, default: 4 },
  to: { type: String, default: '' },
})

const active = computed(() => props.members.filter((m) => !m.invited))
const shown = computed(() =>
  active.value.slice(0, props.max).map((m) => ({ ...m, initials: initials(m.name), color: avatarColor(m.email) })),
)
const rest = computed(() => active.value.length - shown.value.length)
const title = computed(() => active.value.map((m) => m.name).join(', '))
</script>

<template>
  <component :is="to ? 'RouterLink' : 'span'" :to="to || undefined" class="mstack" :title="title">
    <span v-for="m in shown" :key="m.email" class="mstack__av" :style="{ background: m.color }">{{ m.initials }}</span>
    <span v-if="rest > 0" class="mstack__av is-rest tnum">+{{ rest }}</span>
  </component>
</template>

<style scoped>
.mstack {
  display: inline-flex;
  align-items: center;
}

.mstack__av {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  margin-left: -7px;
  border-radius: 50%;
  font-size: 10.5px;
  font-weight: 500;
  color: #fff;
  box-shadow: 0 0 0 2px var(--t-bg, var(--color-paper-white));
  transition: transform 0.2s var(--ease-out);
}

.mstack__av:first-child {
  margin-left: 0;
}

.mstack__av.is-rest {
  color: var(--color-ink-black);
  background: var(--color-paper-white);
}

a.mstack:hover .mstack__av {
  transform: translateY(-1px);
}
</style>
