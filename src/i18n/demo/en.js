import { tree } from '../tree'

export default tree(import.meta.glob('../locales/en/*.js', { eager: true, import: 'default' }))
