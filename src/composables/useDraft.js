import { computed, reactive, shallowRef } from 'vue'

const clone = (v) => JSON.parse(JSON.stringify(v))
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b)

/** A form draft: edits go to the hub only by the "Save" button */
export function useDraft(initial) {
  const form = reactive(clone(initial))
  const saved = shallowRef(clone(initial))
  const changed = () => Object.keys(saved.value).filter((k) => !same(form[k], saved.value[k]))
  const changes = () => Object.fromEntries(changed().map((k) => [k, clone(form[k])]))
  return {
    form,
    dirty: computed(() => changed().length > 0),
    /** Fields that differ from the saved ones */
    changes,
    /** Saved values: show them */
    reset(values) {
      saved.value = clone(values)
      Object.assign(form, clone(values))
    },
    cancel: () => Object.assign(form, clone(saved.value)),
  }
}
