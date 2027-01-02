import http from 'node:http'
import { test, expect, uploadTestFile } from './fixtures.js'

/**
 * Tests for upload failure handling and retry functionality.
 *
 * Strategy: intercept POST /file/* requests via page.route() to simulate
 * server errors, verify the error UI, then unroute and retry.
 */
test.describe('Upload failure and retry', () => {
    test('Retry button re-uploads the file successfully', async ({ page }) => {
        // Intercept to fail on first attempt
        let shouldFail = true
        await page.route('**/file/**', (route) => {
            if (route.request().method() === 'POST' && shouldFail) {
                return route.fulfill({
                    status: 500,
                    contentType: 'application/json',
                    body: JSON.stringify({ message: 'Temporary failure' }),
                })
            }
            return route.continue()
        })

        await page.goto('/')
        await page.waitForLoadState('networkidle')

        const input = page.locator('input[type="file"]')
        await input.setInputFiles({
            name: 'retry-test.txt',
            mimeType: 'text/plain',
            buffer: Buffer.from('retry me'),
        })

        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await page.waitForURL(/[?&]id=/, { timeout: 10_000 })
        await page.waitForLoadState('networkidle')

        // Wait for error
        await expect(page.getByRole('button', { name: 'Retry' }).first()).toBeVisible({ timeout: 10_000 })
        await expect(page.getByText('Temporary failure')).toBeVisible()

        // Remove the failure intercept and retry
        shouldFail = false
        await page.getByRole('button', { name: 'Retry' }).first().click()

        // File should upload and error should disappear
        await expect(page.getByRole('button', { name: 'Retry' })).not.toBeVisible({ timeout: 10_000 })

        // The file should now be in the uploaded files list
        await expect(page.getByText('retry-test.txt').first()).toBeVisible()
    })

    test('a file is uploaded even if the answer of the server is lost', async ({ page }) => {
        await page.route('**/file/**', async (route) => {
            if (route.request().method() !== 'POST') return route.continue()
            await route.fetch()
            return route.abort()
        })

        await uploadTestFile(page, 'lost-answer.txt')
        await expect(page.getByRole('link', { name: 'lost-answer.txt' })).toBeVisible({ timeout: 10_000 })
        await expect(page.getByRole('button', { name: 'Retry' })).not.toBeVisible()
    })

    test('Retry removes the error of a file that the server has', async ({ page }) => {
        let networkDown = false
        await page.route('**/file/**', async (route) => {
            if (route.request().method() !== 'POST' || networkDown) return route.continue()
            await route.fetch()
            networkDown = true
            return route.abort()
        })
        await page.route('**/upload/*', (route) => networkDown ? route.abort() : route.continue())

        await uploadTestFile(page, 'lost-status.txt')
        await expect(page.getByRole('button', { name: 'Retry', exact: true })).toBeVisible({ timeout: 10_000 })

        await page.unroute('**/upload/*')
        await page.getByRole('button', { name: 'Retry', exact: true }).click()
        await expect(page.getByRole('link', { name: 'lost-status.txt' })).toBeVisible({ timeout: 10_000 })
        await expect(page.getByRole('button', { name: 'Retry' })).not.toBeVisible()
    })

    test('Try again uploads the files when the page failed to load', async ({ page }) => {
        await page.route('**/upload/*', (route) => route.abort(), { times: 1 })

        await uploadTestFile(page, 'late.txt')
        await page.getByRole('button', { name: 'Try again' }).click({ timeout: 10_000 })
        await expect(page.getByRole('link', { name: 'late.txt' })).toBeVisible({ timeout: 10_000 })
    })

    test('a cancelled file is removed from the server', async ({ page }) => {
        // The first 5 files keep the upload busy, so the last one never starts
        await page.route('**/file/**', (route) => route.request().method() === 'POST' ? undefined : route.continue())

        await page.goto('/')
        await page.waitForLoadState('networkidle')
        await page.locator('input[type="file"]').setInputFiles(
            [1, 2, 3, 4, 5, 6].map(n => ({ name: `file${n}.txt`, mimeType: 'text/plain', buffer: Buffer.from('data') })))
        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await page.waitForURL(/[?&]id=/, { timeout: 10_000 })

        const removed = page.waitForResponse(resp => resp.request().method() === 'DELETE' && resp.url().endsWith('/file6.txt'))
        await page.getByRole('button', { name: 'Cancel upload' }).last().click()
        expect((await removed).ok()).toBeTruthy()
    })

    test('a file added later is removed too when it is cancelled', async ({ page }) => {
        await uploadTestFile(page, 'first.txt')
        await expect(page.getByRole('link', { name: 'first.txt' })).toBeVisible({ timeout: 10_000 })
        const uploadId = page.url().match(/[?&]id=([^&]+)/)[1]

        // 6 MB at 1 MB/s: the cancel comes in the middle
        const network = await page.context().newCDPSession(page)
        await network.send('Network.emulateNetworkConditions',
            { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: 1_000_000 })
        await page.locator('input[type="file"]').setInputFiles({ name: 'added.txt', mimeType: 'text/plain', buffer: Buffer.alloc(6_000_000, 'x') })
        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await expect.poll(async () => (await (await page.request.get(`./upload/${uploadId}`)).json()).files.length).toBe(2)

        await page.getByRole('button', { name: 'Cancel upload' }).click()
        await expect(page.getByText('Removed')).toBeVisible()
    })

    test('dismissing a refused file keeps the one that someone else is sending', async ({ page, baseURL }) => {
        const created = page.waitForResponse(resp => resp.request().method() === 'POST' && resp.url().endsWith('/upload'))
        await uploadTestFile(page, 'first.txt')
        const { id, uploadToken } = await (await created).json()
        await expect(page.getByRole('link', { name: 'first.txt' })).toBeVisible({ timeout: 10_000 })

        const other = http.request(`${baseURL}/file/${id}`,
            { method: 'POST', headers: { 'X-UploadToken': uploadToken, 'Content-Type': 'multipart/form-data; boundary=x' } })
        other.on('error', () => {}) // It is still open at the end
        other.write('--x\r\nContent-Disposition: form-data; name="file"; filename="same.txt"\r\n\r\nhalf')
        await expect.poll(async () => (await (await page.request.get(`./upload/${id}`)).json()).files.length).toBe(2)

        await page.locator('input[type="file"]').setInputFiles({ name: 'same.txt', mimeType: 'text/plain', buffer: Buffer.from('data') })
        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await expect(page.getByText('already in this upload')).toBeVisible()

        const deleted = page.waitForRequest(req => req.method() === 'DELETE', { timeout: 2_000 }).then(() => true, () => false)
        await page.getByRole('button', { name: 'Dismiss' }).click()
        expect(await deleted).toBe(false)
        other.destroy()
    })

    test('Retry and Add Files don\'t wait for the files being sent', async ({ page }) => {
        let shouldFail = true
        await page.route('**/file/**', (route) => {
            const url = route.request().url()
            if (url.endsWith('/slow.txt')) return // Never ends
            if (!url.endsWith('/failed.txt') || !shouldFail) return route.continue()
            shouldFail = false
            return route.abort()
        })
        const file = name => ({ name, mimeType: 'text/plain', buffer: Buffer.from('data') })

        await page.goto('/')
        await page.waitForLoadState('networkidle')
        await page.locator('input[type="file"]').setInputFiles([file('slow.txt'), file('failed.txt')])
        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await page.getByRole('button', { name: 'Retry', exact: true }).click({ timeout: 10_000 })
        await expect(page.getByRole('link', { name: 'failed.txt' })).toBeVisible()

        await page.locator('input[type="file"]').setInputFiles(file('added.txt'))
        await expect(page.getByRole('link', { name: 'added.txt' })).toBeVisible()
        await page.locator('input[type="file"]').setInputFiles(file('added.txt'))
        await expect(page.getByText('already in this upload')).toBeVisible()
    })

    test('Retry Failed button retries all failed files', async ({ page }) => {
        // Intercept to fail on all initial attempts
        let shouldFail = true
        await page.route('**/file/**', (route) => {
            if (route.request().method() === 'POST' && shouldFail) {
                return route.fulfill({
                    status: 500,
                    contentType: 'application/json',
                    body: JSON.stringify({ message: 'Batch failure' }),
                })
            }
            return route.continue()
        })

        await page.goto('/')
        await page.waitForLoadState('networkidle')

        // Upload 2 files
        const input = page.locator('input[type="file"]')
        await input.setInputFiles([
            { name: 'batch1.txt', mimeType: 'text/plain', buffer: Buffer.from('file 1') },
            { name: 'batch2.txt', mimeType: 'text/plain', buffer: Buffer.from('file 2') },
        ])

        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await page.waitForURL(/[?&]id=/, { timeout: 10_000 })
        await page.waitForLoadState('networkidle')

        // Wait for both to fail
        await expect(page.getByRole('button', { name: 'Retry' }).first()).toBeVisible({ timeout: 10_000 })

        // "Retry Failed" button should appear
        const retryAllBtn = page.getByRole('button', { name: /Retry Failed/i })
        await expect(retryAllBtn).toBeVisible({ timeout: 5_000 })

        // Remove failure and click Retry Failed
        shouldFail = false
        await retryAllBtn.click()

        // All retry buttons should disappear
        await expect(page.getByRole('button', { name: 'Retry' }).first()).not.toBeVisible({ timeout: 10_000 })

        // Both files should be uploaded
        await expect(page.getByText('batch1.txt').first()).toBeVisible()
        await expect(page.getByText('batch2.txt').first()).toBeVisible()
    })

    test('Cancel button stops uploading', async ({ page }) => {
        // Use a slow route to keep the upload in-progress long enough to cancel
        await page.route('**/file/**', async (route) => {
            if (route.request().method() === 'POST') {
                // Delay response to keep upload "in progress"
                await new Promise(resolve => setTimeout(resolve, 30_000))
                return route.fulfill({ status: 200, body: '{}' })
            }
            return route.continue()
        })

        await page.goto('/')
        await page.waitForLoadState('networkidle')

        const input = page.locator('input[type="file"]')
        await input.setInputFiles({
            name: 'cancel-test.txt',
            mimeType: 'text/plain',
            buffer: Buffer.from('cancel me'),
        })

        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await page.waitForURL(/[?&]id=/, { timeout: 10_000 })

        // Look for Cancel button on the file row during upload
        const cancelBtn = page.getByRole('button', { name: /Cancel/i }).first()
        await expect(cancelBtn).toBeVisible({ timeout: 10_000 })

        // Click cancel
        await cancelBtn.click()

        // The cancel button should disappear
        await expect(cancelBtn).not.toBeVisible({ timeout: 5_000 })
    })
})
