import { tree } from '../tree'

export default tree(import.meta.glob(['../locales/cs/*.js', '!**/*.demo.js', '!**/mock.js'], { eager: true, import: 'default' }))
