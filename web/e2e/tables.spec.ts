import { expect, test, type Page } from '@playwright/test'
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { checkPage, doc, newIssue, open, paragraph } from './helpers'

const cell = (text: string, attrs?: object, type = 'tableCell') => ({ type, ...(attrs && { attrs }), content: [text ? paragraph(text) : { type: 'paragraph' }] })
const row = (...content: object[]) => ({ type: 'tableRow', content })
const table = (...content: object[]) => ({ type: 'table', content })
const box = (page: Page) => page.getByRole('textbox', { name: en['comment.text'], exact: true })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

async function comment(page: Page, body?: object, texts: Record<string, string> = en, locale = 'en') {
  const key = await newIssue(page.request)
  if (body) expect((await page.request.post(`/rest/api/3/issue/${key}/comment`, { data: { body } })).status()).toBe(201)
  await open(page, '/browse/' + key, locale)
  await (body ? page.locator('[data-comment]').getByRole('button').first() : button(page, texts['comment.add']!)).click()
  await expect(page.locator('.ProseMirror')).toBeFocused()
  return async () => (await (await page.request.get(`/rest/api/3/issue/${key}/comment`)).json()).comments[0].body
}

test('a table is written with the keyboard, changed and deleted', async ({ page }) => {
  const saved = await comment(page)
  await button(page, en['editor.table']).press('Enter')
  await expect(box(page)).toBeFocused()
  const tools = page.getByRole('toolbar', { name: en['editor.tableTools'] })
  for (const text of ['Part', 'Size', 'Price', 'Hinge']) {
    await page.keyboard.type(text)
    await page.keyboard.press('Tab')
  }
  await page.keyboard.press('Shift+Tab')
  await page.keyboard.press('ArrowRight') // the text is selected, so this goes to its end
  await page.keyboard.press('ArrowRight')
  await page.keyboard.type('Big')
  await tools.getByRole('button', { name: en['editor.columnDelete'] }).click()
  await tools.getByRole('button', { name: en['editor.rowAbove'] }).click()
  await tools.getByRole('button', { name: en['editor.headingColumn'] }).press('Enter')
  await expect(tools.getByRole('button', { name: en['editor.headingColumn'] })).toHaveAttribute('aria-pressed', 'true')
  await button(page, en['comment.add']).click()

  const shown = page.locator('[data-comment]').getByRole('table')
  await expect(shown.getByRole('row')).toHaveCount(4)
  await expect(shown.getByRole('columnheader', { name: 'Price' })).toBeVisible()
  const head = (text: string) => cell(text, undefined, 'tableHeader')
  expect(await saved()).toMatchObject(doc(table(row(head('Part'), head('Price')), row(head(''), cell('')), row(head('Hinge'), cell('')), row(head(''), cell('')))))

  await page.locator('[data-comment]').getByRole('button').first().click()
  await page.locator('.ProseMirror td').first().click()
  await tools.getByRole('button', { name: en['editor.tableDelete'] }).click()
  await expect(page.locator('.ProseMirror table')).toHaveCount(0)
  await expect(tools).toHaveCount(0)
})

test('Tab leaves the editor after the last cell', async ({ page }) => {
  await comment(page, doc(table(row(cell('One'), cell('Two')))))
  await page.locator('.ProseMirror td').first().click()
  await page.keyboard.press('Tab')
  await expect(page.locator('.ProseMirror')).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(page.locator('.ProseMirror')).not.toBeFocused()
})

test('a table from elsewhere can be edited and loses nothing', async ({ page }) => {
  const rows = (first: string) => row(cell(first, { colspan: 2, background: '#ffebe6', colwidth: [120, 90] }), cell('End'))
  const before = { type: 'table', attrs: { isNumberColumnEnabled: true, layout: 'wide' }, content: [rows('Both'), row(cell('a'), cell('b'), cell('c'))] }
  const saved = await comment(page, doc(paragraph('Intro'), before))
  await page.locator('.ProseMirror td').first().click()
  await page.keyboard.press('End')
  await page.keyboard.type('!')
  await page.locator('form').filter({ has: page.locator('.ProseMirror') }).locator('[type=submit]').click()
  await expect(page.locator('.ProseMirror')).toHaveCount(0)
  expect(await saved()).toEqual(doc(paragraph('Intro'), { ...before, content: [rows('Both!'), before.content[1]] }))
  await expect(page.locator('[data-comment] td').first()).toHaveAttribute('colspan', '2')
})

test('cells from a spreadsheet are pasted as a table', async ({ page }) => {
  await comment(page)
  await box(page).evaluate((target) => {
    const data = new DataTransfer()
    data.setData('text/plain', 'Part\tSize\nHinge\t4')
    data.setData('text/html', '<table><tr><td>Part</td><td>Size</td></tr><tr><td colspan="999999999">Hinge</td></tr></table>')
    target.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: data }))
  })
  await expect(box(page).locator('tr')).toHaveCount(2)
  await expect(box(page).locator('td')).toHaveText(['Part', 'Size', 'Hinge'])
  await expect(box(page).locator('td').last()).toHaveAttribute('colspan', '2')
})

test('in Hebrew, the columns and the arrow keys go from right to left', async ({ page }) => {
  await comment(page, doc(table(row(cell('אחת'), cell('שתיים')), row(cell('שלוש'), cell('ארבע')))), he, 'he')
  const cells = page.locator('.ProseMirror td')
  expect((await cells.first().boundingBox())!.x).toBeGreaterThan((await cells.nth(1).boundingBox())!.x)
  const inCell = () => page.evaluate(() => {
    const at = getSelection()!.anchorNode!
    return (at instanceof Element ? at : at.parentElement!).closest('td')?.textContent
  })
  await cells.first().click()
  await page.keyboard.press('End')
  await page.keyboard.press('ArrowLeft')
  await expect.poll(inCell).toBe('שתיים')
  await page.keyboard.press('ArrowRight')
  await expect.poll(inCell).toBe('אחת')
  await page.keyboard.press('Shift+ArrowLeft')
  await expect(page.locator('.ProseMirror .selectedCell')).toHaveCount(2)
  await page.keyboard.press('Delete')
  await expect(cells.first()).toHaveText('')
  await expect(cells.nth(2)).toHaveText('שלוש')
})

for (const [locale, texts] of [['en', en], ['he', he]] as const) {
  test(`a wide table scrolls by itself (${locale})`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 720 })
    const wide = table(row(...Array.from({ length: 8 }, (_, i) => cell('Column ' + i, undefined, 'tableHeader'))), row(...Array.from({ length: 8 }, () => cell('x'))))
    await comment(page, doc(wide), texts, locale)
    await page.locator('.ProseMirror th').first().click()
    await expect(page.getByRole('toolbar', { name: texts['editor.tableTools'] })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
    expect(await page.locator('.ProseMirror').evaluate((e) => e.scrollWidth > e.clientWidth)).toBe(true)
    await checkPage(page)
    await page.reload()
    await page.locator('[data-comment] table').waitFor()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
    await checkPage(page)
  })
}
