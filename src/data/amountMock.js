// ——— Demo data amount ———
// Pages are tested not only on the full fleet: ?data=partial — four hosts and an empty project,
// min — one calm host, empty — right after installation, many — a large fleet with dozens of problems.
// ?data=full returns the usual set. The value lives until the tab is closed, edits are kept apart from the usual ones.
const AMOUNTS = ['full', 'partial', 'min', 'empty', 'many']

function read() {
  try {
    const param = new URLSearchParams(window.location.search).get('data')
    if (AMOUNTS.includes(param)) window.sessionStorage.setItem('kazami:data', param)
    const saved = window.sessionStorage.getItem('kazami:data')
    return AMOUNTS.includes(saved) ? saved : 'full'
  } catch {
    return 'full'
  }
}
export const AMOUNT = read()

/** Own value for the amount; if not given, as in the full set */
export const byAmount = (full, other) => (AMOUNT in other ? other[AMOUNT] : full)
/** Only these records; ids by amount, if not given, all */
export const only = (list, ids) => (AMOUNT in ids ? list.filter((x) => ids[AMOUNT].includes(x.id)) : list)
/** localStorage key: edits of a cut-down set do not mix with the usual ones */
export const amountKey = (key) => (AMOUNT === 'full' ? key : `${key}:${AMOUNT}`)
