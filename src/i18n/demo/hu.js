import { tree } from '../tree'

export default tree(import.meta.glob('../locales/hu/*.js', { eager: true, import: 'default' }))
