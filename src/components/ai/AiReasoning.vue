<script setup>
import { computed, ref } from 'vue'
import { Bell, Boxes, ChartSpline, ChevronRight, Container, HeartPulse, History, ScrollText, Search, Server, Workflow, Zap } from 'lucide-vue-next'
import AiMarkup from './AiMarkup.vue'
import { t } from '@/i18n'

// The assistant's reasoning: while it thinks, it is typed out in gray text,
// then collapses into a "Reasoning" line that can be expanded.
// Steps are tool calls (metrics, logs, events…) with links to the same places
// the assistant looked at: any conclusion can be checked in one click.
const props = defineProps({ msg: { type: Object, required: true } })

const open = ref(false)
const thinking = computed(() => props.msg.status === 'thinking')
const ICONS = {
  metrics: ChartSpline, chart: ChartSpline, catalog: Search, search: Search, logs: ScrollText, histogram: ScrollText, count: ScrollText,
  hosts: Server, host: Server, containers: Container, container: Container, events: Zap, alerts: Bell, history: History, checks: HeartPulse, clusters: Boxes,
  traces: Workflow, trace: Workflow,
}
const seconds = computed(() => (props.msg.finishedAt ? Math.max(1, Math.round((props.msg.finishedAt - props.msg.startedAt) / 1000)) : 0))
const about = computed(() =>
  [seconds.value && t('ai.reasoning.seconds', { n: seconds.value }), props.msg.steps.length && t('ai.reasoning.steps', props.msg.steps.length)].filter(Boolean),
)
const step = computed(() => props.msg.steps.at(-1))
</script>

<template>
  <div v-if="thinking || msg.reasoning || msg.steps.length" class="ai-reason" :class="{ 'is-thinking': thinking }">
    <template v-if="thinking">
      <span class="ai-reason__live">{{ t('ai.reasoning.thinking') }}</span>
      <div class="ai-reason__tail">
        <p class="ai-reason__text"><AiMarkup :text="msg.reasoning" /><span class="ai-reason__caret" aria-hidden="true" /></p>
      </div>
      <p v-if="step" class="ai-reason__now"><component :is="ICONS[step.kind] ?? Search" :size="13" aria-hidden="true" />{{ step.text }}</p>
    </template>

    <template v-else>
      <button type="button" class="ai-reason__toggle" :aria-expanded="open" @click="open = !open">
        {{ t('ai.reasoning.title') }}
        <span v-for="x in about" :key="x" class="tnum">· {{ x }}</span>
        <ChevronRight :size="14" class="ai-reason__chev" :class="{ 'is-open': open }" aria-hidden="true" />
      </button>

      <div v-if="open" class="ai-reason__body">
        <p v-if="msg.reasoning" class="ai-reason__text"><AiMarkup :text="msg.reasoning" /></p>
        <ol v-if="msg.steps.length" class="ai-reason__steps">
          <li v-for="(s, i) in msg.steps" :key="i">
            <component :is="ICONS[s.kind] ?? Search" :size="13" aria-hidden="true" />
            <RouterLink v-if="s.to" :to="s.to">{{ s.text }}</RouterLink>
            <span v-else>{{ s.text }}</span>
          </li>
        </ol>
      </div>
    </template>
  </div>
</template>

<style scoped>
.ai-reason {
  font-size: 13px;
}

.ai-reason__live {
  display: inline-block;
  margin-bottom: 4px;
  color: transparent;
  background: linear-gradient(90deg, var(--color-ash-gray) 0%, var(--color-ink-black) 50%, var(--color-ash-gray) 100%) 0 0 / 200% 100%;
  -webkit-background-clip: text;
  background-clip: text;
  animation: ai-shimmer 1.6s linear infinite;
}

@keyframes ai-shimmer {
  to {
    background-position: -200% 0;
  }
}

.ai-reason__text {
  max-width: 560px;
  line-height: 1.55;
  white-space: pre-line;
  overflow-wrap: anywhere;
  color: var(--color-ash-gray);
}

/* Long reasoning does not push the page: the last lines are visible */
.ai-reason__tail {
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  max-height: 210px;
  overflow: hidden;
}

.ai-reason__now {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 8px;
  font-size: 12.5px;
  overflow-wrap: anywhere;
  color: var(--color-slate-gray);
}

.ai-reason__now svg {
  flex: none;
}

.ai-reason__caret {
  display: inline-block;
  width: 6px;
  height: 13px;
  margin-left: 2px;
  vertical-align: -2px;
  border-radius: 1px;
  background: var(--color-smoke-gray);
  animation: ai-blink 1s steps(2) infinite;
}

@keyframes ai-blink {
  50% {
    opacity: 0;
  }
}

.ai-reason__toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.ai-reason__toggle:hover {
  color: var(--color-ink-black);
}

.ai-reason__toggle span {
  color: var(--color-ash-gray);
}

.ai-reason__chev {
  transition: transform 0.2s var(--ease-out);
}

.ai-reason__chev.is-open {
  transform: rotate(90deg);
}

.ai-reason__body {
  margin-top: 8px;
  padding-left: 12px;
  border-left: 2px solid var(--border-hairline);
}

.ai-reason__steps {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 10px 0 0;
  padding: 0;
  list-style: none;
  font-size: 12.5px;
  color: var(--color-slate-gray);
}

.ai-reason__steps li {
  display: flex;
  align-items: baseline;
  gap: 7px;
  overflow-wrap: anywhere;
}

.ai-reason__steps li svg {
  align-self: flex-start;
  margin-top: 3px;
}

.ai-reason__steps svg {
  flex: none;
  color: var(--color-ash-gray);
}

.ai-reason__steps a {
  text-decoration: underline;
  text-decoration-color: var(--line-strong);
  text-underline-offset: 2px;
  transition: color 0.15s, text-decoration-color 0.15s;
}

.ai-reason__steps a:hover {
  color: var(--color-ink-black);
  text-decoration-color: currentColor;
}

@media (prefers-reduced-motion: reduce) {
  .ai-reason__live,
  .ai-reason__caret {
    animation: none;
    color: var(--color-slate-gray);
  }
}
</style>
