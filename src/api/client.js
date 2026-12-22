// @ts-check
// Requests to the hub: session cookie, CSRF header, one shape for errors, retry of reads on a network drop.
// Paths and request and response fields are described in types.d.ts — it is built from api/openapi.json (npm run api:types).
import { locale, t } from '@/i18n'

const PREFIX = '/api/v1'
const RETRY_MS = 400

let csrf = ''
let onUnauthorized = () => {}
let onMfaRequired = () => {}

/** Key for changing requests — comes with the profile */
export const setCsrf = (token) => (csrf = token)

/** What to do when the session has ended and when the organization has required a second factor */
export function onAccessChange({ unauthorized, mfaRequired }) {
  onUnauthorized = unauthorized
  onMfaRequired = mfaRequired
}

/** Hub error: message is a ready text in the interface language, fields are form field errors */
export class ApiError extends Error {
  constructor(status, { code, message, fields = {}, position, query }) {
    super(message)
    this.status = status
    this.code = code
    /** @type {Record<string, string>} */
    this.fields = fields ?? {}
    /** Position of the error in the PromQL query text */
    this.position = position
    /** Which of the widget's several queries failed to parse: A, B… */
    this.query = query
  }

  /** The most specific thing that can be shown in one line */
  get text() {
    return Object.values(this.fields)[0] ?? this.message
  }
}

const offline = () => new ApiError(0, { code: 'offline', message: t('hub.offline') })
const badAnswer = (status) => new ApiError(status, { code: 'bad_answer', message: t('hub.badAnswer', { status }) })

function fill(path, params = {}) {
  return path.replace(/\{(\w+)\}/g, (_, name) => encodeURIComponent(params[name]))
}

function search(query = {}) {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) for (const x of [v].flat()) if (x != null && x !== '') q.append(k, String(x))
  return q.size ? `?${q}` : ''
}

async function send(method, path, { params, query, body, version, signal } = {}) {
  /** @type {Record<string, string>} */
  const headers = { 'Accept-Language': locale }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (method !== 'get' && csrf) headers['X-Kazami-CSRF'] = csrf
  if (version) headers['If-Match'] = String(version)
  const request = () =>
    fetch(PREFIX + fill(path, params) + search(query), {
      method: method.toUpperCase(),
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    })
  let res
  try {
    res = await request().catch(async (e) => {
      if (method !== 'get' || signal?.aborted) throw e
      await new Promise((r) => setTimeout(r, RETRY_MS))
      return request()
    })
  } catch (e) {
    throw signal?.aborted ? e : offline()
  }
  if (res.ok) return res
  const info = (await res.json().catch(() => null))?.error
  // The request is found in the hub log by this number
  const id = res.headers.get('X-Request-Id')
  if (info && res.status === 500 && id) info.message += ` ${t('hub.requestId', { id })}`
  const error = info ? new ApiError(res.status, info) : badAnswer(res.status)
  if (error.code === 'unauthorized') onUnauthorized()
  if (error.code === 'mfa_setup_required') onMfaRequired()
  throw error
}

/** A plain request: api('delete', '/me/sessions/{id}', { params: { id } }) */
export async function api(method, path, options) {
  const res = await send(method, path, options)
  if (res.status === 204) return null
  return res.json().catch(() => {
    throw badAnswer(res.status)
  })
}

/** A request that the hub answers with a stream of events */
export async function apiStream(method, path, options, onEvent) {
  const res = await send(method, path, options)
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  let buffer = ''
  for (;;) {
    const { value, done } = await reader.read().catch(() => {
      throw offline()
    })
    if (done) return
    buffer += value
    const parts = buffer.split('\n\n')
    buffer = parts.pop()
    for (const part of parts) {
      const data = part.split('\n').filter((l) => l.startsWith('data:')).map((l) => l.slice(5)).join('\n')
      if (data) onEvent(JSON.parse(data))
    }
  }
}
