import { test, expect, protectedUpload } from './fixtures.js'

test('recipient password accepts a custom login and grants access only to that upload', async ({ request, page }) => {
    const first = await protectedUpload(request, 'user')
    const second = await protectedUpload(request, 'user')
    await page.goto(`./#/?id=${first.id}`)
    await page.getByLabel('Password', { exact: true }).fill('example')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByRole('alert')).toHaveText('Invalid credentials')
    await page.getByRole('checkbox', { name: 'I also received a login' }).check()
    await page.getByLabel('Login', { exact: true }).fill('user')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await page.reload()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await page.goto(`./#/?id=${second.id}`)
    await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
})

test('recipient password ignores a resume URL for another upload', async ({ request, page }) => {
    const { id } = await protectedUpload(request, 'plik')
    const other = await protectedUpload(request, 'plik')
    const target = `/file/${other.id}/${other.file.id}/sample.bin`
    await page.goto(`./#/?id=${id}&download=${encodeURIComponent(target)}`)
    await page.getByLabel('Password', { exact: true }).fill('example')
    await page.getByRole('button', { name: 'Unlock' }).click()
    await expect(page.getByText('sample.bin').first()).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`[?]id=${id}&`))
})

test('recipient password follows the active theme after an incorrect password', async ({ request, page, withThemes }) => {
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
