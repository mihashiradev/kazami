// Style for .tint-live: sets the tint colors through animatable variables.
const KEYS = ['bg', 'ink', 'mid', 'line', 'accent', 'badge']

export function liveTint(tint) {
  return Object.fromEntries(KEYS.map((k) => [`--tl-${k}`, `var(--${tint}-${k})`]))
}
