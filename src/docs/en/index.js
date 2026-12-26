// The articles of this language in one file: the interface loads only its own language, see src/lib/docs.js
export default import.meta.glob('./*.md', { query: '?raw', import: 'default', eager: true })
