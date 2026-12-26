import { tree } from '../tree'

export default tree(import.meta.glob('../locales/sv/*.js', { eager: true, import: 'default' }))
