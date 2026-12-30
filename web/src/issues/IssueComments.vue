<script setup lang="ts">
import { nextTick, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { usePart } from '../app/changes'
import { useDates } from '../app/dates'
import { focusInView, showMore } from '../app/focus'
import PersonPicture from '../people/PersonPicture.vue'
import type { Doc } from '../richtext/doc'
import RichText from '../richtext/RichText'
import { toEditor } from '../richtext/schema'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import AppIcon from '../ui/AppIcon.vue'
import EmptyState from '../ui/EmptyState.vue'
import IconButton from '../ui/IconButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import CommentForm from './CommentForm.vue'
import { usePaged } from './paged'
import { useReaders } from './readers'
import { useRuleMark } from './ruleMark'

type Comment = Schemas['Comment']
const props = defineProps<{ issue: string; can: (key: string) => boolean }>()
/** A comment was added, edited or deleted, which updates the issue too. */
const emit = defineEmits<{ changed: [] }>()
const PATH = '/rest/api/3/issue/{issueIdOrKey}/comment'
const ONE = `${PATH}/{id}` as const
const { t } = useI18n()
const { formatTime } = useDates()
const { note } = useReaders()
const ruleMark = useRuleMark()
const session = useSessionStore()
const root = useTemplateRef<HTMLElement>('root')

const { items, total, failed, load, renew, drop } = usePaged<Comment>(async (startAt) => {
  const { data } = await api.GET(PATH, { params: { path: { issueIdOrKey: props.issue }, query: { startAt, maxResults: 50 } } })
  return data && { values: data.comments, total: data.total }
})

// The server checks this again.
const me = () => session.user?.accountId
const canEdit = (c: Comment) => props.can('EDIT_OWN_COMMENTS') && c.author?.accountId === me() && toEditor(c.body as Doc) !== null
const canDelete = (c: Comment) => props.can('DELETE_ALL_COMMENTS') || (props.can('DELETE_OWN_COMMENTS') && c.author?.accountId === me())

const route = useRoute()
onMounted(async () => {
  // A notification can link to a comment beyond the first page.
  const anchor = route.hash
  await load()
  if (!/^#comment-\d+$/.test(anchor)) return
  while (root.value && route.hash === anchor && !failed.value) {
    await nextTick()
    const target = root.value?.querySelector<HTMLElement>(anchor)
    if (document.activeElement !== document.body && document.activeElement?.tagName !== 'H1') return
    if (target) {
      focusInView(target)
      return
    }
    const before = items.value?.length ?? 0
    if (before >= total.value) return
    await load()
    if (items.value?.length === before) return
  }
})

/** Moves the focus on when what had it is gone. */
async function focus(selector: string) {
  await nextTick()
  root.value?.querySelector<HTMLElement>(selector)?.focus()
}

// A move can add a comment too.
defineExpose({ reload: () => load(true) })

/** Whether the server refused the role or group. */
const refused = (error: unknown) => ((error as { errors?: Record<string, string> } | undefined)?.errors?.visibility ? 'readers' : false)

const adding = ref(false)
async function add(body: Doc, visibility?: Schemas['Visibility']) {
  try {
    const { data, error } = await api.POST(PATH, { params: { path: { issueIdOrKey: props.issue } }, body: { body, ...(visibility && { visibility }) } })
    if (!data) return refused(error)
  } catch {
    return false
  }
  void load(true) // everything up to the new one, which is the last
  emit('changed')
  return true
}
function stopAdding() {
  adding.value = false
  void focus('[data-add]')
}

const editing = ref<string>()
usePart(() => renew(() => !!editing.value || removing.value))
async function edit(comment: Comment, body: Doc, visibility?: Schemas['Visibility']) {
  // The server keeps what isn't sent, and null opens the comment to everyone.
  const change = visibility === comment.visibility ? {} : { visibility: (visibility ?? null) as Schemas['Visibility'] }
  try {
    const { data, error } = await api.PUT(ONE, { params: { path: { issueIdOrKey: props.issue, id: comment.id! } }, body: { body, ...change } })
    if (!data) return refused(error)
    items.value = items.value?.map((c) => (c.id === comment.id ? data : c))
  } catch {
    return false
  }
  emit('changed')
  return true
}
function stopEditing(comment: Comment) {
  editing.value = undefined
  void focus(`[data-comment="${comment.id}"] [data-edit-comment]`)
}

const removing = ref(false)
const chosen = ref<Comment>()
const removeFailed = ref(false)
const busy = ref(false)
function startRemoving(comment: Comment) {
  chosen.value = comment
  removeFailed.value = false
  removing.value = true
}
async function remove() {
  const comment = chosen.value
  if (busy.value || !comment) return
  busy.value = true
  removeFailed.value = false
  try {
    const { response } = await api.DELETE(ONE, { params: { path: { issueIdOrKey: props.issue, id: comment.id! } } })
    // 404: it was deleted somewhere else, which is just as good.
    if (response.ok || response.status === 404) {
      removing.value = false
      await nextTick() // the dialog gives the focus back to a button that goes now
      drop(comment)
      emit('changed')
      void focus('[data-add]')
    } else removeFailed.value = true
  } catch {
    removeFailed.value = true
  }
  busy.value = false
}
</script>

<template>
  <div ref="root">
    <ul v-if="items?.length" class="mb-4">
      <li v-for="comment in items" :key="comment.id" :data-comment="comment.id" class="border-b border-hair py-3 first:pt-0">
        <div class="-me-3 mb-1 flex min-h-11 items-center">
          <p :id="`comment-${comment.id}`" class="min-w-0 grow wrap-anywhere">
            <PersonPicture :person="comment.author" /><bdi class="font-bold">{{ comment.author?.displayName }}</bdi>
            <span class="ms-2 text-sm text-muted">{{ formatTime(comment.created!) }}<template v-if="comment.updated !== comment.created"> · {{ t('comment.edited', { date: formatTime(comment.updated!) }) }}</template></span>
            <span v-if="comment.automation" data-by-rule class="block text-sm">{{ ruleMark(comment.automation) }}</span>
            <span v-if="comment.visibility" data-limited class="flex items-start gap-1 text-sm font-bold"><AppIcon name="lock" /><span class="min-w-0">{{ note(comment.visibility) }}</span></span>
          </p>
          <template v-if="editing !== comment.id">
            <IconButton v-if="canEdit(comment) && !editing" data-edit-comment icon="edit" :label="t('comment.edit')" :aria-describedby="`comment-${comment.id}`" @click="editing = comment.id" />
            <IconButton v-if="canDelete(comment)" icon="trash" :label="t('comment.delete')" :aria-describedby="`comment-${comment.id}`" @click="startRemoving(comment)" />
          </template>
        </div>
        <CommentForm v-if="editing === comment.id" :issue="issue" :doc="comment.body as Doc" :readers="comment.visibility" :action="t('action.save')" :save="(body, readers) => edit(comment, body, readers)" @close="stopEditing(comment)" />
        <RichText v-else :doc="comment.body as Doc" />
      </li>
    </ul>
    <EmptyState v-if="failed" class="mb-4" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!items" />
    <p v-else-if="items.length === 0" class="mb-4 text-muted">{{ t('comment.none') }}</p>
    <AppButton v-else-if="items.length < total" class="mb-4" @click="showMore(() => root?.querySelector('ul'), load)">{{ t('activity.more') }}</AppButton>

    <CommentForm v-if="adding" :issue="issue" :action="t('comment.add')" :save="add" @close="stopAdding" />
    <div v-else-if="can('ADD_COMMENTS')"><AppButton data-add @click="adding = true">{{ t('comment.add') }}</AppButton></div>

    <AppDialog v-model:open="removing" :title="t('comment.deleteTitle')">
      <p>{{ t('comment.deleteText') }}</p>
      <div role="alert"><p v-if="removeFailed" class="mt-3 font-bold text-accent">{{ t('error.connection') }}</p></div>
      <template #footer>
        <AppButton @click="removing = false">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" @click="remove">{{ t('action.delete') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
