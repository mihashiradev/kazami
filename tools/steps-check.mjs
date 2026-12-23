// The parsing of count steps in the interface understands the examples the same way as the hub: node tools/steps-check.mjs
import { readFileSync } from 'node:fs'
import { parseSteps, splitSteps, stepsText } from '../src/lib/logSteps.js'

const { good, none, bad } = JSON.parse(readFileSync(new URL('../internal/store/logs/testdata/steps.json', import.meta.url), 'utf8'))
let problems = 0
const same = (text, got, want) => {
  if (got === want) return
  problems++
  console.log(`${text}\n  got:  ${got}\n  want:  ${want}`)
}
const read = (text) => {
  const { steps } = splitSteps(text)
  if (!steps) return 'none'
  const parsed = parseSteps(steps)
  return parsed ? stepsText(parsed) : 'bad'
}
for (const [text, want] of Object.entries(good)) {
  same(text, read(text), want)
  same(want, read(`| ${want}`), want)
}
for (const text of none) same(text, read(text), 'none')
for (const text of Object.keys(bad)) same(text, read(text), 'bad')
console.log(problems ? `Differences: ${problems}` : `Examples: ${Object.keys(good).length + none.length + Object.keys(bad).length}, no differences`)
process.exit(problems ? 1 : 0)
