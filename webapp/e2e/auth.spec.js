import { test, expect, ADMIN_LOGIN, ADMIN_PASSWORD } from './fixtures.js'

test.describe('Authentication', () => {
    test('login page shows form', async ({ page }) => {
        await page.goto('/#/login')
        await page.waitForLoadState('networkidle')

        await expect(page.getByText('Sign in to your account')).toBeVisible()
        await expect(page.getByPlaceholder('Enter your login')).toBeVisible()
        await expect(page.getByPlaceholder('Enter your password')).toBeVisible()
        await expect(page.getByRole('button', { name: /Sign in/i })).toBeVisible()
    })

    test('login with valid credentials redirects to upload page', async ({ page }) => {
        await page.goto('/#/login')
        await page.waitForLoadState('networkidle')

        await page.getByPlaceholder('Enter your login').fill(ADMIN_LOGIN)
        await page.getByPlaceholder('Enter your password').fill(ADMIN_PASSWORD)
        await page.getByRole('button', { name: /Sign in/i }).click()

        // After successful login, should land on the main upload page
        await expect(page.getByRole('heading', { name: 'Upload Settings' })).toBeVisible({ timeout: 5_000 })
    })

    test('login with invalid credentials shows error', async ({ page }) => {
        await page.goto('/#/login')
        await page.waitForLoadState('networkidle')

        await page.getByPlaceholder('Enter your login').fill('baduser')
        await page.getByPlaceholder('Enter your password').fill('badpassword')
        await page.getByRole('button', { name: /Sign in/i }).click()

        await expect(page.getByText('Invalid credentials')).toBeVisible()
    })

    test('login shows the error of the server when it fails', async ({ page }) => {
        await page.route('**/auth/local/login', (route) => route.fulfill({ status: 500, body: 'unable to get user from metadata backend' }))
        await page.goto('/#/login')

        await page.getByPlaceholder('Enter your login').fill(ADMIN_LOGIN)
        await page.getByPlaceholder('Enter your password').fill(ADMIN_PASSWORD)
        await page.getByRole('button', { name: /Sign in/i }).click()

        await expect(page.getByText('unable to get user from metadata backend')).toBeVisible()
    })

    test('logout clears session', async ({ authenticatedPage: page }) => {
        await page.goto('/#/home')
        await page.waitForLoadState('networkidle')

        // Click the "Sign out" button in the sidebar
        await page.getByRole('button', { name: 'Sign out', exact: true }).click()
        await expect(page.getByRole('heading', { name: 'Upload Settings' })).toBeVisible()

        // The reload reads the session again
        await page.goto('/#/home')
        await page.reload()
        await expect(page.getByText('Sign in to your account')).toBeVisible({ timeout: 5_000 })
    })

    test('a failed logout shows the error, the user is still logged in', async ({ authenticatedPage: page }) => {
        await page.route('**/auth/logout', (route) => route.abort())
        await page.goto('/#/home')
        await page.getByRole('button', { name: 'Sign out', exact: true }).click()

        await expect(page.locator('main .glass-card.border-danger-500\\/50')).toContainText('Network error')
        await expect(page.getByRole('button', { name: 'Sign out', exact: true })).toBeVisible()
    })

    test('after a logout in another tab, an upload waits for the login instead of being anonymous', async ({ authenticatedPage: page, context }) => {
        await page.goto('/')
        await page.locator('input[type="file"]').setInputFiles({ name: 'mine.txt', mimeType: 'text/plain', buffer: Buffer.from('mine') })
        await context.request.get('/auth/logout')
        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await expect(page.getByText('Your session has ended')).toBeVisible()

        await context.request.post('/auth/local/login', { data: { login: ADMIN_LOGIN, password: ADMIN_PASSWORD } })
        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await page.waitForURL(/[?&]id=/)
        await page.goto('/#/home/uploads')
        await expect(page.getByText('mine.txt').first()).toBeVisible()
    })
})

