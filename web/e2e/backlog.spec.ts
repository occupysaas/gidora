import { expect, test, type Page } from '@playwright/test'
import { checkPage, choose, newIssue, open } from './helpers'

async function putInBacklog(page: Page, issues: string[]) {
  const project = issues[0]!.split('-')[0]!
  const boards = await page.request.get(`/rest/agile/1.0/board?projectKeyOrId=${project}`)
  const id = (await boards.json()).values[0].id
  const moved = await page.request.post(`/rest/agile/1.0/backlog/${id}/issue`, { data: { issues } })
  expect(moved.status()).toBe(204)
}

const move = (page: Page, key: string) => page.getByRole('button', { name: `Move ${key}`, exact: true })
const link = (page: Page, key: string) => page.getByRole('link', { name: new RegExp(key) })
// The empty backlog is announced after it.
const result = (page: Page) => page.locator('main').getByRole('status').first()

test('an issue links to its location and moves both ways by keyboard', async ({ page }) => {
  const issue = await newIssue(page.request)
  const project = issue.split('-')[0]
  await open(page, `/browse/${issue}`)
  await page.getByRole('link', { name: 'On the board' }).click()
  await move(page, issue).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Status').selectOption({ label: 'Backlog' })
  await expect(dialog.getByLabel('Position')).toBeHidden()
  await dialog.getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await expect(result(page)).toContainText(`Moved ${issue} to the backlog`)
  await expect(link(page, issue)).toHaveCount(0)
  await page.goto(`/browse/${issue}?activity=history`)
  await expect(page.getByText('Location', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'In the backlog' }).click()
  await expect(page).toHaveURL(`/backlog?project=${project}`)
  for (const text of ['It breaks', 'Bug', 'Medium', 'Nobody']) await expect(link(page, issue)).toContainText(text)
  await page.getByRole('button', { name: /Move to board/ }).press('Enter')
  await expect(result(page)).toContainText(`Moved ${issue} to the board`)
  await expect(page.getByText('The backlog is empty')).toBeVisible()
  await page.locator('main').getByRole('link', { name: 'Board' }).click()
  await expect(link(page, issue)).toBeVisible()
})

test('starting work returns the issue to the board and removes the backlog destination', async ({ page }) => {
  const issue = await newIssue(page.request)
  await putInBacklog(page, [issue])
  await open(page, `/browse/${issue}`)
  await expect(page.getByRole('link', { name: 'In the backlog' })).toBeVisible()
  await page.getByRole('button', { name: /Edit: Status/ }).click()
  await page.getByLabel('Status').selectOption({ label: 'In Progress' })
  await page.getByRole('button', { name: 'Save' }).click()
  await page.getByRole('link', { name: 'On the board' }).click()
  const column = page.getByRole('button', { name: 'In Progress (1)' })
  await expect(page.locator('main li')).toHaveCount(1)
  if (await column.isVisible()) await column.click()
  await move(page, issue).press('Enter')
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Status')).toHaveValue('2')
  await expect(dialog.getByRole('option', { name: 'Backlog' })).toHaveCount(0)
})

test('dragging and the Move dialog persist the same order', async ({ page }) => {
  const first = await newIssue(page.request)
  const key = first.split('-')[0]!
  const fields = { project: { key }, issuetype: { name: 'Task' }, summary: 'Another issue' }
  expect((await page.request.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  const second = `${key}-2`
  await putInBacklog(page, [first, second])
  await open(page, `/backlog?project=${key}`)
  await link(page, second).dragTo(link(page, first), { targetPosition: { x: 12, y: 12 } })
  await expect(result(page)).toContainText(`Moved ${second} to position 1`)
  await page.reload()
  await expect(page.locator('main li').first()).toContainText(second)
  await move(page, second).press('Enter')
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Position')).toBeFocused()
  await dialog.getByLabel('Position').selectOption({ label: 'Down one place' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await expect(result(page)).toContainText(`Moved ${second} to position 2`)
  await expect(link(page, second)).toBeFocused()
  await page.reload()
  await expect(page.locator('main li').first()).toContainText(first)
})

test('changing projects replaces the list and keeps the choice in the address', async ({ page }) => {
  const first = await newIssue(page.request)
  const other = await newIssue(page.request)
  await putInBacklog(page, [first])
  await open(page, `/backlog?project=${first.split('-')[0]}`)
  await expect(link(page, first)).toBeVisible()
  const key = other.split('-')[0]!
  await choose(page.getByLabel('Project'), key, { value: key })
  await expect(page).toHaveURL(`/backlog?project=${key}`)
  await expect(page.getByText('The backlog is empty')).toBeVisible()
  await expect(link(page, first)).toHaveCount(0)
  await page.goBack()
  await expect(link(page, first)).toBeVisible()
})

test('a failed transfer restores the row and announces the failure', async ({ page }) => {
  const issue = await newIssue(page.request)
  await putInBacklog(page, [issue])
  await open(page, `/backlog?project=${issue.split('-')[0]}`)
  await page.route('**/rest/agile/1.0/board/*/issue', (route) => route.fulfill({ status: 403, json: {} }))
  await page.getByRole('button', { name: /Move to board/ }).click()
  await expect(page.getByRole('alert').filter({ hasText: issue })).toContainText('permission')
  await expect(link(page, issue)).toBeFocused()
})

test('loads 100 at a time and retries the next page without losing rows', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]
  let requests = 0
  await page.route('**/rest/software/1.0/board/*/backlog*', (route) => {
    const params = new URL(route.request().url()).searchParams
    expect(params.get('maxResults')).toBe('100')
    expect(params.get('nextPageToken')).toBe(requests ? '100.100' : null)
    if (++requests === 2) return route.abort()
    const issues = Array.from({ length: requests === 1 ? 100 : 1 }, (_, n) => {
      const id = String(requests === 1 ? n + 1 : 101)
      return { id, key: `${key}-${id}`, fields: { summary: 'Task', status: { id: '1' } } }
    })
    return route.fulfill({ json: { issues, isLast: requests > 1, nextPageToken: '100.100' } })
  })
  await open(page, `/backlog?project=${key}`)
  await expect(page.locator('main li')).toHaveCount(100)
  expect(requests).toBe(1)
  await page.getByRole('button', { name: 'Show more' }).click()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.locator('main li')).toHaveCount(101)
  await expect(link(page, `${key}-101`)).toBeFocused()
  await expect(page.getByRole('button', { name: 'Show more' })).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the backlog in ${locale}, ${theme} fits the window and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const issue = await newIssue(page.request, { summary: 'x'.repeat(255) })
    await putInBacklog(page, [issue])
    await open(page, `/backlog?project=${issue.split('-')[0]}`, locale, theme)
    await expect(link(page, issue)).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
