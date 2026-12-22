// Development hub: builds the binary and runs it at http://localhost:18080 with data in data/dev.
// node tools/dev-hub.mjs [public URL]: for npm run dev:hub it is http://localhost:5174.
// The interface inside is from the last npm run build. To start from the wizard, delete data/dev.
import { randomBytes } from 'node:crypto'
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const dir = `${root}data/dev`
const bin = `${root}bin/kazami-hub-dev${process.platform === 'win32' ? '.exe' : ''}`

mkdirSync(dir, { recursive: true })
const keyFile = `${dir}/secret.key`
if (!existsSync(keyFile)) writeFileSync(keyFile, randomBytes(32).toString('base64'), { mode: 0o600 })

const env = { GOTOOLCHAIN: 'auto', ...process.env, CGO_ENABLED: '0' }
const build = spawnSync('go', ['build', '-o', bin, './cmd/kazami-hub'], { cwd: root, env, stdio: 'inherit' })
if (build.status !== 0) process.exit(1)

const hub = spawn(bin, ['--data-dir', dir, '--http-addr', 'localhost:18080', '--otlp-http-addr', 'localhost:4318', '--otlp-grpc-addr', 'localhost:4317', '--syslog-addr', 'localhost:514'], {
  env: { ...env, KAZAMI_SECRET_KEY: readFileSync(keyFile, 'utf8'), KAZAMI_PUBLIC_URL: process.argv[2] ?? 'http://localhost:18080' },
  stdio: 'inherit',
})
for (const s of ['SIGINT', 'SIGTERM']) process.on(s, () => hub.kill(s))
hub.on('exit', (code) => process.exit(code ?? 1))
