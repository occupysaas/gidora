import { expect, test, type Page } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

// Tests share one server and so its statuses. These answer for it instead.
const long = `Waiting for ${'x'.repeat(48)}`
const categories = { new: 'To Do', indeterminate: 'In Progress', done: 'Done' }
const statuses = ([['1', 'To Do', 'new'], ['2', 'In Progress', 'indeterminate'], ['10', 'High', 'indeterminate'], ['3', 'Done', 'done'], ['11', 'Ready', 'new'], ['12', long, 'done']] as const)
  .map(([id, name, key]) => ({ id, name, statusCategory: { key, name: categories[key] } }))
const card = (key: string, n: number, name: string) => ({
  id: String(n), key: `${key}-${n}`,
  fields: { summary: `Card ${n}`, status: statuses.find((s) => s.name === name), issuetype: { name: 'Task' }, priority: { name: 'High' } },
})

async function show(page: Page, place: 'board' | 'backlog', names: string[], locale = 'en') {
  const key = (await newIssue(page.request)).split('-')[0]!
  await page.route('**/board-columns', (route) => route.fulfill({
    json: { automatic: true, statuses, counts: {}, columns: statuses.map((s) => ({ name: s.name, statuses: [s.id] })) },
  }))
  const list = place === 'board' ? 'issue' : 'backlog'
  await page.route(`**/rest/software/1.0/board/*/${list}?*`, (route) => route.fulfill({ json: { issues: names.map((name, i) => card(key, i + 1, name)), isLast: true } }))
  const cards = names.map((name, i) => card(key, i + 1, name))
  await page.route(/\/rest\/api\/3\/issue\/\d+$/, (route) => route.fulfill({ json: cards.find((c) => c.id === route.request().url().split('/').at(-1)) }))
  const sent: string[] = []
  await page.route(/\/(rank|transitions)$/, (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: { transitions: statuses.map((s) => ({ id: `move-${s.id}`, name: s.name, to: s })) } })
    const [id, what] = route.request().url().split('/').slice(-2)
    sent.push(what!)
    if (what === 'transitions') cards.find((c) => c.id === id)!.fields.status = statuses.find((s) => `move-${s.id}` === route.request().postDataJSON().transition.id)
    return route.fulfill({ status: 204 })
  })
  await open(page, `/${place}?project=${key}`, locale)
  await expect(page.locator('main li').first()).toBeAttached()
  return { key, sent }
}

const move = (page: Page, issue: string) => page.getByRole('button', { name: `Move ${issue}`, exact: true })

test('any number of columns stay in one row and fit the page', async ({ page, isMobile }) => {
  await show(page, 'board', ['To Do'])
  if (isMobile) {
    await page.setViewportSize({ width: 375, height: 800 })
    await expect(page.getByRole('button', { name: `${long} (0)` })).toBeVisible()
  } else {
    const headings = page.locator('main section > h2:first-child')
    await expect(headings).toHaveCount(6)
    const tops = await headings.evaluateAll((all) => all.map((h) => Math.round(h.getBoundingClientRect().top)))
    expect(new Set(tops).size).toBe(1)
    const last = headings.last()
    await last.scrollIntoViewIfNeeded()
    await expect(last).toBeInViewport()
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
  await checkPage(page)
})

test('a status with the name of a priority is not translated', async ({ page, isMobile }) => {
  await show(page, 'board', ['To Do'], 'de')
  const columns = isMobile ? page.locator('main button[data-column]') : page.locator('main section > h2:first-child')
  await expect(columns.nth(2)).toContainText('High')
  await expect(columns.nth(3)).not.toContainText('Done')
})

test('the backlog takes issues from every To Do status, also right after a move', async ({ page, isMobile }) => {
  const { key } = await show(page, 'board', ['Ready', 'High'])
  const dialog = page.getByRole('dialog')
  const backlog = dialog.getByRole('option', { name: 'Backlog' })
  if (isMobile) await page.getByRole('button', { name: 'Ready (1)' }).click()
  await move(page, `${key}-1`).press('Enter')
  await dialog.getByLabel('Status').selectOption({ label: 'Backlog' })
  await expect(dialog).toContainText('The status will stay the same.')
  await dialog.getByLabel('Status').selectOption({ label: 'Ready' })
  await dialog.getByRole('button', { name: 'Cancel' }).click()

  if (isMobile) await page.getByRole('button', { name: 'High (1)' }).click()
  await move(page, `${key}-2`).press('Enter')
  await expect(dialog.getByLabel('Status')).toBeVisible()
  await expect(backlog).toHaveCount(0)
  await dialog.getByLabel('Status').selectOption({ label: 'Ready' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(page.locator('main').getByRole('status')).toContainText(`Moved ${key}-2 to Ready`)
  await move(page, `${key}-2`).press('Enter')
  await expect(backlog).toHaveCount(1)
})

test('the backlog is one list for every status in it', async ({ page }) => {
  const { key, sent } = await show(page, 'backlog', ['To Do', 'Ready'])
  await expect(page.locator('main li')).toHaveCount(2)
  await move(page, `${key}-2`).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Position').selectOption({ label: 'Top' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(page.locator('main').getByRole('status').first()).toContainText(`Moved ${key}-2 to position 1`)
  await expect(page.locator('main li').first()).toContainText('Card 2')
  expect(sent).toEqual(['rank'])
})
