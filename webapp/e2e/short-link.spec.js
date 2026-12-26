import { test, expect, uploadTestFile } from './fixtures.js'

test('upload with a short link shares short links', async ({ page, withConfig }) => {
    await withConfig({ feature_short_link: 'default' }) // the toggle is already on
    await page.addInitScript(() => { navigator.share = async () => {} }) // the link stays visible next to the Share button
    const shortLink = await uploadTestFile(page, 'short.txt', 'short content')

    // Address bar and Share box
    expect(shortLink).toMatch(/\/[0-9a-z]{4}-[0-9a-z]{4}$/)
    await expect(page.getByText(shortLink, { exact: true })).toBeVisible()

    // File link
    const fileLink = page.getByRole('link', { name: 'short.txt' }).first()
    await expect(fileLink).toHaveAttribute('href', /\/[0-9a-z]{4}-[0-9a-z]{4}\/short\.txt/)
    const file = await page.request.get(await fileLink.getAttribute('href'))
    expect(await file.text()).toBe('short content')

    // The short link opens the upload page and stays in the address bar
    await page.goto('about:blank')
    await page.goto(shortLink)
    await expect(page.getByText('short.txt').first()).toBeVisible()
    expect(page.url()).toBe(shortLink)

    // The other pages keep their address
    await page.getByRole('link', { name: 'CLI' }).click()
    await expect(page).toHaveURL(/:\d+\/#\/clients$/)
    await page.goBack()
    await expect(page).toHaveURL(shortLink)
    await expect(page.getByText('short.txt').first()).toBeVisible()
})

test('the owner can turn on the short link after the upload', async ({ page, browser }) => {
    const longLink = await uploadTestFile(page, 'later.txt', 'later content')
    const shareLink = page.getByText(/^http\S+$/).first()
    const toggle = page.locator('label', { hasText: 'Short link' }).locator('.toggle-switch')
    const fileLink = page.getByRole('link', { name: 'later.txt' }).first()
    await expect(shareLink).toHaveText(longLink)

    await toggle.click()
    await expect(shareLink).toHaveText(/\/[0-9a-z]{4}-[0-9a-z]{4}$/)
    await expect(fileLink).toHaveAttribute('href', /\/[0-9a-z]{4}-[0-9a-z]{4}\/later\.txt/)
    await expect(toggle).toBeDisabled()

    // Somebody else opens it
    const shortLink = await shareLink.textContent()
    const visitor = await browser.newPage()
    await visitor.goto(shortLink)
    await expect(visitor.getByText('later.txt').first()).toBeVisible()
    await expect(visitor.locator('label', { hasText: 'Short link' })).toHaveCount(0)
    await visitor.close()
})
