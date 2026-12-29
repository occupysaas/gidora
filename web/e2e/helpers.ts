import AxeBuilder from '@axe-core/playwright'
import { expect, type APIRequestContext, type Locator, type Page } from '@playwright/test'
import type { createMockServer } from '../mock/server'
import { misaligned } from './alignment'

/**
 * Opens a page with a language and theme already chosen, but without live updates. News of
 * what a test just added can come late. The page would read everything again in the middle of the test.
 */
export async function open(page: Page, path: string, locale = 'en', theme = 'light') {
  await page.route('**/rest/gidora/1/news', (route) => route.fulfill({ status: 503 }))
  await openLive(page, path, locale, theme)
}

/** Opens a page that also hears what others change. */
export async function openLive(page: Page, path: string, locale = 'en', theme = 'light') {
  await page.addInitScript(([l, t]) => {
    localStorage.setItem('gidora.locale', l!)
    localStorage.setItem('gidora.theme', t!)
  }, [locale, theme])
  await page.goto(path)
  await page.locator('h1').first().waitFor()
  await page.evaluate(() => document.fonts.ready)
}

/** Lets a mock server of its own answer a page. */
export async function answerWith(page: Page, handle: ReturnType<typeof createMockServer>) {
  await page.route('**/rest/**', async (route) => {
    const req = route.request()
    // The stream of news never ends, but a route can only be answered as a whole.
    if (req.url().endsWith('/rest/gidora/1/news')) return route.fulfill({ status: 503 })
    const reply = await handle(new Request(req.url(), { method: req.method(), body: req.postData() }))
    await route.fulfill({ status: reply.status, headers: Object.fromEntries(reply.headers), body: await reply.text() })
  })
}

export const paragraph = (text: string) => ({ type: 'paragraph', content: [{ type: 'text', text }] })
export const doc = (...content: object[]) => ({ type: 'doc', version: 1, content })

/** Adds an issue in a project of its own and returns its key. */
export async function newIssue(request: APIRequestContext, fields: object = {}) {
  const key = `T${Math.random().toString(36).slice(2, 10).toUpperCase()}`
  expect((await request.post('/rest/api/3/project', { data: { key, name: 'Demo shop' } })).status()).toBe(201)
  const reply = await request.post('/rest/api/3/issue', { data: { fields: { project: { key }, issuetype: { name: 'Bug' }, summary: 'It breaks', ...fields } } })
  expect(reply.status(), await reply.text()).toBe(201)
  return `${key}-1`
}

// A label also names the button that clears the field, and the list while it's open.
const searchBox = (field: Locator) => field.and(field.page().locator('[role=combobox]'))
/** The options of a field that searches, while its list is open. */
export const searchOptions = (field: Locator) => searchBox(field).locator('xpath=../..').getByRole('option')
/** Types in a field that searches, and takes the option with this text, or with another name or value. Without text it only opens the list. */
export async function choose(field: Locator, text: string, { name = text, value }: { name?: string | RegExp; value?: string } = {}) {
  if (text) await searchBox(field).fill(text)
  else await searchBox(field).click()
  const list = searchBox(field).locator('xpath=../..')
  await (value === undefined ? list.getByRole('option', { name, exact: true }) : list.locator(`[role=option][data-value="${value}"]`)).click()
}
/** Takes back what was chosen in a field that searches. */
export async function clear(field: Locator) {
  await searchBox(field).locator('xpath=following-sibling::button').click()
}

/** Opens the dialog with the sign-in settings, at its tab for groups if wanted. */
export async function signInDialog(page: Page, groups = false) {
  await page.locator('main button').first().click()
  const dialog = page.getByRole('dialog').filter({ has: page.locator('#sign-in-settings') })
  if (groups) await dialog.getByRole('tab').last().click()
  return dialog
}

/** Check the page or open dialog after its contents have loaded. */
export async function checkPage(page: Page) {
  expect(await misaligned(page)).toEqual([])
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

/** Open the same forms in the language checks and the keyboard checks. */
const openers = {
  'new project': 'main button',
  'new member': 'main section:has([id^="member-"]) > button',
  move: '[data-move]',
  'new filter': 'main button[aria-expanded] + button',
  'new person': 'main button',
  'new token': 'main section > div > h2 + button:visible',
}
export async function checkDialog(page: Page, name: keyof typeof openers) {
  // The keyboard also reaches the button of a card, which a mouse doesn't need.
  await page.locator(openers[name]).first().press('Enter')
  const dialog = page.locator('dialog[open]')
  await expect(dialog.locator('input, select').first()).toBeVisible()
  await expect(dialog.getByRole('status')).toHaveCount(0)
  expect(await misaligned(page)).toEqual([])
}
