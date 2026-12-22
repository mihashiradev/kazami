/** Dictionary files → key tree: './settings.demo.js' becomes { settings: { demo } } */
export function tree(files) {
  const out = {}
  for (const [path, texts] of Object.entries(files).sort(([a], [b]) => a.length - b.length)) {
    const names = path.match(/([^/]+)\.js$/)[1].split('.')
    const last = names.pop()
    const parent = names.reduce((o, k) => (o[k] = { ...o[k] }), out)
    parent[last] = texts
  }
  return out
}
