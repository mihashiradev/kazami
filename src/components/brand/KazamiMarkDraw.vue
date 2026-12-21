<script setup>
import { useId } from 'vue'
import { SPIRAL_LINE, SPIRAL_WIDTH, SQUIRCLE } from './logo'

// Animated Kazami mark: the square appears, the spiral is drawn from the bar to the center.
// The spiral is a stroke in the background color (--mark-bg) over the square, clipped to it;
// at the end of the animation the mark matches the regular logo. Restart it by changing key.
defineProps({ delay: { type: Number, default: 0 } }) // seconds before the start
const clip = `kz-clip-${useId()}`
</script>

<template>
  <svg class="kz-draw" viewBox="0 0 520 520" role="img" aria-label="Kazami" :style="{ '--delay': `${delay}s` }">
    <defs>
      <clipPath :id="clip"><path :d="SQUIRCLE" /></clipPath>
    </defs>
    <path class="kz-draw__body" :d="SQUIRCLE" fill="currentColor" />
    <path
      class="kz-draw__spiral"
      :d="SPIRAL_LINE"
      :clip-path="`url(#${clip})`"
      fill="none"
      :stroke-width="SPIRAL_WIDTH"
      stroke-linecap="round"
      pathLength="1"
    />
  </svg>
</template>

<style scoped>
.kz-draw {
  display: block;
  flex: none;
  width: auto;
  height: 1em;
  overflow: visible;
}

.kz-draw__body {
  transform-box: fill-box;
  transform-origin: center;
  animation: kz-body 0.6s cubic-bezier(0.3, 1.4, 0.5, 1) var(--delay) both;
}

.kz-draw__spiral {
  stroke: var(--mark-bg, var(--color-paper-white));
  stroke-dasharray: 1 2;
  stroke-dashoffset: 1;
  animation: kz-spiral 1.25s cubic-bezier(0.55, 0.1, 0.25, 1) calc(var(--delay) + 0.35s) forwards;
}

@keyframes kz-body {
  from {
    opacity: 0;
    transform: scale(0.4) rotate(-25deg);
  }
}

@keyframes kz-spiral {
  to {
    stroke-dashoffset: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .kz-draw__body,
  .kz-draw__spiral {
    animation: none;
    stroke-dashoffset: 0;
  }
}
</style>
