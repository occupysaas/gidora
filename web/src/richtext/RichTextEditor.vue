<script setup lang="ts">
import { toggleMark } from 'prosemirror-commands'
import { EditorState, NodeSelection, type Command } from 'prosemirror-state'
import { isInTable } from 'prosemirror-tables'
import { EditorView, type NodeView } from 'prosemirror-view'
import { Fragment, Slice, type Node as EditorNode } from 'prosemirror-model'
import { computed, getCurrentInstance, h, inject, onBeforeUnmount, onMounted, provide, ref, render, shallowRef, useTemplateRef, watch, watchEffect } from 'vue'
import { useI18n } from 'vue-i18n'
import { useUnsaved } from '../app/unsaved'
import { isolate, upload, uploadLimit, useFileSizes } from '../issues/attachments'
import type { IconName } from '../ui/AppIcon.vue'
import AppButton from '../ui/AppButton.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import { fieldKey } from '../ui/field'
import { addTable, around, asAddress, currentLink, currentStyle, hasMark, inCode, indent, insertBlock, outdent, plugins, goBelow, setLink, setStyle, startMention, toggleList, toggleQuote, typedMention } from './commands'
import { inlineText, type Doc, type Node } from './doc'
import MentionList from './MentionList.vue'
import { useToolbar } from './toolbar'
import { usePeople, type Person, type Place } from './people'
import { newPicture, pictureId, picturesKey, pictureTypes } from './pictures'
import PictureView from './PictureView.vue'
import './richtext.css'
import TableTools from './TableTools.vue'
import { fromEditor, pictureNode, pictureOut, schema, toEditor } from './schema'

// Edits a document. Use it inside a FormField, and only for a document that
// `toEditor` can take. It reads the value once, when it appears.
const model = defineModel<Doc | null>({ required: true })
// Without a place, it offers nobody to mention. With one, people and groups.
const props = defineProps<{ place?: Place }>()
const { t } = useI18n()
const people = usePeople()
const field = inject(fieldKey)
provide(fieldKey, undefined) // the field's label is for the text, not for the tools
const root = useTemplateRef<HTMLElement>('root')
const page = useTemplateRef<HTMLElement>('page')
const { nodes: n, marks: m } = schema

function start() {
  const doc = toEditor(model.value) ?? toEditor(null)!
  // A line to go on writing below a table, for example. It isn't saved if empty.
  const more = doc.lastChild!.isTextblock ? doc : doc.copy(doc.content.addToEnd(n.paragraph!.create()))
  return EditorState.create({ doc: more, plugins })
}
const state = shallowRef(start())
let view: EditorView | undefined

const chooser = useTemplateRef<InstanceType<typeof MentionList>>('chooser')
const focused = ref(false)
const dismissed = ref<number>()
const mentioning = computed(() => (props.place && focused.value ? typedMention(state.value) : undefined))
watch(() => mentioning.value?.from, (from) => {
  if (from !== dismissed.value) dismissed.value = undefined
})
const typed = computed(() => (mentioning.value?.from === dismissed.value ? undefined : mentioning.value))
const at = computed(() => {
  if (!typed.value || !view || !root.value) return { left: 0, top: 0 }
  const { left, bottom } = view.coordsAtPos(typed.value.from)
  const box = root.value.getBoundingClientRect()
  return { left: Math.max(0, Math.min(left - box.left, box.width - 288)), top: bottom - box.top }
})
/** Puts in a mention of the person or group that was chosen. Both are saved in the same way. */
function choose(chosen: Person) {
  const { from, to } = typed.value!
  people.remember(chosen)
  const tr = state.value.tr.replaceWith(from, to, [n.mention!.create({ id: chosen.id, text: `@${chosen.name}` }), schema.text(' ')])
  view!.dispatch(tr.scrollIntoView())
  view!.focus()
}

