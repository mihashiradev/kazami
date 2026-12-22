import { tree } from '../tree'

export default tree(import.meta.glob('../locales/uk/*.js', { eager: true, import: 'default' }))
