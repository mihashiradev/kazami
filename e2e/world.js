// Everything around the browser: a hub with empty data, an agent and a service that receives webhooks.
import { spawn } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { createServer } from 'node:http'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const exe = process.platform === 'win32' ? '.exe' : ''
const listening = (server) => new Promise((ok) => server.listen(0, '127.0.0.1', () => ok(server.address().port)))

async function freePort() {
  const server = createServer()
  const port = await listening(server)
  await new Promise((ok) => server.close(ok))
  return port
}

/** A program from bin/ with a log; stop() waits until it finishes. */
function run(name, args, env) {
  const child = spawn(join(root, 'bin', name + exe), args, { env: { ...process.env, ...env } })
  const p = { log: '', stop: () => (child.exitCode === null && child.kill(), done) }
  const done = new Promise((ok, fail) => {
    child.on('exit', ok)
    child.on('error', fail)
  })
  done.catch((e) => (p.log += e))
  p.stopped = done
  for (const out of [child.stdout, child.stderr]) out.on('data', (d) => (p.log += d))
  return p
}

export async function until(what, ready, ms = 30_000) {
  for (const end = Date.now() + ms; ; ) {
    const v = await ready()
    if (v) return v
    if (Date.now() > end) throw new Error(`did not get it in ${ms / 1000} s: ${what}`)
    await new Promise((ok) => setTimeout(ok, 200))
  }
}

export async function startWorld() {
  const dir = mkdtempSync(join(tmpdir(), 'kazami-e2e-'))
  const url = `http://localhost:${await freePort()}`
  const hub = run('kazami-hub', ['--data-dir', join(dir, 'hub'), '--http-addr', new URL(url).host, '--otlp-http-addr', '127.0.0.1:0', '--otlp-grpc-addr', '127.0.0.1:0', '--syslog-addr', '127.0.0.1:0', '--no-update-check'], {
    KAZAMI_SECRET_KEY: randomBytes(32).toString('base64'), KAZAMI_PUBLIC_URL: url,
  })
  const hooks = []
  const receiver = createServer(async (req, res) => {
    let body = ''
    for await (const part of req) body += part
    hooks.push(JSON.parse(body))
    res.end()
  })
  const programs = [hub]
  await until('the hub has started', () => fetch(`${url}/readyz`).then((r) => r.ok, () => false)).catch((e) => { throw new Error(`${e.message}\n${hub.log}`) })
  return {
    url, hub, hooks,
    hookUrl: `http://127.0.0.1:${await listening(receiver)}/alerts`,
    setupCode: () => until('the setup code in the log', () => hub.log.match(/setup code: ([0-9A-Z]{4}-[0-9A-Z]{4})/)?.[1]),
    /** An agent with the settings from the command that the wizard showed. */
    startAgent(env) {
      const agent = run('kazami-agent', [], { KAZAMI_STATE_DIR: join(dir, 'agent'), ...env })
      programs.push(agent)
      return agent
    },
    /** The agent's test message: the program does its job and exits. */
    async watchTest(env) {
      const agent = run('kazami-agent', ['watch-test'], env)
      return { code: await agent.stopped, log: agent.log }
    },
    async stop() {
      for (const p of programs.reverse()) await p.stop()
      receiver.close()
      receiver.closeAllConnections()
      rmSync(dir, { recursive: true, force: true, maxRetries: 10 })
    },
  }
}
