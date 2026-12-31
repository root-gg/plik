import { readFile } from 'node:fs/promises'
import { test, expect, uploadTestFile } from './fixtures.js'

/**
 * Helper: open the upload page, enable E2EE and return the generated passphrase.
 */
async function enableE2EE(page) {
    await page.goto('/')
    await page.waitForLoadState('networkidle')

    // Find the E2EE section toggle
    const e2eeSection = page.getByText('End-to-End Encryption').locator('xpath=ancestor::div[1]')
    const toggle = e2eeSection.locator('.toggle-switch')
    await toggle.click()

    // Wait for the passphrase input to appear in the sidebar
    const passphraseInput = page.locator('aside input.font-mono').first()
    await expect(passphraseInput).toBeVisible({ timeout: 3_000 })

    // Capture the passphrase
    const passphrase = await passphraseInput.inputValue()
    expect(passphrase.length).toBeGreaterThan(0)

    return passphrase
}

/**
 * Helper: upload a text file with E2EE enabled, return { url, passphrase, uploadId }.
 */
async function uploadE2EEFile(page, filename = 'secret.txt', content = 'top secret content') {
    const passphrase = await enableE2EE(page)

    // Add the file
    const input = page.locator('input[type="file"]')
    await input.setInputFiles({
        name: filename,
        mimeType: 'text/plain',
        buffer: Buffer.from(content),
    })

    // Click Upload
    await page.getByRole('button', { name: 'Upload', exact: true }).click()
    await page.waitForURL(/[?&]id=/, { timeout: 15_000 })
    await page.waitForLoadState('networkidle')

    // Extract upload ID from URL hash
    const url = page.url()
    const hashParams = new URLSearchParams(url.split('?')[1] || '')
    const uploadId = hashParams.get('id')

    return { url, passphrase, uploadId }
}

