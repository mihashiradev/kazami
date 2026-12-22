// The path of a new team: setup wizard → first host → rule → notification → acknowledge and silence → log alert → container log.
import { execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { startWorld, until } from './world.js'

const HOST = 'e2e-host'
const RULE = 'Any memory in use'
const docker = process.env.E2E_DOCKER === '1'
const container = `kazami-e2e-${process.pid}`

let world, page, agent, token
const problems = []

test.describe.configure({ mode: 'serial' })

test.beforeAll(async ({ browser }) => {
  world = await startWorld()
  page = await browser.newPage({ baseURL: world.url })
  page.on('pageerror', (e) => problems.push(String(e)))
  page.on('console', (m) => m.type() === 'error' && !/status of 401/.test(m.text()) && problems.push(m.text()))
})

test.afterAll(async () => {
  if (docker) execFileSync('docker', ['rm', '-f', container], { stdio: 'ignore' })
  await world?.stop()
})

const button = (name, at = page) => at.getByRole('button', { name, exact: true })
/** The previous wizard step is still sliding out, and fields on the steps share names. */
async function next(title, by = 'Next') {
  await button(by).click()
  await expect(page.locator('.setup__content h1')).toHaveText(title)
}
/** The address changes without a reload, as with a link in the menu. */
const open = (href) => page.locator(`nav a[href="${href}"]`).first().click()

test('the wizard sets the hub up and lets the owner in at once', async () => {
  const password = randomBytes(12).toString('base64url')
  await page.goto('/')
  await page.getByLabel('Code from the log').fill(await world.setupCode())
  await button('Confirm').click()
  await expect(page.getByText('Code confirmed')).toBeVisible()

  await next('Organization')
  await page.getByLabel('Name', { exact: true }).fill('Acme')

  await next('Owner')
  await page.getByLabel('Name', { exact: true }).fill('Olha')
  await page.getByLabel('Work email').fill('olha@example.com')
  await page.locator('input[autocomplete=new-password]').first().fill(password)
  await page.locator('input[autocomplete=new-password]').last().fill(password)
  await next('Sign-in')
  await next('Email')
  await next('Data', 'Skip')
  await next('Kazami AI')
  await next('Ready to launch')
  await button('Launch Kazami').click()
  await expect(page.getByRole('heading', { name: 'Kazami is ready' })).toBeVisible()
  expect(world.hub.log).not.toContain(password)
})

test('a host connects with the command of the wizard', async () => {
  await button('Connect the first host').click()
  const wizard = page.getByRole('dialog', { name: 'Add host' })
  await wizard.getByRole('radio', { name: /docker run/ }).click()
  await wizard.locator('.wizard__foot .ui-btn--primary').click()
  await wizard.getByLabel('Host name').fill(HOST)
  await wizard.locator('.wizard__foot .ui-btn--primary').click()
  const command = await wizard.locator('pre').innerText()
  const env = Object.fromEntries([...command.matchAll(/-e (KAZAMI_\w+)=(\S+)/g)].map((m) => [m[1], m[2]]))
  expect(env).toMatchObject({ KAZAMI_HUB: world.url, KAZAMI_HOSTNAME: HOST })
  token = env.KAZAMI_TOKEN
  await wizard.locator('.wizard__foot .ui-btn--primary').click()
  await expect(wizard.getByText('Waiting for first data')).toBeVisible()

  if (docker) execFileSync('docker', ['run', '-d', '--name', container, 'busybox:1.37', 'sh', '-c', 'i=0; while true; do i=$((i+1)); echo "order $i paid"; sleep 1; done'])
  agent = world.startAgent(env)
  await expect(wizard.getByText(`${HOST} connected`), agent.log).toBeVisible({ timeout: 60_000 })
  await button('Done', wizard).click()
  await page.getByRole('link', { name: HOST }).first().click()
  await expect(page.getByRole('heading', { name: HOST })).toBeVisible()
  expect(agent.log).not.toContain(env.KAZAMI_TOKEN)
})

test('a webhook comes about a fired rule', async () => {
  await open('/notifications')
  await button('New channel').click()
  const channel = page.getByRole('dialog', { name: 'Notification channel' })
  await button('Webhook', channel).click()
  await channel.getByLabel(/^Name/).fill('On-call')
  await channel.getByLabel('URL').fill(world.hookUrl)
  await button('Send test', channel).click()
  await expect(channel.getByText(/^Delivered at/)).toBeVisible()
  expect(world.hooks.shift()).toMatchObject({ kind: 'test' })
  await button('Add channel', channel).click()
  await expect(channel).toBeHidden()

  await page.getByRole('tab', { name: /^Routes/ }).click()
  await page.getByText('everything not matched above').click()
  const route = page.getByRole('dialog', { name: 'Route' })
  await route.getByRole('button', { name: 'On-call' }).click()
  await route.getByLabel('Wait before first send').selectOption({ label: 'immediately' })
  await button('Save', route).click()
  await expect(route).toBeHidden()

  await open('/alerts')
  await button('New rule').click()
  const rule = page.getByRole('dialog', { name: 'Alert rule' })
  await rule.getByLabel(/^Name/).fill(RULE)
  await rule.getByLabel('PromQL query').fill('host_memory_usage_percent')
  await rule.getByLabel('Fires when the value').first().selectOption('>')
  await rule.getByPlaceholder('threshold').fill('0')
  await rule.getByLabel('For at least').selectOption({ index: 0 })
  await expect(rule.getByText('Fires for 1 series')).toBeVisible()
  await button('Create rule', rule).click()
  await expect(rule).toBeHidden()

  const hook = await until('a webhook about an alert', () => world.hooks.find((h) => h.alert.name === RULE), 60_000)
  expect(hook).toMatchObject({ kind: 'fired', org: 'acme', alert: { state: 'firing', labels: { host: HOST } } })
  expect(hook.alert.url).toContain(world.url)
})

test('an alert is acknowledged and silenced', async () => {
  await page.getByRole('tab', { name: /^Active/ }).click()
  const row = page.locator('.arow', { hasText: RULE })
  await row.click()
  const details = page.getByRole('dialog', { name: /alert/i })
  await button('Acknowledge', details).click()
  await expect(details.getByText(/Olha/).first()).toBeVisible()
  await button('Silence', details).click()
  const silence = page.getByRole('dialog', { name: 'Silence', exact: true })
  await silence.getByLabel(/^Reason/).fill('Planned work')
  await button('Add silence', silence).click()
  await expect(silence).toBeHidden()
  if (await details.isVisible()) await button('Close', details).click()
  await expect(row.getByText('Silenced')).toBeVisible()
  await page.getByRole('tab', { name: /^Silences/ }).click()
  await expect(page.getByText('Planned work')).toBeVisible()
  await page.getByRole('tab', { name: 'History' }).click()
  await expect(page.locator('.hrow', { hasText: RULE }).filter({ hasText: 'Olha' }).first()).toBeVisible()
})

test('an alert on words in logs comes with the line and a link to it', async () => {
  const LINE = 'database connection failed: order 7 answered 503'
  const say = async (...lines) => {
    const attr = (key, stringValue) => ({ key, value: { stringValue } })
    const logRecords = lines.map((stringValue, i) => ({ timeUnixNano: String((Date.now() + i) * 1e6), severityNumber: 17, body: { stringValue } }))
    const res = await fetch(`${world.url}/otlp/v1/logs`, {
      method: 'POST',
      headers: { 'content-type': 'application/json', authorization: `Bearer ${token}` },
      body: JSON.stringify({ resourceLogs: [{ resource: { attributes: [attr('service.name', 'shop')] }, scopeLogs: [{ logRecords }] }] }),
    })
    expect(res.status, await res.text()).toBe(200)
  }
  await say('database connection failed before the rule')

  await open('/alerts')
  await button('New rule').click()
  const rule = page.getByRole('dialog', { name: 'Alert rule' })
  await rule.getByLabel(/^Name/).fill('Database is lost')
  await rule.getByRole('tab', { name: 'Logs', exact: true }).click()
  await rule.getByPlaceholder('For example, database connection failed').fill('Database * failed')
  await page.keyboard.press('Enter')
  await button('5**', rule).click()
  await rule.getByPlaceholder('For example, healthcheck').fill('order 8')
  await page.keyboard.press('Enter')
  await expect(rule.getByText('1 line found')).toBeVisible()
  await button('Create rule', rule).click()
  await expect(rule).toBeHidden()

  await say('order 5 paid in 512ms', LINE, 'order 8 answered 502')
  const hook = await until('a webhook about an alert on logs', () => world.hooks.find((h) => h.alert.name === 'Database is lost'), 60_000)
  expect(hook).toMatchObject({ kind: 'fired', alert: { value: 1, labels: { service: 'shop' }, line: { text: LINE, name: 'shop' } } })

  await page.goto(hook.alert.url)
  await expect(page.locator('.log-details__msg')).toHaveText(LINE)
  await open('/alerts')
  await page.locator('.arow', { hasText: LINE }).click()
  const details = page.getByRole('dialog', { name: /alert/i })
  await expect(details.locator('pre')).toHaveText(LINE)
  await details.getByRole('link', { name: /^Open this place/ }).click()
  await expect(page.locator('.log-details__msg')).toHaveText(LINE)
})

test('the log of a container goes in real time', async () => {
  test.skip(!docker, 'needs Docker: E2E_DOCKER=1')
  await open('/containers')
  await page.getByText(container).first().click()
  const log = page.locator('.logs__msg', { hasText: /order \d+ paid/ })
  await expect(log.first()).toBeVisible()
  const last = async () => Number((await log.last().innerText()).match(/\d+/)[0])
  const seen = await last()
  await expect.poll(last).toBeGreaterThan(seen)
})

test('there are no errors in the browser and in the logs all the way', () => {
  expect(problems).toEqual([])
  for (const p of [world.hub, agent]) expect(p.log).not.toMatch(/"level":"ERROR"|level=ERROR/)
})