function placeholder(tag: 'span' | 'div') {
  return (node: EditorNode): NodeView => {
    const dom = document.createElement(tag)
    const text = inlineText(node.attrs.json as Node)
    if (text === undefined) dom.className = 'unknown'
    dom.textContent = text ?? t('richText.unknown')
    return { dom }
  }
}

function mention(node: EditorNode): NodeView {
  const dom = document.createElement('bdi')
  dom.dataset.mention = node.attrs.id ?? ''
  const stop = watchEffect(() => {
    const name = people.nameOf(node.attrs.id)
    dom.textContent = name === undefined ? (node.attrs.text ?? '@') : `@${name}`
  })
  return { dom, ignoreMutation: () => true, destroy: stop }
}

// Pictures are uploaded one after another while the person goes on writing. Each
// waits at a place in the text, which moves along with the changes before it.
const pictures = inject(picturesKey, undefined)
const { tooLarge } = useFileSizes()
const limit = ref<number>()
const canAdd = computed(() => !!pictures?.canAdd() && limit.value !== 0)
watch(() => pictures?.canAdd(), async (can) => {
  if (can) limit.value = await uploadLimit()
}, { immediate: true })
const waiting: { file: File; place: { pos: number } }[] = []
const places = new Set<{ pos: number }>()
const uploading = ref(false)
const uploads = new AbortController()
const progress = ref('')
const problems = ref<string[]>([])
useUnsaved(() => uploading.value)

async function addPictures(files: File[], pos = state.value.selection.to) {
  if (!uploading.value) problems.value = []
  if (!canAdd.value) {
    problems.value = [t('editor.pictureDenied')]
    return
  }
  const place = { pos }
  places.add(place)
  waiting.push(...files.map((file) => ({ file, place })))
  if (uploading.value) return
  uploading.value = true
  let added = false
  for (let next = waiting.shift(); next; next = waiting.shift()) {
    const { file, place } = next
    const name = isolate(file.name)
    const refuse = (message: string) => void problems.value.push(message)
    if (!pictureTypes.includes(file.type)) refuse(t('editor.pictureType', { name }))
    else if (limit.value && file.size > limit.value) refuse(tooLarge(file, limit.value))
    else {
      progress.value = t('attachment.uploading', { name })
      const { saved, problem } = await upload(pictures!.issue(), file, uploads.signal)
      if (uploads.signal.aborted) return
      progress.value = saved?.thumbnail ? t('attachment.added', { name }) : ''
      if (saved) added = true
      if (!saved) refuse(t(problem, { name }))
      // The server looks at the content, not at the name.
      else if (!saved.thumbnail) refuse(t('editor.pictureType', { name }))
      else show(saved.id!, place)
    }
  }
  uploading.value = false
  blocked.value = false
  places.clear()
  if (added) pictures!.changed()
}
// Where the new pictures are, until someone was asked for their descriptions.
const unasked = ref<number[]>([])
const noted = ref(false)
function show(id: string, place: { pos: number }) {
  const picture = pictureNode(newPicture(id))
  const { tr, at } = insertBlock(state.value, place.pos, picture)
  const empty = at < place.pos // the next one goes above the same empty line
  view!.dispatch(tr)
  if (!empty) place.pos = at + picture.nodeSize
  unasked.value.push(at)
  noted.value = true
}

// The browser's own control can't be styled, so it isn't on the page.
let chooserInput: HTMLInputElement | undefined
function choosePictures() {
  chooserInput = document.createElement('input')
  Object.assign(chooserInput, { type: 'file', multiple: true, accept: pictureTypes.join(), onchange: () => void addPictures([...chooserInput!.files!]) })
  chooserInput.click()
}

// A text can't be saved without a picture that is still on its way.
const blocked = ref(false)
function hold(event: Event) {
  if (!uploading.value) return
  event.preventDefault()
  event.stopImmediatePropagation()
  blocked.value = true
}
let form: HTMLFormElement | null | undefined

