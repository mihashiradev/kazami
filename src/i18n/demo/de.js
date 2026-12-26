import { tree } from '../tree'

export default tree(import.meta.glob('../locales/de/*.js', { eager: true, import: 'default' }))
