// Documentation check: npm run docs:check
// Compares translations with the Russian original: the same files, front matter (title, description),
// the same number of headings, tables, lists and code blocks, the same images and links between articles.
// Fixes nothing, only shows where a translation diverges from the original.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const DOCS = join(root, 'src/docs')
const IMG = join(root, 'public/docs/img')
const BASE = 'ru'
const LANGS = readdirSync(DOCS, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name)

let problems = 0
const warn = (msg) => (problems++, console.log(msg))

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
    code: (body.match(/```/g) ?? []).length / 2,
    images: [...body.matchAll(/!\[[^\]]*\]\(([^)\s]+)\)/g)].map((m) => m[1]),
    links: [...noCode.matchAll(/(?<!!)\[[^\]]*\]\(([^)\s#]+)(#[^)\s]*)?\)/g)].map((m) => m[1]).filter((h) => !/^(https?:|mailto:|\/)/.test(h)),
  }
}

const baseFiles = readdirSync(join(DOCS, BASE)).filter((f) => f.endsWith('.md'))
const slugs = new Set(baseFiles.map((f) => f.replace(/^\d+-|\.md$/g, '')))

for (const lang of LANGS) {
  const files = readdirSync(join(DOCS, lang)).filter((f) => f.endsWith('.md'))
  for (const f of files) if (!baseFiles.includes(f)) warn(`[${lang}] ${f}: there is no such article in ${BASE}, the file name must be the same`)
  for (const f of baseFiles) {
    const path = join(DOCS, lang, f)
    if (!existsSync(path)) {
      warn(`[${lang}] ${f}: no translation, the Russian version is shown`)
      continue
    }
    const a = parse(join(DOCS, BASE, f))
    const b = parse(path)
    if (!b.meta.title) warn(`[${lang}] ${f}: no title in the header`)
    if (!b.meta.description) warn(`[${lang}] ${f}: no description in the header`)
    for (const k of ['h2', 'h3', 'tables', 'rows', 'notes', 'code']) {
      if (a[k] !== b[k]) warn(`[${lang}] ${f}: ${k} — ${a[k]} in the original, ${b[k]} in the translation`)
    }
    if (a.images.join() !== b.images.join()) warn(`[${lang}] ${f}: the pictures differ (${a.images.join(', ')} ≠ ${b.images.join(', ')})`)
    for (const img of b.images) {
      if (/^(https?:)?\//.test(img)) continue
      if (!existsSync(join(IMG, lang, img))) {
        if (existsSync(join(IMG, BASE, img))) warn(`[${lang}] ${f}: no screenshot ${lang}/${img}, the Russian one is shown`)
        else warn(`[${lang}] ${f}: no picture ${img} in ${lang} or in ${BASE}`)
      }
    }
    for (const l of b.links) if (!slugs.has(l)) warn(`[${lang}] ${f}: a link to an article that does not exist: "${l}"`)
  }
}

console.log(problems ? `\nProblems: ${problems}` : `The help is in order: ${baseFiles.length} articles × ${LANGS.length} languages`)
process.exitCode = problems ? 1 : 0
