// @ts-check
// What the hub knows about itself: address, version, key fingerprint and whether it is set up
import { reactive, ref } from 'vue'
import { api } from '../client'

export const INSTANCE = reactive({
  publicUrl: '',
  version: '',
  secretKey: { set: false, bits: 0, fingerprint: '' },
  endpoints: { remoteWrite: '', otlpHttp: '', otlpGrpc: '', agentImage: '', agentChart: '', chartVersion: '', agentManifest: '', pin: '' }, // where programs send data
  localAgent: false, // an agent sits next to the hub and waits for setup to finish
  passwordReset: false, // mail is set up, the password can be reset by email
})

const configured = ref(false)
export const isConfigured = () => configured.value
export const markConfigured = () => (configured.value = true)

export async function loadInstance() {
  const { configured: done, ...rest } = await api('get', '/instance')
  Object.assign(INSTANCE, rest)
  configured.value = done
}
