import { expect as soon, test, type Page } from '@playwright/test'
import { newIssue, openLive, paragraph, doc } from './helpers'

// A page that has just read rests for ten seconds, so a change can take that long.
const expect = soon.configure({ timeout: 20_000 })
test.describe.configure({ timeout: 60_000 })
// Without this, changes also wait for a random moment.
test.beforeEach(({ page }) => page.addInitScript(() => { Math.random = () => 0 }))

const issue = (key: string) => `/rest/api/3/issue/${key}`
const cards = (page: Page) => page.locator('[data-card]').filter({ visible: true })

async function project(page: Page) {
  const key = (await newIssue(page.request, { summary: 'First' })).split('-')[0]!
  const add = async (summary: string) => {
    const reply = await page.request.post('/rest/api/3/issue', { data: { fields: { project: { key }, issuetype: { name: 'Bug' }, summary } } })
    expect(reply.status()).toBe(201)
    return (await reply.json()).key as string
  }
  await add('Second')
  return { key, add }
}
/** Waits until this page hears about changes. */
async function listening(page: Page, path: string) {
  // The server tells of the issues that were just added within a second. That would be
  // the first change here, and what the test does would have to wait.
  await page.waitForTimeout(1500)
  const stream = page.waitForResponse('**/rest/gidora/1/news')
  await openLive(page, path)
  expect((await stream).status()).toBe(200)
}

test('a board shows new and changed issues, and the focus stays', async ({ page }) => {
  const { key, add } = await project(page)
  await listening(page, `/board?project=${key}`)
  await expect(cards(page)).toHaveCount(2)
  const second = cards(page).filter({ hasText: 'Second' }).getByRole('link')
  await second.focus()
  await page.evaluate(() => { (window as { same?: boolean }).same = true })

  const third = await add('Third')
  expect((await page.request.put(issue(`${key}-1`), { data: { fields: { summary: 'First, but better' } } })).status()).toBe(204)
  expect((await page.request.put('/rest/agile/1.0/issue/rank', { data: { issues: [third], rankBeforeIssue: `${key}-1` } })).status()).toBe(204)
  await expect(cards(page)).toHaveCount(3)
  await expect(cards(page).first()).toContainText('Third')
  await expect(cards(page).nth(1)).toContainText('First, but better')
  await expect(second).toBeFocused()
  expect(await page.evaluate(() => (window as { same?: boolean }).same)).toBe(true)
})

test('a board waits while a card is dragged', async ({ page, isMobile }) => {
  test.skip(isMobile, 'dragged with a mouse')
  const { key } = await project(page)
  await listening(page, `/board?project=${key}`)
  const first = cards(page).filter({ hasText: 'First' })
  const box = (await first.boundingBox())!
  await page.mouse.move(box.x + 20, box.y + 20)
  await page.mouse.down()
  await page.mouse.move(box.x + 30, box.y + 40, { steps: 3 })
  await expect(first).toHaveCSS('opacity', '0.5')
  expect((await page.request.put(issue(`${key}-2`), { data: { fields: { summary: 'Changed meanwhile' } } })).status()).toBe(204)
  await page.waitForTimeout(2500) // longer than it takes to arrive
  await expect(first).toHaveCSS('opacity', '0.5')
  await expect(cards(page).filter({ hasText: 'Second' })).toBeVisible()
  await page.mouse.move(box.x + 20, box.y + 20, { steps: 3 })
  await page.mouse.up()
  await expect(cards(page).filter({ hasText: 'Changed meanwhile' })).toBeVisible()
})

test('an issue shows what changed', async ({ page }) => {
  const key = await newIssue(page.request, { summary: 'Before' })
  const { id } = await (await page.request.post(`${issue(key)}/comment`, { data: { body: doc(paragraph('An old comment')) } })).json()
  await listening(page, `/browse/${key}`)
  await expect(page.getByText('An old comment')).toBeVisible()
  await page.getByRole('button', { name: 'Edit: Summary' }).focus()
  expect((await page.request.put(issue(key), { data: { fields: { summary: 'After' } } })).status()).toBe(204)
  expect((await page.request.post(`${issue(key)}/comment`, { data: { body: doc(paragraph('From someone else')) } })).status()).toBe(201)
  expect((await page.request.delete(`${issue(key)}/comment/${id}`)).status()).toBe(204)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('After')
  await expect(page.getByText('From someone else')).toBeVisible()
  await expect(page.getByText('An old comment')).toBeHidden()
  await expect(page.getByRole('button', { name: 'Edit: Summary' })).toBeFocused()
})

