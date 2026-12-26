// Documentation check: npm run docs:check
// Compares translations with the Russian original: the same files, front matter (title, description),
// the same number of headings, tables, lists and code blocks, the same images and links between articles,
// live anchors in links. One language: node tools/docs-check.mjs --lang=de
// Fixes nothing, only shows where a translation diverges from the original.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const root = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const DOCS = join(root, 'src/docs')
const IMG = join(root, 'public/docs/img')
const BASE = 'ru'
const PICTURES = 'en' // where there are no own images, the English ones are shown
const one = process.argv.find((x) => x.startsWith('--lang='))?.slice(7)
const LANGS = one ? [one] : readdirSync(DOCS, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name)

let problems = 0
const warn = (msg) => (problems++, console.log(msg))

// Same as in src/lib/docs.js
const anchorOf = (text) =>
  text.toLowerCase().replaceAll('ё', 'е').replace(/<[^>]+>/g, '').replace(/[^\p{L}\p{N}]+/gu, '-').replace(/^-|-$/g, '')

function parse(file) {
  const raw = readFileSync(file, 'utf8')
  const fm = raw.match(/^---\r?\n([\s\S]*?)\r?\n---/)
  const meta = Object.fromEntries((fm?.[1] ?? '').split(/\r?\n/).map((l) => [l.slice(0, l.indexOf(':')).trim(), l.slice(l.indexOf(':') + 1).trim()]))
  const body = fm ? raw.slice(fm[0].length) : raw
  const noCode = body.replace(/```[\s\S]*?```/g, '')
  return {
    meta,
    h2: (noCode.match(/^## /gm) ?? []).length,
    h3: (noCode.match(/^### /gm) ?? []).length,
    tables: (noCode.match(/^\|\s*-{3}/gm) ?? []).length,
    rows: (noCode.match(/^\|/gm) ?? []).length,
    notes: (noCode.match(/^> /gm) ?? []).length,
    warnings: (word) => noCode.split(`> **${word}`).length - 1,
    anchors: new Set([...noCode.matchAll(/^#{2,3} (.+)$/gm)].map((m) => anchorOf(m[1]))),
    jumps: [...noCode.matchAll(/(?<!!)\[[^\]]*\]\(([^)\s#]*)#([^)\s]+)\)/g)].map((m) => [m[1], m[2]]).filter(([to]) => !/^(https?:|\/)/.test(to)),
    code: (body.match(/```/g) ?? []).length / 2,
    images: [...body.matchAll(/!\[[^\]]*\]\(([^)\s]+)\)/g)].map((m) => m[1]),
    links: [...noCode.matchAll(/(?<!!)\[[^\]]*\]\(([^)\s#]+)(#[^)\s]*)?\)/g)].map((m) => m[1]).filter((h) => !/^(https?:|mailto:|\/)/.test(h)),
  }
}

const baseFiles = readdirSync(join(DOCS, BASE)).filter((f) => f.endsWith('.md'))
const slugs = new Set(baseFiles.map((f) => f.replace(/^\d+-|\.md$/g, '')))

const textOf = async (lang, file, get) => get((await import(pathToFileURL(join(root, `src/i18n/locales/${lang}/${file}.js`)).href)).default)
const important = (lang) => textOf(lang, 'docs', (x) => x.important)
const baseWord = await important(BASE)

for (const lang of LANGS) {
  const word = await important(lang).catch(() => '')
  const anchors = {}
  const files = readdirSync(join(DOCS, lang)).filter((f) => f.endsWith('.md'))
  for (const f of files) if (!baseFiles.includes(f)) warn(`[${lang}] ${f}: there is no such article in ${BASE}, the file name must be the same`)
  for (const f of baseFiles) {
    const path = join(DOCS, lang, f)
    if (!existsSync(path)) {
      warn(`[${lang}] ${f}: no translation`)
      continue
    }
    const a = parse(join(DOCS, BASE, f))
    const b = parse(path)
    if (!b.meta.title) warn(`[${lang}] ${f}: no title in the header`)
    if (!b.meta.description) warn(`[${lang}] ${f}: no description in the header`)
    for (const k of ['h2', 'h3', 'tables', 'rows', 'notes', 'code']) {
      if (a[k] !== b[k]) warn(`[${lang}] ${f}: ${k} — ${a[k]} in the original, ${b[k]} in the translation`)
    }
    if (a.warnings(baseWord) !== b.warnings(word)) warn(`[${lang}] ${f}: ${b.warnings(word)} warnings "${word}", ${a.warnings(baseWord)} in the original`)
    anchors[f.replace(/^\d+-|\.md$/g, '')] = b.anchors
    if (a.images.join() !== b.images.join()) warn(`[${lang}] ${f}: the pictures differ (${a.images.join(', ')} ≠ ${b.images.join(', ')})`)
    for (const img of b.images) {
      if (/^(https?:)?\//.test(img)) continue
      if (!existsSync(join(IMG, lang, img))) {
        if (existsSync(join(IMG, lang))) warn(`[${lang}] ${f}: no screenshot ${lang}/${img}, the English one is shown`)
        else if (!existsSync(join(IMG, PICTURES, img))) warn(`[${lang}] ${f}: no picture ${PICTURES}/${img}`)
      }
    }
    for (const l of b.links) if (!slugs.has(l)) warn(`[${lang}] ${f}: a link to an article that does not exist: "${l}"`)
  }
  // The container page links to this section: containers.control.anchor
  const control = await textOf(lang, 'containers', (x) => x.control.anchor).catch(() => '')
  if (anchors.hosts && !anchors.hosts.has(control)) warn(`[${lang}] the article "hosts" has no section #${control}, the page of a container links to it`)
  for (const f of baseFiles) {
    const path = join(DOCS, lang, f)
    if (!existsSync(path)) continue
    for (const [to, at] of parse(path).jumps) {
      const page = to || f.replace(/^\d+-|\.md$/g, '')
      if (anchors[page] && !anchors[page].has(decodeURIComponent(at))) warn(`[${lang}] ${f}: the article "${page}" has no section #${at}`)
    }
  }
}

console.log(problems ? `\nProblems: ${problems}` : `The help is in order: ${baseFiles.length} articles, ${LANGS.length} languages`)
process.exitCode = problems ? 1 : 0
