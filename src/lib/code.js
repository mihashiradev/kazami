// Light highlighting for shell, yaml, env and json. HTML is escaped first,
// so values typed by the user can safely be inserted through v-html.
const esc = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

const RULES = {
  shell: [
    [/(^|\s)(--?[a-z][\w-]*)/g, '$1<span class="c-flag">$2</span>'],
    [/(\\\s*)$/gm, '<span class="c-dim">$1</span>'],
    [/^(docker|sudo|curl)\b/gm, '<span class="c-cmd">$1</span>'],
    [/(KAZAMI_[A-Z_]+|OTEL_[A-Z_]+)(=)/g, '<span class="c-key">$1</span>$2'],
  ],
  yaml: [
    [/^(\s*)([\w.-]+)(:)/gm, '$1<span class="c-key">$2</span>$3'],
    [/(#.*)$/gm, '<span class="c-dim">$1</span>'],
  ],
  env: [[/^([A-Z_]+)(=)/gm, '<span class="c-key">$1</span>$2']],
  json: [[/^(\s*)("[\w-]+")(:)/gm, '$1<span class="c-key">$2</span>$3']],
}

export function highlight(code, lang = 'shell') {
  let html = esc(code)
  for (const [re, rep] of RULES[lang] ?? []) html = html.replace(re, rep)
  return html
}

/** Shell command without line breaks: "\" at the end of a line and the indent of the next become a space */
export const inOneLine = (code) => code.replace(/\s*\\\n\s*/g, ' ')

/** Copy to the clipboard with a fallback for an insecure context */
export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const area = Object.assign(document.createElement('textarea'), { value: text })
    area.style.cssText = 'position:fixed;opacity:0'
    document.body.append(area)
    area.select()
    const ok = document.execCommand('copy')
    area.remove()
    return ok
  }
}
