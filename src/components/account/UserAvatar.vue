<script setup>
import { computed } from 'vue'
import { useAuth } from '@/composables/useAuth'
import { avatarColor, initials } from '@/lib/people'

// A person's avatar: the profile photo, otherwise initials on a color that is stable per email
const props = defineProps({
  email: { type: String, required: true },
  name: { type: String, default: '' },
  size: { type: Number, default: 32 },
  muted: { type: Boolean, default: false }, // invited or disabled
})
const auth = useAuth()
const photo = computed(() => auth.profileOf(props.email).avatar)
</script>

<template>
  <span
    class="avatar"
    :class="{ 'is-muted': muted }"
    :style="{ width: `${size}px`, height: `${size}px`, fontSize: `${Math.round(size * 0.36)}px`, background: photo || muted ? undefined : avatarColor(email) }"
    aria-hidden="true"
  >
    <img v-if="photo" :src="photo" alt="" />
    <template v-else>{{ initials(name || email) }}</template>
  </span>
</template>

<style scoped>
.avatar {
  display: inline-grid;
  place-items: center;
  flex: none;
  overflow: hidden;
  border-radius: 50%;
  font-weight: 500;
  line-height: 1;
  color: #fff;
  user-select: none;
}

.avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.avatar.is-muted {
  color: var(--color-slate-gray);
  background: transparent;
  box-shadow: inset 0 0 0 1.5px var(--color-smoke-gray);
}
</style>
