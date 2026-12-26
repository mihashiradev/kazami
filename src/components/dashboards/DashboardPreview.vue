<script setup>
import { computed, ref } from 'vue'
import VariableBar from './VariableBar.vue'
import WidgetFrame from './WidgetFrame.vue'
import { useElementSize } from '@/composables/useElementSize'

// The whole dashboard, scaled down to the available width: the same grid and the same widgets as on the page.
// View only: no clicking inside, only the variable lists work.
const props = defineProps({ dashboard: { type: Object, required: true } })

const ROW = 72
const GAP = 12
const box = ref(null)
const sheet = ref(null)
const { width } = useElementSize(box)
const { height } = useElementSize(sheet)
// On a phone, one column, same as on the dashboard page
const narrow = computed(() => width.value < 520)
const inner = computed(() => (narrow.value ? 480 : 1120))
const scale = computed(() => Math.min(1, width.value / inner.value))

const vars = ref(props.dashboard.variables.length ? null : {})
</script>

<template>
  <div class="dprev">
    <VariableBar v-if="dashboard.variables.length" v-model="vars" :variables="dashboard.variables" local />
    <div ref="box" class="dprev__box" :style="{ height: `${height * scale}px` }" inert>
      <div v-if="width" ref="sheet" class="dprev__grid" :class="{ 'is-narrow': narrow }" :style="{ width: `${inner}px`, transform: `scale(${scale})`, '--row': `${ROW}px`, '--gap': `${GAP}px` }">
        <WidgetFrame
          v-for="w in dashboard.widgets"
          :key="w.id"
          :widget="w"
          :vars="vars"
          :can-edit="false"
          :style="narrow ? { gridRow: `span ${w.h}` } : { gridColumn: `span ${w.w}`, gridRow: `span ${w.h}` }"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.dprev__box {
  position: relative;
  overflow: hidden;
}

.dprev__grid {
  position: absolute;
  top: 0;
  left: 0;
  display: grid;
  grid-template-columns: repeat(12, minmax(0, 1fr));
  grid-auto-rows: var(--row);
  grid-auto-flow: row dense;
  gap: var(--gap);
  transform-origin: 0 0;
}

.dprev__grid.is-narrow {
  grid-template-columns: minmax(0, 1fr);
}

.dprev__grid > * {
  min-height: 0;
}
</style>
