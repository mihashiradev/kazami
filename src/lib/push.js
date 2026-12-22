// @ts-check
import { sleep } from './time'

// Push notifications in this browser: what it can do and its subscription. The hub decides whom to send to.
const SERVICE_MS = 60_000 // five seconds is usually enough, but a freshly opened Chrome can take half a minute

const isApple = () => /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)

/** Why notifications cannot be enabled here: insecure, install, unsupported, denied; '' means they can */
export function pushProblem() {
  if (!isSecureContext) return 'insecure'
  if (!('serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window)) return isApple() ? 'install' : 'unsupported'
  return Notification.permission === 'denied' ? 'denied' : ''
}

const bytes = (text) => Uint8Array.from(atob(text.replaceAll('-', '+').replaceAll('_', '/')), (c) => c.charCodeAt(0))
const same = (a, b) => !!a && a.byteLength === b.byteLength && new Uint8Array(a).every((x, i) => x === b[i])

/** This browser's subscription, if there is one */
export async function subscription() {
  if (!('serviceWorker' in navigator)) return null
  const reg = await navigator.serviceWorker.getRegistration('/')
  return (await reg?.pushManager?.getSubscription()) ?? null
}

/** Subscribes the browser to messages signed with the hub key. Asks for permission, so only on a click */
export async function subscribe(key) {
  if ((await Notification.requestPermission()) !== 'granted') throw Object.assign(new Error('denied'), { reason: 'denied' })
  // The browser does not register a worker from a page whose certificate it does not trust
  await navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch((e) => {
    throw Object.assign(e, { reason: 'certificate' })
  })
  const { pushManager } = await navigator.serviceWorker.ready
  const applicationServerKey = bytes(key)
  const old = await pushManager.getSubscription()
  // A subscription with a foreign key is left over, for example, from a hub that used to live at this address
  if (old && !same(old.options.applicationServerKey, applicationServerKey)) await old.unsubscribe()
  // If the browser's push service is unreachable from this network, Chrome waits for it forever
  const tooLong = sleep(SERVICE_MS).then(() => Promise.reject(new Error('timeout')))
  return Promise.race([pushManager.subscribe({ userVisibleOnly: true, applicationServerKey }), tooLong]).catch((e) => {
    throw Object.assign(e, { reason: 'service' })
  })
}

/** By the fingerprint of the address the browser finds itself in the device list */
export async function endpointHash(endpoint) {
  const sum = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(endpoint))
  return [...new Uint8Array(sum)].map((b) => b.toString(16).padStart(2, '0')).join('')
}
