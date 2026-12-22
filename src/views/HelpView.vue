<script setup>
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Bell,
  BookOpen,
  ChartLine,
  ChevronLeft,
  ChevronRight,
  CircleHelp,
  Download,
  FolderKanban,
  LayoutGrid,
  Rocket,
  Server,
  Settings,
  Sparkles,
  Waypoints,
} from 'lucide-vue-next'
import PageTopBar from '@/components/layout/PageTopBar.vue'
import UiModal from '@/components/ui/UiModal.vue'
import UiSearchInput from '@/components/ui/UiSearchInput.vue'
import { DOCS, docBySlug, searchDocs } from '@/lib/docs'
import { t } from '@/i18n'

// Documentation: table of contents on the left, article in the center, "On this page" on the right.
// The texts are Markdown files in src/docs/<language>/, see src/docs/README.md
const route = useRoute()
const router = useRouter()

const ICONS = {
  start: Rocket,
  overview: LayoutGrid,
  hosts: Server,
  data: ChartLine,
  alerts: Bell,
  sources: Waypoints,
  projects: FolderKanban,
  ai: Sparkles,
  settings: Settings,
  install: Download,
  faq: CircleHelp,
}
const iconOf = (slug) => ICONS[slug] ?? BookOpen

const page = computed(() => (route.params.slug ? docBySlug(route.params.slug) : null))
const index = computed(() => (page.value ? DOCS.indexOf(page.value) : -1))
const prev = computed(() => (index.value > 0 ? DOCS[index.value - 1] : null))
const next = computed(() => (index.value >= 0 && index.value < DOCS.length - 1 ? DOCS[index.value + 1] : null))

// A non-existent article goes to the table of contents
watch(
  () => route.params.slug,
  (slug) => slug && !docBySlug(slug) && router.replace('/help'),
  { immediate: true },
)
watch(
  page,
  (p) => (document.title = `${p ? p.title : t('docs.title')} · Kazami`),
  { immediate: true },
)

// ——— Search ———
const query = ref('')
const results = computed(() => searchDocs(query.value))
function openResult(r) {
  query.value = ''
  router.push({ path: `/help/${r.doc.slug}`, hash: r.anchor ? `#${r.anchor}` : '' })
}

// ——— Article body: anchors, internal links, screenshots ———
const body = ref(null)
const scroller = () => document.querySelector('.shell__main')

function scrollToHash(hash, smooth = true) {
  if (!hash) return
  const el = document.getElementById(decodeURIComponent(hash.slice(1)))
  el?.scrollIntoView({ behavior: smooth ? 'smooth' : 'auto', block: 'start' })
}
watch(
  () => [route.params.slug, route.hash],
  async ([, hash], old) => {
    await nextTick()
    if (hash) scrollToHash(hash, old?.[0] === route.params.slug)
    else scroller()?.scrollTo({ top: 0 })
    observeHeadings()
  },
  { immediate: true },
)

const shot = ref(null) // { src, alt, ratio }: an enlarged screenshot
// The window follows the picture proportions: it fits the screen entirely, both in width and in height
const ZOOM_CHROME = 176 // window margin at the top and bottom, padding and caption
const vh = ref(window.innerHeight)
const onResize = () => (vh.value = window.innerHeight)
window.addEventListener('resize', onResize)
const shotMaxH = computed(() => `${Math.max(200, vh.value - ZOOM_CHROME)}px`)
const shotWidth = computed(() => {
  if (!shot.value) return 1240
  const fitByHeight = (vh.value - ZOOM_CHROME) * shot.value.ratio + 24
  return Math.round(Math.max(320, Math.min(1240, fitByHeight)))
})
function onBodyClick(e) {
  const img = e.target.closest('img')
  // On a narrow screen a screenshot is already full width: a gesture will enlarge it, not a window
  if (img && window.innerWidth >= 640) {
    shot.value = { src: img.currentSrc || img.src, alt: img.alt, ratio: img.naturalWidth / img.naturalHeight || 4 / 3 }
    return
  }
  const a = e.target.closest('a')
  if (!a) return
  const href = a.getAttribute('href')
  if (href.startsWith('#')) {
    e.preventDefault()
    router.replace({ hash: href })
    scrollToHash(href)
  } else if (a.hasAttribute('data-internal')) {
    e.preventDefault()
    router.push(href)
  }
}
// No screenshot in this language: take the Russian one
function onBodyError(e) {
  const img = e.target
  if (img.tagName === 'IMG' && img.dataset.fallback && img.src !== new URL(img.dataset.fallback, location.href).href) {
    img.src = img.dataset.fallback
  }
}

