import { createApp } from 'vue'
import App from './App.vue'
import router from './router.js'
import i18n from './i18n.js'
import { loadConfig } from './config.js'
import { loadSettings } from './settings.js'
import { checkSession } from './authStore.js'
import './style.css'

const app = createApp(App)

// Load server config, webapp settings, and check auth session before installing the router.
// The router must be installed AFTER config loads because navigation guards
// rely on config values (e.g. feature_authentication for forced-auth redirect).
// Settings must load before mount to avoid flicker (name, background, custom CSS/JS).
// The session is checked after both: the config tells if authentication is enabled,
// the settings list the themes and languages a user can have.
// i18n must be installed before router so $t() is available in all components.
Promise.all([loadConfig(), loadSettings()]).then(checkSession).then(() => {
    app.use(i18n)
    app.use(router)
    app.mount('#app')
})
