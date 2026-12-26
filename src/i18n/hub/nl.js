import { tree } from '../tree'

export default tree(import.meta.glob(['../locales/nl/*.js', '!**/*.demo.js', '!**/mock.js'], { eager: true, import: 'default' }))