// ——— "On this page": highlight the section that is on screen now ———
const active = ref('')
let io = null
function observeHeadings() {
  io?.disconnect()
  active.value = page.value?.headings[0]?.id ?? ''
  if (!body.value || !page.value?.headings.length) return
  io = new IntersectionObserver(
    (entries) => {
      const visible = entries.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)
      if (visible[0]) active.value = visible[0].target.id
    },
    { root: scroller(), rootMargin: '0px 0px -70% 0px' },
  )
  for (const h of page.value.headings) {
    const el = document.getElementById(h.id)
    if (el) io.observe(el)
  }
}
onBeforeUnmount(() => {
  io?.disconnect()
  window.removeEventListener('resize', onResize)
})

const tocOpen = ref(false)
watch(() => route.fullPath, () => (tocOpen.value = false))
</script>

<template>
  <PageTopBar :title="page ? page.title : t('docs.title')" />

  <div class="docs-page">
  <div class="docs" :class="{ 'is-home': !page }">
    <!-- Table of contents and search -->
    <aside class="docs__nav">
      <UiSearchInput v-model="query" :placeholder="t('docs.search')" />

      <ul v-if="query.trim().length >= 2" class="docs__results">
        <li v-for="r in results" :key="r.doc.slug + r.anchor">
          <button type="button" @click="openResult(r)">
            <b>{{ r.doc.title }}</b>
            <small>{{ r.snippet }}</small>
          </button>
        </li>
        <li v-if="!results.length" class="docs__empty">{{ t('docs.noResults', { query: query.trim() }) }}</li>
      </ul>

      <template v-else>
        <button type="button" class="docs__toggle" :aria-expanded="tocOpen" @click="tocOpen = !tocOpen">
          {{ page ? page.title : t('docs.contents') }}
          <ChevronRight :size="16" :class="{ 'is-open': tocOpen }" />
        </button>
        <nav class="docs__list" :class="{ 'is-open': tocOpen }" :aria-label="t('docs.contents')">
          <RouterLink to="/help" class="docs__link" :class="{ 'is-active': !page }">
            <BookOpen :size="16" />{{ t('docs.allArticles') }}
          </RouterLink>
          <RouterLink v-for="d in DOCS" :key="d.slug" :to="`/help/${d.slug}`" class="docs__link" :class="{ 'is-active': page?.slug === d.slug }">
            <component :is="iconOf(d.slug)" :size="16" />{{ d.title }}
          </RouterLink>
        </nav>
      </template>
    </aside>

    <!-- Table of contents as a cover -->
    <section v-if="!page" class="home">
      <h1>{{ t('docs.title') }}</h1>
      <p class="home__lead">{{ t('docs.lead') }}</p>
      <div class="home__grid">
        <RouterLink v-for="d in DOCS" :key="d.slug" :to="`/help/${d.slug}`" class="home__card">
          <component :is="iconOf(d.slug)" :size="20" class="home__icon" />
          <b>{{ d.title }}</b>
          <small>{{ d.description }}</small>
        </RouterLink>
      </div>
    </section>

    <!-- Article -->
    <article v-else :key="page.slug" class="doc">
      <header class="doc__head">
        <h1>{{ page.title }}</h1>
        <p v-if="page.description">{{ page.description }}</p>
      </header>
      <p v-if="page.fallback" class="doc__fallback">{{ t('docs.fallback') }}</p>

      <!-- The articles are our own files from the repository, not user input -->
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div ref="body" class="doc__body" @click="onBodyClick" @error.capture="onBodyError" v-html="page.html" />

      <nav class="doc__pager">
        <RouterLink v-if="prev" :to="`/help/${prev.slug}`" class="doc__pg">
          <small><ChevronLeft :size="14" />{{ t('docs.prev') }}</small>
          <b>{{ prev.title }}</b>
        </RouterLink>
        <span v-else />
        <RouterLink v-if="next" :to="`/help/${next.slug}`" class="doc__pg is-next">
          <small>{{ t('docs.next') }}<ChevronRight :size="14" /></small>
          <b>{{ next.title }}</b>
        </RouterLink>
      </nav>
      <p class="doc__source">{{ t('docs.source', { file: page.file }) }}</p>
    </article>

    <!-- On this page -->
    <aside v-if="page && page.headings.length > 1" class="docs__toc">
      <p>{{ t('docs.onThisPage') }}</p>
      <a
        v-for="h in page.headings"
        :key="h.id"
        :href="`#${h.id}`"
        :class="{ 'is-sub': h.depth === 3, 'is-active': active === h.id }"
        @click.prevent="(router.replace({ hash: `#${h.id}` }), scrollToHash(`#${h.id}`))"
      >
        {{ h.text }}
      </a>
    </aside>
  </div>
  </div>

  <UiModal :open="!!shot" :width="shotWidth" :max-height="4000" :label="shot?.alt ?? ''" @update:open="(v) => !v && (shot = null)">
    <figure v-if="shot" class="zoom">
      <img :src="shot.src" :alt="shot.alt" :style="{ maxHeight: shotMaxH }" />
      <figcaption v-if="shot.alt">{{ shot.alt }}</figcaption>
    </figure>
  </UiModal>
