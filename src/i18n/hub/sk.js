import { tree } from '../tree'

export default tree(import.meta.glob(['../locales/sk/*.js', '!**/*.demo.js', '!**/mock.js'], { eager: true, import: 'default' }))
