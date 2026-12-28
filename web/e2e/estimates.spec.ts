import { expect, test, type Page } from '@playwright/test'
import { checkPage, choose, newIssue, open } from './helpers'

const type = 'com.atlassian.jira.plugin.system.customfieldtypes:float'
const fields: string[] = []
test.afterEach(async ({ request }) => {
  for (const id of fields.splice(0)) await request.post(`/rest/api/3/field/${id}/trash`)
})

const main = (page: Page) => page.locator('main')
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true })
const dialog = (page: Page) => page.getByRole('dialog')
const said = (page: Page, text: string) => expect(main(page).getByRole('status').filter({ hasText: text })).toHaveCount(1)

async function newField(page: Page, name: string) {
  const reply = await page.request.post('/rest/api/3/field', { data: { name, type } })
  expect(reply.status()).toBe(201)
  const { id } = await reply.json()
  fields.push(id)
  return id as string
}

/** A project with an issue for each estimate, where null stands for none. */
async function project(page: Page, estimates: (string | null)[], name = 'Points') {
  const key = (await newIssue(page.request)).split('-')[0]!
  for (let n = 1; n < estimates.length; n++) {
    const data = { fields: { project: { key }, issuetype: { name: 'Task' }, summary: 'Another issue' } }
    expect((await page.request.post('/rest/api/3/issue', { data })).status()).toBe(201)
  }
  const field = await newField(page, `${name} ${key}`)
  expect((await page.request.put(`/rest/gidora/1/project/${key}/estimation`, { data: { fieldId: field } })).status()).toBe(204)
  const boards = await page.request.get(`/rest/agile/1.0/board?projectKeyOrId=${key}`)
  const board = (await boards.json()).values[0].id as number
  for (const [n, value] of estimates.entries()) {
    if (value !== null) expect((await page.request.put(`/rest/agile/1.0/issue/${key}-${n + 1}/estimation?boardId=${board}`, { data: { value } })).status()).toBe(200)
  }
  return { key, board, field }
}

async function sprint(page: Page, board: number, name: string, issues: string[]) {
  const made = await page.request.post('/rest/agile/1.0/sprint', { data: { name, originBoardId: board } })
  expect(made.status()).toBe(201)
  const { id } = await made.json()
  expect((await page.request.post(`/rest/agile/1.0/sprint/${id}/issue`, { data: { issues } })).status()).toBe(204)
  return id as number
}

test('an administrator creates a field with one button and chooses it', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  // Other tests may have number fields at the same time.
  await page.route('**/estimation', (route) => route.fulfill({ json: { fieldId: null, fields: [] } }), { times: 1 })
  await open(page, `/board?project=${key}`)
  await main(page).getByRole('link', { name: 'Estimates', exact: true }).click()
  await expect(main(page)).toContainText('There is no number field yet.')
  const created = page.waitForResponse((r) => r.url().endsWith('/rest/api/3/field') && r.request().method() === 'POST')
  await button(page, 'Create a field for estimates').press('Enter')
  const { id } = await (await created).json()
  fields.push(id)
  const settings = page.getByRole('dialog', { name: 'Estimates' })
  await expect(settings).toContainText('Created the field “Estimate”. Save to use it in this project.')
  const choice = settings.getByRole('combobox', { name: 'Field with the estimate' })
  await expect(choice).toBeFocused()
  await expect(choice).toHaveAttribute('data-value', id)
  await settings.getByRole('button', { name: 'Save' }).press('Enter')
  await expect(settings).toBeHidden()
  await said(page, 'Estimates setting saved.')
  await expect(button(page, 'Edit settings')).toBeFocused()
  await page.reload()
  await expect(main(page).locator('dl')).toContainText('Estimate')

  await main(page).getByRole('link', { name: 'Board', exact: true }).click()
  const column = page.locator('section[data-column="1"]')
  await expect(column).toContainText('Estimate 0 · 1 without an estimate')
  await main(page).getByRole('link', { name: 'Estimates', exact: true }).click()
  await button(page, 'Edit settings').click()
  await expect(choice).toHaveAttribute('data-value', id)
  await choose(choice, 'No estimates')
  await settings.getByRole('button', { name: 'Save' }).click()
  await said(page, 'Estimates setting saved.')
  await expect(main(page).locator('dl')).toContainText('No estimates')
  await main(page).getByRole('link', { name: 'Board', exact: true }).click()
  await expect(column.getByRole('listitem')).toHaveCount(1)
  await expect(column).not.toContainText('Estimate')
})