</template>

<style scoped>
/* The container for width queries is the wrapper, the grid is inside */
.docs-page {
  container-type: inline-size;
  padding: 30px clamp(28px, 3vw, 56px) 96px;
}

.docs {
  display: grid;
  grid-template-columns: 232px minmax(0, 1fr) 200px;
  align-items: start;
  gap: 40px;
}

.docs.is-home {
  grid-template-columns: 232px minmax(0, 1fr);
}

/* ——— Left column ——— */
.docs__nav {
  position: sticky;
  top: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.docs__list {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.docs__link {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 34px;
  padding: 6px 10px;
  border-radius: 10px;
  font-size: 14px;
  line-height: 1.3;
  color: var(--color-slate-gray);
  transition: background 0.15s, color 0.15s;
}

.docs__link svg {
  flex: none;
  color: var(--color-ash-gray);
}

.docs__link:hover {
  color: var(--color-ink-black);
  background: var(--hover-bg);
}

.docs__link.is-active {
  color: var(--color-ink-black);
  background: var(--active-bg);
}

.docs__link.is-active svg {
  color: var(--color-ink-black);
}

.docs__toggle {
  display: none;
}

.docs__results {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.docs__results button {
  display: flex;
  flex-direction: column;
  gap: 3px;
  width: 100%;
  padding: 8px 10px;
  border-radius: 10px;
  text-align: left;
}

.docs__results button:hover {
  background: var(--hover-bg);
}

.docs__results b {
  font-size: 13.5px;
  font-weight: 500;
}

.docs__results small {
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

.docs__empty {
  padding: 8px 10px;
  font-size: 13px;
  color: var(--color-ash-gray);
}

/* ——— Cover ——— */
.home h1,
.doc__head h1 {
  font-family: Georgia, ui-serif, serif;
  font-size: clamp(30px, 4vw, 40px);
  font-weight: 400;
  letter-spacing: -0.6px;
  line-height: 1.15;
}

.home__lead {
  max-width: 620px;
  margin: 10px 0 28px;
  font-size: 16px;
  line-height: 1.55;
  color: var(--color-slate-gray);
}

.home__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 250px), 1fr));
  gap: 10px;
}

