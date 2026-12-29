import { createRouter, createWebHistory } from 'vue-router'
import { base, toAddress, toRoute } from './address.js'
import { config, isFeatureForced } from './config.js'
import { auth } from './authStore.js'
import RootView from './views/RootView.vue'
import LoginView from './views/LoginView.vue'
import HomeView from './views/HomeView.vue'
import AdminView from './views/AdminView.vue'
import ClientsView from './views/ClientsView.vue'
import CLIAuthView from './views/CLIAuthView.vue'

const routes = [
    {
        path: '/',
        name: 'root',
        component: RootView,
    },
    {
        path: '/login',
        name: 'login',
        component: LoginView,
    },
    {
        path: '/home',
        redirect: '/home/stats',
    },
    {
        path: '/home/:tab(stats|uploads|tokens)',
        name: 'home',
        component: HomeView,
        meta: { requiresAuth: true },
    },
    {
        path: '/admin',
        redirect: '/admin/stats',
    },
    {
        path: '/admin/:tab(stats|users|uploads)',
        name: 'admin',
        component: AdminView,
        meta: { requiresAuth: true, requiresAdmin: true },
    },
    {
        path: '/clients',
        name: 'clients',
        component: ClientsView,
    },
    {
        path: '/cli-auth',
        name: 'cli-auth',
        component: CLIAuthView,
        meta: { requiresAuth: true },
    },
    {
        path: '/upload/:id',
        redirect: to => {
            // Redirect old URLs to new format
            return { path: '/', query: { id: to.params.id, ...to.query } }
        }
    },
]

const webHistory = createWebHistory(new URL(base).pathname)

const router = createRouter({
    history: {
        ...webHistory,
        get location() { return toRoute(webHistory.location) },
        get state() { return webHistory.state },
        push: (route, data) => webHistory.push(toAddress(route), data),
        replace: (route, data) => webHistory.replace(toAddress(route), data),
        listen: callback => webHistory.listen((to, from, info) => callback(toRoute(to), toRoute(from), info)),
        createHref: route => webHistory.createHref(toAddress(route)),
    },
    routes,
})

// Users who must log in go to the login page, then come back to the page they wanted.
// It's kept in sessionStorage: a login with Google or GitHub leaves the webapp.
router.beforeEach((to) => {
    // App.vue shows the error instead of the page
    if (config.error || auth.error) return true

    if (!auth.user && requiresLogin(to)) {
        sessionStorage.setItem('plik-auth-redirect', to.fullPath)
        return { name: 'login' }
    }

    if (auth.user && to.name === 'login') {
        const redirect = sessionStorage.getItem('plik-auth-redirect') || '/'
        sessionStorage.removeItem('plik-auth-redirect')
        return redirect
    }

    if (to.meta.requiresAdmin && !auth.originalUser.admin) return '/'
    return true
})

// When authentication is forced, only the login page, the downloads and the command line clients are public
function requiresLogin(to) {
    if (to.meta.requiresAuth) return true
    if (!isFeatureForced('authentication')) return false
    const isDownload = to.name === 'root' && to.query.id
    return to.name !== 'login' && to.name !== 'clients' && !isDownload
}

export default router