test('people who don’t administer the project can’t change the setting', async ({ page }) => {
  const { key } = await project(page, ['1'])
  await page.route('**/rest/api/3/mypermissions?*', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    for (const name of ['ADMINISTER_PROJECTS', 'EDIT_ISSUES']) json.permissions[name].havePermission = false
    await route.fulfill({ response, json })
  })
  await open(page, `/backlog?project=${key}`)
  await expect(main(page)).toContainText('The backlog is empty')
  await expect(main(page).getByRole('link', { name: 'Estimates', exact: true })).toHaveCount(0)
  await page.goto(`/projects/${key}/estimates`)
  await expect(main(page)).toContainText('Only administrators of this project can change its estimates setting.')
  await expect(button(page, 'Edit settings')).toHaveCount(0)
  await page.unrouteAll({ behavior: 'wait' })
  await page.goto('/projects/NONE/estimates')
  await expect(main(page)).toContainText('Project not found')
})

test('the sums of the columns follow a card', async ({ page, isMobile }) => {
  const { key } = await project(page, ['0.1', '0.2', null])
  await open(page, `/board?project=${key}`)
  const toDo = page.locator('section[data-column="1"] h2'), doing = page.locator('section[data-column="2"] h2')
  await expect(toDo).toContainText('Estimate 0.3 · 1 without an estimate')
  await expect(page.locator('[data-card]').filter({ hasText: `${key}-1` })).toContainText('Estimate 0.1')
  await button(page, `Move ${key}-1`).press('Enter')
  await dialog(page).getByLabel('Status').selectOption({ label: 'In Progress' })
  await dialog(page).getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await said(page, `Moved ${key}-1 to In Progress`)
  await expect(doing).toContainText('Estimate 0.1')
  if (isMobile) await page.locator('button[data-column="1"]').click()
  await expect(toDo).toContainText('Estimate 0.2 · 1 without an estimate')
})

test('old sums disappear when they can’t be read again', async ({ page }) => {
  const { key } = await project(page, ['1', '2'])
  await open(page, `/board?project=${key}`)
  const heading = page.locator('section[data-column="1"] h2')
  await expect(heading).toContainText('Estimate 3')
  await page.route('**/board-columns', (route) => route.abort())
  await button(page, `Move ${key}-1`).press('Enter')
  await dialog(page).getByLabel('Status').selectOption({ label: 'In Progress' })
  await dialog(page).getByRole('button', { name: 'Move', exact: true }).click()
  await said(page, `Moved ${key}-1 to In Progress`)
  await expect(heading).not.toContainText('Estimate')
})

test('estimate on the backlog by keyboard, and plan by the sums', async ({ page }) => {
  const { key, board } = await project(page, ['5', null, '-1.5'])
  const id = await sprint(page, board, 'Week 1', [`${key}-1`])
  await open(page, `/backlog?project=${key}`)
  const week = page.locator(`section[data-column="sprint-${id}"]`), rest = page.locator('section[data-column="sprint-0"]')
  await expect(week).toContainText('Estimate 5')
  await expect(rest.getByRole('heading', { level: 2 })).toContainText('Estimate -1.5 · 1 without an estimate')

  const edit = button(page, `Estimate · ${key}-2`)
  const field = dialog(page).getByRole('textbox', { name: `Points ${key}` })
  await edit.press('Enter')
  await expect(field).toBeFocused()
  await field.fill('many')
  await field.press('Enter')
  await expect(field).toHaveAttribute('aria-invalid', 'true')
  await expect(field).toBeFocused()
  await field.press('Escape')
  await expect(dialog(page)).toContainText('Discard')
  await dialog(page).getByRole('button', { name: 'Keep editing' }).press('Enter')
  await field.fill('2.25')
  await field.press('Enter')
  await expect(dialog(page)).toBeHidden()
  await said(page, `Saved the estimate for ${key}-2.`)
  await expect(edit).toBeFocused()
  await expect(rest.getByRole('heading', { level: 2 })).toContainText('Estimate 0.75')
  await expect(rest.locator('[data-card]').filter({ hasText: `${key}-2` })).toContainText('Estimate 2.25')

  await button(page, `Move ${key}-2`).press('Enter')
  await dialog(page).getByLabel('Sprint or backlog').selectOption({ label: 'Week 1' })
  await dialog(page).getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await said(page, `Moved ${key}-2 to Week 1`)
  await expect(week).toContainText('Estimate 7.25')
  await expect(rest.getByRole('heading', { level: 2 })).toContainText('Estimate -1.5')

  await edit.press('Enter')
  await expect(field).toHaveValue('2.25')
  await field.fill('')
  await field.press('Enter')
  await expect(dialog(page)).toBeHidden()
  await expect(week).toContainText('Estimate 5 · 1 without an estimate')
})

