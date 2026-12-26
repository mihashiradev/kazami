import { tree } from '../tree'

export default tree(import.meta.glob(['../locales/sv/*.js', '!**/*.demo.js', '!**/mock.js'], { eager: true, import: 'default' }))
