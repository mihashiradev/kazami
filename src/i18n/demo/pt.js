import { tree } from '../tree'

export default tree(import.meta.glob('../locales/pt/*.js', { eager: true, import: 'default' }))
