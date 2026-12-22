<script setup>
import { computed } from 'vue'
import { ArrowUpRight, ChartColumnBig, CircleAlert, CornerDownRight, RotateCcw } from 'lucide-vue-next'
import UiStatusDot from '@/components/ui/UiStatusDot.vue'
import UiCopyButton from '@/components/ui/UiCopyButton.vue'
import AiMarkup from './AiMarkup.vue'
import AiChartCard from './AiChartCard.vue'
import { modelNames } from '@/data/llm'
import { t } from '@/i18n'

// Structured answer: charts, a metrics table, findings, a verdict and what
// to ask next. Blocks appear one by one, as they are "generated".
const props = defineProps({ msg: { type: Object, required: true } })
const emit = defineEmits(['ask', 'retry'])

const strip = (s) => s.replace(/\*\*|`/g, '')

// The whole answer as plain text, for copying into a ticket or a team chat
const plain = computed(() =>
  props.msg.blocks
    .map((b) => {
      if (b.type === 'heading') return `\n${b.text}`
      if (b.type === 'text') return strip(b.text)
      if (b.type === 'bullets') return b.items.map((it, i) => `${b.ordered ? `${i + 1}.` : '•'} ${strip(it)}`).join('\n')
      if (b.type === 'metrics') return [b.title, ...b.rows.map((r) => `${r.label}: ${r.value}${r.delta ? ` (${r.delta})` : ''}`)].join('\n')
      if (b.type === 'code') return b.text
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
      <template v-for="(b, i) in msg.blocks" :key="i">
        <div v-if="b.type === 'charts'" class="ai-charts">
          <AiChartCard v-for="c in b.items" :key="c.title" :chart="c" />
        </div>

        <section v-else-if="b.type === 'metrics'" class="ai-table">
          <h3 v-if="b.title">{{ b.title }}</h3>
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
                  <RouterLink v-if="r.to" :to="r.to" class="ai-table__link"><ChartColumnBig :size="13" aria-hidden="true" />{{ r.label }}</RouterLink>
                  <template v-else>{{ r.label }}</template>
                </td>
                <td class="is-num tnum">{{ r.value }}</td>
                <td class="is-num tnum" :class="`is-${r.tone || 'neutral'}`">{{ r.delta }}</td>
              </tr>
            </tbody>
          </table>
        </section>

        <h3 v-else-if="b.type === 'heading'" class="ai-heading">{{ b.text }}</h3>

        <component :is="b.ordered ? 'ol' : 'ul'" v-else-if="b.type === 'bullets'" class="ai-bullets" :class="{ 'is-ordered': b.ordered }">
          <li v-for="(it, k) in b.items" :key="k"><AiMarkup :text="it" /></li>
        </component>

        <div v-else-if="b.type === 'code'" class="ai-code-block">
          <pre>{{ b.text }}</pre>
          <UiCopyButton :text="b.text" compact />
        </div>

        <section v-else-if="b.type === 'verdict'" class="ai-table">
          <h3 v-if="b.title">{{ b.title }}</h3>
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

    <p v-if="msg.status === 'error'" class="ai-answer__err" role="alert">
      <CircleAlert :size="15" aria-hidden="true" />
      <span>{{ msg.error }}</span>
      <button type="button" @click="emit('retry')"><RotateCcw :size="13" aria-hidden="true" />{{ t('ai.answer.retry') }}</button>
    </p>

    <footer v-if="['done', 'stopped', 'error'].includes(msg.status) && (plain || msg.status === 'stopped')" class="ai-answer__foot">
      <span v-if="msg.status === 'stopped'" class="ai-muted">{{ t('ai.stopped') }}</span>
      <UiCopyButton v-if="plain" :text="plain" compact :label="t('ai.answer.copy')" />
      <span v-if="msg.model" class="ai-answer__model">{{ modelNames[msg.model] ?? msg.model }}</span>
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

.ai-bullets.is-ordered {
  padding-left: 22px;
  list-style: decimal;
}

.ai-bullets.is-ordered li::marker {
  color: var(--color-slate-gray);
}

.ai-text {
  max-width: 680px;
  overflow-wrap: anywhere;
}

.ai-code-block {
  position: relative;
  padding: 12px 44px 12px 14px;
  border-radius: 12px;
  background: var(--surface-card-mist);
}

.ai-code-block pre {
  margin: 0;
  overflow-x: auto;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.55;
}

.ai-code-block :deep(.ui-copy) {
  position: absolute;
  top: 8px;
  right: 8px;
}

.ai-answer__err {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  padding: 10px 14px;
  border-radius: 12px;
  font-size: 13px;
  color: var(--crit-deep);
  background: color-mix(in srgb, var(--status-crit) 10%, transparent);
}

.ai-answer__err span {
  flex: 1;
  min-width: 200px;
  overflow-wrap: anywhere;
}

.ai-answer__err button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-weight: 500;
}

.ai-answer__model {
  color: var(--color-ash-gray);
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
