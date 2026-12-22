import { tree } from '../tree'

export default tree(import.meta.glob('../locales/ru/*.js', { eager: true, import: 'default' }))
