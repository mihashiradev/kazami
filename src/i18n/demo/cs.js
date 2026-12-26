import { tree } from '../tree'

export default tree(import.meta.glob('../locales/cs/*.js', { eager: true, import: 'default' }))