test('an issue waits while someone writes', async ({ page }) => {
  const key = await newIssue(page.request, { summary: 'Before' })
  await listening(page, `/browse/${key}`)
  await page.getByRole('button', { name: 'Add comment' }).click()
  await page.locator('[contenteditable=true]').fill('Still writing')
  expect((await page.request.put(issue(key), { data: { fields: { summary: 'After' } } })).status()).toBe(204)
  expect((await page.request.post(`${issue(key)}/comment`, { data: { body: doc(paragraph('From someone else')) } })).status()).toBe(201)
  await page.waitForTimeout(2500)
  await expect(page.locator('[contenteditable=true]')).toHaveText('Still writing')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Before')
  // Giving up the comment is no change, so nothing but the waiting page itself reads now.
  await page.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: 'Discard' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('After')
  await expect(page.getByText('From someone else')).toBeVisible()
})

test('an issue that is deleted goes from the board', async ({ page }) => {
  const { key } = await project(page)
  await listening(page, `/board?project=${key}`)
  await cards(page).filter({ hasText: 'Second' }).getByRole('link').focus()
  expect((await page.request.delete(issue(`${key}-2`))).status()).toBe(204)
  await expect(cards(page)).toHaveCount(1)
  // The focus isn't lost with it.
  expect(await page.evaluate(() => document.activeElement !== document.body)).toBe(true)
})

test('a long backlog keeps the pages that were loaded', async ({ page }) => {
  const { key } = await project(page)
  let name = 'Task'
  await page.route('**/rest/software/1.0/board/*/backlog*', (route) => {
    const start = Number(new URL(route.request().url()).searchParams.get('nextPageToken') ?? 0)
    const issues = Array.from({ length: 100 }, (_, n) => ({ id: String(start + n + 1), key: `${key}-${start + n + 1}`, fields: { summary: name, status: { id: '1' } } }))
    return route.fulfill({ json: { issues, isLast: start === 200, nextPageToken: String(start + 100) } })
  })
  await listening(page, `/backlog?project=${key}`)
  await page.getByRole('button', { name: 'Show more' }).click()
  await expect(cards(page)).toHaveCount(200)
  await expect(cards(page).nth(100).getByRole('link')).toBeFocused()
  const before = await page.evaluate(() => scrollY)
  name = 'Changed'
  expect((await page.request.put(issue(`${key}-1`), { data: { fields: { summary: 'Anything' } } })).status()).toBe(204)
  await expect(cards(page).nth(150)).toContainText('Changed')
  await expect(cards(page)).toHaveCount(200)
  await expect(page.getByRole('button', { name: 'Show more' })).toBeVisible()
  await expect(cards(page).nth(100).getByRole('link')).toBeFocused()
  expect(Math.abs(await page.evaluate(() => scrollY) - before)).toBeLessThan(5)
})

test('the board behind a ticket shows its changes when the ticket closes', async ({ page }) => {
  const { key } = await project(page)
  await listening(page, `/board?project=${key}`)
  await cards(page).filter({ hasText: 'First' }).getByRole('link').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('heading', { level: 1 })).toHaveText('First')
  expect((await page.request.put(issue(`${key}-1`), { data: { fields: { summary: 'Renamed' } } })).status()).toBe(204)
  expect((await page.request.put(issue(`${key}-2`), { data: { fields: { summary: 'Renamed too' } } })).status()).toBe(204)
  await expect(dialog.getByRole('heading', { level: 1 })).toHaveText('Renamed')
  await dialog.getByRole('button', { name: 'Close' }).click()
  await expect(cards(page).filter({ hasText: 'Renamed' })).toHaveCount(2)
})
