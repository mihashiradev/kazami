import { Marked } from 'marked'
import { locale } from '@/i18n'
import { normalize } from '@/lib/format'

// Documentation: Markdown articles, one folder per language: src/docs/<language>/<NN>-<slug>.md.
// The number sets the order, the slug sets the link /help/<slug>. One file name in all languages = one article.
// What the current language lacks is shown in Russian with a note. Images: public/docs/img/<language>/<file>.

const FALLBACK = 'ru'
const files = import.meta.glob('../docs/*/*.md', { query: '?raw', import: 'default', eager: true })

// The article header between --- … ---: simple "key: value" lines
function frontmatter(raw) {
  const m = raw.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?/)
  if (!m) return { meta: {}, body: raw }
  const meta = {}
  for (const line of m[1].split(/\r?\n/)) {
    const i = line.indexOf(':')
    if (i > 0) meta[line.slice(0, i).trim()] = line.slice(i + 1).trim()
  }
  return { meta, body: raw.slice(m[0].length) }
}

const byLang = {}
for (const [path, raw] of Object.entries(files)) {
  const [, lang, file] = path.match(/\/docs\/([^/]+)\/([^/]+)\.md$/)
  const fm = file.match(/^(\d+)-(.+)$/)
  if (!fm) continue
  const { meta, body } = frontmatter(raw)
  ;(byLang[lang] ??= {})[fm[2]] = { slug: fm[2], order: Number(fm[1]), file: `src/docs/${lang}/${file}.md`, lang, meta, body }
}

export const anchorOf = (text) =>
  normalize(text)
    .replace(/<[^>]+>/g, '')
    .replace(/&[#\w]+;/g, '-')
    .replace(/[^\p{L}\p{N}]+/gu, '-')
    .replace(/^-|-$/g, '')

// Markdown → HTML. Own rules: anchors on headings, images with a caption from alt,
// links to other articles are internal, a quote "> **Tip.** …" is a hint callout.
function render(page) {
  const headings = []
  const imgBase = (name) => `${import.meta.env.BASE_URL}docs/img/${page.lang}/${name}`
  const md = new Marked({
    gfm: true,
    renderer: {
      heading({ tokens, depth }) {
        const text = this.parser.parseInline(tokens)
        const id = anchorOf(text)
        if (depth === 2 || depth === 3) headings.push({ id, text: text.replace(/<[^>]+>/g, ''), depth })
        return `<h${depth} id="${id}"><a class="doc__anchor" href="#${id}" aria-hidden="true">#</a>${text}</h${depth}>\n`
      },
      // A paragraph of a single image becomes a <figure> directly, without a <p> around it
      paragraph({ tokens }) {
        const inner = this.parser.parseInline(tokens)
        return tokens.length === 1 && tokens[0].type === 'image' ? `${inner}\n` : `<p>${inner}</p>\n`
      },
      image({ href, text }) {
        const src = /^(https?:)?\//.test(href) ? href : imgBase(href)
        const fallback = /^(https?:)?\//.test(href) ? '' : ` data-fallback="${import.meta.env.BASE_URL}docs/img/${FALLBACK}/${href}"`
        return `<figure class="doc__shot"><img src="${src}" alt="${text}" loading="lazy"${fallback} />${text ? `<figcaption>${text}</figcaption>` : ''}</figure>`
      },
      link({ href, title, tokens }) {
        const text = this.parser.parseInline(tokens)
        const t = title ? ` title="${title}"` : ''
        if (/^(https?:|mailto:)/.test(href)) return `<a href="${href}"${t} target="_blank" rel="noopener">${text}</a>`
        if (href.startsWith('#')) return `<a href="${href}"${t}>${text}</a>`
        // Internal ones: "hosts", "hosts#adding-a-host" → an article; "/alerts" → an app section
        const to = href.startsWith('/') ? href : `/help/${href}`
        return `<a href="${to}" data-internal${t}>${text}</a>`
      },
      blockquote({ tokens }) {
        const html = this.parser.parse(tokens)
        const tone = /^<p><strong>(Важно|Важливо|Important)/.test(html) ? 'warn' : 'tip'
        return `<aside class="doc__note is-${tone}">${html}</aside>\n`
      },
    },
  })
  const html = md.parse(page.body)
  return { html, headings }
}

function build(lang) {
  const own = byLang[lang] ?? {}
  const base = byLang[FALLBACK] ?? {}
  const slugs = new Set([...Object.keys(base), ...Object.keys(own)])
  return [...slugs]
    .map((slug) => {
      const page = own[slug] ?? base[slug]
      const { html, headings } = render(page)
      return {
        slug,
        order: page.order,
        title: page.meta.title || slug,
        description: page.meta.description || '',
        file: page.file,
        fallback: page.lang !== lang,
        html,
        headings,
        // For search: the text without markup
        text: normalize(page.body.replace(/!\[[^\]]*\]\([^)]*\)/g, '').replace(/[#>*_`[\]()|-]/g, ' ')),
        raw: page.body,
      }
    })
    .sort((a, b) => a.order - b.order)
}

export const DOCS = build(locale)
export const docBySlug = (slug) => DOCS.find((d) => d.slug === slug)

/** Search: title matches rank higher, text matches come with a snippet around the first one */
export function searchDocs(query) {
  const q = normalize(query.trim())
  if (q.length < 2) return []
  const words = q.split(/\s+/)
  return DOCS.map((d) => {
    const inTitle = words.every((w) => normalize(d.title).includes(w))
    const inText = words.every((w) => d.text.includes(w) || normalize(d.title).includes(w))
    if (!inTitle && !inText) return null
    const plain = d.raw.replace(/!\[[^\]]*\]\([^)]*\)/g, '').replace(/<\/?kbd>/g, '').replace(/[*_`]/g, '').replace(/[#>|]/g, ' ').replace(/-{3,}/g, ' ').replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/\s+/g, ' ')
    const at = normalize(plain).indexOf(words[0])
    const from = Math.max(0, at - 50)
    const snippet = at < 0 ? d.description : `${from ? '…' : ''}${plain.slice(from, at + 110).trim()}…`
    // The nearest heading before the match, to jump straight to the spot
    let anchor = ''
    if (!inTitle) {
      for (const line of d.raw.split('\n')) {
        const h = line.match(/^#{2,3}\s+(.+)/)
        if (h) anchor = anchorOf(h[1])
        if (normalize(line).includes(words[0])) break
      }
    }
    return { doc: d, snippet, anchor, score: inTitle ? 0 : 1 }
  })
    .filter(Boolean)
    .sort((a, b) => a.score - b.score || a.doc.order - b.doc.order)
}
