import { expect, test, type Page } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

const names: Record<string, string> = { 1: 'To Do', 2: 'In Progress', 3: 'Done' }

/** Answers like a project whose board has these numbers of issues by status, and none for the others. */
async function large(page: Page, totals: Record<string, number>, columns = Object.keys(names).map((id) => ({ name: names[id]!, statuses: [id] })), summary = 'Card') {
  const key = (await newIssue(page.request)).split('-')[0]!
  const statuses = Object.entries(names).map(([id, name]) => ({ id, name }))
  const asked: string[] = []
  const ranked: object[] = []
  // The number of a card says its status and its place there: 2005 is the fifth In Progress.
  const card = (status: string, n: number) => {
    const id = String(Number(status) * 1000 + n)
    return { id, key: `${key}-${id}`, fields: { summary, status: { id: status, name: names[status] }, issuetype: { name: 'Task' }, priority: { name: 'Medium' } } }
  }
  // News of the project's own issue can come late. The board would read these answers again, which don't know what moved.
  await page.route('**/rest/gidora/1/news', (route) => route.fulfill({ status: 503 }))
  await page.route('**/board-columns', (route) => route.fulfill({ json: { automatic: false, columns, statuses, counts: totals } }))
  await page.route('**/rest/software/1.0/board/*/issue?*', (route) => route.abort())
  await page.route('**/board-issues?*', (route) => {
    const query = new URL(route.request().url()).searchParams
    const wanted = query.getAll('status')
    const start = Number(query.get('nextPageToken') ?? 0)
    asked.push(`${wanted.join('+')} from ${start}`)
    const all = wanted.flatMap((status) => Array.from({ length: Math.min(totals[status] ?? 0, start + 101) }, (_, n) => card(status, n + 1)))
    const issues = all.slice(start, start + 100)
    const isLast = all.length <= start + 100
    return route.fulfill({ json: { issues, isLast, ...(!isLast && { nextPageToken: String(start + 100) }) } })
  })
  await page.route('**/rest/agile/1.0/issue/rank', (route) => {
    ranked.push(route.request().postDataJSON())
    return route.fulfill({ status: 204 })
  })
  await page.route('**/rest/api/3/issue/*/transitions', (route) => route.request().method() === 'GET'
    ? route.fulfill({ json: { transitions: statuses.map(({ id, name }) => ({ id: `1${id}`, name, to: { id, name } })) } })
    : route.fulfill({ status: 204 }))
  return { key, asked, ranked }
}
const column = (page: Page, id: string) => page.locator(`section[data-column="${id}"]`)

test('a board with more than 1,000 issues shows more of each column on demand, by keyboard', async ({ page }) => {
  const { key, asked } = await large(page, { 1: 230, 2: 900, 3: 1 })
  await open(page, `/board?project=${key}`)
  await expect(page.getByText(/more than 1,000 issues/)).toBeVisible()
  await expect(page.locator('main').getByRole('link', { name: 'Search' })).toHaveAttribute('href', new RegExp(`/search\\?jql=.*${key}`))
  await expect(column(page, '1').locator('li')).toHaveCount(100)
  await expect(column(page, '2').locator('li')).toHaveCount(100)
  await expect(column(page, '3').locator('li')).toHaveCount(1)
  expect(asked.toSorted()).toEqual(['1 from 0', '2 from 0', '3 from 0'])
  await expect(column(page, '1').locator('h2')).toContainText('230')
  await expect(column(page, '2').locator('h2')).toContainText('900')
  await expect(page.getByRole('button', { name: 'Show more · Done' })).toHaveCount(0)
  const more = page.getByRole('button', { name: 'Show more · To Do' })
  for (const [loaded, first] of [[200, 1101], [230, 1201]]) {
    await more.focus()
    await page.keyboard.press('Enter')
    await expect(column(page, '1').locator('li')).toHaveCount(loaded!)
    await expect(page.getByRole('link', { name: `${key}-${first}` })).toBeFocused()
    await expect(column(page, '1').locator('h2')).toContainText('230')
  }
  await expect(more).toHaveCount(0)
  await expect(column(page, '2').locator('li')).toHaveCount(100)
})

test('the order stays right around cards that aren’t loaded', async ({ page, isMobile }) => {
  const { key, ranked } = await large(page, { 1: 5, 2: 1200 })
  await page.route('**/rest/api/3/issue/1001', (route) => route.fulfill({ json: { id: '1001', key: `${key}-1001`, fields: { summary: 'Card', status: { id: '2', name: 'In Progress' } } } }))
  await open(page, `/board?project=${key}`)
  const dialog = page.getByRole('dialog')
  await page.getByRole('button', { name: `Move ${key}-1001`, exact: true }).press('Enter')
  await expect(dialog.getByLabel('Position').getByRole('option', { name: 'Bottom' })).toHaveCount(1)
  await dialog.getByLabel('Status').selectOption({ label: 'In Progress' })
  // Its end isn't loaded, so nothing can go there.
  await expect(dialog.getByLabel('Position').getByRole('option')).toHaveText(['Top'])
  await dialog.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(page.locator('main').getByRole('status')).toContainText(`Moved ${key}-1001 to In Progress, position 1`)
  expect(ranked).toEqual([{ issues: ['1001'], rankBeforeIssue: '2001' }])
  await expect(column(page, '1').locator('h2')).toContainText('4')
  await expect(column(page, '2').locator('h2')).toContainText('1201')
  if (isMobile) await page.locator('button[data-column="2"]').click()
  await page.getByRole('button', { name: 'Show more · In Progress' }).click()
  await expect(column(page, '2').locator('li')).toHaveCount(201)
  await expect(column(page, '2').locator('h2')).toContainText('1201')
  await expect(page.getByRole('link', { name: `${key}-2101` })).toBeFocused()
})

test('a page that fails to load can be asked for again', async ({ page }) => {
  const { key } = await large(page, { 1: 1500 })
  await open(page, `/board?project=${key}`)
  await expect(column(page, '1').locator('li')).toHaveCount(100)
  await page.route('**/board-issues?*nextPageToken*', (route) => route.abort())
  await page.getByRole('button', { name: 'Show more · To Do' }).click()
  await expect(column(page, '1').getByText('Something went wrong')).toBeVisible()
  await expect(column(page, '1').locator('li')).toHaveCount(100)
  await page.unroute('**/board-issues?*nextPageToken*')
  await column(page, '1').getByRole('button', { name: 'Try again' }).click()
  await expect(column(page, '1').locator('li')).toHaveCount(200)
})

test('a large board counts issues whose status has no column', async ({ page }) => {
  const { key, asked } = await large(page, { 1: 3, 2: 1200, 3: 7 }, [{ name: 'Work', statuses: ['1', '3'] }, { name: 'Empty', statuses: [] }])
  await open(page, `/board?project=${key}`)
  await expect(page.locator('main')).toContainText('Issues not shown because their status has no column: 1200. In Progress')
  await expect(column(page, '1').locator('li')).toHaveCount(10)
  expect(asked).toEqual(['1+3 from 0'])
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`a large board in ${locale}, ${theme} fits the window and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { key } = await large(page, { 1: 1100, 2: 3 }, [{ name: 'x'.repeat(60), statuses: ['1'] }, { name: 'עמודה', statuses: ['2', '3'] }], 'x'.repeat(100))
    await open(page, `/board?project=${key}`, locale, theme)
    await expect(column(page, '1').locator('li')).toHaveCount(100)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
