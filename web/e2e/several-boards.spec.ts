import { expect, test, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { checkPage, choose, newIssue, open } from './helpers'

const main = (page: Page) => page.locator('main')
const card = (page: Page, key: string) => main(page).getByRole('link', { name: new RegExp(key + '\\b') })

/** A project with a bug and a task in To Do. */
async function project(page: Page) {
  const bug = await newIssue(page.request)
  const key = bug.split('-')[0]!
  const fields = { project: { key }, issuetype: { name: 'Task' }, summary: 'Paint the wall' }
  expect((await page.request.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  return { key, bug, task: `${key}-2` }
}
async function addBoard(page: Page, key: string, name: string, jql: string) {
  const reply = await page.request.post(`/rest/gidora/1/project/${key}/boards`, { data: { name, jql } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as number
}

test('add a board with a filter, change it and delete it', async ({ page }) => {
  const { key, bug, task } = await project(page)
  await open(page, `/board?project=${key}`)
  await expect(card(page, task)).toBeVisible()
  await expect(page.getByLabel('Board', { exact: true })).toHaveCount(0)
  await main(page).getByRole('link', { name: 'Boards', exact: true }).click()
  await expect(page.getByText('A project needs at least one board')).toBeVisible()
  await expect(page.getByRole('button', { name: /^Delete board/ })).toHaveCount(0)

  await page.getByRole('button', { name: 'Create board' }).click()
  const dialog = page.getByRole('dialog')
  const query = dialog.getByLabel('JQL query')
  await dialog.getByLabel('Name *').fill('Bugs')
  await query.fill('type = Bug ORDER BY created')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(query).toHaveAttribute('aria-invalid', 'true')
  await query.fill('type = Bug')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByText(/Created the board .*Bugs/)).toBeVisible()

  await main(page).getByRole('link', { name: 'Bugs', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/board\\?project=${key}&board=\\d+$`))
  await expect(page.getByText('only the issues that match its filter')).toBeVisible()
  await expect(card(page, bug)).toBeVisible()
  await expect(card(page, task)).toHaveCount(0)

  // The choice stays, and the first board has the short address.
  const address = page.url()
  await page.goto('/board')
  await expect(page).toHaveURL(address)
  await choose(page.getByLabel('Board', { exact: true }), 'Demo shop')
  await expect(page).toHaveURL(`/board?project=${key}`)
  await expect(card(page, task)).toBeVisible()

  await main(page).getByRole('link', { name: 'Boards', exact: true }).click()
  await page.getByRole('button', { name: /^Edit board.*Bugs/ }).click()
  await dialog.getByLabel('Name *').fill('Broken things')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(main(page).getByRole('link', { name: 'Broken things', exact: true })).toBeVisible()
  await page.getByRole('button', { name: /^Delete board.*Broken things/ }).click()
  await dialog.getByRole('button', { name: 'Delete board' }).click()
  await expect(page.getByText(/Deleted the board .*Broken things/)).toBeVisible()
  await expect(main(page).getByRole('listitem')).toHaveCount(1)

  await page.goto(address)
  await expect(page.getByText('Board not found')).toBeVisible()
  await page.getByRole('button', { name: 'Open the first board of the project' }).click()
  await expect(card(page, bug)).toBeVisible()
})

test('a card that no longer matches leaves the board', async ({ page }) => {
  const { key, bug, task } = await project(page)
  const id = await addBoard(page, key, 'To do', 'status = "To Do"')
  await open(page, `/board?project=${key}&board=${id}`)
  await page.getByRole('button', { name: `Move ${bug}`, exact: true }).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Status').selectOption({ label: 'In Progress' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(main(page).getByRole('status')).toContainText(`Moved ${bug} to In Progress. It no longer matches`)
  await expect(card(page, bug)).toHaveCount(0)
  await expect(page.locator('body')).not.toBeFocused()
  await page.goto(`/board?project=${key}`)
  await expect(main(page).locator('li')).toHaveCount(2)
  expect((await (await page.request.get(`/rest/api/3/issue/${bug}`)).json()).fields.status.name).toBe('In Progress')
  expect((await (await page.request.get(`/rest/api/3/issue/${task}`)).json()).fields.status.name).toBe('To Do')
})

test('each board has columns of its own', async ({ page }) => {
  const { key } = await project(page)
  const id = await addBoard(page, key, 'Team', '')
  await open(page, `/projects/${key}/columns?board=${id}`)
  await expect(main(page).getByText('Team', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Edit columns' }).click()
  await page.getByRole('spinbutton', { name: 'Maximum for column 1' }).fill('1')
  await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('Columns saved.')).toBeVisible()
  await main(page).getByRole('link', { name: 'Board', exact: true }).click()
  await expect(page).toHaveURL(`/board?project=${key}&board=${id}`)
  await expect(page.locator('section[data-column="1"] h2').first()).toContainText('Above maximum')
  await choose(page.getByLabel('Board', { exact: true }), 'Demo shop')
  await expect(page).toHaveURL(`/board?project=${key}`)
  await expect(page.locator('section[data-column="1"] h2').first()).toBeVisible()
  await expect(page.getByText('Above maximum')).toHaveCount(0)
})

test('a filter that doesn’t work says so without naming what is hidden', async ({ page }) => {
  const { key, bug } = await project(page)
  const id = await addBoard(page, key, 'Broken', 'type = Bug')
  const answer = await (await page.request.get(`/rest/gidora/1/project/${key}/board-columns?boardId=${id}`)).json()
  await page.route('**/board-columns?boardId=*', (route) => route.fulfill({ json: { ...answer, counts: {}, filter: 'unknown' } }))
  await open(page, `/board?project=${key}&board=${id}`)
  await expect(page.getByText('The filter of this board doesn’t work')).toBeVisible()
  await expect(card(page, bug)).toHaveCount(0)
  await expect(page.getByText('type = Bug')).toHaveCount(0)
})

for (const [locale, theme, text] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test('boards fit and are accessible in ' + locale, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const { key } = await project(page)
    const id = await addBoard(page, key, 'Reparaturwerkstattterminvereinbarungen'.repeat(3), 'summary ~ "Donaudampfschifffahrtsgesellschaft" OR type = Bug')
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await open(page, `/board?project=${key}&board=${id}`, locale, theme)
    await expect(page.getByText(text['board.filtered'])).toBeVisible()
    await fits()
    await page.goto(`/projects/${key}/columns?board=${id}`)
    await expect(page.locator('main ol > li').first()).toBeVisible()
    await fits()
    await page.goto(`/projects/${key}/boards`)
    await expect(main(page).getByRole('listitem')).toHaveCount(2)
    await fits()
    await main(page).getByRole('button', { name: new RegExp('^' + text['boards.edit']) }).last().click()
    await expect(page.getByRole('dialog').getByRole('textbox').first()).toBeVisible()
    await fits()
    await page.keyboard.press('Escape')
    await main(page).getByRole('button', { name: new RegExp('^' + text['boards.delete']) }).last().click()
    await expect(page.getByRole('dialog').getByText(text['boards.deleteText'])).toBeVisible()
    await fits()
  })
}
