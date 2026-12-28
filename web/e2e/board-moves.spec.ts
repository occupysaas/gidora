import { expect, test, type Page } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

async function board(page: Page) {
  const first = await newIssue(page.request)
  const key = first.split('-')[0]!
  const fields = { project: { key }, issuetype: { name: 'Task' }, summary: 'Second card' }
  expect((await page.request.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  await open(page, `/board?project=${key}`)
  await expect(page.getByText(first)).toBeVisible()
  return [first, `${key}-2`] as const
}

const link = (page: Page, key: string) => page.getByRole('link', { name: new RegExp(key) })
const move = (page: Page, key: string) => page.getByRole('button', { name: `Move ${key}`, exact: true })
const result = (page: Page) => page.locator('main').getByRole('status')

async function choose(page: Page, key: string, status: string, position = 'Top') {
  await move(page, key).press('Enter')
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Status')).toBeFocused()
  await dialog.getByLabel('Status').selectOption({ label: status })
  await dialog.getByLabel('Position').selectOption({ label: position })
  await dialog.getByRole('button', { name: 'Move', exact: true }).press('Enter')
}

test('mouse drag changes the order and a click still opens the card', async ({ page }) => {
  const [first, second] = await board(page)
  await link(page, second).dragTo(link(page, first), { targetPosition: { x: 12, y: 12 } })
  await expect(result(page)).toContainText(`Moved ${second} to To Do, position 1`)
  await expect(link(page, second)).toBeFocused()
  await page.reload()
  await expect(page.locator('main li').first()).toContainText(second)
  await link(page, second).click()
  await expect(page).toHaveURL(new RegExp(`issue=${second}$`))
  await page.getByRole('dialog').getByRole('button', { name: /Edit: Status/ }).click()
  await page.getByRole('dialog').getByLabel('Status').selectOption({ label: 'Done' })
  await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('button', { name: /Edit: Status/ })).toContainText('Done')
})

test('nothing but the card is shown for a mouse, and the keyboard finds the Move button', async ({ page }) => {
  const [first, second] = await board(page)
  const shown = () => move(page, first).evaluate((el) => {
    const { x, y, width, height } = el.getBoundingClientRect()
    return document.elementFromPoint(x + width / 2, y + height / 2) === el
  })
  expect(await shown()).toBe(false)
  await link(page, first).focus()
  await page.keyboard.press('Tab')
  await expect(move(page, first)).toBeFocused()
  await expect.poll(shown).toBe(true)
  await checkPage(page)
  await page.keyboard.press('Tab')
  await expect(link(page, second)).toBeFocused()
  await expect.poll(shown).toBe(false)
})

test('a finger scrolls the page, opens a card with a tap and moves it after holding', async ({ page, isMobile }) => {
  test.skip(!isMobile, 'needs a touch screen')
  const [first, second] = await board(page)
  const session = await page.context().newCDPSession(page)
  const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', at?: { x: number; y: number }) =>
    session.send('Input.dispatchTouchEvent', { type, touchPoints: at ? [at] : [] })
  const middle = async (key: string) => {
    const box = (await link(page, key).boundingBox())!
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 }
  }
  const from = await middle(second)
  const to = { x: from.x, y: (await link(page, first).boundingBox())!.y + 4 }
  // Moving at once isn't a drag.
  await touch('touchStart', from)
  await touch('touchMove', to)
  await touch('touchEnd')
  await expect(page.locator('main li').first()).toContainText(first)
  await expect(result(page)).toHaveText('')

  await touch('touchStart', await middle(second))
  await expect(page.locator('main li').last()).toHaveClass(/opacity-50/)
  await touch('touchMove', { x: from.x, y: from.y - 20 })
  await touch('touchMove', { x: from.x, y: (await link(page, first).boundingBox())!.y + 4 })
  await touch('touchEnd')
  await expect(result(page)).toContainText(`Moved ${second} to To Do, position 1`)
  await expect(page).toHaveURL(/\/board/)
  await link(page, second).tap()
  await expect(page).toHaveURL(new RegExp(`issue=${second}$`))
})

test('keyboard moves keep focus and persist across columns and reloads', async ({ page, isMobile }) => {
  const [first, second] = await board(page)
  await choose(page, first, 'To Do', 'Down one place')
  await expect(result(page)).toContainText(`Moved ${first} to To Do, position 2`)
  await expect(link(page, first)).toBeFocused()
  await choose(page, first, 'Done')
  await expect(result(page)).toContainText(`Moved ${first} to Done`)
  if (isMobile) await page.getByRole('button', { name: 'To Do (1)' }).click()
  await choose(page, second, 'Done', 'Bottom')
  await expect(result(page)).toContainText(`Moved ${second} to Done, position 2`)
  await expect(link(page, second)).toBeFocused()
  await page.reload()
  if (isMobile) await page.getByRole('button', { name: 'Done (2)' }).click()
  await expect(page.locator('main li').first()).toContainText(first)
  await expect(page.locator('main li').last()).toContainText(second)
})

test('rapid moves of the same card reach the server in order', async ({ page }) => {
  const [first] = await board(page)
  const targets: string[] = []
  let resume!: () => void
  const waiting = new Promise<void>((resolve) => { resume = resolve })
  await page.route('**/issue/*/transitions', async (route) => {
    if (route.request().method() === 'GET') return route.continue()
    targets.push(route.request().postDataJSON().transition.id)
    await waiting
    await route.continue()
  })
  await choose(page, first, 'Done')
  await expect.poll(() => targets).toEqual(['3'])
  await choose(page, first, 'In Progress')
  await expect(page.getByRole('heading', { name: /In Progress 1/ })).toBeVisible()
  expect(targets).toEqual(['3'])
  resume()
  await expect(result(page)).toContainText(`Moved ${first} to In Progress`)
  expect(targets).toEqual(['3', '2'])
})

test('a refused transition restores the optimistic move and announces why', async ({ page }) => {
  const [first] = await board(page)
  let refuse!: () => void
  const pending = new Promise<void>((resolve) => { refuse = resolve })
  await page.route('**/issue/*/transitions', async (route) => {
    if (route.request().method() === 'GET') return route.continue()
    await pending
    await route.fulfill({ status: 403, json: {} })
  })
  await choose(page, first, 'Done')
  await expect(page.getByRole('heading', { name: /Done 1/ })).toBeVisible()
  refuse()
  await expect(page.getByRole('alert').filter({ hasText: first })).toContainText('permission')
  await expect(page.getByRole('heading', { name: /To Do 2/ })).toBeVisible()
  await expect(link(page, first)).toBeFocused()
})

test('a refused rank keeps the saved status and restores the original order', async ({ page, isMobile }) => {
  const [first, second] = await board(page)
  await choose(page, first, 'Done')
  await expect(result(page)).toContainText(`Moved ${first}`)
  if (isMobile) await page.getByRole('button', { name: 'To Do (1)' }).click()
  await page.route('**/issue/rank', (route) => route.fulfill({ status: 400, json: {} }))
  await choose(page, second, 'Done')
  await expect(page.getByRole('alert').filter({ hasText: second })).toContainText('position could not be saved')
  await expect(page.getByRole('heading', { name: /Done 2/ })).toBeVisible()
  await expect(page.locator('main li').last()).toContainText(second)
  await expect(link(page, second)).toBeFocused()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`move dialog in ${locale}, ${theme} fits the window and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const issue = await newIssue(page.request)
    await open(page, `/board?project=${issue.split('-')[0]}`, locale, theme)
    await page.getByRole('button', { name: new RegExp(issue) }).press('Enter')
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('combobox').first()).toBeFocused()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
