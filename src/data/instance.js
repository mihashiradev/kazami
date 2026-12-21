// What the hub knows about itself from the environment. .env has only two variables:
//   KAZAMI_SECRET_KEY — the key that encrypts secrets in the hub's database (SSO, S3, LLM, SMTP);
//   KAZAMI_PUBLIC_URL — the public address: API, sign-in, SSO return address, the address for agents.
// Everything else is set in the first setup wizard and then changed in "Settings".
// The interface never sees the key itself — only its fingerprint.
export { INSTANCE, isConfigured } from '@backend/instance'

export const ENV = {
  key: 'KAZAMI_SECRET_KEY',
  url: 'KAZAMI_PUBLIC_URL',
}

// The hub prints the setup code to its log on the first start
export const SETUP_LOG_CMD = 'docker logs kazami-hub 2>&1 | grep "setup code"'

/** Demo build: the data is in the browser, there is no hub */
export const DEMO = import.meta.env.VITE_DEMO === '1'
