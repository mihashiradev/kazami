// The demo parses Grafana files the same way as the hub: node tools/grafana-check.mjs
// The hub responses are written by KAZAMI_UPDATE=1 go test -run TestGrafanaFiles ./internal/service/dashboards
import { readFileSync, readdirSync } from 'node:fs'
import { isDeepStrictEqual } from 'node:util'
import { findGrafana, fromGrafana } from '../src/lib/dashboards/grafana.js'

const dir = new URL('../internal/service/dashboards/testdata/grafana/', import.meta.url)
const read = (name) => JSON.parse(readFileSync(new URL(name, dir), 'utf8'))
let problems = 0
function compare(got, want, at) {
  if (isDeepStrictEqual(got, want)) return
  if (got && want && typeof got === 'object' && typeof want === 'object') {
    for (const k of new Set([...Object.keys(got), ...Object.keys(want)])) compare(got[k], want[k], `${at}.${k}`)
    return
  }
  problems++
  console.log(`${at}\n  got:  ${JSON.stringify(got)}\n  want:  ${JSON.stringify(want)}`)
}
const files = readdirSync(dir).filter((x) => x.endsWith('.json') && !x.endsWith('.want.json'))
for (const name of files) {
  const got = fromGrafana(findGrafana(read(name)))
  const want = read(name.replace('.json', '.want.json'))
  compare({ dashboards: got.map((x) => x.dashboard), reports: got.map((x) => x.report) }, want, name)
}
console.log(problems ? `Differences: ${problems}` : `Files: ${files.length}, no differences`)
process.exit(problems ? 1 : 0)
