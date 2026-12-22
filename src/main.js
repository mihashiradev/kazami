import { createApp } from 'vue'
import '@fontsource-variable/inter'
import './assets/fonts/source-serif-4.css'
import '@styles/variables.css'
import './assets/app.css'
import './assets/dark.css'
import './lib/theme'
import { boot } from '@backend/boot'
import App from './App.vue'
import HubDownView from './views/HubDownView.vue'
import { router } from './router'
import { i18n } from './i18n'

// First we find out what hub this is and who is signed in: the first page depends on it
boot().then(
  () => createApp(App).use(i18n).use(router).mount('#app'),
  (e) => createApp(HubDownView, { error: e.text ?? String(e) }).use(i18n).mount('#app'),
)