const isPicture = (pos: number) => state.value.doc.nodeAt(pos)?.type === n.picture
/** The picture whose description is asked for. */
const described = computed(() => {
  const { selection } = state.value
  if (selection instanceof NodeSelection && isPicture(selection.from)) return selection.from
  return unasked.value[0]
})
const description = computed({
  get: () => (described.value === undefined ? '' : String(state.value.doc.nodeAt(described.value)!.attrs.alt)),
  set: (text) => {
    if (described.value !== undefined) view!.dispatch(state.value.tr.setNodeAttribute(described.value, 'alt', text))
  },
})
/** Goes on to the next new picture, or below this one. */
function describedIt() {
  const at = described.value!
  unasked.value = unasked.value.filter((pos) => pos !== at)
  const next = unasked.value[0]
  view!.dispatch(next === undefined ? goBelow(state.value, at) : state.value.tr.setSelection(NodeSelection.create(state.value.doc, next)))
  if (next === undefined) view!.focus()
}

/** Leaves out pictures of other issues, which the server would refuse. */
function onlyOwn(slice: Slice): Slice {
  const own = new Set(pictures?.files().map((file) => file.id))
  state.value.doc.descendants((node) => {
    if (node.type === n.picture) own.add(pictureId(pictureOut(node).content![0]))
  })
  let foreign = false
  const check = (content: Fragment): Fragment => Fragment.from(content.content.map((node) => {
    if (node.type !== n.picture) return node.isLeaf ? node : node.copy(check(node.content))
    const id = pictureId(pictureOut(node).content![0])
    if (id && own.has(id)) return node
    foreign = true
    return n.paragraph!.create(null, node.attrs.alt ? schema.text(node.attrs.alt) : null)
  }))
  const content = check(slice.content)
  if (!foreign) return slice
  problems.value = [t('editor.pictureElsewhere')]
  return new Slice(content, slice.openStart, slice.openEnd)
}

const { appContext } = getCurrentInstance()!
function picture(node: EditorNode): NodeView {
  const dom = document.createElement('div')
  const draw = (now: EditorNode) => {
    const shown = h(PictureView, { media: pictureOut(now).content![0]!, pictures, editing: true })
    shown.appContext = appContext
    render(shown, dom)
  }
  draw(node)
  return {
    dom,
    ignoreMutation: () => true,
    update(now) {
      if (now.type !== n.picture) return false
      draw(now)
      return true
    },
    destroy: () => render(null, dom),
  }
}

