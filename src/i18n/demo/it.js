import { tree } from '../tree'

export default tree(import.meta.glob('../locales/it/*.js', { eager: true, import: 'default' }))
