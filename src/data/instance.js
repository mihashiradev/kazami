// What the hub knows about itself from the environment. .env has only two variables:
//   KAZAMI_SECRET_KEY — the key that encrypts secrets in the hub's database (SSO, S3, LLM, SMTP);
//   KAZAMI_PUBLIC_URL — the public address: API, sign-in, SSO return address, the address for agents.
// Everything else is set in the first setup wizard and then changed in "Settings".
// In the demo the values are filled in; a real hub gives them to the interface without the key itself — only the fingerprint.
import { HUB } from '@/data/mock'

export const INSTANCE = {
  publicUrl: HUB.url,
  secretKey: { set: true, bits: 256, fingerprint: '9c1e·47af·d2b0' },
  version: HUB.version,
}

export const ENV = {
  key: 'KAZAMI_SECRET_KEY',
  url: 'KAZAMI_PUBLIC_URL',
}

// The hub prints the setup code to its log on the first start
export const SETUP_LOG_CMD = 'docker logs kazami-hub 2>&1 | grep "setup code"'

// Whether the hub is set up. Until it is, any address leads to the wizard.
// The demo organization is already set up; the wizard opens with a button on the sign-in page in test mode.
const KEY = 'kazami:setup:v1'
export function isConfigured() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY))
    return v ? v.done !== false : true
  } catch {
    return true
  }
}
export function markConfigured() {
  try {
    localStorage.setItem(KEY, JSON.stringify({ done: true, at: Date.now() }))
  } catch {
    /* without storage, until a reload */
  }
}
