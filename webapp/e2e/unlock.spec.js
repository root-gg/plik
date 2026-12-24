import { test, expect, protectedUpload } from './fixtures.js'

test('unlock only needs the password, whatever the login, and only opens that upload', async ({ request, page }) => {
    const first = await protectedUpload(request, { login: 'custom' })
    const second = await protectedUpload(request, { login: 'custom' })
    await page.goto(`./#/?id=${first.id}`)
    await page.getByLabel('Password', { exact: true }).fill('incorrect')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByRole('alert')).toHaveText('Invalid credentials')
    await page.getByLabel('Password', { exact: true }).fill('example')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await page.reload()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await page.goto(`./#/?id=${second.id}`)
    await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
})

test('unlock starts the download of a direct link', async ({ request, page }) => {
    const { id, file } = await protectedUpload(request)
    const direct = `/file/${id}/${file.id}/sample.bin?dl=1`

    // Opening it shows the form
    await page.goto(direct)
    await page.getByLabel('Password', { exact: true }).fill('example')
    let download = page.waitForEvent('download')
    await page.getByRole('button', { name: 'Unlock' }).click()
    expect((await download).suggestedFilename()).toBe('sample.bin')

    // Unlocked since then, in another tab for example
    download = page.waitForEvent('download')
    await page.goto(`./#/?id=${id}&download=${encodeURIComponent(direct)}`)
    await page.reload()
    expect((await download).suggestedFilename()).toBe('sample.bin')
})

test('unlock starts the download of a short link', async ({ request, page }) => {
    const { shortId } = await protectedUpload(request, { shortLink: true })
    await page.goto(`/${shortId}/sample.bin?dl=1`)
    await page.getByLabel('Password', { exact: true }).fill('example')
    await expect(page).toHaveURL(new RegExp(`/${shortId}#download=`))
    const download = page.waitForEvent('download')
    await page.getByRole('button', { name: 'Unlock' }).click()
    expect((await download).suggestedFilename()).toBe('sample.bin')
    await expect(page).toHaveURL(`/${shortId}`)
})

test('unlock ignores a resume URL for another upload', async ({ request, page }) => {
    const { id } = await protectedUpload(request)
    const other = await protectedUpload(request)
    const target = `/file/${other.id}/${other.file.id}/sample.bin`
    await page.goto(`./#/?id=${id}&download=${encodeURIComponent(target)}`)
    await page.getByLabel('Password', { exact: true }).fill('example')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`[?]id=${id}&`))
})

test('unlock lets a visitor remove a file from a removable upload', async ({ request, page }) => {
    const { id } = await protectedUpload(request, { removable: true })
    await page.goto(`./#/?id=${id}`)
    await page.getByLabel('Password', { exact: true }).fill('example')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await page.getByTitle('Remove file').first().click()
    await page.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(page.getByTitle('Remove file')).toHaveCount(0)
    await expect(page.getByText('sample.bin').first()).toBeVisible() // Listed as removed, and no password form
})

test('unlock opens an upload created in the web app', async ({ page, browser }) => {
    await page.goto('/')
    await page.locator('label').filter({ hasText: /^\s*Password/ }).locator('.toggle-switch').click()
    await page.getByPlaceholder('Password', { exact: true }).fill('example')
    await page.locator('input[type="file"]').setInputFiles({
        name: 'sample.txt', mimeType: 'text/plain', buffer: Buffer.from('sample'),
    })
    await page.getByRole('button', { name: 'Upload', exact: true }).click()
    await page.waitForURL(/[?&]id=/)

    // Another browser, without the upload token
    const context = await browser.newContext()
    const visitor = await context.newPage()
    await visitor.goto(page.url())
    await visitor.getByLabel('Password', { exact: true }).fill('example')
    await visitor.getByRole('button', { name: 'Unlock' }).click()
    await expect(visitor.getByText('sample.txt').first()).toBeVisible()
    await context.close()
})

test('unlock does not ask the uploader for the password', async ({ page }) => {
    // The browser asks for the password when a response has this header
    const prompts = []
    page.on('response', response => { if (response.headers()['www-authenticate']) prompts.push(response.url()) })
    await page.goto('/')
    await page.locator('label').filter({ hasText: /^\s*Password/ }).locator('.toggle-switch').click()
    await page.locator('input[type="file"]').setInputFiles({
        name: 'pixel.png', mimeType: 'image/png',
        buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64'),
    })
    await page.getByRole('button', { name: 'Upload', exact: true }).click()
    const preview = page.getByRole('img', { name: 'pixel.png' })
    await expect(preview).toHaveJSProperty('naturalWidth', 1)

    // The upload token is gone, the cookie remains
    await page.reload()
    await expect(preview).toHaveJSProperty('naturalWidth', 1)
    expect(prompts).toEqual([])
})
