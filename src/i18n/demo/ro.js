import { tree } from '../tree'

export default tree(import.meta.glob('../locales/ro/*.js', { eager: true, import: 'default' }))
