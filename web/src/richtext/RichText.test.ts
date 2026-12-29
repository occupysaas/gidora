import { createPinia } from 'pinia'
import { createApp, h } from 'vue'
import { expect, it } from 'vitest'
import { i18n } from '../i18n'
import type { Doc, Node } from './doc'
import RichText from './RichText'

function show(...content: Node[]) {
  const root = document.createElement('div')
  createApp({ render: () => h(RichText, { doc: { type: 'doc', version: 1, content } as unknown as Doc }) }).use(i18n).use(createPinia()).mount(root)
  return root
}
const linked = (href: string): Node => ({ type: 'paragraph', content: [{ type: 'text', text: 'x', marks: [{ type: 'link', attrs: { href } }] }] })

it('links only to addresses that are safe', () => {
  expect(show(linked('https://example.com')).querySelector('a')?.getAttribute('href')).toBe('https://example.com')
  for (const href of ['javascript:alert(1)', ' javascript:alert(1)', 'data:text/html,x', '//example.com']) {
    expect(show(linked(href)).querySelector('a'), href).toBeNull()
  }
})

it('shows text as text, never as HTML', () => {
  const root = show({ type: 'paragraph', content: [{ type: 'text', text: '<img src=x>' }] })
  expect(root.querySelector('img')).toBeNull()
  expect(root.textContent).toBe('<img src=x>')
})

const media = (attrs: object): Node => ({ type: 'mediaSingle', content: [{ type: 'media', attrs: { collection: '', ...attrs } }] })

it('shows files of this site as pictures', () => {
  const img = show(media({ type: 'file', id: '10000', alt: 'A button' })).querySelector('img')
  expect(img?.getAttribute('src')).toMatch(/^\/rest\/api\/3\/attachment\/thumbnail\/10000\?/)
  expect(img?.alt).toBe('A button')
})

it('never loads pictures from other addresses', () => {
  for (const attrs of [{ type: 'external', url: 'https://example.com/a.png' }, { type: 'file', id: 'jira-10000' }, { type: 'file', id: '../../x' }, { type: 'link', id: '1' }, {}]) {
    const root = show(media({ ...attrs, alt: 'A button' }))
    expect(root.querySelector('img'), JSON.stringify(attrs)).toBeNull()
    expect(root.textContent).toBe('A buttonThis picture can’t be shown here.')
  }
})

it('shows tables, with merged cells and the direction of their text', () => {
  const cell = (type: string, text: string, attrs?: object) => ({ type, attrs, content: [{ type: 'paragraph', content: [{ type: 'text', text }] }] }) as Node
  const root = show({ type: 'table', content: [{ type: 'tableRow', content: [cell('tableHeader', 'שם', { colspan: 2, background: 'red' })] }, { type: 'tableRow', content: [cell('tableCell', '1'), cell('tableCell', '2')] }] })
  expect(root.querySelector('.rich-table')!.outerHTML).toContain('dir="rtl"')
  expect(root.querySelector('table')!.innerHTML).toBe('<tbody><tr><th colspan="2"><p dir="auto">שם</p></th></tr><tr><td><p dir="auto">1</p></td><td><p dir="auto">2</p></td></tr></tbody>')
})

it('has a placeholder for what it does not know, and shows the rest', () => {
  const root = show({ type: 'table', content: [] }, { type: 'paragraph', content: [{ type: 'mention', attrs: { text: '@Ada' } }] })
  expect(root.textContent).toBe('This content can’t be shown here yet.@Ada')
})
