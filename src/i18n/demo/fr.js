import { tree } from '../tree'

export default tree(import.meta.glob('../locales/fr/*.js', { eager: true, import: 'default' }))