onMounted(() => {
  form = root.value!.closest('form')
  form?.addEventListener('submit', hold, true)
  view = new EditorView(page.value!, {
    state: state.value,
    nodeViews: { mention, picture, unknownInline: placeholder('span'), unknownBlock: placeholder('div') },
    attributes: () => ({
      class: 'rich-text',
      role: 'textbox',
      'aria-multiline': 'true',
      ...(field && { id: field.id, 'aria-label': field.label.value, 'aria-invalid': String(field.invalid.value) }),
      ...(field?.describedBy.value && { 'aria-describedby': field.describedBy.value }),
      ...(props.place && { 'aria-autocomplete': 'list', 'aria-haspopup': 'listbox' }),
      ...(chooser.value?.shown && { 'aria-controls': chooser.value.id }),
      ...(chooser.value?.active && { 'aria-activedescendant': chooser.value.active }),
    }),
    dispatchTransaction(tr) {
      for (const place of places) place.pos = tr.mapping.map(place.pos, -1)
      state.value = state.value.apply(tr)
      if (tr.docChanged) unasked.value = unasked.value.map((pos) => tr.mapping.map(pos)).filter(isPicture)
      view!.updateState(state.value)
      if (!tr.docChanged) return
      model.value = fromEditor(state.value.doc)
      // Tell the form around it, as a normal input would.
      root.value?.dispatchEvent(new Event('input', { bubbles: true }))
    },
    handleKeyDown(_view, event) {
      if (!typed.value || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return false
      if (event.key === 'Escape' && chooser.value?.shown) {
        event.stopPropagation() // a dialog around the editor stays open
        dismissed.value = typed.value.from
        return true
      }
      return chooser.value?.press(event.key) ?? false
    },
    handleDOMEvents: {
      focus: () => void (focused.value = true),
      blur: () => void (focused.value = false),
      // Otherwise the browser would leave the page and open the file.
      drop(_view, event) {
        const files = [...event.dataTransfer?.files ?? []]
        if (!files.length || view!.dragging) return false
        event.preventDefault()
        void addPictures(files, view!.posAtCoords({ left: event.clientX, top: event.clientY })?.pos)
        return true
      },
    },
    transformPasted: onlyOwn,
    // Pasting only an address makes a link, of the selected text if there is any.
    handlePaste(_view, event) {
      const text = event.clipboardData?.getData('text/plain').trim() ?? ''
      const files = [...event.clipboardData?.files ?? []]
      // Text from a spreadsheet comes with a picture of itself.
      if (!text && files.length) {
        void addPictures(files)
        return true
      }
      return /^https?:\/\/\S+$/.test(text) && !inCode(state.value) && run(setLink(text))
    },
  })
})
onBeforeUnmount(() => {
  uploads.abort()
  form?.removeEventListener('submit', hold, true)
  view?.destroy()
})
watch(() => [field?.label.value, field?.invalid.value, field?.describedBy.value, chooser.value?.shown, chooser.value?.active], () => view?.setProps({}))

function run(command: Command) {
  const done = command(state.value, view!.dispatch)
  view!.focus()
  return done
}

interface Tool {
  icon: IconName
  label: string
  command?: Command
  action?: () => void
  pressed?: boolean
  disabled?: boolean
}
const tools = computed<Tool[]>(() => {
  const s = state.value
  const code = inCode(s)
  const list = around(s, n.bulletList!, n.orderedList!)?.node.type
  const mark = (icon: IconName, label: string, type: keyof typeof m) => ({ icon, label, command: toggleMark(m[type]!), pressed: hasMark(s, m[type]!), disabled: code })
  return [
    mark('bold', t('editor.bold'), 'strong'),
    mark('italic', t('editor.italic'), 'em'),
    mark('strike', t('editor.strike'), 'strike'),
    mark('code', t('editor.code'), 'code'),
    { icon: 'link', label: t('editor.link'), pressed: !!currentLink(s), disabled: code },
    ...(props.place ? [{ icon: 'at' as const, label: t('editor.mention'), command: startMention, disabled: code }] : []),
    ...(canAdd.value ? [{ icon: 'picture' as const, label: t('editor.picture'), action: choosePictures }] : []),
    { icon: 'bullets', label: t('editor.bullets'), command: toggleList(n.bulletList!), pressed: list === n.bulletList },
    { icon: 'numbers', label: t('editor.numbers'), command: toggleList(n.orderedList!), pressed: list === n.orderedList },
    { icon: 'table', label: t('editor.table'), command: addTable, disabled: !addTable(s) },
    { icon: 'outdent', label: t('editor.outdent'), command: outdent, disabled: !outdent(s) },
    { icon: 'indent', label: t('editor.indent'), command: indent, disabled: !indent(s) },
    { icon: 'quote', label: t('editor.quote'), command: toggleQuote, pressed: !!around(s, n.blockquote!) },
  ]
})

const style = computed({ get: () => currentStyle(state.value), set: (value) => run(setStyle(value)) })
const styles = computed(() => [
  { value: 'text', label: t('editor.text') },
  ...[1, 2, 3, 4, 5, 6].filter((level) => level < 4 || style.value === String(level)).map((level) => ({ value: String(level), label: t('editor.heading', { level }) })),
  { value: 'code', label: t('editor.codeBlock') },
])

const { current, stop, move } = useToolbar(tools)

const linking = ref(false)
const address = ref('')
const addressError = ref('')
const linkRow = useTemplateRef<HTMLElement>('linkRow')
function use(tool: Tool, index: number) {
  current.value = index
  if (tool.command) return run(tool.command)
  if (tool.action) return tool.action()
  address.value = currentLink(state.value)?.href ?? ''
  addressError.value = ''
  linking.value = !linking.value
}
watch(linkRow, (row) => row?.querySelector('input')?.focus())
function closeLink() {
  linking.value = false
  view?.focus()
}
function applyLink(href = asAddress(address.value)) {
  if (!href) {
    addressError.value = t('editor.linkWrong')
    return
  }
  linking.value = false
  run(setLink(href))
}
function removeLink() {
  linking.value = false
  run(setLink(null))
}
</script>

<template>
  <div ref="root" class="relative rounded border bg-bg focus-within:outline-3 focus-within:outline-offset-2 focus-within:outline-focus" :class="field?.invalid.value ? 'border-accent' : 'border-rule'">
    <FormRow toolbar class="border-b border-hair p-1">
      <FormField class="w-36" :label="t('editor.style')">
        <SelectInput v-model="style" :options="styles" />
      </FormField>
      <FormActions>
        <div role="toolbar" :aria-label="t('editor.tools')" class="flex flex-wrap" @keydown="move">
          <IconButton
            v-for="(tool, i) in tools"
            :key="tool.icon"
            :icon="tool.icon"
            :label="tool.label"
            :aria-pressed="tool.pressed"
            :disabled="tool.disabled"
            :tabindex="i === stop ? 0 : -1"
            @mousedown.prevent
            @click="use(tool, i)"
          />
        </div>
      </FormActions>
    </FormRow>
    <TableTools v-if="isInTable(state)" :state="state" @run="run" />
    <div v-if="linking" ref="linkRow" class="border-b border-hair px-3 pt-2" @keydown.esc.stop.prevent="closeLink" @keydown.enter="($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), applyLink())">
      <FormRow>
        <FormField :label="t('editor.linkAddress')" :error="addressError"><TextInput v-model="address" dir="ltr" autocomplete="off" inputmode="url" /></FormField>
        <FormActions>
          <AppButton @click="applyLink()">{{ t('editor.linkSet') }}</AppButton>
          <AppButton v-if="currentLink(state)" @click="removeLink">{{ t('editor.linkRemove') }}</AppButton>
          <AppButton v-else @click="closeLink">{{ t('action.cancel') }}</AppButton>
        </FormActions>
      </FormRow>
    </div>
    <div v-if="described !== undefined" class="border-b border-hair px-3 pt-2" @keydown.esc.stop.prevent="describedIt" @keydown.enter="($event.target as HTMLElement).tagName === 'INPUT' && ($event.preventDefault(), describedIt())">
      <FormRow>
        <FormField :label="t('editor.pictureText')" :hint="t('editor.pictureHint')"><TextInput v-model="description" dir="auto" autocomplete="off" /></FormField>
        <FormActions><AppButton @click="describedIt">{{ t('editor.pictureDone') }}</AppButton></FormActions>
      </FormRow>
    </div>
    <div ref="page" />
    <div class="px-3 text-sm wrap-anywhere">
      <p role="status">{{ progress }}</p>
      <div role="alert" class="font-bold text-accent">
        <p v-if="blocked">{{ t('editor.pictureWait') }}</p>
        <p v-for="(problem, i) in problems" :key="i">{{ problem }}</p>
      </div>
      <p v-if="noted" class="text-muted">{{ t('editor.pictureNote') }}</p>
    </div>
    <MentionList v-if="typed && place" ref="chooser" :place="place" :query="typed.query" :left="at.left" :top="at.top" @choose="choose" />
  </div>
</template>
