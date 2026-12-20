<script setup>
import { computed } from 'vue'
import { ArrowUpRight, ChartColumnBig, CornerDownRight } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import AiMarkup from './AiMarkup.vue'
import AiChartCard from './AiChartCard.vue'
import { t } from '@/i18n'

// Structured answer: charts, a metrics table, findings, a verdict and what
// to ask next. Blocks appear one by one, as they are "generated".
const props = defineProps({ msg: { type: Object, required: true } })
const emit = defineEmits(['ask'])

const blocks = computed(() => props.msg.blocks.slice(0, props.msg.visible))
const strip = (s) => s.replace(/\*\*|`/g, '')

// The whole answer as plain text, for copying into a ticket or a team chat
const plain = computed(() =>
  props.msg.blocks
    .map((b) => {
      if (b.type === 'heading') return `\n${b.text}`
      if (b.type === 'text') return strip(b.text)
      if (b.type === 'bullets') return b.items.map((i) => `• ${strip(i)}`).join('\n')
      if (b.type === 'metrics') return [b.title, ...b.rows.map((r) => `${r.label}: ${r.value} (${r.delta})`)].join('\n')
      if (b.type === 'verdict') return [b.title, ...b.rows.map((r) => `${r.area} — ${r.rating}: ${r.reason}`)].join('\n')
      return ''
    })
    .filter(Boolean)
    .join('\n\n')
    .trim(),
)
</script>

<template>
  <div class="ai-answer">
    <TransitionGroup name="ai-block">
      <template v-for="(b, i) in blocks" :key="i">
        <div v-if="b.type === 'charts'" class="ai-charts">
          <AiChartCard v-for="c in b.items" :key="c.title" :chart="c" />
        </div>

        <section v-else-if="b.type === 'metrics'" class="ai-table">
          <h3>{{ b.title }}</h3>
          <table>
            <thead>
              <tr>
                <th>{{ t('ai.answer.metric') }}</th>
                <th class="is-num">{{ t('ai.answer.value') }}</th>
                <th class="is-num">{{ t('ai.answer.change') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in b.rows" :key="r.label">
                <td>
                  <RouterLink :to="r.to" class="ai-table__link"><ChartColumnBig :size="13" aria-hidden="true" />{{ r.label }}</RouterLink>
                </td>
                <td class="is-num tnum">{{ r.value }}</td>
                <td class="is-num tnum" :class="`is-${r.tone}`">{{ r.delta }}</td>
              </tr>
            </tbody>
          </table>
        </section>

        <h3 v-else-if="b.type === 'heading'" class="ai-heading">{{ b.text }}</h3>

        <ul v-else-if="b.type === 'bullets'" class="ai-bullets">
          <li v-for="(it, k) in b.items" :key="k"><AiMarkup :text="it" /></li>
        </ul>

        <section v-else-if="b.type === 'verdict'" class="ai-table">
          <h3>{{ b.title }}</h3>
          <table>
            <thead>
              <tr>
                <th>{{ t('ai.answer.area') }}</th>
                <th>{{ t('ai.answer.rating') }}</th>
                <th class="hide-narrow">{{ t('ai.answer.why') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="r in b.rows" :key="r.area">
                <td>{{ r.area }}</td>
                <td>
                  <span class="ai-rating"><UiStatusDot :status="r.status" />{{ r.rating }}</span>
                </td>
                <td class="ai-muted hide-narrow">{{ r.reason }}</td>
              </tr>
            </tbody>
          </table>
        </section>

        <p v-else-if="b.type === 'text'" class="ai-text"><AiMarkup :text="b.text" /></p>

        <div v-else-if="b.type === 'next'" class="ai-next">
          <template v-for="n in b.items" :key="n.label">
            <RouterLink v-if="n.to" :to="n.to" class="ai-next__item">
              <ArrowUpRight :size="13" aria-hidden="true" />{{ n.label }}
            </RouterLink>
            <button v-else type="button" class="ai-next__item" @click="emit('ask', n.prompt)">
              <CornerDownRight :size="13" aria-hidden="true" />{{ n.label }}
            </button>
          </template>
        </div>
      </template>
    </TransitionGroup>

    <footer v-if="msg.status === 'done' || msg.status === 'stopped'" class="ai-answer__foot">
      <span v-if="msg.status === 'stopped'" class="ai-muted">{{ t('ai.stopped') }}</span>
      <UiCopyButton v-if="plain" :text="plain" compact :label="t('ai.answer.copy')" />
    </footer>
  </div>
</template>

<style scoped>
.ai-answer {
  display: flex;
  flex-direction: column;
  gap: 22px;
  font-size: 14px;
  line-height: 1.55;
}

.ai-charts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 14px;
}

.ai-table h3,
.ai-heading {
  margin-bottom: 8px;
  font-size: 16px;
  font-weight: 500;
  letter-spacing: -0.1px;
}

.ai-heading {
  margin-bottom: -10px;
}

.ai-table table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.ai-table th {
  padding: 0 0 6px;
  font-size: 12px;
  font-weight: 400;
  text-align: left;
  color: var(--color-ash-gray);
}

.ai-table td {
  padding: 9px 0;
  border-top: 1px solid var(--border-hairline);
  vertical-align: middle;
}

.ai-table th + th,
.ai-table td + td {
  padding-left: 16px;
}

.ai-table .is-num {
  text-align: right;
  white-space: nowrap;
}

.ai-table__link {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--series-1);
  transition: color 0.15s;
}

.ai-table__link:hover {
  color: var(--blue-ink);
}

.is-bad { color: var(--status-crit); }
.is-good { color: var(--status-ok); }
.is-neutral { color: var(--color-slate-gray); }

.ai-rating {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  white-space: nowrap;
}

.ai-muted {
  color: var(--color-slate-gray);
}

.ai-bullets {
  list-style: disc;
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0;
  padding-left: 18px;
}

.ai-bullets li::marker {
  color: var(--color-smoke-gray);
}

.ai-text {
  max-width: 680px;
}

.ai-next {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.ai-next__item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 12px;
  border: 1px solid var(--border-hairline);
  border-radius: 9999px;
  font-size: 12.5px;
  color: var(--color-ink-soft);
  transition: background 0.15s, border-color 0.15s;
}

.ai-next__item svg {
  color: var(--color-ash-gray);
}

.ai-next__item:hover {
  border-color: transparent;
  background: var(--surface-card-mist);
}

.ai-answer__foot {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: -8px;
  font-size: 12.5px;
}

.ai-block-enter-active {
  transition: opacity 0.35s ease, transform 0.4s var(--ease-out);
}

.ai-block-enter-from {
  opacity: 0;
  transform: translateY(6px);
}

@container (max-width: 560px) {
  .hide-narrow {
    display: none;
  }
}
</style>
