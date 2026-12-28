import { expect, test } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

test('save limits, move outside them and back', async ({ page, isMobile }) => {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  const fields = { project: { key }, issuetype: { name: 'Task' }, summary: 'Another card' }
  expect((await page.request.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  await open(page, `/projects/${key}/columns`)
  await page.getByRole('button', { name: 'Edit columns' }).click()
  const dialog = page.getByRole('dialog', { name: 'Edit columns' })
  const min = page.getByRole('spinbutton', { name: 'Minimum for column 1' })
  const max = page.getByRole('spinbutton', { name: 'Maximum for column 1' })
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await min.fill('2')
  await max.fill('1')
  await save.click()
  await expect(max).toBeFocused()
  await min.fill('1')
  await save.click()
  await expect(page.getByText('Columns saved.')).toBeVisible()
  await page.reload()
  await expect(page.locator('main ol > li').first()).toContainText('at least 1 · at most 1')
  await page.locator('main').getByRole('link', { name: 'Board', exact: true }).click()
  const heading = page.locator('section[data-column="1"] h2').first()
  await expect(heading).toContainText('Above maximum')
  async function move(card: string, status: string) {
    await page.getByRole('button', { name: `Move ${card}`, exact: true }).press('Enter')
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Status').selectOption({ label: status })
    await dialog.getByRole('button', { name: 'Move', exact: true }).click()
    await expect(page.locator('main').getByRole('status')).toContainText(`Moved ${card} to ${status}`)
  }
  await move(issue, 'In Progress')
  await expect(heading).not.toContainText('Above maximum')
  if (isMobile) await page.locator('button[data-column="1"]').click()
  await move(`${key}-2`, 'In Progress')
  await expect(heading).toContainText('Below minimum')
  await move(issue, 'To Do')
  await expect(heading).not.toContainText('Below minimum')
  await expect(heading).toBeVisible()
})

test('a column of a large board counts cards that aren’t loaded', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  await page.route('**/board-columns', (route) => route.fulfill({ json: {
    automatic: false, columns: [{ name: 'Work', statuses: ['1', '2'], max: 1000 }, { name: 'Later', statuses: ['3'], max: 1 }],
    statuses: [{ id: '1' }, { id: '2' }, { id: '3' }], counts: { 1: 1000, 2: 1, 3: 2 },
  } }))
  let n = 0
  await page.route('**/board-issues?*', (route) => {
    const status = new URL(route.request().url()).searchParams.get('status')!
    const issues = Array.from({ length: 2 }, () => ({ id: String(++n), key: `${key}-${n}`, fields: { status: { id: status } } }))
    return route.fulfill({ json: status === '3' ? { issues, isLast: true } : { issues, isLast: false, nextPageToken: String(n) } })
  })
  await open(page, `/board?project=${key}`)
  await expect(page.getByRole('heading', { name: /Work.*1001.*Above maximum/ })).toBeVisible()
  const later = page.locator('section[data-column="3"]')
  await expect(later).toContainText('2 · at most 1 · Above maximum')
  await expect(later).not.toContainText('No issues in this column')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`column limits fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = (await newIssue(page.request)).split('-')[0]!
    const columns = [{ name: 'x'.repeat(60), statuses: ['1'], min: 999999, max: 1000000 }]
    expect((await page.request.put(`/rest/gidora/1/project/${key}/board-columns`, { data: { columns } })).status()).toBe(204)
    for (const path of [`/projects/${key}/columns`, `/board?project=${key}`]) {
      await open(page, path, locale, theme)
      const board = path.startsWith('/board')
      const fits = async () => {
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
        await checkPage(page)
      }
      await expect(page.locator(board ? 'main section h2' : 'main ol > li').first()).toBeVisible()
      await fits()
      if (board) continue
      await page.locator('main button').first().click()
      await expect(page.locator('dialog[open] input[type=number]').first()).toBeVisible()
      await fits()
    }
  })
}
