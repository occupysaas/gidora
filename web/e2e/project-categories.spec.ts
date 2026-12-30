import { expect, test, type Page } from '@playwright/test'
import { checkPage, doc, newIssue, open, paragraph } from './helpers'

const letters = () => Array.from({ length: 6 }, () => String.fromCharCode(65 + Math.floor(Math.random() * 26))).join('')

test('categories group the projects, and a picture replaces the first letter', async ({ page }) => {
  const word = letters()
  const category = `Shops ${word}`
  await open(page, '/projects')
  await page.getByRole('link', { name: 'Project categories' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Project categories')
  await page.getByRole('button', { name: 'Add category' }).click()
  const form = page.getByRole('dialog', { name: 'Add category' })
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByLabel('Name')).toBeFocused()
  await form.getByLabel('Name').fill(category)
  await form.getByLabel('Description').fill('Everything we sell')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toBeHidden()
  // The focus goes back to the button that opened the dialog.
  await expect(page.getByRole('button', { name: 'Add category' })).toBeFocused()
  await expect(page.locator('main li').filter({ has: page.getByRole('heading', { name: category }) })).toContainText('Everything we sell')
  await checkPage(page)

  // The same name in other letters is taken.
  await page.getByRole('button', { name: 'Add category' }).click()
  await form.getByLabel('Name').fill(category.toUpperCase())
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByLabel('Name')).toHaveAccessibleDescription(/Another category/)
  await form.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Discard' }).click()

  await page.goto('/projects')
  await page.getByRole('button', { name: 'Create project' }).first().click()
  const dialog = page.getByRole('dialog', { name: 'Create project' })
  await dialog.getByLabel('Name').fill(`Shop ${word}`)
  await dialog.getByLabel('Key').fill(word)
  await expect(dialog.getByRole('radio', { name: 'First letter' })).toBeChecked()
  await dialog.getByLabel('Project category').selectOption({ label: category })
  await dialog.getByRole('radio', { name: 'Star' }).check()
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page).toHaveURL(`/projects/${word}`)
  await expect(page.locator('main dl').first()).toContainText(category)

  await page.goto(`/projects?q=${word}`)
  const section = page.locator('main section').filter({ has: page.getByRole('heading', { name: category }) })
  await expect(section.getByRole('link', { name: `Shop ${word}` })).toBeVisible()
  await checkPage(page)

  // Without a category the project goes back to the plain list, with its first letter.
  await page.goto(`/projects/${word}`)
  await page.getByRole('button', { name: 'Edit project' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit project' })
  await expect(edit.getByRole('radio', { name: 'Star' })).toBeChecked()
  await edit.getByLabel('Project category').selectOption({ label: 'No category' })
  await edit.getByRole('radio', { name: 'First letter' }).check()
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  await expect(page.locator('main dl').first()).toContainText('No category')
  const project = await (await page.request.get(`/rest/api/3/project/${word}`)).json()
  expect(project.projectCategory).toBeUndefined()
  expect(project.avatarUrls['48x48']).toMatch(/\/avatar\/1\?/)

  await page.goto('/project-categories')
  const item = page.locator('main li').filter({ has: page.getByRole('heading', { name: category }) })
  await item.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('dialog', { name: 'Delete category?' }).getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByRole('heading', { name: category })).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})

test('the projects of a category that someone else deleted keep a working dialog', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const made = await page.request.post('/rest/api/3/projectCategory', { data: { name: `Gone ${letters()}` } })
  expect(made.status()).toBe(201)
  const { id, name } = await made.json()
  await open(page, `/projects/${key}`)
  await page.getByRole('button', { name: 'Edit project' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit project' })
  await edit.getByLabel('Project category').selectOption({ label: name })
  expect((await page.request.delete(`/rest/api/3/projectCategory/${id}`)).status()).toBe(204)
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit.getByLabel('Project category')).toBeFocused()
  await expect(edit.getByLabel('Project category')).toHaveAccessibleDescription(/was deleted/)
})

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAGAAAABACAIAAABqVuVZAAAAi0lEQVR42u3XIRXAMAxF0eKxgrJZmbEKrZIKmIOhgH/W+04UXJKkbX3WEAACBAgQIEDHAa1xxw4gQIAAAQIECJBDERAgQIAAARKgeqB+WIAAAcoCEiBAgAABcklnLm9AgAClAwkQIECAAAECBCivaz7lAwgQIECAAAECBAjQ/4G8GoAAAQIkQIAKegHuekooqwyJmwAAAABJRU5ErkJggg==', 'base64')

