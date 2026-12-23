import { test, expect, protectedUpload } from './fixtures.js'

test('unlock accepts a custom login and only opens that upload', async ({ request, page }) => {
    const first = await protectedUpload(request, 'custom')
    const second = await protectedUpload(request, 'custom')
    await page.goto(`./#/?id=${first.id}`)
    await page.getByLabel('Password', { exact: true }).fill('example')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByRole('alert')).toHaveText('Invalid credentials')
    await page.getByRole('checkbox', { name: 'I also received a login' }).check()
    await page.getByLabel('Login', { exact: true }).fill('custom')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await page.reload()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await page.goto(`./#/?id=${second.id}`)
    await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
})

test('unlock ignores a resume URL for another upload', async ({ request, page }) => {
    const { id } = await protectedUpload(request, 'plik')
    const other = await protectedUpload(request, 'plik')
    const target = `/file/${other.id}/${other.file.id}/sample.bin`
    await page.goto(`./#/?id=${id}&download=${encodeURIComponent(target)}`)
    await page.getByLabel('Password', { exact: true }).fill('example')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`[?]id=${id}&`))
})

test('unlock form follows the active theme after an incorrect password', async ({ request, page, withThemes }) => {
    await withThemes(['*'])
    const { id } = await protectedUpload(request, 'plik')
    await page.goto(`./#/?id=${id}`)
    await page.getByLabel('Password', { exact: true }).fill('incorrect')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByRole('alert')).toBeVisible()
    await page.getByRole('checkbox').check()

    await page.locator('#theme-picker-toggle').click()
    const themes = await page.locator('[id^="theme-option-"]').evaluateAll(options =>
        options.map(option => option.id.slice('theme-option-'.length)).filter(name => name !== 'auto'))
    expect(themes).toContain('dark')
    expect(themes).toContain('light')
    for (const theme of themes) {
        await page.locator(`#theme-option-${theme}`).click()
        await expect(page.locator('html')).toHaveAttribute('data-theme', theme)
        const colors = await page.evaluate(() => {
            const probe = document.createElement('span')
            document.body.append(probe)
            const color = name => {
                probe.style.color = `var(--color-${name})`
                return getComputedStyle(probe).color
            }
            const result = { accent: color('accent-500'), danger: color('danger-500'), text: color('surface-100') }
            probe.remove()
            return result
        })
        await expect(page.getByRole('checkbox')).toHaveCSS('accent-color', colors.accent)
        await expect(page.getByRole('alert')).toHaveCSS('border-inline-start-color', colors.danger)
        await expect(page.getByRole('alert')).toHaveCSS('color', colors.text)
        await expect(page.getByLabel('Login', { exact: true })).toBeVisible()
        await page.locator('#theme-picker-toggle').click()
    }
})

for (const feature_password of ['enabled', 'default']) {
    test(`unlock only needs the password of an upload created in the web app (password ${feature_password})`, async ({ page, browser, withConfig }) => {
        await withConfig({ feature_password })
        await page.goto('/')
        if (feature_password === 'enabled') {
            await page.locator('label').filter({ hasText: /^\s*Password/ }).locator('.toggle-switch').click()
        }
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
}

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
