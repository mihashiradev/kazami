import { createApp } from 'vue'
import '@fontsource-variable/inter'
import './assets/fonts/source-serif-4.css'
import '@styles/variables.css'
import './assets/app.css'
import App from './App.vue'
import { router } from './router'
import { i18n } from './i18n'

createApp(App).use(i18n).use(router).mount('#app')
