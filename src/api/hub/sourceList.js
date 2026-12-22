// @ts-check
import { computed } from 'vue'
import { api } from '../client'
import { mayAnywhere } from './alertList'
import { useList } from './list'

// Sources: needed by their own section and by the menu, projects and ingest keys
export const sourceList = useList(['sources'], async (org) =>
  mayAnywhere('sources', 'read') ? (await api('get', '/orgs/{org}/sources', { params: { org } })).items : [])

/** Sources by ingest key */
export const sourcesByKey = computed(() => {
  /** @type {Record<string, { id: string, name: string }[]>} */
  const out = {}
  for (const s of sourceList.items.value) if (s.key && s.state !== 'rejected') (out[s.key.id] ??= []).push({ id: s.id, name: s.name })
  return out
})
