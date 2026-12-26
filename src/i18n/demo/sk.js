import { tree } from '../tree'

export default tree(import.meta.glob('../locales/sk/*.js', { eager: true, import: 'default' }))
