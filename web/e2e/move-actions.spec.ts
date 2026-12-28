import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { checkPage, choose, newIssue, open, searchOptions } from './helpers'

const messages = { en, de, he }
const update = (field: string, mode: string, value: string) => ({ ruleKey: 'system:update-field', parameters: { field, mode, value } })
const mover = { ruleKey: 'system:change-assignee', parameters: { type: 'to-current-user' } }

/** Adds a workflow in which these actions follow Ship, the move to Done. */
async function workflow(request: APIRequestContext, actions: object[] = []) {
  const reply = await request.post('/rest/api/3/workflows/create', { data: { workflows: [{
    name: crypto.randomUUID(), statuses: ['1', '2', '3'].map((statusReference) => ({ statusReference })),
    transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
      { id: '42', name: 'Begin', type: 'GLOBAL', toStatusReference: '2' },
      { id: '43', name: 'Ship', type: 'GLOBAL', toStatusReference: '3', actions },
    ],
  }] } })
  expect(reply.status(), await reply.text()).toBe(200)
  return (await reply.json()).workflows[0].id as string
}
const use = async (request: APIRequestContext, issue: string, workflowId: string) =>
  expect((await request.put(`/rest/gidora/1/project/${issue.split('-')[0]}/workflow`, { data: { workflowId } })).status()).toBe(204)
async function newField(request: APIRequestContext, kind: string, choices: string[] = []) {
  const name = 'Extra ' + crypto.randomUUID().slice(0, 8)
  const { id } = await (await request.post('/rest/api/3/field', { data: { name, type: 'com.atlassian.jira.plugin.system.customfieldtypes:' + kind } })).json()
  const path = `/rest/api/3/field/${id}/context/${id.slice('customfield_'.length)}/option`
  const options = choices.length ? (await (await request.post(path, { data: { options: choices.map((value) => ({ value })) } })).json()).options : []
  return { id: id as string, name, options: options as { id: string }[] }
}
const done = (page: Page) => page.locator('main ol > li').filter({ has: page.getByRole('heading', { name: 'Done', exact: true }) })
const editShip = (page: Page) => done(page).getByRole('button', { name: 'Edit move' })
const stored = async (request: APIRequestContext, id: string) =>
  (await (await request.post('/rest/api/3/workflows', { data: { workflowIds: [id] } })).json()).workflows[0].transitions.find((m: { id: string }) => m.id === '43').actions

test('build actions with the keyboard and see their result on the issue', async ({ page }) => {
  const choice = await newField(page.request, 'multiselect', ['Red', 'Blue'])
  const issue = await newIssue(page.request)
  const id = await workflow(page.request)
  await use(page.request, issue, id)
  const me = await (await page.request.get('/rest/api/3/myself')).json()
  await open(page, '/workflows/' + id)
  const dialog = page.getByRole('dialog')
  await editShip(page).press('Enter')
  const section = dialog.getByRole('group', { name: 'Afterwards' })
  const kind = section.getByLabel('New action')
  const add = section.getByRole('button', { name: 'Add action' })
  const field = section.getByLabel('Field', { exact: true })
  const value = section.getByLabel('Value', { exact: true })

  await add.press('Enter')
  await expect(kind).toBeFocused()
  await expect(kind).toHaveAccessibleDescription(/Choose what happens/)
  await kind.selectOption({ label: 'Assign to whoever makes the move' })
  // What hasn't been added yet doesn't get lost.
  await dialog.getByRole('button', { name: 'Apply', exact: true }).press('Enter')
  await expect(kind).toBeFocused()
  await expect(kind).toHaveAccessibleDescription(/Add this action first/)
  await add.press('Enter')
  await expect(section.getByRole('listitem')).toHaveCount(1)
  await expect(add).toBeFocused()

  await kind.selectOption({ label: 'Add to a field' })
  await add.press('Enter')
  await expect(field).toBeFocused()
  await field.click()
  await expect(searchOptions(field).filter({ hasText: 'Labels' }).first()).toBeVisible()
  await expect(searchOptions(field).filter({ hasText: 'Priority' })).toHaveCount(0)
  await choose(field, 'Labels')
  await add.press('Enter')
  await expect(value).toBeFocused()
  await expect(value).toHaveAccessibleDescription(/Enter a value/)
  await value.fill('shipped')
  await add.press('Enter')
  await kind.selectOption({ label: 'Set a field' })
  await choose(field, 'Priority', { value: 'priority' })
  await value.selectOption({ label: 'Highest' })
  await add.press('Enter')
  await kind.selectOption({ label: 'Set a field' })
  await choose(field, choice.name, { value: choice.id })
  await choose(value, 'Blue', { name: /Blue/ })
  await add.press('Enter')
  const items = section.getByRole('listitem')
  await expect(items).toHaveCount(4)

  // Order, change and remove.
  await section.getByRole('button', { name: /^Move up: .*Blue/ }).press('Enter')
  await expect(section.getByRole('button', { name: /^Move up: .*Blue/ })).toBeFocused()
  await expect(items.nth(2)).toContainText('Blue')
  await section.getByRole('button', { name: /^Change action: Labels/ }).press('Enter')
  await expect(section.getByLabel('Change this action')).toBeFocused()
  await expect(value).toHaveValue('shipped')
  await value.fill('released')
  await section.getByRole('button', { name: 'Update action' }).press('Enter')
  await expect(items.nth(1)).toContainText('released')
  await dialog.getByRole('button', { name: 'Apply', exact: true }).press('Enter')
  await expect(dialog).toBeHidden()
  await expect(done(page)).toContainText('Assign to whoever makes the move')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  expect((await stored(page.request, id)).map((a: { parameters: object }) => a.parameters)).toEqual([
    mover.parameters, update('labels', 'append', 'released').parameters,
    update(choice.id, 'replace', choice.options[1]!.id).parameters, update('priority', 'replace', '1').parameters,
  ])

  await page.goto('/browse/' + issue)
  await page.getByRole('button', { name: /Edit: Status/ }).click()
  await page.getByLabel('Status', { exact: true }).selectOption({ label: 'Ship' })
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('button', { name: /Edit: Labels/ })).toContainText('released')
  await expect(page.getByRole('button', { name: /Edit: Assignee/ })).toContainText(me.displayName)
  await expect(page.getByRole('button', { name: /Edit: Priority/ })).toContainText('Highest')
})

