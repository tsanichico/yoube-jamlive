import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import './style.css'
import './composables/skin'
import { registerPwa } from './pwa'

createApp(App).use(createPinia()).mount('#app')
registerPwa()
