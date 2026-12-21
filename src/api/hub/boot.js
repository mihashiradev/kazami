// @ts-check
// Before the first screen: what hub it is and who is signed in
import { isConfigured, loadInstance } from './instance'
import { useAuth } from './auth'

export async function boot() {
  await loadInstance()
  if (isConfigured()) await useAuth().reload()
}
