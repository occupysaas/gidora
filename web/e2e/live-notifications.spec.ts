import { expect, test, type APIRequestContext, type Browser, type Page } from '@playwright/test'
import { newIssue, openLive } from './helpers'
import { password } from './setup'

const path = '/rest/gidora/1/notifications'
const bell = (page: Page, unread: number) => page.getByRole('link', { name: `Notifications, ${unread} unread`, exact: true })

/** Someone new, whose notifications no other test changes. Ada, who sends the
 * requests, can assign them the issue. */
async function newPerson(ada: APIRequestContext, browser: Browser, baseURL: string, key: string) {
  const email = `mei-${crypto.randomUUID()}@example.com`
  const { token } = await (await ada.post('/rest/gidora/1/people', { data: { name: 'Mei Tanaka', email, administrator: false } })).json()
  const signIn = async () => {
    const context = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
    expect((await context.request.post('/rest/gidora/1/session', { data: { email, password } })).status()).toBe(200)
    return context
  }
  const first = await browser.newContext({ baseURL, storageState: { cookies: [], origins: [] } })
  expect((await first.request.post('/rest/gidora/1/password', { data: { token, password } })).status()).toBe(204)
  await first.close()
  const context = await signIn()
  const { accountId } = await (await context.request.get('/rest/api/3/myself')).json()
  expect((await ada.put(`/rest/gidora/1/project/${key.split('-')[0]}/member/${accountId}`)).status()).toBe(204)
  const assign = async () => {
    for (const id of [null, accountId]) expect((await ada.put(`/rest/api/3/issue/${key}/assignee`, { data: { accountId: id } })).status()).toBe(204)
  }
  return { context, signIn, assign }
}

test('tabs and browsers agree without loading again', async ({ page, browser, baseURL }) => {
  const key = await newIssue(page.request)
  const mei = await newPerson(page.request, browser, baseURL!, key)
  const other = await mei.signIn()
  const [list, second, elsewhere] = [await mei.context.newPage(), await mei.context.newPage(), await other.newPage()]
  let streams = 0
  mei.context.on('request', (request) => { if (request.url().endsWith('/rest/gidora/1/news')) streams++ })
  await openLive(list, '/notifications')
  await openLive(second, '/')
  await openLive(elsewhere, '/')
  await expect(bell(second, 0)).toBeVisible()
  await expect.poll(() => streams).toBe(1)

  await mei.assign()
  for (const tab of [list, second, elsewhere]) await expect(bell(tab, 1)).toBeVisible()
  await expect(second.getByText('You have new notifications')).toBeAttached()
  // New ones are offered, not inserted.
  await expect(list.getByRole('main').getByRole('listitem')).toHaveCount(0)
  await list.getByRole('button', { name: 'Show new notifications' }).click()
  await expect(list.getByRole('button', { name: 'Mark as read' })).toBeVisible()

  const { values } = await (await other.request.get(path)).json()
  expect((await other.request.put(`${path}/${values[0].id}`, { data: { read: true } })).status()).toBe(204)
  for (const tab of [list, second, elsewhere]) await expect(bell(tab, 0)).toBeVisible()
  await expect(list.getByRole('button', { name: 'Mark as unread' })).toBeVisible()
  expect(streams).toBe(1)

  // The other tab takes over.
  await list.close()
  await expect.poll(() => streams).toBe(2)
  await mei.assign()
  await expect(bell(second, 1)).toBeVisible()

  await mei.context.close()
  await other.close()
})

test('signing out in one tab ends the session in the others', async ({ page, browser, baseURL }) => {
  const mei = await newPerson(page.request, browser, baseURL!, await newIssue(page.request))
  const [first, second] = [await mei.context.newPage(), await mei.context.newPage()]
  await openLive(first, '/account')
  await openLive(second, '/projects')
  await expect(bell(second, 0)).toBeVisible()
  await first.getByRole('button', { name: 'Sign out' }).click()
  await expect(first).toHaveURL(/\/sign-in/)
  await expect(second).toHaveURL(/\/sign-in/)
  await mei.context.close()
})

test('without a stream a tab asks each minute', async ({ page }) => {
  await page.clock.install()
  await page.route('**/rest/gidora/1/news', (route) => route.fulfill({ status: 429 }))
  let calls = 0
  await page.route(`**${path}/count`, (route) => route.fulfill({ json: { count: ++calls } }))
  await openLive(page, '/')
  await expect.poll(() => calls).toBeGreaterThan(0)
  await page.clock.runFor(1000)
  const before = calls
  await page.clock.fastForward(60_000)
  await expect(bell(page, before + 1)).toBeVisible()
})