test('an uploaded picture becomes the choice, and a file that is no picture is refused', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  await open(page, `/projects/${key}`)
  await page.getByRole('button', { name: 'Edit project' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit project' })
  let chooser = page.waitForEvent('filechooser')
  await edit.getByRole('button', { name: 'Upload a picture' }).click()
  await (await chooser).setFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('not a picture') })
  await expect(edit.getByText('This file isn’t a PNG, JPEG or GIF picture.')).toBeVisible()
  chooser = page.waitForEvent('filechooser')
  await edit.getByRole('button', { name: 'Upload a picture' }).click()
  // Saving waits for the picture, or it would be left out.
  let letArrive = () => {}
  const arrive = new Promise<void>((resolve) => { letArrive = resolve })
  await page.route('**/avatar2', async (route) => {
    await arrive
    await route.continue()
  })
  await (await chooser).setFiles({ name: 'shop.png', mimeType: 'image/png', buffer: png })
  await expect(edit.getByRole('button', { name: 'Save' })).toBeDisabled()
  letArrive()
  await expect(edit.getByRole('radio', { name: 'Uploaded picture' })).toBeChecked()
  await expect(edit.getByText('This file isn’t a PNG, JPEG or GIF picture.')).toHaveCount(0)
  await checkPage(page)
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  const project = await (await page.request.get(`/rest/api/3/project/${key}`)).json()
  const id = Number(project.avatarUrls['48x48'].match(/\/avatar\/(\d+)\?/)?.[1])
  expect(id).toBeGreaterThanOrEqual(10000)
  const picture = await page.request.get(project.avatarUrls['48x48'])
  expect(picture.status()).toBe(200)
  expect(picture.headers()['content-type']).toBe('image/png')

  // The upload stays a choice the next time.
  await page.getByRole('button', { name: 'Edit project' }).click()
  await expect(edit.getByRole('radio', { name: 'Uploaded picture' })).toBeChecked()
})

for (const kind of [
  { page: '/issue-types', add: '/rest/api/3/issuetype', body: {}, edit: 'Edit issue type', avatarKind: 'issuetype', gone: 204 },
  { page: '/priorities', add: '/rest/api/3/priority', body: { statusColor: '#667085' }, edit: 'Edit priority', avatarKind: 'priority', gone: 303 },
]) {
  test(`a picture uploaded in ${kind.page} becomes the icon`, async ({ page }) => {
    const name = `Pictured ${letters()}`
    const made = await page.request.post(kind.add, { data: { name, ...kind.body } })
    expect(made.status(), await made.text()).toBe(201)
    const { id } = await made.json()
    await open(page, kind.page)
    const item = page.getByRole('main').getByRole('list').first().getByRole('listitem').filter({ hasText: name })
    await item.getByRole('button', { name: kind.edit }).click()
    const dialog = page.getByRole('dialog')
    const chooser = page.waitForEvent('filechooser')
    await dialog.getByRole('button', { name: 'Upload a picture' }).click()
    await (await chooser).setFiles({ name: 'mark.png', mimeType: 'image/png', buffer: png })
    await expect(dialog.getByRole('radio', { name: 'Uploaded picture' })).toBeChecked()
    await checkPage(page)
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(dialog).toBeHidden()
    // The list shows the uploaded picture instead of a drawing, and the server serves it.
    const picture = item.locator('img').first()
    await expect(picture).toHaveAttribute('src', new RegExp(`/universal_avatar/view/type/${kind.avatarKind}/avatar/\\d{5,}\\?size=large$`))
    const shown = await page.request.get((await picture.getAttribute('src'))!)
    expect(shown.status()).toBe(200)
    expect(shown.headers()['content-type']).toBe('image/png')
    // The upload stays a choice the next time.
    await item.getByRole('button', { name: kind.edit }).click()
    await expect(dialog.getByRole('radio', { name: 'Uploaded picture' })).toBeChecked()
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    expect((await page.request.delete(`${kind.add}/${id}`)).status()).toBe(kind.gone)
  })
}

test('a person chooses a drawing as their picture in the account page', async ({ page }) => {
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  const selected = async () => {
    const reply = await page.request.get(`/rest/api/3/universal_avatar/type/user/owner/${encodeURIComponent(accountId)}`)
    expect(reply.status()).toBe(200)
    return ((await reply.json()).system as { id: string; isSelected: boolean }[]).find((a) => a.isSelected)?.id
  }
  await open(page, '/account')
  const drawings = page.getByRole('group', { name: 'Drawing', exact: true })
  await expect(drawings.getByRole('radio')).toHaveCount(13)
  await checkPage(page)

  const saved = page.waitForResponse((r) => r.url().endsWith('/rest/gidora/1/avatar') && r.request().method() === 'PUT')
  await drawings.getByRole('radio', { name: 'Star', exact: true }).check()
  expect((await saved).status()).toBe(204)
  expect(await selected()).toBe('4')
  // The person's links name the person, and now show the star.
  const picture = await page.request.get(`/rest/api/3/universal_avatar/view/type/user/owner/${encodeURIComponent(accountId)}?size=large`)
  expect(picture.headers()['content-type']).toContain('image/svg+xml')

  await page.reload()
  await expect(drawings.getByRole('radio', { name: 'Star', exact: true })).toBeChecked()
  await drawings.getByRole('radio', { name: 'First letter', exact: true }).check()
  await expect.poll(selected).toBe('1')

  // A choice made while another is being saved is saved too.
  let letArrive = () => {}
  const arrive = new Promise<void>((resolve) => { letArrive = resolve })
  await page.route('**/rest/gidora/1/avatar', async (route) => {
    await arrive
    await route.continue()
  })
  const first = page.waitForRequest('**/rest/gidora/1/avatar')
  await drawings.getByRole('radio', { name: 'Star', exact: true }).check()
  await first
  await drawings.getByRole('radio', { name: 'Beetle', exact: true }).check()
  letArrive()
  await expect.poll(selected).toBe('2')
  await expect(drawings.getByRole('radio', { name: 'Beetle', exact: true })).toBeChecked()
})

