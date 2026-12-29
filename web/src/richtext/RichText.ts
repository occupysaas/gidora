import { defineComponent, h, inject, type PropType, type VNodeChild } from 'vue'
import { useI18n } from 'vue-i18n'
import { allText, inlineText, isInline, isSafeLink, nodes, textDirection, type Doc, type Node } from './doc'
import { usePeople } from './people'
import { picturesKey } from './pictures'
import PictureView from './PictureView.vue'
import './richtext.css'

const markTags: Record<string, string> = { strong: 'strong', em: 'em', strike: 's', code: 'code' }
const blockTags: Record<string, string> = { paragraph: 'p', bulletList: 'ul', orderedList: 'ol', blockquote: 'blockquote', caption: 'p' }

/** Shows a document. What it doesn't know becomes a placeholder. */
export default defineComponent({
  props: { doc: { type: Object as PropType<Doc>, required: true } },
  setup(props) {
    const { t } = useI18n()
    const people = usePeople()
    const pictures = inject(picturesKey, undefined)

    function text(node: Node): VNodeChild {
      let out: VNodeChild = node.text ?? ''
      for (const mark of [...(node.marks ?? [])].reverse()) {
        const href = mark.attrs?.href
        if (mark.type === 'link' && isSafeLink(href)) out = h('a', { href, rel: 'noopener noreferrer' }, [out])
        else if (markTags[mark.type]) out = h(markTags[mark.type]!, [out])
      }
      return out
    }

    function show(node: Node): VNodeChild {
      const content = () => (node.content ?? []).map(show)
      const level = Math.min(6, Math.max(1, Number(node.attrs?.level) || 1))
      switch (node.type) {
        case 'text':
          return text(node)
        case 'hardBreak':
          return h('br')
        case 'heading':
          // The page's own headings are levels 1 and 2.
          return h(`h${Math.min(6, level + 2)}`, { dir: 'auto', 'data-level': level }, content())
        case 'listItem':
          return h('li', content())
        case 'codeBlock':
          return h('pre', { dir: 'ltr', tabindex: 0 }, h('code', content()))
        case 'rule':
          return h('hr')
        case 'mediaSingle':
        case 'mediaGroup':
          return h('div', content())
        case 'table':
          if (!node.content?.some((row) => row.content?.length)) break
          return h('div', { class: 'rich-table', dir: textDirection(allText(node)), tabindex: 0 }, h('table', h('tbody', content())))
        case 'tableRow':
          return h('tr', content())
        case 'tableHeader':
        case 'tableCell':
          return h(node.type === 'tableHeader' ? 'th' : 'td', { colspan: node.attrs?.colspan, rowspan: node.attrs?.rowspan }, content())
        case 'media':
          return h(PictureView, { media: node, pictures })
      }
      if (node.type === 'mention') {
        const name = people.nameOf(node.attrs?.id)
        const shown = name === undefined ? inlineText(node) : `@${name}`
        if (shown) return h('bdi', { 'data-mention': '' }, shown)
      }
      const tag = blockTags[node.type]
      if (tag) return h(tag, { dir: 'auto', start: tag === 'ol' ? Number(node.attrs?.order ?? 1) : undefined }, content())
      return inlineText(node) ?? h(isInline(node) ? 'span' : 'p', { class: 'unknown' }, t('richText.unknown'))
    }
    return () => h('div', { class: 'rich-text' }, nodes(props.doc).map(show))
  },
})
