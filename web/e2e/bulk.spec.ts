import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, checkPage, choose, newIssue, open } from './helpers'

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`bulk selection in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 740 })
    const key = await newIssue(page.request)
    await open(page, '/search?jql=key%3D' + key, locale, theme)
    const box = page.getByRole('checkbox', { name: new RegExp(key) }).first()
    await box.press('Space')
    await expect(box).toBeChecked()
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await check()
    await page.locator('[data-bulk]').click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await check()
    await page.keyboard.press('Escape')
    await page.goto('/bulk')
    await page.locator('main h1').waitFor()
    await check()
  })
}

test('review a label change, return to its progress and confirm the delete count', async ({ page }) => {
  await answerWith(page, createMockServer())
  const key = 'DEMO-1'
  const search = '/search?jql=key%3D' + key
  await open(page, search)
  const select = page.getByRole('button', { name: 'Select issues on this page' })
  await select.click()
  const start = page.getByRole('button', { name: 'Change selected issues' })
  await start.press('Enter')
  const dialog = page.getByRole('dialog')
  const next = dialog.getByRole('button', { name: 'Next' })
  await next.click()
  await choose(dialog.getByLabel('Field to change'), 'Labels', { value: 'labels' })
  await dialog.getByLabel('Labels', { exact: true }).fill('followup')
  await next.click()
  await expect(dialog.getByText('Issues selected: 1')).toBeVisible()
  await dialog.getByRole('button', { name: 'Start changes' }).click()
  await expect(page.getByText('Bulk change finished')).toBeVisible()
  const job = page.url()
  await page.getByRole('link', { name: 'Recent changes' }).click()
  await page.getByRole('link', { name: /Edit a field/ }).first().click()
  await expect(page).toHaveURL(job)
  await expect(page.getByText('Done: 1 · Failed: 0 · Left: 0')).toBeVisible()
  await page.goto(search)
  await select.click()
  await start.click()
  await dialog.getByLabel('Action').selectOption('delete')
  await next.click()
  await expect(dialog.getByText('Delete these issues permanently? Total: 1')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(start).toBeFocused()
})

for (const [locale, theme] of [['en', 'light'], ['he', 'dark']] as const) {
  test(`move issues to another project in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 740 })
    const there = (await newIssue(page.request)).split('-')[0]!
    const key = await newIssue(page.request, { labels: ['kept'] })
    const from = key.split('-')[0]!
    await open(page, '/search?jql=key%3D' + key, locale, theme)
    await page.getByRole('checkbox', { name: new RegExp(key) }).first().check()
    await page.locator('[data-bulk]').click()
    const dialog = page.getByRole('dialog')
    await dialog.locator('select').selectOption('move')
    const next = dialog.locator('button[type=submit]')
    await next.click()
    const project = dialog.getByRole('combobox').first()
    await expect(project).toBeVisible()
    // Without a project there is nothing to review.
    await next.click()
    await expect(project).toBeFocused()
    await expect(project).toHaveAttribute('aria-invalid', 'true')
    await project.fill(there)
    await dialog.getByRole('option', { name: new RegExp(there) }).click()
    await expect(dialog.locator('select')).toHaveCount(1)
    await expect(dialog.locator('select option:checked')).toHaveCount(1)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
    await next.click()
    await expect(dialog.getByRole('definition').filter({ hasText: there })).toBeVisible()
    // An account has one change at a time, and other tests use this one too.
    await expect(async () => {
      if (!/\/bulk\/\d+/.test(page.url())) await next.click({ timeout: 500 })
      await expect(page).toHaveURL(/\/bulk\/\d+/, { timeout: 1000 })
    }).toPass()
    // The old address leads to the new one.
    await expect(async () => {
      expect((await (await page.request.get('/rest/api/3/issue/' + key)).json()).key).toBe(there + '-2')
    }).toPass()
    await page.goto('/browse/' + key)
    await expect(page).toHaveURL(new RegExp(there + '-2'))
    await expect(page.getByText('kept').first()).toBeVisible()
    expect((await page.request.get(`/rest/api/3/project/${from}`)).status()).toBe(200)
  })
}

test('asks for what the new project needs before moving issues', async ({ page }) => {
  const handle = createMockServer()
  await answerWith(page, handle)
  const call = async (method: string, path: string, body?: unknown) => {
    const reply = await handle(new Request('http://mock' + path, { method, body: body === undefined ? undefined : JSON.stringify(body) }))
    expect(reply.ok, path).toBe(true)
    return reply.status === 204 ? undefined : reply.json()
  }
  await call('POST', '/rest/api/3/project', { key: 'SHOP', name: 'Shop two' })
  await open(page, '/search?jql=' + encodeURIComponent('key in (DEMO-1, DEMO-2)'))
  await page.getByRole('button', { name: 'Select issues on this page' }).click()
  await page.getByRole('button', { name: 'Change selected issues' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Action').selectOption('move')
  const next = dialog.getByRole('button', { name: 'Next' })
  await next.click()
  await choose(dialog.getByLabel('New project'), 'SHOP', { name: /SHOP/ })
  // One list for each type among the selected issues.
  const types = dialog.getByLabel(/^New type for/)
  await expect(types).toHaveCount(2)
  await types.first().selectOption({ index: 0 })
  await next.click()
  await dialog.getByRole('button', { name: 'Back' }).click()
  // Going back keeps the answers.
  await expect(dialog.getByLabel('New project')).toHaveValue(/SHOP/)
  await next.click()
  await dialog.getByRole('button', { name: 'Start changes' }).click()
  await expect(page.getByText('Done: 2 · Failed: 0 · Left: 0')).toBeVisible()
  expect((await call('GET', '/rest/api/3/issue/DEMO-1')).key).toMatch(/^SHOP-/)
})
