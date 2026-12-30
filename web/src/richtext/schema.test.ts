import { EditorState, TextSelection } from 'prosemirror-state'
import { describe, expect, it } from 'vitest'
import { addColumnAfter, deleteColumn } from 'prosemirror-tables'
import { addTable, asAddress, currentLink, goBelow, insertBlock, setLink, typedMention, toggleList, toggleQuote } from './commands'
import { textDirection, textLength, type Doc, type Node } from './doc'
import { fromEditor, pictureNode, schema, toEditor } from './schema'

const doc = (...content: Node[]) => ({ type: 'doc', version: 1, content }) as unknown as Doc
const t = (text: string, ...marks: Node['marks'] & object): Node => ({ type: 'text', text, ...(marks.length > 0 && { marks }) })
const p = (...content: Node[]): Node => ({ type: 'paragraph', content })
const li = (...content: Node[]): Node => ({ type: 'listItem', content })
const picture = (attrs: object = {}, id = '10000'): Node => ({ type: 'mediaSingle', attrs: { layout: 'center' }, content: [{ type: 'media', attrs: { type: 'file', id, collection: '', ...attrs } }] })
const cell = (type: string, attrs: object, ...content: Node[]): Node => ({ type, ...(Object.keys(attrs).length > 0 && { attrs: { ...attrs } }), content })
const table = (...rows: Node[][]): Node => ({ type: 'table', attrs: { isNumberColumnEnabled: true, localId: 'x' }, content: rows.map((content) => ({ type: 'tableRow', ...(content.length > 0 && { content }) })) })
const link = (href: string) => ({ type: 'link', attrs: { href } })

describe('a document that is opened and saved', () => {
  it.each<[string, Node]>([
    ['marks', p(t('a', { type: 'strong' }), t('b', { type: 'em' }), t('c', { type: 'strike' }), t('d', { type: 'code' }), t('e', link('https://example.com')))],
    ['a line break', p(t('a'), { type: 'hardBreak' }, t('b'))],
    ['a heading', { type: 'heading', attrs: { level: 5 }, content: [t('a')] }],
    ['nested lists', { type: 'bulletList', content: [li(p(t('a')), { type: 'orderedList', attrs: { order: 3 }, content: [li(p(t('b')))] })] }],
    ['a quote', { type: 'blockquote', content: [p(t('a')), p(t('b'))] }],
    ['code', { type: 'codeBlock', attrs: { language: 'go' }, content: [t('a\n\nb')] }],
    ['a divider', { type: 'rule' }],
    ['a table', { type: 'table', attrs: { layout: 'wide' }, content: [{ type: 'tableRow', content: [] }] }],
    ['a table with everything', table([cell('tableHeader', { colspan: 2, colwidth: [100, 200], background: '#ffffff' }, p(t('a')))], [cell('tableCell', { rowspan: 2, colspan: 1 }, p(t('b')), { type: 'bulletList', content: [li(p(t('c')))] }), cell('tableCell', {}, picture())], [cell('tableCell', { colwidth: [1, 2] }, p(t('d')))])],
    ['a row that the cells above fill', table([cell('tableCell', { rowspan: 2 }, p(t('a')))], [])],
    ['a table that would be huge', table([cell('tableCell', { colspan: 1e9 }, p(t('a')))])],
    ['a wide and long table', table(...Array.from({ length: 30 }, () => [cell('tableCell', { colspan: 1000 }, p(t('a')))]))],
    ['a table with a wrong span', table([cell('tableCell', { colspan: '2' }, p(t('a')))])],
    ['a cell that the editor could not keep', table([cell('tableCell', {}, t('no paragraph'))])],
    ['a table in a table', table([cell('tableCell', {}, table([cell('tableCell', {}, p(t('a')))]))])],
    ['a picture', picture({ alt: 'A button' })],
    ['more on a picture', { ...picture({ width: 20, occurrenceKey: 'x' }), attrs: { layout: 'wide', width: 50 }, marks: [{ type: 'border' }] }],
    ['a picture with an empty text', picture({ alt: '' })],
    ['a picture with a caption', { type: 'mediaSingle', content: [...picture().content!, { type: 'caption', content: [t('Below')] }] }],
    ['several files', { type: 'mediaGroup', content: [...picture().content!, ...picture().content!] }],
    ['a node with the name of ours', { type: 'picture', attrs: { json: 1 } }],
    ['a mention', p(t('Ask '), { type: 'mention', attrs: { id: '1', text: '@Ada' } })],
    ['more on a mention', p({ type: 'mention', attrs: { id: '1', text: '@Ada', accessLevel: 'CONTAINER' } }, { type: 'mention', attrs: { text: '@Ada' } })],
    ['unknown marks', p(t('a', { type: 'underline' }, { type: 'textColor', attrs: { color: '#ff0000' } }))],
    ['unknown attributes', { type: 'paragraph', attrs: { localId: '1' }, marks: [{ type: 'alignment', attrs: { align: 'center' } }], content: [t('a')] }],
    ['a link with more attributes', p(t('a', { type: 'link', attrs: { href: 'https://example.com', title: 'x' } }))],
  ])('keeps %s', (_name, node) => {
    const before = doc(node, p(t('End')))
    expect(fromEditor(toEditor(before)!)).toEqual(before)
  })

  it('puts a paragraph into an empty cell, and leaves the rest', () => {
    const saved = fromEditor(toEditor(doc(table([{ type: 'tableCell', attrs: { background: '#ff0000' } }], [cell('tableCell', {}, p(t('a')))])))!)
    expect(saved).toEqual(doc(table([cell('tableCell', { background: '#ff0000' }, { type: 'paragraph' })], [cell('tableCell', {}, p(t('a')))])))
  })

  it('fills a short row at its end', () => {
    const [a, b, c] = ['a', 'b', 'c'].map((text) => cell('tableCell', {}, p(t(text)))) as [Node, Node, Node]
    expect(fromEditor(toEditor(doc(table([a], [b, c])))!)).toEqual(doc(table([a, cell('tableCell', {}, { type: 'paragraph' })], [b, c])))
  })

  it('loses only empty lines at its end', () => {
    expect(fromEditor(toEditor(doc(p(t('a')), { type: 'paragraph' }))!)).toEqual(doc(p(t('a'))))
    expect(fromEditor(toEditor(null)!)).toBeNull()
  })

  it('is refused if the editor could not keep it', () => {
    expect(toEditor(doc({ type: 'bulletList', content: [p(t('not an item'))] }))).toBeNull()
    expect(toEditor(doc(t('text outside a paragraph')))).toBeNull()
  })
})