.home__card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 18px;
  border-radius: var(--radius-card);
  background: var(--surface-card-mist);
  transition: box-shadow 0.2s, transform 0.2s var(--ease-out);
}

.home__card:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
  transform: translateY(-1px);
}

.home__icon {
  margin-bottom: 8px;
  color: var(--color-slate-gray);
}

.home__card b {
  font-size: 15px;
  font-weight: 500;
}

.home__card small {
  font-size: 13px;
  line-height: 1.45;
  color: var(--color-slate-gray);
}

/* ——— Article ——— */
.doc {
  min-width: 0;
  max-width: 760px;
}

.doc__head p {
  margin-top: 10px;
  font-size: 16px;
  line-height: 1.55;
  color: var(--color-slate-gray);
}

.doc__fallback {
  margin-top: 18px;
  padding: 10px 14px;
  border-radius: 12px;
  font-size: 13px;
  color: var(--orange-ink);
  background: var(--orange-bg);
}

.doc__pager {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  margin-top: 48px;
}

.doc__pg {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 14px 16px;
  border-radius: 14px;
  box-shadow: inset 0 0 0 1px var(--border-hairline);
  transition: box-shadow 0.15s;
}

.doc__pg:hover {
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray);
}

.doc__pg.is-next {
  align-items: flex-end;
  text-align: right;
}

