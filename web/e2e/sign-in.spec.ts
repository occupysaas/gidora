import { expect, test, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'
import { password } from './setup'

test.use({ storageState: { cookies: [], origins: [] } })
const email = () => process.env.E2E_EMAIL!

async function signIn(page: Page, secret = password) {
  await page.getByLabel('Email address').fill(email())
  await page.getByLabel('Password').fill(secret)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

test('signing in leads to the page that was asked for', async ({ page }) => {
  await open(page, '/backlog?project=DEMO')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')
  await expect(page.getByRole('navigation')).toHaveCount(0)

  await signIn(page, 'not the password')
  await expect(page.getByRole('alert').getByText('The email address or password is wrong.')).toBeVisible()
  await signIn(page)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Backlog')
  await expect(page).toHaveURL('/backlog?project=DEMO')
})

test('after too many attempts it says how long to wait', async ({ page }) => {
  await open(page, '/sign-in')
  await page.route('**/rest/gidora/1/session', (route) => route.request().method() === 'POST'
    ? route.fulfill({ status: 429, headers: { 'Retry-After': '900' }, json: { errorMessages: [], errors: {} } })
    : route.fallback())
  await signIn(page)
  await expect(page.getByRole('alert').getByText('Too many attempts. Wait 15 minutes, then try again.')).toBeVisible()
  await checkPage(page)
})

test('empty fields say what to do', async ({ page }) => {
  await open(page, '/sign-in')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByLabel('Email address')).toHaveAccessibleDescription('Enter your email address.')
  await expect(page.getByLabel('Password')).toHaveAccessibleDescription('Enter your password.')
})

test('an address outside the app is not followed after signing in', async ({ page }) => {
  await open(page, '/sign-in?to=//example.com/')
  await signIn(page)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home')
  await expect(page).toHaveURL('/')
})

test('signing out, and a session that ends elsewhere, both lead to signing in', async ({ page }) => {
  await open(page, '/account')
  await signIn(page)
  await expect(page.getByText(email())).toBeVisible()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')
  await page.goto('/board')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')

  await signIn(page)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Board')
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home')
  await page.context().clearCookies()
  // A request in the background may notice first, and take the link away.
  await page.getByRole('link', { name: 'Your account' }).click({ timeout: 5000 }).catch(() => {})
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')
})

test('an API token works until it is deleted', async ({ page, playwright, baseURL }) => {
  await open(page, '/account')
  await signIn(page)
  const name = `Script ${Date.now()}`
  await page.getByRole('button', { name: 'Create API token' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Create API token' }).click()
  await expect(dialog.getByLabel('Name')).toHaveAccessibleDescription(/Enter a name/)
  await dialog.getByLabel('Name').fill(name)
  await dialog.getByRole('button', { name: 'Create API token' }).click()
  await expect(dialog.getByLabel('API token')).toBeFocused()
  const token = await dialog.getByLabel('API token').inputValue()
  await dialog.getByRole('button', { name: 'Close' }).last().click()

  const script = await playwright.request.newContext({
    baseURL: baseURL!,
    extraHTTPHeaders: { Authorization: `Basic ${Buffer.from(`${email()}:${token}`).toString('base64')}` },
  })
  expect((await script.get('/rest/api/3/myself')).status()).toBe(200)

  const row = page.getByRole('listitem').filter({ hasText: name })
  await row.getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog).toBeHidden()
  await expect(row).toHaveCount(0)
  expect((await script.get('/rest/api/3/myself')).status()).toBe(401)
  await script.dispose()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the sign-in page in ${locale}, ${theme}: fits the window and passes accessibility checks`, async ({ page }) => {
    await open(page, '/sign-in', locale, theme)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}

/** This server has no mail server, so what it offers and answers is made up. */
async function withLinks(page: Page, status = 204) {
  await page.route('**/rest/gidora/1/oidc', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), forgotten: true } })
  })
  const asked: unknown[] = []
  await page.route('**/rest/gidora/1/password/forgotten', (route) => {
    asked.push(route.request().postDataJSON())
    return route.fulfill(status === 204 ? { status } : { status, json: { errorMessages: [], errors: {} } })
  })
  return asked
}

test('someone who forgot their password asks for a link', async ({ page }) => {
  const asked = await withLinks(page)
  await open(page, '/sign-in')
  await checkPage(page)
  await page.getByRole('link', { name: 'Forgot your password?' }).press('Enter')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Forgot your password?')
  await checkPage(page)
  await page.getByRole('button', { name: 'Send link' }).click()
  await expect(page.getByLabel('Email address')).toBeFocused()
  await expect(page.getByLabel('Email address')).toHaveAccessibleDescription('Enter your email address.')
  await page.getByLabel('Email address').fill(' mei@example.com ')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('main').getByRole('status')).toContainText('If mei@example.com belongs to an account, an email is on its way.')
  expect(asked).toEqual([{ email: 'mei@example.com', language: 'en' }])
  await checkPage(page)
  await page.getByRole('link', { name: 'Back to signing in' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')
})

for (const [status, message] of [[429, 'Too many attempts. Wait 15 minutes, then try again.'], [409, 'This server can’t send links for passwords. Ask an administrator for one.'], [500, 'Something went wrong. Check your connection, then try again.']] as const) {
  test(`asking for a link says what is wrong after ${status}`, async ({ page }) => {
    await withLinks(page, status)
    await open(page, '/forgotten-password')
    await page.getByLabel('Email address').fill('mei@example.com')
    await page.getByRole('button', { name: 'Send link' }).click()
    await expect(page.getByRole('alert').filter({ hasText: message })).toBeVisible()
    await expect(page.getByRole('main').getByRole('status')).toHaveText('')
  })
}

test('a link that ended leads to a new one, but only if the server can send it', async ({ page }) => {
  await open(page, '/sign-in')
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Forgot your password?' })).toHaveCount(0)
  await open(page, '/password#ENDED')
  const save = async () => {
    await page.getByLabel('New password').fill('a long enough password')
    await page.getByRole('button', { name: 'Save' }).click()
  }
  await save()
  await expect(page.getByRole('main').getByRole('status')).toHaveText('This link is invalid or expired. Ask an administrator for a new one.')
  await withLinks(page)
  await save()
  await expect(page.getByRole('main').getByRole('status')).toHaveText('This link is invalid or expired.')
  await checkPage(page)
})
