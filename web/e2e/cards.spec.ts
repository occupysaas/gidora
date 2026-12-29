import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, checkPage, open } from './helpers'

const address = 'https://example.org/rest/gidora/1/issue/DEMO-1/card'
const headers = { Authorization: 'Bearer mock-program' }

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test('a card fits and is accessible in ' + locale, async ({ page }) => {
    const handle = createMockServer()
    await answerWith(page, handle)
    const card = {
      title: 'Invoice 4711', state: 'attention', url: 'https://books.example.org/4711',
      lines: [{ name: 'Amount', value: '120 €' }, { name: 'Customer', value: '<b>' + 'x'.repeat(200) + '</b>' }],
    }
    expect((await handle(new Request(address, { method: 'PUT', headers, body: JSON.stringify(card) }))).status).toBe(204)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/browse/DEMO-1', locale, theme)
    const section = page.locator('[data-cards]')
    const link = section.getByRole('link', { name: 'Invoice 4711' })
    await expect(link).toHaveAttribute('href', card.url)
    await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    if (locale === 'en') await expect(section.getByText('Needs attention')).toBeVisible()
    // Text stays text.
    await expect(section.getByRole('definition').last()).toContainText('<b>xxx')
    await expect(section.getByText('Books', { exact: true })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}

test('an issue without cards shows nothing, and a failure can be retried', async ({ page }) => {
  await answerWith(page, createMockServer())
  await page.route('**/cards', (route) => route.fulfill({ status: 503 }), { times: 1 })
  await open(page, '/browse/DEMO-1')
  await expect(page.locator('h1')).toBeVisible()
  await page.locator('[data-cards]').getByRole('button').click()
  await expect(page.locator('[data-cards]')).toHaveCount(0)
})
