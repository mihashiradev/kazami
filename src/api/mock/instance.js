import { HUB } from '@/data/mock'

// Demo: the address, version and key fingerprint are filled in
export const INSTANCE = {
  publicUrl: HUB.url,
  secretKey: { set: true, bits: 256, fingerprint: '9c1e·47af·d2b0' },
  version: HUB.version,
  passwordReset: true,
  localAgent: true, // the agent runs next to the hub
}

// The demo organization is already set up; the wizard is opened by a button on the sign-in page in test mode
export const isConfigured = () => true
