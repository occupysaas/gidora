import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, checkPage, open, signInDialog } from './helpers'

const root = '/rest/gidora/1/oidc'
async function provider(page: Page, name = 'Example') {
  const handle = createMockServer(name)
  await handle(new Request('http://localhost/rest/gidora/1/session', { method: 'DELETE' }))
  await answerWith(page, handle)
}

/** Answers for the server, which would say that nobody is signed in. */
async function asAdministrator(page: Page) {
  await page.route('**/rest/gidora/1/session', (route) => route.fulfill({ json: { signedIn: true, administrator: true } }))
  await page.route('**/rest/gidora/1/notifications/count', (route) => route.fulfill({ json: { count: 0 } }))
  await page.route('**/rest/gidora/1/group', (route) => route.fulfill({ json: [] }))
  await page.route('**/rest/gidora/1/provisioning', (route) => route.fulfill({ json: [] }))
}

test('keyboard sign-in returns to the account and removal checks the password', async ({ page }) => {
  await provider(page)
  await open(page, '/account')
  const link = page.getByRole('link', { name: 'Sign in with Example' })
  await expect(link).toHaveAttribute('href', root + '/start?provider=main&return=%2Faccount')
  await page.getByRole('button', { name: 'Sign in' }).focus()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Forgot your password?' })).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(link).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByText('Mei Tanaka', { exact: true }).first()).toBeVisible()
  await page.getByRole('button', { name: 'Remove sign-in link' }).click()
  const dialog = page.getByRole('dialog')
  const submit = dialog.getByRole('button', { name: 'Remove sign-in link' })
  await submit.click()
  await expect(dialog.getByLabel('Current password')).toHaveAccessibleDescription('Enter your password.')
  await expect(dialog.getByLabel('Current password')).toBeFocused()
  await dialog.getByLabel('Current password').fill(crypto.randomUUID())
  await submit.click()
  await expect(page.getByText('Not linked', { exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: /example/i })).toBeFocused()
})

test('People offers removal only for linked accounts', async ({ page }) => {
  await provider(page)
  await open(page, root + '/start?return=/account')
  await page.getByRole('button', { name: 'Sign out' }).click()
  await page.getByLabel('Email address').fill('ada@example.com')
  await page.getByLabel('Password').fill(crypto.randomUUID())
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('link', { name: 'People' }).first()).toBeVisible()
  await open(page, '/people')
  const remove = page.getByRole('listitem').getByRole('button', { name: 'Remove sign-in link' })
  await remove.click()
  await expect(page.getByRole('dialog')).toContainText('Mei Tanaka')
  await page.getByRole('dialog').getByRole('button', { name: 'Remove sign-in link' }).click()
  await expect(remove).toHaveCount(0)
  await expect(page.getByRole('listitem').getByText('Mei Tanaka', { exact: true })).toBeFocused()
})