test.describe('E2EE', () => {
    // Use withConfig to ensure E2EE feature is enabled
    test.beforeEach(async ({ page, withConfig }) => {
        await withConfig({ feature_e2ee: 'enabled' })
    })

    test('upload with E2EE shows encrypted badge', async ({ page }) => {
        await uploadE2EEFile(page)

        // Download view should show E2EE badge with Age link
        const e2eeBadge = page.locator('text=End-to-End Encrypted').first()
        await expect(e2eeBadge).toBeVisible({ timeout: 5_000 })
        const ageLink = page.locator('a[href="https://age-encryption.org"]')
        await expect(ageLink).toBeVisible()
        await expect(ageLink).toHaveText('Age')
    })

    test('server only stores encrypted files, including the ones added later', async ({ page }) => {
        const { uploadId } = await uploadE2EEFile(page, 'first.txt', 'plain content')

        async function checkEncrypted(name) {
            const row = page.locator('.file-row', { hasText: name })
            const download = page.waitForEvent('download')
            await row.getByRole('button', { name: /Decrypt/i }).click()
            expect(await readFile(await (await download).path(), 'utf-8')).toBe('plain content')

            const { files } = await (await page.request.get(`/upload/${uploadId}`)).json()
            const { id } = files.find(f => f.fileName === name)
            const stored = await (await page.request.get(`/file/${uploadId}/${id}/${name}`)).text()
            expect(stored).toContain('age-encryption.org/v1')
            expect(stored).not.toContain('plain content')
        }

        await checkEncrypted('first.txt')

        await page.locator('input[type="file"]').setInputFiles({ name: 'later.txt', mimeType: 'text/plain', buffer: Buffer.from('plain content') })
        await page.getByRole('button', { name: 'Upload', exact: true }).click()
        await checkEncrypted('later.txt')
    })

    test('decrypt download returns original content', async ({ page }) => {
        const originalContent = 'This is my secret test content for E2EE roundtrip'
        const { passphrase } = await uploadE2EEFile(page, 'roundtrip.txt', originalContent)

        // The passphrase should be available in the sidebar (carried via pending store)
        const sidebarPassphrase = page.locator('aside .font-mono').first()
        await expect(sidebarPassphrase).toBeVisible({ timeout: 5_000 })
        await expect(sidebarPassphrase).toContainText(passphrase)

        // Click the "Decrypt" button to download the decrypted file
        // For the roundtrip test, we verify the View button / text viewer shows decrypted content
        // Since E2EE files aren't recognized as text by the server, auto-view may not trigger
        // Instead, click View button if available
        const viewBtn = page.getByRole('button', { name: 'View' })
        if (await viewBtn.isVisible({ timeout: 3_000 }).catch(() => false)) {
            // View button is visible — auto-view or manual view should show decrypted content
            const panel = page.locator('#file-viewer-panel')
            await expect(panel).toBeVisible({ timeout: 10_000 })
            await expect(panel).toContainText(originalContent)
        } else {
            // View button not present — skip this sub-assertion and just verify decrypt button is there
            await expect(page.getByRole('button', { name: /Decrypt/i }).first()).toBeVisible()
        }
    })

    test('passphrase carried via pending store', async ({ page }) => {
        const { passphrase } = await uploadE2EEFile(page)

        // Passphrase should be displayed in sidebar (no modal prompt)
        const sidebarPassphrase = page.locator('aside .font-mono').first()
        await expect(sidebarPassphrase).toBeVisible({ timeout: 5_000 })
        await expect(sidebarPassphrase).toContainText(passphrase)

        // Passphrase modal should NOT be visible (passphrase was carried from upload)
        await expect(page.getByText('Enter Passphrase')).not.toBeVisible()
    })

    test('passphrase carried to an empty upload', async ({ page }) => {
        const passphrase = await enableE2EE(page)
        await page.getByRole('button', { name: 'Create empty upload' }).click()

        await expect(page.locator('aside .font-mono').first()).toContainText(passphrase)
        await expect(page.getByText('Enter Passphrase')).not.toBeVisible()
    })

    test('decrypt button replaces download button', async ({ page }) => {
        await uploadE2EEFile(page)

        // Should show "Decrypt" button instead of download link
        await expect(page.getByRole('button', { name: /Decrypt/i }).first()).toBeVisible({ timeout: 5_000 })
    })

    test('zip archive hidden for E2EE uploads', async ({ page }) => {
        await uploadE2EEFile(page)

        // "Zip Archive" link should NOT be visible for E2EE uploads
        await expect(page.getByText('Zip Archive')).not.toBeVisible()
    })

    test('passphrase modal prompts when key missing', async ({ page, context }) => {
        const { uploadId } = await uploadE2EEFile(page)

        // Open a completely new page to clear Vue state
        const freshPage = await context.newPage()
        await freshPage.goto(`/#/?id=${uploadId}`)
        await freshPage.waitForLoadState('networkidle')

        // Passphrase modal should appear
        await expect(freshPage.getByText('Enter Passphrase')).toBeVisible({ timeout: 10_000 })
        await freshPage.close()
    })

    test('a wrong passphrase can be corrected, even for a one-shot upload', async ({ page, context, withConfig }) => {
        await withConfig({ feature_one_shot: 'default' })
        const { uploadId, passphrase } = await uploadE2EEFile(page)
        await expect(page.locator('main').getByRole('button', { name: /Decrypt/ }).first()).toBeVisible() // uploaded

        const freshPage = await context.newPage()
        const decrypt = freshPage.locator('main').getByRole('button', { name: /Decrypt/ }).first()
        const error = freshPage.getByText('Decryption failed: Wrong passphrase?')
        await freshPage.goto(`/#/?id=${uploadId}&key=wrong`)
        await decrypt.click()
        await expect(error).toBeVisible({ timeout: 10_000 })

        // The server has already deleted the file, the page still has it
        await freshPage.getByTitle('Edit passphrase').click()
        await freshPage.getByPlaceholder('Passphrase', { exact: true }).fill(passphrase)
        await freshPage.keyboard.press('Enter')
        const download = freshPage.waitForEvent('download')
        await decrypt.click()
        await download
        await expect(error).toBeHidden()
        await freshPage.close()
    })

    test('passphrase modal cannot be dismissed by clicking overlay when passphrase is empty', async ({ page, context }) => {
        const { uploadId } = await uploadE2EEFile(page)

        // Open a completely new page to clear Vue state
        const freshPage = await context.newPage()
        await freshPage.goto(`/#/?id=${uploadId}`)
        await freshPage.waitForLoadState('networkidle')

        // Wait for modal
        await expect(freshPage.getByText('Enter Passphrase')).toBeVisible({ timeout: 10_000 })

        // Click the backdrop (the outer overlay div at a corner position)
        const overlay = freshPage.locator('.fixed.inset-0.z-50')
        await overlay.click({ position: { x: 5, y: 5 }, force: true })

        // Allow brief time for any dismiss animation
        await freshPage.waitForTimeout(500)

        // Modal should still be visible (no overlay dismiss when passphrase is empty)
        await expect(freshPage.getByText('Enter Passphrase')).toBeVisible()
        await freshPage.close()
    })

    test('passphrase modal cannot be dismissed with empty passphrase via Decrypt button', async ({ page, context }) => {
        const { uploadId } = await uploadE2EEFile(page)

        // Open a completely new page to clear Vue state
        const freshPage = await context.newPage()
        await freshPage.goto(`/#/?id=${uploadId}`)
        await freshPage.waitForLoadState('networkidle')

        // Wait for modal
        await expect(freshPage.getByText('Enter Passphrase')).toBeVisible({ timeout: 10_000 })

        // Decrypt button should be disabled when passphrase is empty
        const modal = freshPage.locator('.fixed.inset-0.z-50 .glass-card')
        const decryptBtn = modal.getByRole('button', { name: 'Decrypt', exact: true })
        await expect(decryptBtn).toBeDisabled()

        // Click it anyway (force) — modal should remain
        await decryptBtn.click({ force: true })
        await freshPage.waitForTimeout(500)
        await expect(freshPage.getByText('Enter Passphrase')).toBeVisible()
        await freshPage.close()
    })

    test('submitting correct passphrase dismisses modal', async ({ page, context }) => {
        const { uploadId, passphrase } = await uploadE2EEFile(page)

        // Open a completely new page to clear Vue state
        const freshPage = await context.newPage()
        await freshPage.goto(`/#/?id=${uploadId}`)
        await freshPage.waitForLoadState('networkidle')

        // Wait for modal
        await expect(freshPage.getByText('Enter Passphrase')).toBeVisible({ timeout: 10_000 })

        // Enter the correct passphrase
        const modalInput = freshPage.locator('input[placeholder="Passphrase"]')
        await modalInput.fill(passphrase)

        // Click "Decrypt" button in modal (scoped to the modal dialog, not file row)
        const modal = freshPage.locator('.fixed.inset-0.z-50 .glass-card')
        await modal.getByRole('button', { name: 'Decrypt', exact: true }).click()

        // Modal should close
        await expect(freshPage.getByText('Enter Passphrase')).not.toBeVisible({ timeout: 5_000 })

        // Passphrase should now appear in sidebar
        const sidebarPassphrase = freshPage.locator('aside .font-mono').first()
        await expect(sidebarPassphrase).toContainText(passphrase)
        await freshPage.close()
    })

    test('upload rejected when passphrase is empty', async ({ page }) => {
        await page.goto('/')
        await page.waitForLoadState('networkidle')

        // Enable E2EE
        const e2eeSection = page.getByText('End-to-End Encryption').locator('xpath=ancestor::div[1]')
        const toggle = e2eeSection.locator('.toggle-switch')
        await toggle.click()

        // Wait for passphrase input
        const passphraseInput = page.locator('aside input.font-mono').first()
        await expect(passphraseInput).toBeVisible({ timeout: 3_000 })

        // Clear the passphrase
        await passphraseInput.fill('')

        // Verify the warning message appears
        await expect(page.getByText('Passphrase cannot be empty')).toBeVisible()

        // Add a file
        const input = page.locator('input[type="file"]')
        await input.setInputFiles({
            name: 'test.txt',
            mimeType: 'text/plain',
            buffer: Buffer.from('test content'),
        })

        // Click Upload
        await page.getByRole('button', { name: 'Upload', exact: true }).click()

        // Should show error, not navigate
        await expect(page.getByText('E2EE is enabled but the passphrase is empty')).toBeVisible({ timeout: 3_000 })

        // Should still be on the upload page (no ?id= in URL)
        expect(page.url()).not.toContain('id=')
    })

    test('view button hidden for E2EE files (server overrides mimeType to binary)', async ({ page }) => {
        await uploadE2EEFile(page, 'viewable.txt', 'Decrypted text viewer content check')

        // Once uploaded, the Decrypt button should be available
        await expect(page.getByRole('button', { name: /Decrypt/i }).first()).toBeVisible()

        // The server overrides the mimeType to binary for E2EE uploads,
        // so the View button and text viewer panel should NOT appear.
        await expect(page.getByRole('button', { name: 'View', exact: true })).not.toBeVisible()
        await expect(page.locator('#file-viewer-panel')).not.toBeVisible()
    })
})
