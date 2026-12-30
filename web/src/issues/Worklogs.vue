<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { usePart } from '../app/changes'
import { readTime, useDates } from '../app/dates'
import { catchFocus, focusError, showMore } from '../app/focus'
import PersonPicture from '../people/PersonPicture.vue'
import { isBlank, textLength, type Doc } from '../richtext/doc'
import RichText from '../richtext/RichText'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import { toEditor } from '../richtext/schema'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import DateTimeInput from '../ui/DateTimeInput.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import CommentReaders from './CommentReaders.vue'
import { duration, seconds } from './duration'
import { usePaged } from './paged'
import { useReaders } from './readers'

type Work = Schemas['Worklog']
const props = defineProps<{ issue: string; can: (key: string) => boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const { formatTime } = useDates()
const { note } = useReaders()
const session = useSessionStore()
const path = '/rest/api/3/issue/{issueIdOrKey}/worklog'
const one = `${path}/{id}` as const
const root = useTemplateRef<HTMLElement>('root')
const { items, total, failed, load, renew } = usePaged<Work>(async startAt => {
  const { data, response } = await api.GET(path, { params: { path: { issueIdOrKey: props.issue }, query: { startAt, maxResults: 50 } } })
  if (response.status === 404) emit('changed')
  return data && { values: data.worklogs, total: data.total }
})
onMounted(() => load())
usePart(() => renew(() => open.value))

function allowed(action: string, entry: Work) {
  return props.can(action + '_ALL_WORKLOGS') || (entry.author?.accountId === session.user?.accountId && props.can(action + '_OWN_WORKLOGS'))
}

const open = ref(false)
const busy = ref(false)
const deleting = ref(false)
const entry = shallowRef<Work>()
const spent = ref('')
const started = ref('')
let initialStart = ''
const comment = shallowRef<Doc | null>(null)
const readers = shallowRef<Schemas['Visibility']>()
const adjust = ref('auto')
const amount = ref('')
const errors = ref<Record<string, string>>({})
const snapshot = () => JSON.stringify([spent.value, started.value, comment.value, readers.value, adjust.value, amount.value])
const before = ref('')
const title = computed(() => t(deleting.value ? 'work.delete' : entry.value ? 'work.edit' : 'work.add'))
const modes: Record<string, string> = { auto: 'work.auto', leave: 'work.leave', new: 'work.new', manual: 'work.manual' }
const choices = computed(() => ['auto', 'leave', 'new', ...(entry.value && !deleting.value ? [] : ['manual'])].map(value => ({ value, label: t(modes[value]!) })))

function start(item?: Work, remove = false) {
  entry.value = item
  deleting.value = remove
  spent.value = duration(item?.timeSpentSeconds)
  const date = item?.started ? readTime(item.started) : new Date()
  started.value = new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
  initialStart = started.value
  comment.value = item?.comment as Doc ?? null
  readers.value = item?.visibility
  adjust.value = 'auto'
  amount.value = ''
  errors.value = {}
  before.value = snapshot()
  open.value = true
}

async function submit() {
  if (busy.value) return
  const wrong: Record<string, string> = {}
  if (!deleting.value) {
    if (!seconds(spent.value)) wrong.spent = t('work.invalid')
    if (Number.isNaN(Date.parse(started.value))) wrong.started = t('custom.dateTime')
    if (textLength(comment.value) > 32767) wrong.comment = t('comment.tooLong')
  }
  const mode = adjust.value as 'new' | 'manual' | 'leave' | 'auto'
  if (['new', 'manual'].includes(mode) && seconds(amount.value) == null) wrong.amount = t('work.invalid')
  errors.value = wrong
  if (Object.keys(wrong).length) return focusError('#work-form')
  busy.value = true
  try {
    const item = entry.value
    const query = { adjustEstimate: mode, ...(mode === 'new' && { newEstimate: amount.value }),
      ...(mode === 'manual' && (deleting.value ? { increaseBy: amount.value } : { reduceBy: amount.value })) }
    const params = { path: { issueIdOrKey: props.issue, id: item?.id ?? '' }, query }
    const body = {
      timeSpent: spent.value,
      ...((!item || started.value !== initialStart) && { started: new Date(started.value).toISOString() }),
      comment: comment.value && !isBlank(comment.value) ? comment.value : null,
      ...(readers.value !== item?.visibility && { visibility: (readers.value ?? null) as Schemas['Visibility'] }),
    }
    const { response, error } = deleting.value ? await api.DELETE(one, { params })
      : item ? await api.PUT(one, { params, body }) : await api.POST(path, { params, body })
    if (!response.ok) {
      const fields = (error as { errors?: Record<string, string> } | undefined)?.errors
      if (fields?.visibility) errors.value.readers = t('comment.limitRefused')
      else if (fields?.comment) errors.value.comment = t('issue.refused')
      else errors.value.form = t(response.status === 404 ? 'work.missing' : 'issue.saveFailed')
      return focusError('#work-form')
    }
    open.value = false
    emit('changed')
    items.value = undefined
    void load()
    void catchFocus(() => root.value?.querySelector('h3'))
  } catch {
    errors.value.form = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section ref="root" class="mt-6 border-t border-rule pt-4">
    <h3 tabindex="-1" class="mb-2 font-bold tracking-normal normal-case">{{ t('work.title') }}</h3>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="items = undefined; load()">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!items" />
    <p v-else-if="!items.length" class="mb-3 text-muted">{{ t('work.empty') }}</p>
    <template v-else>
      <ul>
        <li v-for="item in items" :key="item.id" class="mb-3 border-b border-hair pb-2 wrap-anywhere">
          <p :id="'work-' + item.id"><PersonPicture :person="item.author" /><bdi class="font-bold">{{ item.author?.displayName }}</bdi> · {{ formatTime(item.started!) }} · <bdi>{{ duration(item.timeSpentSeconds) }}</bdi></p>
          <p v-if="item.visibility" class="text-sm">{{ note(item.visibility) }}</p>
          <RichText v-if="item.comment" :doc="item.comment as Doc" />
          <div class="mt-1 flex flex-wrap gap-2">
            <AppButton v-if="allowed('EDIT', item) && toEditor(item.comment as Doc ?? null) !== null" :aria-describedby="'work-' + item.id" @click="start(item)">{{ t('work.edit') }}</AppButton>
            <AppButton v-if="allowed('DELETE', item)" :aria-describedby="'work-' + item.id" @click="start(item, true)">{{ t('work.delete') }}</AppButton>
          </div>
        </li>
      </ul>
      <AppButton v-if="items.length < total" @click="showMore(() => root?.querySelector('ul'), load)">{{ t('activity.more') }}</AppButton>
    </template>
    <AppButton v-if="can('WORK_ON_ISSUES')" @click="start()">{{ t('work.add') }}</AppButton>
    <AppDialog :open="open" :title="title" :dirty="snapshot() !== before" @update:open="!busy && (open = $event)">
      <form v-if="open" id="work-form" novalidate @submit.prevent="submit">
        <p v-if="deleting" class="mb-4">{{ t('work.confirm') }} <bdi>{{ spent }}</bdi> · {{ formatTime(entry!.started!) }}</p>
        <template v-else>
          <FormField :label="t('work.timeSpent')" :hint="t('work.hint')" :error="errors.spent"><TextInput v-model="spent" dir="ltr" /></FormField>
          <FormField :label="t('work.started')" :error="errors.started"><DateTimeInput v-model="started" /></FormField>
          <FormField :label="t('comment.text')" :error="errors.comment"><RichTextEditor v-model="comment" :place="{ issueKey: issue }" /></FormField>
          <CommentReaders v-model="readers" :issue="issue" :before="entry?.visibility" work :error="errors.readers" />
        </template>
        <FormField :label="t('work.remainingEstimate')" :hint="t('work.shared')"><SelectInput v-model="adjust" :options="choices" /></FormField>
        <FormField v-if="adjust === 'manual' || adjust === 'new'" :label="t(adjust === 'new' ? 'work.replace' : deleting ? 'work.increase' : 'work.reduce')" :hint="t('work.hint')" :error="errors.amount"><TextInput v-model="amount" dir="ltr" /></FormField>
        <p role="alert" class="font-bold text-accent">{{ errors.form }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="work-form" :variant="deleting ? 'danger' : 'primary'">{{ t(deleting ? 'action.delete' : 'action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