for (const [code, text] of Object.entries({
  unavailable: 'unavailable', refused: 'refused', expired: 'expired', unverified: 'verify your email',
  'no-account': 'No matching account', inactive: 'inactive', 'unexpected-text': 'could not sign you in',
})) {
  test(`sign-in error ${code} is translated and removed`, async ({ page }) => {
    await provider(page)
    await open(page, '/sign-in?to=/account&error=oidc-' + code)
    await expect(page.getByRole('alert').filter({ hasText: text })).toBeVisible()
    await expect(page).toHaveURL('/sign-in?to=/account')
    await expect(page.locator('body')).not.toContainText('oidc-' + code)
    await page.reload()
    await expect(page.getByLabel('Password')).toBeVisible()
    await expect(page.getByText(text)).toHaveCount(0)
  })
}

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`OpenID pages fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    await provider(page, 'Example'.repeat(12))
    await open(page, '/sign-in?to=/account&error=oidc-expired', locale, theme)
    const link = page.locator('a[href*="/oidc/start"]')
    await expect(link).toBeVisible()
    for (const account of [false, true]) {
      if (account) {
        await link.click()
        await expect(page.getByRole('heading', { name: /example/i })).toBeVisible()
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
  })
}

test('a failed provider round trip keeps the requested page for a retry', async ({ page }) => {
  await provider(page)
  await page.route('**/oidc/start?*', (route) => route.fulfill({
    status: 302, headers: { location: '/sign-in?error=oidc-expired' },
  }), { times: 1 })
  await open(page, '/account?view=links#top')
  const link = page.getByRole('link', { name: 'Sign in with Example' })
  await link.click()
  await expect(page.getByText(/attempt expired/)).toBeVisible()
  await expect(link).toHaveAttribute('href', root + '/start?provider=main&return=%2Faccount%3Fview%3Dlinks%23top')
  await link.click()
  await expect(page).toHaveURL('/account?view=links#top')
})

test('password sign-in still works if provider settings fail', async ({ page }) => {
  await provider(page)
  await page.route('**/1/oidc', (route) => route.abort())
  await open(page, '/account')
  await page.getByLabel('Email address').fill('mei@example.com')
  await page.getByLabel('Password').fill(crypto.randomUUID())
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('Mei Tanaka', { exact: true }).first()).toBeVisible()
})

test('a linked account without a password gets instructions instead of removal', async ({ page }) => {
  await provider(page)
  await page.route('**/oidc/link', (route) => route.fulfill({ json: { hasPassword: false, links: [{ id: 'main', name: 'Example', linked: true, available: true }] } }))
  await open(page, root + '/start?return=/account')
  await expect(page.getByText(/You need a password/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove sign-in link' })).toHaveCount(0)
})

test('administrators choose who gets an account and turn passwords off', async ({ page }) => {
  await provider(page)
  const settings = { passwords: true, accountDomains: [{ domain: 'example.com', provider: 'main' }], providers: [{ id: 'main', name: 'Example', groupsClaim: 'groups', signOut: false }], viaProvider: false, groupsProvider: 'main', groupsSource: 'signIn', groups: [], administratorGroups: [] }
  const sent: unknown[] = []
  await asAdministrator(page)
  await page.route('**/rest/gidora/1/sign-in-settings', async (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: settings })
    const body = route.request().postDataJSON()
    if (body.accountDomains.some((d: { domain: string }) => d.domain === 'wrong')) return route.fulfill({ status: 400, json: { errorMessages: [], errors: {} } })
    sent.push(body)
    Object.assign(settings, body)
    return route.fulfill({ status: 204 })
  })
  await open(page, '/people/sign-in')
  let dialog = await signInDialog(page)
  const passwords = page.getByRole('checkbox', { name: 'Allow signing in with a password' })
  await expect(passwords).toBeDisabled()
  await expect(passwords).toHaveAccessibleDescription(/first sign in through your provider/)
  settings.viaProvider = true
  await page.reload()
  await expect(page.locator('main dl').first()).toContainText('example.com')
  dialog = await signInDialog(page)
  const domains = page.getByLabel('Email domains whose people get an account')
  await expect(domains).toHaveValue('example.com')
  await domains.fill('wrong')
  // The mistake is on the other tab.
  await dialog.getByRole('tab', { name: 'Groups' }).click()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(domains).toBeFocused()
  await domains.fill('example.com\nexample.org, example.net')
  await passwords.uncheck()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('button', { name: 'Edit settings' })).toBeFocused()
  await expect(page.locator('main dl').first()).toContainText(/example\.net.*Turned off/)
  await expect(page.getByText('Settings saved.')).toBeVisible()
  expect(sent).toEqual([{ passwords: false, accountDomains: ['example.com', 'example.org', 'example.net'].map((domain) => ({ domain, provider: 'main' })), groupsProvider: 'main', groupsSource: 'signIn', groups: [], administratorGroups: [] }])
})

test('the sign-in page has no password form when passwords are off', async ({ page }) => {
  await provider(page)
  let reply: object = { providers: [{ id: 'main', name: 'Example' }], passwords: false }
  await page.route('**/1/oidc', (route) => route.fulfill({ json: reply }))
  await open(page, '/sign-in?error=oidc-refused')
  await expect(page.getByRole('link', { name: 'Sign in with Example' })).toBeVisible()
  await expect(page.getByRole('alert').filter({ hasText: 'ask an administrator' })).toBeVisible()
  await expect(page.getByLabel('Password')).toHaveCount(0)
  await page.getByRole('link', { name: 'Sign in with Example' }).click()
  await page.goto('/account')
  await expect(page.getByText('Linked', { exact: true })).toBeVisible()
  await expect(page.getByText('Change password')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Remove sign-in link' })).toHaveCount(0)
  reply = { providers: [], passwords: false }
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page.getByText('Nobody can sign in at the moment.')).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`sign-in settings fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    await provider(page)
    await asAdministrator(page)
    await page.route('**/rest/gidora/1/sign-in-settings', (route) => route.fulfill({ json: { passwords: true, accountDomains: [{ domain: 'example.com', provider: 'main' }], providers: [{ id: 'main', name: 'Example', groupsClaim: 'groups', signOut: false }], viaProvider: false, groupsProvider: 'main', groupsSource: 'signIn', groups: [], administratorGroups: [] } }))
    await open(page, '/people/sign-in', locale, theme)
    await expect(page.locator('main dl').first()).toBeVisible()
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await fits()
    const dialog = await signInDialog(page)
    await expect(dialog.getByRole('checkbox')).toBeVisible()
    await fits()
  })
}
