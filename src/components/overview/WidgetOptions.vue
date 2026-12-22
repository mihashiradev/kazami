<script setup>
import { computed } from 'vue'
import { Check } from 'lucide-vue-next'
import UiSegmented from '@/components/ui/UiSegmented.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import { useFleetState } from '@/composables/useFleetState'
import { links as allLinks } from '@/lib/overview/catalog'
import { t } from '@/i18n'

const LINKS = allLinks()

// Widget settings from the field descriptions in the catalog: no queries, only ready options
const props = defineProps({ fields: { type: Array, required: true } })
const model = defineModel({ type: Object, required: true })

const fleet = useFleetState()

const set = (key, value) => (model.value = { ...model.value, [key]: value })
const opts = (f) => (typeof f.options === 'function' ? f.options(fleet) : f.options ?? [])

// Host choice: grouped by projects, online on top
const groups = computed(() =>
  [...fleet.projects.value, { id: null, name: t('sources.tokens.noProject') }]
    .map((p) => ({ p, hosts: fleet.hostsOf(p.id).map((r) => r.host).sort((a, b) => b.online - a.online) }))
    .filter((g) => g.hosts.length),
)
function toggleIn(key, value, max) {
  const cur = model.value[key] ?? []
  if (cur.includes(value)) return set(key, cur.filter((x) => x !== value))
  if (max && cur.length >= max) return
  set(key, [...cur, value])
}
</script>

<template>
  <div class="wopts">
    <div v-for="f in fields" :key="f.key" class="k-field">
      <span>{{ f.label }}</span>

      <UiSelect v-if="f.type === 'select'" :model-value="model[f.key]" :options="opts(f)" @update:model-value="set(f.key, $event)" />

      <UiSegmented v-else-if="f.type === 'segmented'" class="wopts__seg" :model-value="model[f.key]" :options="opts(f)" size="sm" :label="f.label" @update:model-value="set(f.key, $event)" />

      <input v-else-if="f.type === 'text'" class="k-input" :value="model[f.key]" :placeholder="f.placeholder" maxlength="60" @input="set(f.key, $event.target.value)" />

      <textarea v-else-if="f.type === 'textarea'" class="k-input wopts__area" rows="4" :value="model[f.key]" :placeholder="f.placeholder" maxlength="600" @input="set(f.key, $event.target.value)" />

      <div v-else-if="f.type === 'hosts'" class="wopts__hosts">
        <div v-for="g in groups" :key="g.p.id" class="wopts__group">
          <small>{{ g.p.name }}</small>
          <div class="wopts__chips">
            <button
              v-for="h in g.hosts"
              :key="h.id"
              type="button"
              class="wchip"
              :class="{ 'is-on': (model[f.key] ?? []).includes(h.id) }"
              :disabled="!h.online || (!(model[f.key] ?? []).includes(h.id) && (model[f.key] ?? []).length >= f.max)"
              :aria-pressed="(model[f.key] ?? []).includes(h.id)"
              @click="toggleIn(f.key, h.id, f.max)"
            >
              <Check v-if="(model[f.key] ?? []).includes(h.id)" :size="13" />{{ h.id }}
            </button>
          </div>
        </div>
        <small class="wopts__count tnum">{{ t('overview.picker.selected', { n: (model[f.key] ?? []).length, max: f.max }) }}</small>
      </div>

      <div v-else-if="f.type === 'links'" class="wopts__chips">
        <button
          v-for="l in LINKS"
          :key="l.value"
          type="button"
          class="wchip"
          :class="{ 'is-on': (model[f.key] ?? []).includes(l.value) }"
          :aria-pressed="(model[f.key] ?? []).includes(l.value)"
          @click="toggleIn(f.key, l.value)"
        >
          <Check v-if="(model[f.key] ?? []).includes(l.value)" :size="13" />{{ l.label }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.wopts {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.wopts__seg {
  align-self: flex-start;
}

.wopts__area {
  height: auto !important;
  padding-top: 10px !important;
  padding-bottom: 10px !important;
  resize: vertical;
  line-height: 1.45;
}

.wopts__hosts {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.wopts__group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.wopts__group > small,
.wopts__count {
  font-size: 12px;
  color: var(--color-ash-gray);
}

.wopts__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.wchip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 11px;
  border-radius: 9999px;
  font-size: 12.5px;
  background: var(--surface-card-mist);
  transition: background 0.15s, box-shadow 0.15s;
}

.wchip:hover:not(:disabled) {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.wchip.is-on {
  color: var(--color-paper-white);
  background: var(--color-ink-black);
}

.wchip:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>
