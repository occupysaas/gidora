import { expect, test, type Page } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

const card = (page: Page, key: string) => page.locator('[data-card]').getByRole('link', { name: new RegExp(key) })
const ticket = (page: Page, key: string) => page.getByRole('dialog', { name: key, exact: true })
async function board(page: Page, path = '/board') {
  const key = await newIssue(page.request)
  const project = key.split('-')[0]!
  if (path === '/backlog') {
    const { values } = await (await page.request.get(`/rest/agile/1.0/board?projectKeyOrId=${project}`)).json()
    expect((await page.request.post(`/rest/agile/1.0/backlog/${values[0].id}/issue`, { data: { issues: [key] } })).status()).toBe(204)
  }
  await open(page, `${path}?project=${project}`)
  await expect(card(page, key)).toBeVisible()
  return { key, project }
}

for (const path of ['/board', '/backlog']) {
  test(`a click on ${path} opens the ticket over it, and the card shows what changed`, async ({ page }) => {
    const { key, project } = await board(page, path)
    await card(page, key).click()
    const dialog = ticket(page, key)
    await expect(dialog.getByRole('heading', { level: 1 })).toHaveText('It breaks')
    await expect(dialog.getByRole('heading', { level: 1 })).toBeFocused()
    await expect(page).toHaveURL(`${path}?project=${project}&issue=${key}`)
    await checkPage(page)
    await dialog.getByRole('button', { name: 'Edit: Summary' }).click()
    await dialog.getByRole('textbox', { name: 'Summary' }).fill('It works')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog.getByRole('heading', { level: 1 })).toHaveText('It works')
    await dialog.getByRole('button', { name: 'Close' }).click()
    await expect(dialog).toBeHidden()
    await expect(card(page, key)).toContainText('It works')
    await expect(card(page, key)).toBeFocused()
    await expect(page).toHaveURL(`${path}?project=${project}`)
  })
}

test('changing the status in the dialog moves the card', async ({ page, isMobile }) => {
  const { key } = await board(page)
  await card(page, key).press('Enter')
  const dialog = ticket(page, key)
  await dialog.getByRole('button', { name: /Edit: Status/ }).click()
  await dialog.getByLabel('Status').selectOption({ label: 'Done' })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('button', { name: /Edit: Status/ })).toContainText('Done')
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  if (isMobile) await page.getByRole('button', { name: 'Done (1)' }).click()
  await expect(page.locator('section').filter({ has: page.getByRole('heading', { name: /^Done/ }) }).locator('[data-card]')).toContainText(key)
})

test('Back closes the ticket, Forward and a link open it, and its key leads to the page', async ({ page }) => {
  const { key, project } = await board(page)
  await card(page, key).click()
  await expect(ticket(page, key).getByRole('heading', { level: 1 })).toHaveText('It breaks')
  await page.goBack()
  await expect(ticket(page, key)).toBeHidden()
  await expect(page).toHaveURL(`/board?project=${project}`)
  await expect(card(page, key)).toBeFocused()
  await page.goForward()
  await expect(ticket(page, key)).toBeVisible()
  await page.reload()
  await expect(ticket(page, key).getByRole('heading', { level: 1 })).toHaveText('It breaks')
  await expect(card(page, key)).toHaveCount(1) // the board has loaded behind it
  await ticket(page, key).getByRole('button', { name: 'Close' }).click()
  await expect(page).toHaveURL(`/board?project=${project}`)
  await expect(card(page, key)).toBeFocused()
  await card(page, key).click()
  await ticket(page, key).getByRole('link', { name: key, exact: true }).click()
  await expect(page).toHaveURL(`/browse/${key}`)
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('Escape first gives up a field, and nothing typed is lost without asking', async ({ page }) => {
  const { key, project } = await board(page)
  await card(page, key).click()
  const dialog = ticket(page, key)
  await dialog.getByRole('button', { name: 'Edit: Summary' }).click()
  await page.keyboard.press('Escape')
  await expect(dialog.getByRole('textbox', { name: 'Summary' })).toHaveCount(0)
  await expect(dialog).toBeVisible()

  await dialog.getByRole('button', { name: 'Edit: Summary' }).click()
  await dialog.getByRole('textbox', { name: 'Summary' }).fill('Not saved')
  await page.goBack()
  await expect(dialog.getByText('Discard your changes?')).toBeVisible()
  await expect(page).toHaveURL(`/board?project=${project}&issue=${key}`)
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Summary' })).toHaveValue('Not saved')
  await dialog.getByRole('button', { name: 'Close' }).click()
  await dialog.getByRole('button', { name: 'Discard' }).click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(card(page, key)).toContainText('It breaks')
})

test('a ticket that is gone says so, and the board still works', async ({ page }) => {
  const { key, project } = await board(page)
  await page.goto(`/board?project=${project}&issue=${project}-999`)
  await expect(ticket(page, `${project}-999`).getByRole('heading', { level: 1 })).toHaveText('Issue not found')
  await page.keyboard.press('Escape')
  await expect(card(page, key)).toBeVisible()
  await expect(page).toHaveURL(`/board?project=${project}`)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the ticket dialog in ${locale}, ${theme} fits and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await newIssue(page.request)
    await open(page, `/board?project=${key.split('-')[0]}&issue=${key}`, locale, theme)
    const dialog = ticket(page, key)
    await expect(dialog.locator('.issue-layout')).toBeVisible()
    expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