.doc__pg small {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.doc__pg b {
  font-size: 14px;
  font-weight: 500;
}

.doc__source {
  margin-top: 18px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

/* ——— Right: on this page ——— */
.docs__toc {
  position: sticky;
  top: 16px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-left: 14px;
  border-left: 1px solid var(--border-hairline);
}

.docs__toc p {
  margin-bottom: 6px;
  font-size: 12px;
  color: var(--color-ash-gray);
}

.docs__toc a {
  padding: 4px 0;
  font-size: 13px;
  line-height: 1.35;
  color: var(--color-slate-gray);
  transition: color 0.15s;
}

.docs__toc a.is-sub {
  padding-left: 12px;
  font-size: 12.5px;
}

.docs__toc a:hover,
.docs__toc a.is-active {
  color: var(--color-ink-black);
}

.docs__toc a.is-active {
  font-weight: 500;
}

/* ——— Enlarged screenshot ——— */
.zoom {
  display: flex;
  flex-direction: column;
  align-items: center;
  min-height: 0;
  padding: 12px;
}

.zoom img {
  display: block;
  max-width: 100%;
  width: auto;
  height: auto;
  object-fit: contain;
  border-radius: 10px;
  box-shadow: 0 0 0 1px var(--border-hairline);
}

.zoom figcaption {
  margin-top: 10px;
  text-align: center;
  font-size: 13px;
  color: var(--color-slate-gray);
}

/* ——— Responsiveness ——— */
@container (max-width: 1180px) {
  .docs {
    grid-template-columns: 220px minmax(0, 1fr);
    gap: 32px;
  }
  .docs__toc {
    display: none;
  }
}

@container (max-width: 820px) {
  .docs,
  .docs.is-home {
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
  }
  .docs__nav {
    position: static;
  }
  .docs__toggle {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 40px;
    padding: 0 12px;
    border-radius: 12px;
    font-size: 14px;
    background: var(--surface-card-mist);
  }
  .docs__toggle svg {
    transition: transform 0.2s;
  }
  .docs__toggle svg.is-open {
    transform: rotate(90deg);
  }
  .docs__list {
    display: none;
  }
  .docs__list.is-open {
    display: flex;
  }
  .is-home .docs__toggle,
  .is-home .docs__list {
    display: none;
  }
}

@media (max-width: 639.98px) {
  .docs-page {
    padding: 20px 14px 64px;
  }
  .doc__pager {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>

<!-- Article text styles: v-html, so without scoped -->
<style>
.doc__body {
  margin-top: 28px;
  font-size: 15px;
  line-height: 1.65;
  color: var(--color-ink-black);
}

.doc__body > * + * {
  margin-top: 14px;
}

.doc__body h2,
.doc__body h3 {
  position: relative;
  scroll-margin-top: 16px;
  font-weight: 500;
  line-height: 1.3;
}

.doc__body h2 {
  margin-top: 40px;
  font-size: 21px;
  letter-spacing: -0.2px;
}

.doc__body h3 {
  margin-top: 28px;
  font-size: 17px;
}

.doc__anchor {
  position: absolute;
  left: -20px;
  padding-right: 6px;
  color: var(--color-ash-gray);
  opacity: 0;
  transition: opacity 0.15s;
}

.doc__body h2:hover .doc__anchor,
.doc__body h3:hover .doc__anchor {
  opacity: 1;
}

.doc__body a:not(.doc__anchor) {
  text-decoration: underline;
  text-decoration-color: color-mix(in srgb, currentColor 30%, transparent);
  text-underline-offset: 3px;
}

.doc__body a:not(.doc__anchor):hover {
  text-decoration-color: currentColor;
}

.doc__body ul,
.doc__body ol {
  padding-left: 22px;
}

.doc__body ul {
  list-style: disc;
}

.doc__body ol {
  list-style: decimal;
}

.doc__body li + li {
  margin-top: 6px;
}

.doc__body li::marker {
  color: var(--color-ash-gray);
}

.doc__body strong {
  font-weight: 500;
}

.doc__body code {
  padding: 1px 6px;
  border-radius: 6px;
  font-family: ui-monospace, 'SF Mono', Menlo, Consolas, monospace;
  font-size: 0.86em;
  background: var(--surface-card-mist);
}

.doc__body pre {
  overflow-x: auto;
  padding: 14px 16px;
  border-radius: 12px;
  font-size: 13px;
  line-height: 1.55;
  background: var(--surface-card-mist);
}

.doc__body pre code {
  padding: 0;
  background: none;
}

.doc__body kbd {
  display: inline-block;
  min-width: 22px;
  padding: 0 6px;
  border-radius: 6px;
  font-family: inherit;
  font-size: 12px;
  line-height: 20px;
  text-align: center;
  background: var(--color-paper-white);
  box-shadow: inset 0 0 0 1px var(--color-smoke-gray), 0 1px 0 var(--color-smoke-gray);
}

.doc__body table {
  width: 100%;
  border-collapse: collapse;
  font-size: 14px;
}

.doc__body th,
.doc__body td {
  padding: 9px 12px 9px 0;
  border-bottom: 1px solid var(--border-hairline);
  text-align: left;
  vertical-align: top;
}

.doc__body th {
  font-weight: 500;
  color: var(--color-slate-gray);
}

.doc__shot {
  margin: 22px 0;
}

.doc__shot img {
  display: block;
  max-width: 100%;
  width: 100%;
  border-radius: 14px;
  box-shadow: 0 0 0 1px var(--border-hairline), 0 12px 32px -18px rgb(0 0 0 / 0.25);
  cursor: zoom-in;
}

@media (max-width: 639.98px) {
  .doc__shot img {
    cursor: default;
  }
}

.doc__shot figcaption {
  margin-top: 10px;
  font-size: 13px;
  color: var(--color-slate-gray);
  text-align: center;
}

.doc__note {
  padding: 12px 16px;
  border-radius: 12px;
  font-size: 14px;
  color: var(--blue-ink);
  background: var(--blue-bg);
}

.doc__note.is-warn {
  color: var(--orange-ink);
  background: var(--orange-bg);
}

.doc__note p + p {
  margin-top: 6px;
}
</style>
