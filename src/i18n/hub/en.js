import { tree } from '../tree'

export default tree(import.meta.glob(['../locales/en/*.js', '!**/*.demo.js', '!**/mock.js'], { eager: true, import: 'default' }))