/** A state with the text from `from` to `to` selected. */
function select(content: Doc, from: number, to = from) {
  const state = EditorState.create({ doc: toEditor(content)! })
  return state.apply(state.tr.setSelection(TextSelection.create(state.doc, from, to)))
}
function run(state: EditorState, command: ReturnType<typeof setLink>) {
  let next = state
  expect(command(state, (tr) => (next = state.apply(tr)))).toBe(true)
  return next
}

it('changes, removes and inserts links', () => {
  const linked = doc(p(t('see '), t('this page', link('https://a.example')), t(' now')))
  const inside = select(linked, 7)
  expect(currentLink(inside)).toEqual({ href: 'https://a.example', from: 5, to: 14 })
  expect(fromEditor(run(inside, setLink('https://b.example')).doc)).toEqual(doc(p(t('see '), t('this page', link('https://b.example')), t(' now'))))
  expect(fromEditor(run(inside, setLink(null)).doc)).toEqual(doc(p(t('see this page now'))))
  expect(currentLink(select(linked, 2))).toBeUndefined()
  expect(fromEditor(run(select(doc(p(t('a '))), 3), setLink('https://b.example')).doc)).toEqual(doc(p(t('a '), t('https://b.example', link('https://b.example')))))
})

it('turns lists and quotes on, over and off', () => {
  const plain = doc(p(t('a')))
  const bullets = run(select(plain, 2), toggleList(schema.nodes.bulletList!))
  expect(fromEditor(bullets.doc)).toEqual(doc({ type: 'bulletList', content: [li(p(t('a')))] }))
  const numbers = run(bullets, toggleList(schema.nodes.orderedList!))
  expect(fromEditor(numbers.doc)).toEqual(doc({ type: 'orderedList', content: [li(p(t('a')))] }))
  expect(fromEditor(run(numbers, toggleList(schema.nodes.orderedList!)).doc)).toEqual(plain)
  expect(fromEditor(run(run(select(plain, 2), toggleQuote), toggleQuote).doc)).toEqual(plain)
})