test('a refused estimate stays in the dialog', async ({ page }) => {
  const { key, board } = await project(page, ['5'])
  await sprint(page, board, 'Week 1', [`${key}-1`])
  await open(page, `/backlog?project=${key}`)
  await page.route('**/estimation?*', (route) => route.fulfill({ status: 400, json: { errorMessages: [], errors: {} } }), { times: 1 })
  await button(page, `Estimate · ${key}-1`).click()
  const field = dialog(page).getByRole('textbox', { name: `Points ${key}` })
  await field.fill('8')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(field).toBeFocused()
  await expect(field).toHaveAccessibleDescription(/could not be saved/)
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(main(page)).toContainText('Estimate 8')
})

test('a late answer leaves the dialog of another issue open', async ({ page }) => {
  const { key, board } = await project(page, ['5', '3'])
  await sprint(page, board, 'Week 1', [`${key}-1`, `${key}-2`])
  await open(page, `/backlog?project=${key}`)
  let answer = () => {}
  const held = new Promise<void>((resolve) => { answer = resolve })
  await page.route('**/estimation?*', async (route) => { await held; await route.continue() }, { times: 1 })
  await button(page, `Estimate · ${key}-1`).click()
  const field = dialog(page).getByRole('textbox', { name: `Points ${key}` })
  await field.fill('8')
  await field.press('Enter')
  await dialog(page).getByRole('button', { name: 'Cancel', exact: true }).click()
  await dialog(page).getByRole('button', { name: 'Discard', exact: true }).click()
  await expect(dialog(page)).toBeHidden()
  await button(page, `Estimate · ${key}-2`).click()
  await expect(field).toHaveValue('3')
  answer()
  await expect(page.locator('[data-card]').filter({ hasText: `${key}-1` })).toContainText('Estimate 8')
  await expect(field).toHaveValue('3')
})

const label = { en: 'Estimate', de: 'Schätzung', he: 'הערכה' }
const number = { en: '1,234.5', de: '1.234,5', he: '1,234.5' }
for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`estimates fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { key, board } = await project(page, ['1234.5', '1e300', null], 'אב' + 'x'.repeat(200))
    async function check() {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await open(page, `/projects/${key}/estimates`, locale, theme)
    await main(page).locator('dl').waitFor()
    await check()
    await page.locator('[data-edit-estimates]').click()
    await dialog(page).getByRole('combobox').waitFor()
    await check()
    await open(page, `/board?project=${key}`, locale, theme)
    await expect(page.locator('[data-card]').filter({ hasText: `${key}-1` })).toContainText(number[locale])
    await check()
    await sprint(page, board, 'Week 1', [`${key}-1`])
    await open(page, `/backlog?project=${key}`, locale, theme)
    await expect(page.locator('section').filter({ has: page.getByRole('heading', { name: 'Week 1' }) })).toContainText(number[locale])
    await check()
    await button(page, `${label[locale]} · ${key}-1`).click()
    await expect(dialog(page).getByRole('textbox')).toHaveValue('1234.5')
    await check()
  })
}