test.describe('Auth redirects', () => {
    test('unauthenticated user is redirected from /home to login', async ({ page }) => {
        await page.goto('/#/home')
        await page.waitForLoadState('networkidle')

        // Router guard: requiresAuth → redirect to login
        await expect(page.getByText('Sign in to your account')).toBeVisible({ timeout: 5_000 })
    })

    test('unauthenticated user is redirected from /admin to login', async ({ page }) => {
        await page.goto('/#/admin')
        await page.waitForLoadState('networkidle')

        // Router guard: requiresAuth → redirect to login (before requiresAdmin check)
        await expect(page.getByText('Sign in to your account')).toBeVisible({ timeout: 5_000 })
    })

    test('authenticated non-admin is redirected from /admin to main page', async ({ authenticatedPage: page }) => {
        await page.route('**/me', async (route) => {
            const user = await (await route.fetch()).json()
            await route.fulfill({ json: { ...user, admin: false } })
        })
        await page.goto('/#/admin')
        await page.reload()

        await expect(page.getByRole('heading', { name: 'Upload Settings' })).toBeVisible()
    })

    test('a login with a provider comes back to the wanted page', async ({ page }) => {
        await page.goto('/#/home/tokens')
        await expect(page.getByText('Sign in to your account')).toBeVisible()

        // The provider sends the user back to the server, which opens the session and the login page
        await page.request.post('/auth/local/login', { data: { login: ADMIN_LOGIN, password: ADMIN_PASSWORD } })
        await page.goto('/#/login')
        await page.reload()
        await expect(page).toHaveURL(/#\/home\/tokens$/)

        // Only once
        await page.goto('/#/login')
        await expect(page.getByRole('heading', { name: 'Upload Settings' })).toBeVisible()
    })

    test('plik --login: the user logs in, approves, and the command line gets a token', async ({ page, request }) => {
        const { code, secret } = await (await request.post('/auth/cli/init', { data: {} })).json()
        const poll = async () => (await request.post('/auth/cli/poll', { data: { code, secret } })).json()

        await page.goto(`/#/cli-auth?code=${code}&hostname=my-pc`)
        await page.getByPlaceholder('Enter your login').fill(ADMIN_LOGIN)
        await page.getByPlaceholder('Enter your password').fill(ADMIN_PASSWORD)
        await page.getByRole('button', { name: /Sign in/i }).click()

        await expect(page.getByPlaceholder('XXXX-XXXX')).toHaveValue(code)
        expect(await poll()).toEqual({ status: 'pending' })
        await page.getByRole('button', { name: 'Authorize CLI' }).click()
        await expect(page.getByText('CLI Authorized!')).toBeVisible()
        expect((await poll()).token).toMatch(/^plik_/)
    })
})

test.describe('Forced authentication mode', () => {
    test('main page redirects to login when not authenticated', async ({ page, withConfig }) => {
        await withConfig({ feature_authentication: 'forced' })
        await page.goto('/')
        await page.waitForLoadState('networkidle')

        await expect(page.getByText('Sign in to your account')).toBeVisible({ timeout: 5_000 })
    })

    test('download page is still accessible without auth', async ({ page, withConfig }) => {
        await withConfig({ feature_authentication: 'forced' })
        await page.goto('/#/?id=nonexistent')
        await page.waitForLoadState('networkidle')

        // Should NOT be redirected to login — should see an error (upload not found)
        await expect(page.getByText('Sign in to your account')).not.toBeVisible()
        await expect(page.locator('.text-danger-500').first()).toBeVisible({ timeout: 5_000 })
    })

    test('clients page is still accessible without auth', async ({ page, withConfig }) => {
        await withConfig({ feature_authentication: 'forced' })
        await page.goto('/#/clients')
        await page.waitForLoadState('networkidle')

        await expect(page.getByText('Sign in to your account')).not.toBeVisible()
    })

    test('authenticated user can access main page in forced mode', async ({ authenticatedPage: page, withConfig }) => {
        await withConfig({ feature_authentication: 'forced' })
        await page.goto('/')
        await page.waitForLoadState('networkidle')

        await expect(page.getByRole('heading', { name: 'Upload Settings' })).toBeVisible({ timeout: 5_000 })
    })
})

test.describe('Login provider buttons', () => {
    test('no OAuth buttons shown by default', async ({ page }) => {
        await page.goto('/#/login')
        await page.waitForLoadState('networkidle')

        await expect(page.getByRole('button', { name: /Sign in with Google/i })).not.toBeVisible()
        await expect(page.getByRole('button', { name: /Sign in with OVH/i })).not.toBeVisible()
        await expect(page.getByText('or continue with')).not.toBeVisible()
    })

    for (const [provider, name] of [['google', 'Google'], ['github', 'GitHub'], ['ovh', 'OVH'], ['oidc', 'Keycloak']]) {
        test(`${name} button opens the login page of the provider`, async ({ page, withConfig }) => {
            await withConfig({ [`${provider}Authentication`]: true, oidcProviderName: 'Keycloak' })
            await page.route(`**/auth/${provider}/login`, (route) => route.fulfill({ body: 'https://provider.example.com/' }))
            await page.route('https://provider.example.com/', (route) => route.fulfill({ body: 'Login page of the provider' }))
            await page.goto('/#/login')

            await expect(page.getByText('or continue with')).toBeVisible()
            await page.getByRole('button', { name: `Sign in with ${name}` }).click()
            await expect(page.getByText('Login page of the provider')).toBeVisible()
        })
    }

    test('a provider button shows the error of the server', async ({ page, withConfig }) => {
        await withConfig({ githubAuthentication: true })
        await page.route('**/auth/github/login', (route) => route.fulfill({ status: 400, body: 'GitHub authentication is disabled' }))
        await page.goto('/#/login')

        await page.getByRole('button', { name: 'Sign in with GitHub' }).click()
        await expect(page.getByText('GitHub authentication is disabled')).toBeVisible()
    })
})
