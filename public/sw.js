// Shows push notifications about alerts even when Kazami is closed. Does not cache pages:
// old metrics are worse than a "no connection" message.
// What comes in a message — internal/notify/push.go.
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()))

self.addEventListener('push', (e) => {
  let n = {}
  try {
    n = e.data.json().notification
  } catch {
    // an empty message: the browser still requires something to be shown
  }
  e.waitUntil(
    self.registration.showNotification(n.title || 'Kazami', {
      body: n.body,
      lang: n.lang,
      icon: '/icon-192.png',
      badge: '/badge-96.png',
      data: { url: n.navigate || '/' },
      // news about the same alert replaces the previous one, but sounds again
      ...(n.tag && { tag: n.tag, renotify: true }),
    }),
  )
})

self.addEventListener('notificationclick', (e) => {
  e.notification.close()
  e.waitUntil(show(new URL(e.notification.data.url, self.location.origin).href))
})

async function show(url) {
  const [page] = await self.clients.matchAll({ type: 'window' })
  if (page && new URL(url).origin === self.location.origin) {
    try {
      await page.focus()
      await page.navigate(url)
      return
    } catch {
      // the page cannot be controlled — open a new one
    }
  }
  await self.clients.openWindow(url)
}

// The browser changed the subscription address: without the new one alerts would stop arriving
self.addEventListener('pushsubscriptionchange', (e) => e.waitUntil(renew(e)))

async function renew(e) {
  const sub = e.newSubscription ?? (e.oldSubscription && (await self.registration.pushManager.subscribe(e.oldSubscription.options)))
  if (!sub) return
  const me = await fetch('/api/v1/me')
  if (!me.ok) return
  const { csrfToken } = await me.json()
  await fetch('/api/v1/me/push', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Kazami-CSRF': csrfToken },
    body: JSON.stringify(sub),
  })
}
