import { test, expect, uploadTestFile } from './fixtures.js'

test.describe('Error display components', () => {
    test.describe('Download view — ErrorState', () => {
        test('shows error state for invalid upload ID', async ({ page }) => {
            await page.goto('/#/?id=nonexistentuploadid')
            await page.waitForLoadState('networkidle')

            // ErrorState component should be visible with error message
            const errorCard = page.locator('.glass-card.border-danger-500\\/50')
            await expect(errorCard).toBeVisible({ timeout: 5_000 })

            // Should contain the error message text
            await expect(errorCard).toContainText('not found')

            // Should have a "Try again" button
            const retryBtn = errorCard.getByRole('button', { name: 'Try again' })
            await expect(retryBtn).toBeVisible()
        })

        test('retry button re-fetches upload', async ({ page }) => {
            await page.goto('/#/?id=nonexistentuploadid')
            await page.waitForLoadState('networkidle')

            const errorCard = page.locator('.glass-card.border-danger-500\\/50')
            await expect(errorCard).toBeVisible({ timeout: 5_000 })

            // Click retry — should still show error (upload doesn't exist)
            const retryPromise = page.waitForResponse(resp =>
                resp.url().includes('/upload/nonexistentuploadid')
            )
            await errorCard.getByRole('button', { name: 'Try again' }).click()
            await retryPromise

            // Error should still be visible (upload still doesn't exist)
            await expect(errorCard).toBeVisible()
        })
    })

    test('Download view — a failed refresh keeps the page and shows a banner', async ({ page }) => {
        await uploadTestFile(page, 'kept.txt')
        await expect(page.getByRole('link', { name: 'kept.txt' })).toBeVisible({ timeout: 10_000 })

        await page.route('**/upload/**', (route) => route.abort())
        await page.getByRole('button', { name: 'Remove file' }).click()
        await page.getByRole('button', { name: 'Delete', exact: true }).last().click()

        await expect(page.locator('main .glass-card.border-danger-500\\/50')).toBeVisible({ timeout: 5_000 })
        await expect(page.getByRole('link', { name: 'kept.txt' })).toBeVisible()
    })

    test('a failed session check shows the error instead of the login page', async ({ authenticatedPage: page }) => {
        await page.route('**/me', (route) => route.fulfill({ status: 500, body: 'unable to get user from session' }))
        await page.goto('/#/home/uploads')
        await page.reload()

        await expect(page.locator('main .glass-card.border-danger-500\\/50')).toContainText('unable to get user from session')
        await expect(page).toHaveURL(/#\/home\/uploads$/)

        await page.unroute('**/me')
        await page.getByRole('button', { name: 'Try again' }).click()
        await expect(page.getByRole('button', { name: 'Tokens', exact: true })).toBeVisible()
    })

    test('the page does not open without the settings of the server', async ({ authenticatedPage: page }) => {
        await page.route('**/config', (route) => route.fulfill({ status: 502, contentType: 'text/html', body: '<html></html>' }))
        await page.goto('/#/home/uploads')
        await page.reload()

        await expect(page.locator('main .glass-card.border-danger-500\\/50')).toContainText('Unknown error')
        await expect(page).toHaveURL(/#\/home\/uploads$/)

        await page.unroute('**/config')
        await page.getByRole('button', { name: 'Try again' }).click()
        await expect(page.getByRole('button', { name: 'Tokens', exact: true })).toBeVisible()
    })

    test('the HTML page of a proxy is not shown as an error', async ({ page }) => {
        await page.route('**/upload/someuploadid', (route) => route.fulfill({
            status: 502, contentType: 'text/html', body: '<html><head><title>502 Bad Gateway</title></head></html>',
        }))
        await page.goto('/#/?id=someuploadid')

        await expect(page.locator('main .glass-card.border-danger-500\\/50')).toContainText('Unknown error (HTTP 502)')
    })

    test.describe('Home view — ErrorBanner', () => {
        test('shows error banner when API fails', async ({ authenticatedPage: page }) => {
            // Intercept the uploads API to return 500
            await page.route('**/me/uploads*', (route) => {
                route.fulfill({
                    status: 500,
                    contentType: 'application/json',
                    body: JSON.stringify({ message: 'Internal Server Error' }),
                })
            })

            await page.goto('/#/home')
            await page.waitForLoadState('networkidle')

            // Click Uploads tab to trigger the intercepted call
            await page.getByRole('button', { name: 'Uploads', exact: true }).click()
            await page.waitForLoadState('networkidle')

            // ErrorBanner should be visible
            const banner = page.locator('main .glass-card.border-danger-500\\/50')
            await expect(banner).toBeVisible({ timeout: 5_000 })
            await expect(banner).toContainText('Could not load uploads')

            // Click dismiss button (× icon)
            await banner.locator('button').last().click()

            // Banner should disappear
            await expect(banner).not.toBeVisible()
        })
    })

    test.describe('Admin view — ErrorBanner', () => {
        test('shows error banner when API fails', async ({ authenticatedPage: page }) => {
            // Intercept the admin uploads API to return 500
            await page.route('**/uploads?*', (route) => {
                const url = route.request().url()
                // Only intercept admin uploads listing, not individual upload fetches
                if (url.includes('/uploads?') || url.endsWith('/uploads')) {
                    route.fulfill({
                        status: 500,
                        contentType: 'application/json',
                        body: JSON.stringify({ message: 'Internal Server Error' }),
                    })
                } else {
                    route.continue()
                }
            })

            await page.goto('/#/admin')
            await page.waitForLoadState('networkidle')

            // Click Uploads tab to trigger the intercepted call
            await page.getByRole('button', { name: 'Uploads', exact: true }).click()
            await page.waitForLoadState('networkidle')

            // ErrorBanner should be visible
            const banner = page.locator('main .glass-card.border-danger-500\\/50')
            await expect(banner).toBeVisible({ timeout: 5_000 })
            await expect(banner).toContainText('Could not load uploads')

            // Click dismiss button (× icon)
            await banner.locator('button').last().click()

            // Banner should disappear
            await expect(banner).not.toBeVisible()
        })
    })
})
