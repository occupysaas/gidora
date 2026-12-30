import { expect, test } from '@playwright/test'
import { checkDialog, checkPage, choose, newIssue, open } from './helpers'

test('opens a project board, switches projects and remembers the choice', async ({ page, isMobile }) => {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  const other = await newIssue(page.request)
  const next = other.split('-')[0]!
  await open(page, `/projects/${key}`)
  await page.locator('main').getByRole('link', { name: 'Board' }).click()
  await expect(page).toHaveURL(`/board?project=${key}`)
  const card = page.getByRole('link', { name: new RegExp(issue) })
  for (const text of ['It breaks', 'Bug', 'Medium', 'Nobody']) await expect(card).toContainText(text)
  if (isMobile) {
    await page.getByRole('button', { name: 'Done (0)' }).click()
    await expect(card).toBeHidden()
    await expect(page.getByText('No issues in this column').filter({ visible: true })).toBeVisible()
    await page.getByRole('button', { name: 'To Do (1)' }).click()
    await expect(card).toBeVisible()
  } else {
    await expect(page.getByRole('heading', { level: 2 })).toHaveCount(3)
  }
  await choose(page.getByLabel('Project'), next, { value: next })
  await expect(page).toHaveURL(`/board?project=${next}`)
  await expect(page.getByText(other)).toBeVisible()
  await expect(card).toHaveCount(0)
  await page.goto('/board')
  await expect(page).toHaveURL(`/board?project=${next}`)
  await page.getByText(other).click()
  await expect(page).toHaveURL(`/board?project=${next}&issue=${other}`)
})

test('a former key opens the renamed project, including an empty board', async ({ page }) => {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  const renamed = 'R' + key.slice(1)
  expect((await page.request.delete(`/rest/api/3/issue/${issue}`)).status()).toBe(204)
  expect((await page.request.put(`/rest/api/3/project/${key}`, { data: { key: renamed } })).status()).toBe(200)
  await open(page, `/board?project=${key}`)
  await expect(page).toHaveURL(`/board?project=${renamed}`)
  await expect(page.getByText(/add the first card/)).toBeVisible()
  await expect(page.getByLabel('Project')).toHaveValue(`Demo shop (${renamed})`)
})

test('creating from the header adds a card when coming back', async ({ page }) => {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  await open(page, `/board?project=${key}`)
  await expect(page.getByText(issue)).toBeVisible()
  await page.getByRole('button', { name: 'Create issue' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Project')).toHaveValue(`Demo shop (${key})`)
  await dialog.getByLabel('Type').selectOption({ label: 'Task' })
  await dialog.getByLabel('Summary').fill('Check delivery')
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page).toHaveURL(`/browse/${key}-2`)
  await page.goBack()
  await expect(page.getByRole('link', { name: /Check delivery/ })).toBeVisible()
})

test('a missing project and a failed request have different messages', async ({ page }) => {
  const issue = await newIssue(page.request)
  await open(page, '/board?project=NOTHERE')
  await expect(page.getByText('Project not found')).toBeVisible()
  const path = '**/rest/software/1.0/board/*/issue*'
  await page.route(path, (route) => route.abort())
  await choose(page.getByLabel('Project'), `Demo shop (${issue.split('-')[0]})`)
  await expect(page.getByText('Something went wrong')).toBeVisible()
  await page.unroute(path)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText(issue)).toBeVisible()
})

test('an issue can be created while the page still loads', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  let arrive = () => {}
  const held = new Promise<void>((resolve) => { arrive = resolve })
  await page.route('**/assets/BoardPage-*.js', async (route) => {
    await held
    await route.continue()
  })
  await page.goto(`/board?project=${key}`, { waitUntil: 'commit' })
  await page.getByRole('button', { name: 'Create issue' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  arrive()
  await expect(page.locator('main li')).toHaveCount(1)
  await expect(dialog).toBeVisible()
})

test('follows page tokens up to the last card', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  let requests = 0
  await page.route('**/rest/software/1.0/board/*/issue*', (route) => {
    const token = new URL(route.request().url()).searchParams.get('nextPageToken')
    expect(token).toBe(requests ? `page-${requests}` : null)
    const issues = Array.from({ length: 100 }, (_, i) => {
      const id = String(requests * 100 + i + 1)
      return { id, key: `${key}-${id}`, fields: { summary: 'Card', status: { id: '1' } } }
    })
    requests++
    return route.fulfill({ json: requests < 3 ? { issues, isLast: false, nextPageToken: `page-${requests}` } : { issues, isLast: true } })
  })
  await open(page, `/board?project=${key}`)
  await expect(page.locator('main li')).toHaveCount(300)
  await expect(page.getByText(`${key}-300`, { exact: true })).toBeVisible()
  await expect(page.getByText(/more than 1,000 issues/)).toHaveCount(0)
  expect(requests).toBe(3)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the board in ${locale}, ${theme} fits the window and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const issue = await newIssue(page.request, { summary: 'x'.repeat(255) })
    const key = issue.split('-')[0]!
    await page.request.put(`/rest/api/3/project/${key}`, { data: { name: 'x'.repeat(80) } })
    await open(page, `/board?project=${key}`, locale, theme)
    await expect(page.getByText(issue)).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
    await checkDialog(page, 'move')
  })
}
