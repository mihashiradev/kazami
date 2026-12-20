<script setup>
import { computed } from 'vue'
import { channelType } from '@/composables/useAlerting'

// Notification channel: a type icon in its color and the name.
const props = defineProps({
  channel: { type: Object, required: true },
  compact: { type: Boolean, default: false },
})
const type = computed(() => channelType(props.channel.type))
</script>

<template>
  <span class="chbadge" :class="{ 'is-off': channel.enabled === false, 'is-compact': compact }" :title="`${type.label}: ${channel.name}`">
    <i :style="{ background: type.color }"><component :is="type.icon" :size="compact ? 11 : 13" /></i>
    <span v-if="!compact">{{ channel.name }}</span>
  </span>
</template>

<style scoped>
.chbadge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 12.5px;
  white-space: nowrap;
}

.chbadge i {
  display: grid;
  place-items: center;
  flex: none;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  color: #fff;
}

.chbadge.is-compact i {
  width: 18px;
  height: 18px;
  border-radius: 5px;
}

.chbadge span {
  overflow: hidden;
  text-overflow: ellipsis;
}

.chbadge.is-off {
  opacity: 0.45;
}
</style>