test('the board shows what the actions changed', async ({ page }) => {
  const issue = await newIssue(page.request)
  await use(page.request, issue, await workflow(page.request, [update('priority', 'replace', '1'), mover]))
  await open(page, `/board?project=${issue.split('-')[0]}`)
  const card = page.locator('main li').filter({ has: page.getByRole('link', { name: new RegExp(issue) }) })
  await expect(card).not.toContainText('Highest')
  await page.getByRole('button', { name: new RegExp(issue) }).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('combobox').first().selectOption({ label: 'Done' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: `Moved ${issue} to Done` })).toBeVisible()
  await expect(card).toContainText('Highest')
})

test('a choice and a field that an action names can’t be deleted', async ({ page }) => {
  const choice = await newField(page.request, 'select', ['Red'])
  await workflow(page.request, [update(choice.id, 'replace', choice.options[0]!.id)])
  await open(page, '/fields/' + choice.id)
  const dialog = page.getByRole('dialog')
  await page.getByRole('listitem').getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'First remove it there' })).toContainText(/[0-9a-f]{8}-/)

  expect((await page.request.post(`/rest/api/3/field/${choice.id}/trash`)).status()).toBe(200)
  await page.goto('/fields')
  await page.getByRole('listitem').filter({ hasText: choice.id }).getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('textbox').fill(choice.name)
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'First remove it there' })).toContainText(/[0-9a-f]{8}-/)
})

test('a person who was chosen for a new issue can be exchanged', async ({ page }) => {
  const id = await workflow(page.request)
  const me = await (await page.request.get('/rest/api/3/myself')).json()
  await open(page, '/workflows/' + id)
  await page.locator('main ol > li').filter({ has: page.getByRole('heading', { name: 'To Do', exact: true }) }).getByRole('button', { name: 'Edit move' }).click()
  const section = page.getByRole('dialog').getByRole('group', { name: 'Afterwards' })
  await expect(section).toContainText('every new issue')
  await section.getByLabel('New action').selectOption({ label: 'Assign to a person' })
  await section.getByRole('button', { name: 'Add action' }).click()
  const person = section.getByLabel('Person', { exact: true })
  await expect(person).toBeFocused()
  await choose(person, process.env.E2E_EMAIL!, { value: me.accountId })
  await expect(section.getByRole('button', { name: new RegExp('^Remove .*' + me.displayName) })).toBeVisible()
  await section.getByRole('button', { name: 'Add action' }).click()
  await expect(section.getByRole('listitem')).toContainText(me.displayName)
  await section.getByRole('button', { name: /^Change action/ }).click()
  await expect(section.getByRole('button', { name: new RegExp('^Remove .*' + me.displayName) })).toBeVisible()
  await section.getByRole('button', { name: 'Leave it as it was' }).click()
  await section.getByRole('button', { name: /^Remove action/ }).click()
  await expect(section.getByRole('listitem')).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`actions fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const text = messages[locale]
    const id = await workflow(page.request, [mover, update('labels', 'append', 'x'.repeat(60)), update('duedate', 'replace', '2027-01-31'), update('description', 'append', 'One line and another. '.repeat(20))])
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await open(page, '/workflows/' + id, locale, theme)
    await check()
    await page.getByRole('button', { name: text['workflow.editMove'], exact: true }).last().click()
    const dialog = page.getByRole('dialog')
    const section = dialog.getByRole('group', { name: text['actions.title'] })
    const fitting = async () => {
      expect(await dialog.evaluate((el) => [el, ...el.querySelectorAll('div')].every((x) => x.scrollWidth <= x.clientWidth))).toBe(true)
      await check()
    }
    await section.getByLabel(text['actions.new']).selectOption('append')
    await choose(section.getByLabel(text['actions.field'], { exact: true }), text['issue.description'], { value: 'description' })
    await section.getByRole('button', { name: text['actions.add'], exact: true }).click()
    await expect(section.getByLabel(text['actions.value'], { exact: true })).toBeFocused()
    await fitting()
    await section.getByLabel(text['actions.new']).selectOption('person')
    await expect(section.getByLabel(text['members.person'], { exact: true })).toBeVisible()
    await fitting()
  })
}
