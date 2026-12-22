<script setup>
import { CircleAlert } from 'lucide-vue-next'
import KazamiLogo from '@/components/brand/KazamiLogo.vue'

// A page without a menu: one centered form. Links from emails and the mandatory second factor
defineProps({
  title: { type: String, required: true },
  text: { type: String, default: '' },
  error: { type: String, default: '' },
  wide: { type: Boolean, default: false },
})
</script>

<template>
  <main class="apage">
    <KazamiLogo variant="row" class="apage__logo" />
    <div class="apage__box" :class="{ 'is-wide': wide }">
      <header>
        <h1>{{ title }}</h1>
        <p v-if="text">{{ text }}</p>
      </header>
      <slot />
      <p v-if="error" class="apage__err" role="alert"><CircleAlert :size="15" />{{ error }}</p>
    </div>
  </main>
</template>

<style scoped>
.apage {
  display: flex;
  flex-direction: column;
  min-height: 100dvh;
  padding: 28px clamp(24px, 5vw, 72px);
  background: var(--color-paper-white);
}

.apage__logo {
  height: 30px;
  align-self: flex-start;
  color: var(--color-ink-black);
}

.apage__box {
  display: flex;
  flex: 1;
  flex-direction: column;
  justify-content: center;
  gap: 14px;
  width: 100%;
  max-width: 380px;
  margin: 0 auto;
  padding: 40px 0;
}

.apage__box.is-wide {
  max-width: 560px;
}

.apage__box :deep(.apage__go) {
  justify-content: center;
  width: 100%;
  height: 42px;
}

h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: 34px;
  font-weight: 400;
  letter-spacing: -0.5px;
  line-height: 1.15;
  overflow-wrap: anywhere;
}

header {
  margin-bottom: 8px;
}

header p {
  margin-top: 8px;
  font-size: 14px;
  line-height: 1.5;
  color: var(--color-slate-gray);
}

.apage__err {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.45;
  color: var(--crit-deep);
  background: color-mix(in srgb, var(--status-crit) 10%, transparent);
}

.apage__err svg {
  flex: none;
  margin-top: 1px;
}
</style>
