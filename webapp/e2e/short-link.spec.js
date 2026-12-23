import { test, expect, uploadTestFile } from './fixtures.js'

test('upload with a short link shares short links', async ({ page, withConfig }) => {
    await withConfig({ feature_short_link: 'default' }) // the switch is already on
    await page.addInitScript(() => { navigator.share = async () => {} }) // the link stays visible next to the Share button
    await uploadTestFile(page, 'short.txt', 'short content')

    // Share box
    const shareLink = page.getByText(/\/[0-9a-z]{4}-[0-9a-z]{4}$/)
    await expect(shareLink).toBeVisible()

    // File link
    const fileLink = page.getByRole('link', { name: 'short.txt' }).first()
    await expect(fileLink).toHaveAttribute('href', /\/[0-9a-z]{4}-[0-9a-z]{4}\/short\.txt/)
    const file = await page.request.get(await fileLink.getAttribute('href'))
    expect(await file.text()).toBe('short content')

    // The short link opens the upload page
    const uploadPage = page.url()
    const shortLink = await shareLink.textContent()
    await page.goto('about:blank')
    await page.goto(shortLink)
    await expect(page.getByText('short.txt').first()).toBeVisible()
    expect(page.url()).toBe(uploadPage)
})