it('puts a picture below the line, or above an empty one', () => {
  const put = (content: Doc, pos: number) => fromEditor(insertBlock(select(content, pos), pos, pictureNode(picture())).tr.doc)
  expect(put(doc(p(t('ab')), p(t('c'))), 2)).toEqual(doc(p(t('ab')), picture(), p(t('c'))))
  expect(put(doc(p(t('a')), { type: 'paragraph' }), 4)).toEqual(doc(p(t('a')), picture()))
  expect(put(doc({ type: 'bulletList', content: [li(p(t('a')))] }), 4)).toEqual(doc({ type: 'bulletList', content: [li(p(t('a')), picture())] }))
  expect(put(doc({ type: 'codeBlock', content: [t('a')] }), 1)).toEqual(doc({ type: 'codeBlock', content: [t('a')] }, picture()))
})

it('leaves the cursor where it was, with a line below the picture', () => {
  const { tr, at } = insertBlock(select(doc(p(t('ab'))), 2), 2, pictureNode(picture()))
  expect([at, tr.selection.from, tr.doc.childCount]).toEqual([4, 2, 3])
  expect(goBelow(EditorState.create({ doc: tr.doc }), at).selection.from).toBe(6)
})

it('changes only the description of a picture', () => {
  const state = select(doc(picture({ alt: 'Old', width: 20 }), p(t('a'))), 2)
  const saved = (alt: string) => fromEditor(state.tr.setNodeAttribute(0, 'alt', alt).doc)
  expect(saved('New')).toEqual(doc(picture({ alt: 'New', width: 20 }), p(t('a'))))
  expect(saved('')).toEqual(doc(picture({ width: 20 }), p(t('a'))))
})

it('adds a table with headings, but not into another one', () => {
  const state = run(select(doc(p(t('a'))), 2), addTable)
  const empty = (type: string) => ({ type: 'tableRow', content: [1, 2, 3].map(() => cell(type, {}, { type: 'paragraph' })) })
  expect(fromEditor(state.doc)).toEqual(doc(p(t('a')), { type: 'table', content: [empty('tableHeader'), empty('tableCell'), empty('tableCell')] }))
  expect(state.selection.$from.node(-1).type.name).toBe('tableHeader')
  expect(addTable(state)).toBe(false)
})

it('keeps merged cells whole when rows and columns change', () => {
  const merged = doc(table([cell('tableCell', { colspan: 2, background: '#ff0000' }, p(t('a')))], [cell('tableCell', {}, p(t('b'))), cell('tableCell', {}, p(t('c')))]))
  const inB = select(merged, 11)
  expect(inB.selection.$from.parent.textContent).toBe('b')
  const first = (state: EditorState) => (fromEditor(state.doc) as unknown as Node).content![0]!.content![0]!.content![0]!.attrs
  expect(first(run(inB, addColumnAfter))).toEqual({ colspan: 3, background: '#ff0000' })
  expect(first(run(inB, deleteColumn))).toEqual({ colspan: 1, background: '#ff0000' })
})

it('takes the direction from the first letter', () => {
  expect(['1. שלום a', '(a) שלום', '12', 'مرحبا'].map(textDirection)).toEqual(['rtl', 'ltr', undefined, 'rtl'])
})

it('completes addresses, and refuses what is not one', () => {
  expect(asAddress(' https://example.com/a ')).toBe('https://example.com/a')
  expect(asAddress('example.com/a?b')).toBe('https://example.com/a?b')
  expect(asAddress('ada@example.com')).toBe('mailto:ada@example.com')
  for (const wrong of ['', 'word', 'two words.com', 'javascript:alert(1.2)', '//example.com']) expect(asAddress(wrong), wrong).toBeUndefined()
})

it('counts text as the server does', () => {
  expect(textLength(doc(p(t('a😀')), { type: 'bulletList', content: [li(p(t('bc')))] }))).toBe(4)
})

it('knows when a name is being typed', () => {
  const typed = (text: string) => typedMention(select(doc(p(t(text))), text.length + 1))
  expect(typed('@')).toEqual({ query: '', from: 1, to: 2 })
  expect(typed('Ask (@Mei Tan')).toEqual({ query: 'Mei Tan', from: 6, to: 14 })
  for (const text of ['mei@example', '@ Mei', '@one two three four', 'Mei']) expect(typed(text), text).toBeUndefined()
  expect(typedMention(select(doc({ type: 'codeBlock', content: [t('@a')] }), 3))).toBeUndefined()
  expect(typedMention(select(doc(p(t('@a', { type: 'code' }))), 3))).toBeUndefined()
})
