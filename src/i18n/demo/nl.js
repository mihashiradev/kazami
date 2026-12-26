import { tree } from '../tree'

export default tree(import.meta.glob('../locales/nl/*.js', { eager: true, import: 'default' }))
