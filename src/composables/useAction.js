import { ref } from 'vue'

const textOf = (e) => e.text ?? String(e)

/** An action with a request: busy while it runs, a failure as text in error and by field in fields */
export function useAction() {
  const busy = ref(false)
  const error = ref('')
  const fields = ref({})
  return {
    busy,
    error,
    fields,
    /** The action result (true if it returned nothing) or undefined on failure */
    async run(action) {
      if (busy.value) return
      busy.value = true
      error.value = ''
      fields.value = {}
      try {
        return (await action()) ?? true
      } catch (e) {
        error.value = textOf(e)
        fields.value = e.fields ?? {}
      } finally {
        busy.value = false
      }
    },
  }
}

/** Loading screen data: ready — can be shown, failed — why it did not work */
export function useLoad(load) {
  const ready = ref(false)
  const failed = ref('')
  load().then(
    () => (ready.value = true),
    (e) => (failed.value = textOf(e)),
  )
  return { ready, failed }
}
