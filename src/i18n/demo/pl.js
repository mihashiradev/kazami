import { tree } from '../tree'

export default tree(import.meta.glob('../locales/pl/*.js', { eager: true, import: 'default' }))
