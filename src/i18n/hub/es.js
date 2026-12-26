import { tree } from '../tree'

export default tree(import.meta.glob(['../locales/es/*.js', '!**/*.demo.js', '!**/mock.js'], { eager: true, import: 'default' }))
