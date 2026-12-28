import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

async function board(page: Page, admin: APIRequestContext, locale = 'en', theme = 'light') {
  const email = crypto.randomUUID() + '@example.com'
  const password = crypto.randomUUID()
  const made = await admin.post('/rest/gidora/1/people', { data: { name: 'Mei Tanaka', email, administrator: false } })
  expect(made.status()).toBe(200)
  const { token } = await made.json()
  await page.context().clearCookies()
  expect((await page.request.post('/rest/gidora/1/password', { data: { token, password } })).status()).toBe(204)
  expect((await page.request.post('/rest/gidora/1/session', { data: { email, password } })).status()).toBe(200)
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  const other = await newIssue(admin)
  const key = other.split('-')[0]!
  const permissions = ['BROWSE_PROJECTS', 'ASSIGNABLE_USER'].map(permission => ({ permission, holder: { type: 'user', value: accountId } }))
  const scheme = await admin.post('/rest/api/3/permissionscheme', { data: {
    name: crypto.randomUUID(), permissions: [...permissions, { permission: 'TRANSITION_ISSUES', holder: { type: 'assignee' } }],
  } })
  expect(scheme.status()).toBe(201)
  const { id } = await scheme.json()
  expect((await admin.put(`/rest/api/3/project/${key}/permissionscheme`, { data: { id } })).status()).toBe(200)
  const fields = { project: { key }, issuetype: { name: 'Task' }, summary: 'Mine', assignee: { accountId } }
  expect((await admin.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  const mine = key + '-2'
  await open(page, '/board?project=' + key, locale, theme)
  const link = (issue: string) => page.getByRole('link', { name: new RegExp(issue) })
  const move = page.getByRole('button', { name: new RegExp(mine) })
  await expect(move).toBeVisible()
  await expect(link(other)).toBeVisible()
  await expect(page.getByRole('button', { name: new RegExp(other) })).toHaveCount(0)
  return { mine, move, own: link(mine), other: link(other) }
}

test('drag only the assigned card with mouse or touch, then return by keyboard without ranking', async ({ page, request, isMobile }) => {
  const ranks: string[] = []
  page.on('request', r => { if (r.url().endsWith('/issue/rank')) ranks.push(r.url()) })
  const { mine, move, own, other } = await board(page, request)
  const result = page.locator('main').getByRole('status')
  if (isMobile) {
    const session = await page.context().newCDPSession(page)
    const point = async (target: typeof move) => {
      const box = (await target.boundingBox())!
      return { x: box.x + box.width / 2, y: box.y + box.height / 2 }
    }
    await own.scrollIntoViewIfNeeded()
    const end = await point(page.getByRole('button', { name: 'Done (0)' }))
    await session.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [await point(own)] })
    await expect(page.locator('main li').filter({ has: own })).toHaveClass(/opacity-50/) // held for a moment
    await session.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [end] })
    await session.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  } else {
    const done = page.getByRole('heading', { name: /Done 0/ })
    await other.dragTo(done)
    await expect(page.locator('main section').filter({ has: other }).getByRole('heading')).toHaveText(/To Do.*2/)
    await own.dragTo(done)
  }
  await expect(result).toContainText(`Moved ${mine} to Done`)
  await move.press('Enter')
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('combobox')).toBeFocused()
  await expect(dialog.getByRole('option')).toHaveText(['To Do', 'In Progress'])
  await dialog.getByLabel('Status').selectOption({ label: 'To Do' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await expect(result).toContainText(`Moved ${mine} to To Do, position 2`)
  await expect(own).toBeFocused()
  expect(ranks).toEqual([])
})

test('losing the assignment restores the card and removes Move', async ({ page, request }) => {
  const { mine, move, own } = await board(page, request)
  await move.press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Status').selectOption({ label: 'Done' })
  expect((await request.put('/rest/api/3/issue/' + mine + '/assignee', { data: { accountId: null } })).status()).toBe(204)
  await dialog.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(page.getByRole('alert').filter({ hasText: mine })).toBeVisible()
  await expect(move).toHaveCount(0)
  await expect(own).toBeFocused()
  await expect(page.getByRole('heading', { name: /To Do 2/ })).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`own cards and move dialog fit and are accessible in ${locale}, ${theme}`, async ({ page, request }) => {
    await page.setViewportSize({ width: 320, height: 640 })
    const { move } = await board(page, request, locale, theme)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
    await move.press('Enter')
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('combobox')).toBeFocused()
    expect(await dialog.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
