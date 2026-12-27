// The path of a new team: setup wizard → first host → rule → notification → acknowledge and silence → log alert → a count and what to make of it → container log.
import { execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { readFileSync } from 'node:fs'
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
/** Lines of the shop service with the error level. */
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

  // The features are already chosen: one button gets through the step
  await next('Features')
  await next('Owner')
  await page.getByLabel('Name', { exact: true }).fill('Olha')
  await page.getByLabel('Work email').fill('olha@example.com')
  await page.locator('input[autocomplete=new-password]').first().fill(password)
  await page.locator('input[autocomplete=new-password]').last().fill(password)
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
  await open('/alerts')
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

test('a channel of the hub is given to an agent, which writes there without the hub', async () => {
  await open('/hosts')
  await button('Add host').first().click()
  const wizard = page.getByRole('dialog', { name: 'Add host' })
  const next = wizard.locator('.wizard__foot .ui-btn--primary')
  await next.click()
  await wizard.getByLabel('Host name').fill('watcher')
  await button('Tell people from this server', wizard).click()
  await expect(next).toBeDisabled()
  await wizard.getByRole('checkbox', { name: /On-call/ }).click()
  await next.click()
  const command = await wizard.locator('pre').first().innerText()
  const env = Object.fromEntries([...command.matchAll(/-e (KAZAMI_\w+)=(\S+)/g)].map((m) => [m[1], m[2]]))
  expect(env.KAZAMI_WATCH_CHANNELS).toBeTruthy()

  const sent = await world.watchTest(env)
  expect(sent.code, sent.log).toBe(0)
  const hook = await until('a message of the agent', () => world.hooks.find((h) => h.alert.rule === 'hub-down'))
  expect(hook).toMatchObject({ kind: 'test', alert: { labels: { host: 'watcher' } } })
  await page.keyboard.press('Escape')
})

test('an alert is acknowledged and silenced', async () => {
  await open('/alerts')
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
  await say('database connection failed before the rule')

  await open('/alerts')
  await button('New rule').click()
  const rule = page.getByRole('dialog', { name: 'Alert rule' })
  await rule.getByLabel(/^Name/).fill('Database is lost')
  await rule.getByRole('tab', { name: 'Words in logs', exact: true }).click()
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

test('log lines are counted by fields from the text', async () => {
  await say('10.0.0.1 "GET /cart" 500 in 20ms', '10.0.0.2 "GET /cart" 502 in 40ms', '10.0.0.3 "POST /pay" 500 in 900ms')
  await open('/logs')
  // The link from the notification picked an exact period, and that one does not refresh by itself
  await page.getByText('1h', { exact: true }).click()
  const search = page.getByRole('textbox', { name: 'Search logs' })
  await expect(async () => {
    await search.fill('GET cart')
    await search.press('Enter')
    await expect(page.locator('.exp-list').getByText('/cart').first()).toBeVisible({ timeout: 2000 })
  }).toPass()

  // Pattern: parts of a line are picked by clicking a word
  await page.locator('.exp-list').getByText('502 in 40ms').click()
  await button('Fields from the line').click()
  const editor = page.getByRole('dialog', { name: 'Fields from the line' })
  for (const [word, name] of [['/cart', 'path'], ['502', 'status'], ['40ms', 'took']]) {
    const at = await editor.locator('.pat__line').evaluate((line, text) => {
      for (const part of line.querySelectorAll('[data-at]')) {
        const i = part.textContent.indexOf(text)
        if (i < 0) continue
        const range = document.createRange()
        range.setStart(part.firstChild, i)
        range.setEnd(part.firstChild, i + text.length)
        const box = range.getBoundingClientRect()
        return [box.x + box.width / 2, box.y + box.height / 2]
      }
    }, word)
    await page.mouse.click(...at)
    await editor.getByLabel('Name of this part').fill(name)
    await page.keyboard.press('Enter')
  }
  await button('Save', editor).click()
  await expect(editor).toBeHidden()

  // A count from text and from the builder
  await search.fill('status:>=500 | top 10 path')
  await search.press('Enter')
  const bars = page.locator('.cres__bars li')
  await expect(bars).toHaveText([/\/cart\s*2/, /\/pay\s*1/])
  const builder = page.getByRole('group', { name: 'Count builder' })
  await builder.locator('select').first().selectOption('p95')
  await expect(search).toHaveValue('status:>=500 | p95(took) by path | limit 10')
  await expect(bars).toHaveText([/\/pay\s*900 ms/, /\/cart\s*40 ms/])
  await bars.first().getByRole('button').click()
  await expect(search).toHaveValue('status:>=500 path:=/pay')
  await expect(page.locator('.exp-list').getByText('10.0.0.3')).toBeVisible()
})

test('a count is saved, put on a dashboard, watched and kept as a metric', async () => {
  const search = page.getByRole('textbox', { name: 'Search logs' })
  const count = '| p95(took) by path'
  await search.fill(count)
  await search.press('Enter')
  await expect(page.locator('.cres__bars li')).toHaveCount(2)
  const save = async (what) => {
    await button('Save').click()
    await page.locator('.lsave__menu').getByRole('button', { name: what }).click()
  }

  const file = page.waitForEvent('download')
  await button('Download').click()
  await button('CSV').click()
  expect(readFileSync(await (await file).path(), 'utf8')).toBe('\uFEFFpath,"p95(took), s"\r\n/pay,0.9\r\n/cart,0.04\r\n')

  await save(/^Query/)
  const form = page.locator('.lsave__form')
  await form.getByLabel('Name').fill('Slow pages')
  await button('Save', form).click()
  await expect(form).toBeHidden()
  await search.fill('')
  await search.press('Enter')
  await button('Saved').click()
  await page.getByRole('link', { name: /^Slow pages/ }).click()
  await expect(search).toHaveValue(count)

  // The metric counts only new lines
  await save(/^Metric/)
  const metric = page.getByRole('dialog', { name: 'Metric from logs' })
  await expect(metric.getByLabel('Name of the metric')).toHaveValue('log_took_p95_seconds')
  await button('Start counting', metric).click()
  const chart = metric.getByRole('link', { name: 'Open in Metrics →' })
  await expect(chart).toBeVisible()
  const metricUrl = await chart.getAttribute('href')
  await button('Close', metric).last().click()

  await save(/^Alert/)
  const rule = page.getByRole('dialog', { name: 'Alert rule' })
  await rule.getByLabel(/^Name/).fill('Slow page')
  await rule.getByPlaceholder('threshold').fill('1.5')
  await expect(rule.getByText('in seconds: 2 is 2 s')).toBeVisible()
  await button('Create rule', rule).click()
  await expect(rule).toBeHidden()

  await say('10.0.0.4 "GET /slow" 200 in 1800ms', '10.0.0.4 "GET /cart" 200 in 30ms')
  const hook = await until('a webhook about an alert on a count', () => world.hooks.find((h) => h.alert.name === 'Slow page'), 90_000)
  expect(hook).toMatchObject({ kind: 'fired', alert: { value: 1.8, labels: { path: '/slow' } } })

  await save(/^Dashboard widget/)
  await button('New dashboard', page.locator('.pin')).click()
  await page.getByRole('link', { name: 'Open →' }).click()
  await expect(page.locator('.wframe')).toContainText(/\/slow\s*1[.,]8/)

  await page.goto(hook.alert.url)
  await expect(search).toHaveValue(count)
  await expect(page.locator('.cres__bars li').first()).toHaveText(/\/slow\s*1\.8/)

  await expect(async () => {
    await page.goto(metricUrl)
    await expect(page.locator('main').getByText('/slow').first()).toBeVisible({ timeout: 3000 })
  }).toPass({ timeout: 120_000 })
})

test('a dashboard of Grafana is imported, and a value of a label is picked on it', async () => {
  const target = (expr) => [{ refId: 'A', expr, legendFormat: '{{host}}' }]
  const grafana = {
    title: 'From Grafana', schemaVersion: 41,
    templating: { list: [{ name: 'machine', label: 'Machine', type: 'query', query: 'label_values(host_memory_usage_percent, host)' }] },
    panels: [
      { type: 'row', title: 'Memory of $machine', gridPos: { x: 0, y: 0, w: 24, h: 1 } },
      { type: 'gauge', title: 'Memory', gridPos: { x: 0, y: 1, w: 12, h: 8 }, targets: target('host_memory_usage_percent{host="$machine"}'), fieldConfig: { defaults: { unit: 'percent' } } },
      { type: 'heatmap', title: 'Latency', gridPos: { x: 12, y: 1, w: 12, h: 8 }, targets: target('up') },
    ],
  }
  await open('/dashboards')
  await button('Import').first().click()
  const dialog = page.getByRole('dialog', { name: 'Import dashboards' })
  await dialog.locator('input[type=file]').setInputFiles({ name: 'grafana.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(grafana)) })
  await expect(dialog.getByText('Kazami has no heatmap widget')).toBeVisible()
  await expect(dialog.locator('.wframe', { hasText: '%' })).toBeVisible()
  await button('Import', dialog).click()
  await expect(dialog).toBeHidden() // it has the same list and the same widgets

  // The default value is the first in the list, the list came from the hub
  await expect(page.getByRole('heading', { name: `Memory of ${HOST}` })).toBeVisible()
  const machine = page.getByLabel('Machine')
  await expect(machine).toHaveValue(HOST)
  await machine.selectOption('all')
  await expect(page).toHaveURL(/var-machine=all/)
  await expect(page.locator('.wframe', { hasText: '%' })).toBeVisible()
})

test('the log of a container goes in real time', async () => {
  test.skip(!docker, 'needs Docker: E2E_DOCKER=1')
  await open('/services')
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