const choose = async (page: Page, id: number) =>
  expect((await page.request.put('/rest/gidora/1/avatar', { data: { id: String(id) } })).status()).toBe(204)

test('a first letter stands beside names until someone chooses a drawing', async ({ page }) => {
  await choose(page, 1)
  const key = await newIssue(page.request)
  for (const text of ['One', 'Two']) {
    expect((await page.request.post(`/rest/api/3/issue/${key}/comment`, { data: { body: doc(paragraph(text)) } })).status()).toBe(201)
  }
  const asked: string[] = []
  page.on('request', (r) => { if (r.url().includes('/rest/gidora/1/avatars?')) asked.push(r.url()) })
  await open(page, `/browse/${key}`)
  const comment = page.locator('[data-comment]').first()
  const picture = comment.locator('[data-picture]')
  await expect(picture).toHaveAttribute('data-letter', 'A')
  await expect(picture.locator('svg')).toHaveCount(0)
  // The letter is decoration: the text of the comment starts with the name.
  await expect(comment.locator('p').first()).toHaveText(/^Ada Bello/)
  await expect.poll(() => asked.length).toBeGreaterThan(0)
  // One person is asked for once, wherever the name appears.
  expect(asked).toHaveLength(1)
  await checkPage(page)

  // The account shows a new choice at once.
  await open(page, '/account')
  const own = page.locator('main [data-picture]')
  await expect(own.locator('svg')).toHaveCount(0)
  await page.getByRole('radio', { name: 'Star', exact: true }).check()
  await expect(own.locator('svg')).toHaveCount(1)
  await checkPage(page)
  await open(page, `/browse/${key}`)
  await expect(picture.locator('svg')).toHaveCount(1)
  await choose(page, 1)
})

test('unused uploads are listed and deleted with the keyboard', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const path = `/rest/api/3/project/${key}`
  const add = async () => {
    const reply = await page.request.post(`${path}/avatar2`, { data: png, headers: { 'Content-Type': 'image/png' } })
    expect(reply.status(), await reply.text()).toBe(201)
    return (await reply.json()).id as string
  }
  const custom = async () => ((await (await page.request.get(`${path}/avatars`)).json()).custom as { id: string }[]).map((a) => a.id)
  const [unused, shown] = [await add(), await add()]
  expect((await page.request.put(`${path}/avatar`, { data: { id: shown } })).status()).toBe(204)

  await open(page, `/projects/${key}`)
  await page.getByRole('button', { name: 'Edit project' }).click()
  const edit = page.getByRole('dialog', { name: 'Edit project' })
  await expect(edit.getByRole('radio', { name: 'Uploaded picture 2' })).toBeChecked()
  await edit.getByRole('radio', { name: 'Uploaded picture 1' }).check()
  const remove = edit.getByRole('button', { name: 'Delete this picture' })
  await remove.focus()
  await page.keyboard.press('Enter')
  await expect(edit.getByRole('button', { name: 'Delete', exact: true })).toBeFocused()
  await checkPage(page)
  await edit.getByRole('group', { name: 'Delete this picture' }).getByRole('button', { name: 'Cancel' }).press('Enter')
  await expect(remove).toBeFocused()
  expect(await custom()).toEqual([unused, shown])
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await expect(edit.getByRole('radio', { name: 'First letter' })).toBeFocused()
  await expect(remove).toHaveCount(0)
  expect(await custom()).toEqual([shown])

  // Deleting the one that the project shows needs no saving.
  await edit.getByRole('radio', { name: 'Uploaded picture' }).check()
  await remove.press('Enter')
  await edit.getByRole('button', { name: 'Delete', exact: true }).press('Enter')
  await expect(edit.getByRole('radio', { name: 'First letter' })).toBeChecked()
  expect(await custom()).toEqual([])
  await edit.getByRole('button', { name: 'Cancel' }).click()
  await expect(edit).toBeHidden()
  await page.getByRole('button', { name: 'Edit project' }).click()
  await expect(edit.getByRole('radio', { name: 'First letter' })).toBeChecked()

  // The last place is taken: one has to go first.
  for (let n = 0; n < 20; n++) await add()
  await edit.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: 'Edit project' }).click()
  await expect(edit.getByText('There is no room for more pictures.')).toBeVisible()
  await expect(edit.getByRole('button', { name: 'Upload a picture' })).toHaveCount(0)
  await edit.getByRole('radio', { name: 'Uploaded picture 20' }).check()
  await checkPage(page)
  await remove.press('Enter')
  await edit.getByRole('button', { name: 'Delete', exact: true }).press('Enter')
  await expect(edit.getByRole('button', { name: 'Upload a picture' })).toBeVisible()
})
