<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { usePart } from '../app/changes'
import { focusError, showMore } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import IssueRow from './IssueRow.vue'
import { levels, typesByLevel, type TypeAt } from './levels'
import { useNames } from './names'
import type { Errors, Fields } from './useIssue'

// The sub-tasks of an issue, or the issues in an epic. An epic can have many, so
// those come in pages of their own.
const props = defineProps<{ issue: string; fields: Fields; canCreate: boolean; /** Loads the issue again. */ refresh: () => Promise<unknown> }>()
const { t } = useI18n()
const name = useNames()
const list = useTemplateRef<HTMLElement>('list')
const isEpic = computed(() => props.fields.issuetype?.hierarchyLevel === levels.epic)
const title = computed(() => t(isEpic.value ? 'parent.inEpic' : 'parent.subtasks'))
const adds = computed(() => t(isEpic.value ? 'parent.addIssue' : 'parent.addSubtask'))

type Child = Pick<Schemas['LinkedIssue'], 'id' | 'key' | 'fields'>
const inEpic = shallowRef<Child[]>([])
const next = ref<string>()
const status = ref<'loading' | 'ready' | 'failed'>('loading')
const children = computed<Child[]>(() => isEpic.value ? inEpic.value : props.fields.subtasks ?? [])
const finished = computed(() => children.value.filter((c) => c.fields?.status?.statusCategory?.key === 'done').length)

let latest = 0
const read = async (nextPageToken?: string) => (await api.GET('/rest/software/1.0/epic/{epicIdOrKey}/issue', {
  params: { path: { epicIdOrKey: props.issue } },
  // The contract types fields as empty objects. Send their names.
  querySerializer: () => String(new URLSearchParams({ maxResults: '50', fields: 'summary,status,issuetype', ...(nextPageToken && { nextPageToken }) })),
})).data
async function load(more = false) {
  const mine = ++latest
  status.value = 'loading'
  try {
    const data = await read(more ? next.value : undefined)
    if (mine !== latest) return
    if (!data?.issues) throw new Error()
    inEpic.value = (more ? inEpic.value : []).concat(data.issues as Child[])
    next.value = data.isLast ? undefined : data.nextPageToken
    status.value = 'ready'
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
/** The first page again, or what is shown if that is more. */
async function renew() {
  const before = inEpic.value
  if (!isEpic.value || status.value !== 'ready') return
  const mine = latest
  let fresh: Child[] = []
  let token: string | undefined
  do {
    const data = await read(token).catch(() => undefined)
    if (!data?.issues) return
    fresh = fresh.concat(data.issues as Child[])
    token = data.isLast ? undefined : data.nextPageToken
  } while (token && fresh.length < before.length)
  if (mine !== latest) return
  inEpic.value = fresh
  next.value = token
}
usePart(renew)
watch(isEpic, (epic) => {
  if (epic) void load()
}, { immediate: true })

/** The types for a child. Undefined if they couldn't be read. */
const types = shallowRef<TypeAt[]>()
const typesFailed = ref(false)
const fitting = computed(() => (props.canCreate && types.value?.filter((x) => x.level === (isEpic.value ? levels.standard : levels.subtask))) || [])
async function loadTypes() {
  types.value = await typesByLevel(props.fields.project?.id ?? '')
  typesFailed.value = !types.value
}
watch(() => props.canCreate, (can) => {
  if (can && !types.value) void loadTypes()
}, { immediate: true })

const open = ref(false)
const type = ref('')
const summary = ref('')
const errors = ref<Errors>({})
const error = ref('')
const busy = ref(false)
function start() {
  type.value = fitting.value[0]!.id
  summary.value = error.value = ''
  errors.value = {}
  open.value = true
}
async function add() {
  if (busy.value) return
  const text = summary.value.trim()
  error.value = ''
  errors.value = !text ? { summary: t('issue.summaryMissing') } : [...text].length > 255 ? { summary: t('issue.summaryTooLong') } : {}
  if (errors.value.summary) return focusError('#child-form')
  busy.value = true
  try {
    const { data, error: refused } = await api.POST('/rest/api/3/issue', {
      body: { fields: { project: { id: props.fields.project!.id }, issuetype: { id: type.value }, parent: { key: props.issue }, summary: text } },
    })
    if (data?.key) {
      await (isEpic.value ? load() : props.refresh())
      open.value = false
    } else error.value = Object.keys((refused as Schemas['ErrorCollection'] | undefined)?.errors ?? {}).length ? 'parent.moreFields' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section v-if="isEpic || children.length || fitting.length || typesFailed" class="min-w-0" :aria-label="title">
    <h2 class="flex min-h-11 items-center text-lg">{{ title }}</h2>
    <p v-if="!isEpic && children.length" class="text-muted">{{ t('parent.done', { finished, count: children.length }) }}</p>
    <ul v-if="children.length" ref="list" class="mb-3">
      <li v-for="child in children" :key="child.id" class="flex items-center border-b border-hair py-2"><IssueRow :id="`child-${child.id}`" :issue="child" /></li>
    </ul>
    <template v-if="isEpic">
      <LoadingSpinner v-if="status === 'loading'" />
      <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load(children.length > 0)">{{ t('error.retry') }}</AppButton></EmptyState>
      <p v-else-if="!children.length" class="mb-3 text-muted">{{ t('parent.none') }}</p>
    </template>
    <div class="flex flex-wrap gap-3">
      <AppButton v-if="isEpic && status === 'ready' && children.length && next" @click="showMore(() => list, () => load(true))">{{ t('activity.more') }}</AppButton>
      <AppButton v-if="fitting.length" @click="start">{{ adds }}</AppButton>
    </div>
    <EmptyState v-if="!fitting.length && typesFailed" :title="t('issue.choicesFailed')"><AppButton @click="loadTypes">{{ t('error.retry') }}</AppButton></EmptyState>

    <AppDialog v-model:open="open" :title="adds" :dirty="!!summary">
      <form v-if="open" id="child-form" class="wrap-anywhere" novalidate @submit.prevent="add">
        <FormField v-if="fitting.length > 1" :label="t('issue.type') + ' *'"><SelectInput v-model="type" :options="fitting.map((x) => ({ value: x.id, label: name('type', x.name) }))" /></FormField>
        <FormField :label="t('issue.summary') + ' *'" :error="errors.summary"><TextInput v-model="summary" dir="auto" autocomplete="off" /></FormField>
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="child-form" variant="primary">{{ t('action.create') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
