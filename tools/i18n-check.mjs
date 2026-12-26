// Dictionary check: node tools/i18n-check.mjs [--lang=de] [namespace ...]
// 1) all languages have the same keys, placeholders and required number of forms as ru; 2) messages compile (no bare @ { } |);
// 3) hub texts (internal/i18n/*.toml): complete in all languages and match the interface if the key exists there too;
// 4) all t('ns.key') from src exist in ru; 5) hub audit actions are named and grouped by topic; 6) how many lines with Cyrillic are left in files (a hint).
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { pathToFileURL } from 'node:url'
import { baseCompile } from '@intlify/message-compiler'
import { pluralForms } from '../src/i18n/plural.js'

const root = new URL('..', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1')
const args = process.argv.slice(2)
const one = args.find((x) => x.startsWith('--lang='))?.slice(7)
const only = args.filter((x) => !x.startsWith('--'))
const dir = join(root, 'src/i18n/locales')
const LANGS = one ? [...new Set(['ru', 'en', one])] : readdirSync(dir)
let problems = 0
const report = (msg) => (problems++, console.log(msg))

const flat = (o, p = '', out = {}) => {
  for (const [k, v] of Object.entries(o)) {
    const key = p ? `${p}.${k}` : k
    if (v && typeof v === 'object') flat(v, key, out)
    else out[key] = v
  }
  return out
}

const dicts = {}
for (const lang of LANGS) {
  dicts[lang] = {}
  for (const f of readdirSync(join(dir, lang))) {
    const ns = f.replace(/\.js$/, '')
    if (only.length && !only.includes(ns)) continue
    const mod = await import(pathToFileURL(join(dir, lang, f)).href)
    Object.assign(dicts[lang], flat(mod.default, ns))
  }
}

// "{n} of {total}" → {n},{total}: placeholders must not be lost, translated or invented
const places = (v) => [...new Set(v.match(/\{\{?[\w.]+\}?\}/g))].sort().join()
const CYRILLIC = ['ru', 'uk']
for (const lang of LANGS.filter((l) => l !== 'ru')) {
  for (const k of Object.keys(dicts.ru)) if (!(k in dicts[lang])) report(`[${lang}] no key ${k}`)
  for (const k of Object.keys(dicts[lang])) if (!(k in dicts.ru)) report(`[${lang}] extra key ${k}`)
  for (const [k, v] of Object.entries(dicts[lang])) {
    const base = dicts.ru[k]
    if (typeof v !== 'string' || typeof base !== 'string') continue
    if (places(v) !== places(base)) report(`[${lang}] ${k}: placeholders ${places(v) || 'none'}, want ${places(base) || 'none'}`)
    const forms = v.split(' | ').length
    if (base.includes(' | ') ? forms !== pluralForms(lang) : forms > 1) report(`[${lang}] ${k}: ${forms} plural forms, want ${base.includes(' | ') ? pluralForms(lang) : 1}`)
    if (!CYRILLIC.includes(lang) && /[А-Яа-яЁёІіЇїЄє]/.test(v) && !/[А-Яа-яЁёІіЇїЄє]/.test(dicts.en[k] ?? '')) report(`[${lang}] ${k}: Cyrillic in "${v}"`)
  }
}
for (const lang of LANGS) {
  for (const [k, v] of Object.entries(dicts[lang])) {
    if (typeof v !== 'string') { report(`[${lang}] ${k}: not a string`); continue }
    baseCompile(v, { onError: (e) => report(`[${lang}] ${k}: syntax error in "${v}": ${e.message}`) })
  }
}

// The hub toml has only tables and strings in double quotes
const hubTexts = (lang) => {
  const out = {}
  let table = ''
  readFileSync(join(root, `internal/i18n/${lang}.toml`), 'utf8').split(/\r?\n/).forEach((line, i) => {
    if (!line.trim() || line.startsWith('#')) return
    const head = line.match(/^\[([\w.]+)\]$/)
    const row = line.match(/^(\w+) = (".*")$/)
    if (head) table = head[1]
    else if (row) out[`${table}.${row[1]}`] = JSON.parse(row[2])
    else report(`[${lang}.toml] line ${i + 1} is not parsed: ${line}`)
  })
  return out
}
if (!only.length) {
  const hub = Object.fromEntries(LANGS.map((l) => [l, hubTexts(l)]))
  const plain = (v) => v.replace(/\{'(.*?)'\}/g, '$1')
  for (const lang of LANGS) {
    for (const k of Object.keys(hub.ru)) if (!(k in hub[lang])) report(`[${lang}.toml] no key ${k}`)
    for (const [k, v] of Object.entries(hub[lang])) {
      if (!(k in hub.ru)) report(`[${lang}.toml] extra key ${k}`)
      else if (places(v) !== places(hub.ru[k])) report(`[${lang}.toml] ${k}: placeholders ${places(v) || 'none'}, want ${places(hub.ru[k]) || 'none'}`)
      if (k in dicts[lang] && plain(dicts[lang][k]) !== v) report(`[${lang}] ${k}: "${dicts[lang][k]}" in the interface, "${v}" in the hub`)
    }
  }
}

// Every audit action the hub writes is named in the interface and falls into exactly one filter topic
if (!only.length) {
  const { AUDIT_GROUPS } = await import(pathToFileURL(join(root, 'src/lib/audit.js')).href)
  const src = readFileSync(join(root, 'internal/service/audit/audit.go'), 'utf8')
  const actions = [...src.slice(0, src.indexOf('// Kinds of actors')).matchAll(/^\t\w+\s+= "(\w+)"/gm)].map((m) => m[1])
  if (!actions.length) report('audit.go: no actions found')
  for (const a of actions) {
    if (!(`settings.audit.${a}` in dicts.ru)) report(`audit log: no text settings.audit.${a}`)
    const n = Object.values(AUDIT_GROUPS).flat().filter((x) => x === a).length
    if (n !== 1) report(`audit log: the action ${a} is in ${n} topics of src/lib/audit.js`)
  }
}

const walk = (d, out = []) => {
  for (const f of readdirSync(d)) {
    const p = join(d, f)
    if (statSync(p).isDirectory()) { if (f !== 'i18n') walk(p, out) }
    else if (/\.(vue|js)$/.test(f)) out.push(p)
  }
  return out
}
const RE = /(?<![\w.$])\$?t\(\s*['"`]([A-Za-z0-9_-]+\.[A-Za-z0-9_.-]+)['"`]/g
const left = []
for (const file of walk(join(root, 'src'))) {
  const src = readFileSync(file, 'utf8')
  for (const m of src.matchAll(RE)) {
    const ns = m[1].split('.')[0]
    if (only.length && !only.includes(ns)) continue
    if (!(m[1] in dicts.ru)) report(`${relative(root, file)}: t('${m[1]}') is not in ru`)
  }
  const lines = src.split('\n').filter((l) => /[А-Яа-яЁё]/.test(l) && !/^\s*(\/\/|\/\*|\*|<!--)/.test(l))
  if (lines.length) left.push([lines.length, relative(root, file)])
}
console.log(problems ? `\nProblems: ${problems}` : 'The dictionaries are in order')
process.exitCode = problems ? 1 : 0
if (process.env.LEFT) {
  console.log('\nLines with Cyrillic (without comments):')
  for (const [n, f] of left.sort((a, b) => b[0] - a[0])) console.log(String(n).padStart(4), f)
}
