<script setup lang="ts">
import { computed, nextTick, provide, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import ArchiveDialog from '../archive/ArchiveDialog.vue'
import ArchiveNotice from '../archive/ArchiveNotice.vue'
import { archiveIssue } from '../archive/archive'
import { usePermissions } from '../projects/permissions'
import { catchFocus, pageHeading } from '../app/focus'
import { useChanges, useParts } from '../app/changes'
import { useUnsavedInside } from '../app/unsaved'
import { useDates } from '../app/dates'
import { pageTitle } from '../app/title'
import PersonPicture from '../people/PersonPicture.vue'
import RichText from '../richtext/RichText'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import { textLength, type Doc } from '../richtext/doc'
import { picturesKey } from '../richtext/pictures'
import { toEditor } from '../richtext/schema'
import ScreenTabs from './ScreenTabs.vue'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import { useTypeStatus } from './useTypeStatus'
import FormField from '../ui/FormField.vue'
import InlineEdit from '../ui/InlineEdit.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import CustomControl from './CustomControl.vue'
import CustomField from './CustomField.vue'
import { isPartField, partField, partLabels, partOptions, type PartField } from './customFields'
import { useIssueMetadata } from './useIssueMetadata'
import Development from './Development.vue'
import ProgramCards from './ProgramCards.vue'
import IssueAttachments from './IssueAttachments.vue'
import { duration, seconds } from './duration'
import IssueActivity from './IssueActivity.vue'
import IssueChildren from './IssueChildren.vue'
import IssueLinks from './IssueLinks.vue'
import IssueParent from './IssueParent.vue'
import { levels } from './levels'
import { openBlockers } from './links'
import TellPeople from './TellPeople.vue'
import TransitionDialog from './TransitionDialog.vue'
import UnavailableMoves from './UnavailableMoves.vue'
import IssueDialog from './IssueDialog.vue'
import Votes from './Votes.vue'
import Watchers from './Watchers.vue'
import SecurityTag from './SecurityTag.vue'
import TypeName from './TypeName.vue'
import PriorityName from './PriorityName.vue'
import SprintField from './SprintField.vue'
import StatusTag from './StatusTag.vue'
import { useChoices, type Option } from './choices'
import { useNames } from './names'
import { useIssue, type Fields } from './useIssue'

// The page of a ticket, and what the dialog over a board shows of it. There the
// dialog names the ticket, and the address belongs to the board.
const props = defineProps<{ ticket?: string }>()
/** `changed` is for the board behind the dialog. */
const emit = defineEmits<{ changed: [] }>()
const dirty = defineModel<boolean>('dirty', { default: false })
const { t } = useI18n()
const { formatDate, formatTime } = useDates()
const name = useNames()
const { option, person, nobody, people, reporters } = useChoices()
const route = useRoute()
const router = useRouter()
const wanted = computed(() => props.ticket ?? String(route.params.key))
const unsaved = useUnsavedInside()
watch(unsaved, (now) => (dirty.value = now))
const { status, id, number, fields, screen, inBacklog, hasPlace, archive, load, refresh, save: saveFields, saveStatus } = useIssue(() => wanted.value)
const { can, failed, missing, loadPermissions } = usePermissions('issueKey', () => status.value === 'ready' ? id.value : undefined)
provide(picturesKey, { issue: () => id.value, files: () => fields.value.attachment ?? [], canAdd: () => can('CREATE_ATTACHMENTS'), changed: refresh })
watch(missing, (gone) => {
  if (gone) status.value = 'missing'
})
// A scheme can allow the assignee and the reporter more, and nobody can change what is archived.
watch([() => [fields.value.assignee?.accountId, fields.value.reporter?.accountId, archive.value?.at].join(), id, status], ([people, key, now], [before, oldKey, old]) => {
  if (now === 'ready' && old === now && key === oldKey && people !== before) void loadPermissions()
})
// What others change. While something is typed or chosen here, the page stays as it is.
const article = useTemplateRef<HTMLElement>('article')
const readParts = useParts()
// Closed dialogs have forms too.
const held = () => unsaved.value || editingAll.value || archiving.value || [...article.value?.querySelectorAll('form') ?? []].some((form) => form.checkVisibility())
  || document.querySelectorAll('dialog[open]').length > (props.ticket ? 1 : 0)
const related = computed(() => new Set([number.value, fields.value.parent?.id, ...(fields.value.subtasks ?? []).map((s) => s.id),
  ...(fields.value.issuelinks ?? []).map((l) => (l.inwardIssue ?? l.outwardIssue)?.id)]))
useChanges(
  ({ project, issues }) => project === fields.value.project?.id && (!issues || level.value === levels.epic) || !!issues?.some((i) => related.value.has(i)),
  () => status.value !== 'ready' || held(),
  async () => {
    if (!await refresh(held)) {
      if (status.value === 'missing') return true
      if (held()) return false
      throw new Error()
    }
    await readParts()
    return true
  },
)
// The page that lists the issue. With sprints, a finished one may have none.
const listed = computed(() => {
  if (fields.value.sprint?.state === 'future') return { path: '/backlog', text: 'sprint.planned' }
  if (inBacklog.value) return { path: '/backlog', text: 'backlog.inBacklog' }
  if (!hasPlace.value) return
  return { path: '/board', text: 'backlog.onBoard' }
})
const blockers = computed(() => openBlockers(fields.value.issuelinks))
const canEdit = computed(() => can('EDIT_ISSUES'))
const level = computed(() => fields.value.issuetype?.hierarchyLevel ?? levels.standard)
const editable = computed(() => toEditor(fields.value.description) !== null)
const description = ref<Doc | null>(null)
const editingAll = ref(false)
const parts = ['first', 'text', 'rest'] as const

const { showEmpty, editMetadata, loadMetadata, metadata, metaFailed, members, empty, visible } =
  useIssueMetadata(() => status.value === 'ready' ? id.value : '', fields, canEdit, screen)

function reveal() {
  showEmpty.value = true
  void catchFocus(() => document.querySelector<HTMLElement>('[data-empty] [data-edit]'))
}

// An old link can have a key from before the project's key changed.
watch([status, id], () => {
  editingAll.value = false
  if (!props.ticket && status.value === 'ready' && id.value !== route.params.key) void router.replace({ path: `/browse/${id.value}`, query: route.query, hash: route.hash })
})
watch([status, id, () => fields.value.summary, () => route.path], () => {
  if (!props.ticket) pageTitle.value = status.value === 'ready' ? `${id.value} ${fields.value.summary}` : ''
})
let first = ''
watch([status, fields, inBacklog, archive], () => {
  const now = status.value === 'ready' ? JSON.stringify([fields.value, inBacklog.value, archive.value]) : status.value
  if (!first && status.value === 'ready') first = now
  else if (first && now !== first) emit('changed')
})
// The heading had focus while the page was loading. Its replacement takes it.
watch(status, async () => {
  const hadFocus = document.activeElement?.tagName === 'H1'
  await nextTick()
  if (hadFocus) pageHeading()?.focus({ preventScroll: true })
})

// What is being typed or chosen, by field. An editor fills its own when it opens.
const draft = ref<Record<string, string>>({})
const choices = ref<Record<string, Option[]>>({})
const choicesFailed = ref<Record<string, boolean>>({})

async function save(changed: Partial<Fields>) {
  const project = fields.value.project?.key
  const errors = await saveFields(changed)
  if (!errors) await leaveIfHidden(project)
  return errors
}
/** A change can end our own access. Say so instead of "not found". */
async function leaveIfHidden(project?: string) {
  if (status.value !== 'missing' || !project) return
  await nextTick()
  await router.replace({ path: '/projects/' + project, query: { accessLost: '1' } })
}

async function store(changed: Partial<Fields>) {
  const errors = await save(changed)
  if (errors) return t(Object.keys(changed).some(k => errors[k]) ? 'issue.refused' : 'issue.saveFailed')
}

function saveSummary() {
  const summary = draft.value.summary!.trim()
  if (!summary) return Promise.resolve(t('issue.summaryMissing'))
  if ([...summary].length > 255) return Promise.resolve(t('issue.summaryTooLong'))
  return store({ summary })
}
function saveDescription() {
  if (textLength(description.value) > 32767) return Promise.resolve(t('issue.descriptionTooLong'))
  return store({ description: description.value })
}
const saveLabels = () => store({ labels: draft.value.labels!.split(/\s+/).filter(Boolean) })
const estimates = ['originalEstimate', 'remainingEstimate'] as const
function saveEstimate(key: typeof estimates[number]) {
  const value = draft.value[key]
  if (value && seconds(value) == null) return Promise.resolve(t('work.invalid'))
  return store({ timetracking: { [key]: value || null } })
}
const saveDueDate = () => store({ duedate: draft.value.duedate || null })

/** Opens a list with the current choice, then fetches the others. */
async function startChoosing(field: string, current: Option, fetchAll: () => Promise<Option[] | undefined>) {
  draft.value[field] = current.value
  choices.value[field] = [current]
  choicesFailed.value[field] = false
  const all = await fetchAll()
  if (all) choices.value[field] = all
  else choicesFailed.value[field] = true
}
const chosen = ref<Partial<Record<PartField, Option[]>>>({})
async function saveParts(field: PartField) {
  const list = chosen.value[field] ?? []
  const errors = await save({ [field]: list.map((c) => ({ id: c.value })) })
  if (errors) return t(errors[field] ? list.length ? 'issue.refused' : 'screens.missing' : 'issue.saveFailed')
}
const choiceHint = (field: string) => (choicesFailed.value[field] ? t('issue.loadChoicesFailed') : undefined)

const { choices: typeStatuses, target: typeStatus, problem: typeProblem } = useTypeStatus(() => fields.value, () => draft.value.issuetype)
type Listed = 'issuetype' | 'priority'
const startListed = (field: Listed) => startChoosing(field, option(field === 'issuetype' ? 'type' : field, fields.value[field]), async () => (await editMetadata())?.[field])
async function saveListed(field: Listed) {
  if (field === 'issuetype' && typeProblem.value) return typeProblem.value
  const errors = await save({ [field]: { id: draft.value[field], ...(field === 'issuetype' && typeStatus.value && { statusId: typeStatus.value }) } })
  if (errors) return t(errors.parent || field === 'issuetype' && errors.issuetype ? 'parent.typeRefused' : errors[field] ? 'issue.refused' : 'issue.saveFailed')
}

const choicePriority = (field: string) => choices.value[field]?.find((o) => o.value === draft.value[field])?.priority
const moveDialog = useTemplateRef('moveDialog')
// In a v-for, so this is a list.
const activity = useTemplateRef<{ reload: () => void }[]>('activity')
let screened: string[] = []
const noMoves = ref(false)
function startStatus() {
  noMoves.value = false
  screened = []
  // The others are moves, whose IDs could be the same as this status's.
  const current = { ...option('status', fields.value.status), value: '' }
  return startChoosing('status', current, async () => {
    try {
      const { data } = await api.GET('/rest/api/3/issue/{issueIdOrKey}/transitions', { params: { path: { issueIdOrKey: id.value } } })
      screened = data?.transitions?.filter(m => m.hasScreen).map(m => m.id!) ?? []
      noMoves.value = data?.transitions?.length === 0
      if (data?.transitions) return [current, ...data.transitions.map((s) => option('status', s))]
    } catch {
      return
    }
  })
}
async function storeStatus() {
  const move = draft.value.status!
  if (!screened.includes(move) && !await saveStatus(move)) return t('issue.saveFailed')
}
async function refreshAfterMove() {
  if (!await refresh() && status.value !== 'missing') status.value = 'failed'
}
async function askForFields() {
  const move = draft.value.status!
  if (screened.includes(move) && await moveDialog.value?.show(id.value, fields.value, move)) {
    const project = fields.value.project?.key
    await refreshAfterMove()
    activity.value?.[0]?.reload()
    await leaveIfHidden(project)
  }
}

// Sub-tasks go along with their parent.
const canArchive = computed(() => can('ADMINISTER_PROJECTS') && !archive.value && (level.value !== levels.subtask || !fields.value.parent))
const archiving = ref(false)
const away = ref(true)
function startArchiving(put: boolean) {
  away.value = put
  archiving.value = true
}
async function archived() {
  await refreshAfterMove()
  activity.value?.[0]?.reload()
  void catchFocus(() => document.querySelector<HTMLElement>('[data-archived]') ?? pageHeading())
}

function startAssignee() {
  const current = fields.value.assignee
  return startChoosing('assignee', current ? person(current) : nobody(), () => people(fields.value.project?.id ?? '', current, id.value))
}
function startReporter() {
  const current = fields.value.reporter
  return startChoosing('reporter', current ? person(current) : nobody(), () => reporters(current))
}
const saveSecurity = () => store({ security: draft.value.security ? { id: draft.value.security } : null })
const saveReporter = () => store({ reporter: { accountId: draft.value.reporter } })
const saveAssignee = () => store({ assignee: draft.value.assignee ? { accountId: draft.value.assignee } : null })
</script>

<template>
  <template v-if="status !== 'ready'">
    <PageHeader :title="status === 'missing' ? t('issue.notFound') : wanted" />
    <LoadingSpinner v-if="status === 'loading'" />
    <p v-else-if="status === 'missing'" class="max-w-prose">{{ t('issue.notFoundText') }}</p>
    <EmptyState v-else :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  </template>

  <article v-else ref="article" :key="id" class="issue-layout">
    <div class="issue-main min-w-0">
      <div class="mb-2 flex flex-wrap items-center gap-x-4 gap-y-2">
        <p v-if="!ticket" class="min-w-0 grow font-bold text-muted"><bdi>{{ id }}</bdi></p>
        <RouterLink v-if="listed && !ticket" class="inline-flex min-h-11 items-center font-bold text-accent underline"
          :to="{ path: listed.path, query: { project: fields.project?.key } }">
          {{ t(listed.text) }}
        </RouterLink>
        <TellPeople v-if="can('ADD_COMMENTS')" :key="id" :issue="id" />
        <AppButton v-if="canEdit" @click="editingAll = true">{{ t('issue.editAll') }}</AppButton>
        <AppButton v-if="canArchive" @click="startArchiving(true)">{{ t('archive.start') }}</AppButton>
      </div>
      <ArchiveNotice v-if="archive" class="mb-3" :at="archive.at" :by="archive.by?.displayName" :can-restore="archive.canRestore && !archive.project" @restore="startArchiving(false)">
        <template v-if="archive.project">
          {{ t('archive.projectIssue') }}
          <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${fields.project?.key}`"><bdi>{{ fields.project?.name }}</bdi></RouterLink>
        </template>
        <template v-else>{{ t('archive.readOnly') }} {{ archive.withParent ? t('archive.withParent') : '' }}</template>
      </ArchiveNotice>
      <EmptyState v-if="failed" :title="t('error.title')"><AppButton @click="loadPermissions">{{ t('error.retry') }}</AppButton></EmptyState>
      <InlineEdit :label="t('issue.summary')" :save="canEdit ? saveSummary : undefined" @start="draft.summary = fields.summary ?? ''">
        <template #heading><PageHeader plain :title="fields.summary ?? ''" /></template>
        <template #editor><TextInput v-model="draft.summary" dir="auto" autocomplete="off" /></template>
      </InlineEdit>
      <div v-if="blockers.length" class="mt-3 flex flex-wrap items-center gap-x-3 rounded border border-rule bg-accent-soft px-3 py-2">
        <p id="blocked" class="font-bold">{{ t('links.blocked') }}</p>
        <ul class="flex min-w-0 flex-wrap gap-x-3" aria-labelledby="blocked">
          <li v-for="blocker in blockers" :key="blocker.id">
            <RouterLink :to="`/browse/${blocker.key}`" :title="blocker.fields?.summary" class="inline-flex min-h-11 items-center font-bold text-accent underline hover:text-accent-hover"><bdi>{{ blocker.key }}</bdi></RouterLink>
          </li>
        </ul>
      </div>
    </div>

    <component :is="part === 'first' ? 'div' : 'section'" v-for="part in parts" :key="part" :class="['issue-' + part, part === 'text' ? 'min-w-0' : 'grid content-start gap-3']"
      :aria-label="part === 'rest' ? t('issue.details') : undefined">
      <InlineEdit v-if="part === 'first'" :label="t('issue.status')" :hint="noMoves ? t('issue.noMoves') : choiceHint('status')" :save="can('TRANSITION_ISSUES') ? storeStatus : undefined" @start="startStatus" @saved="askForFields">
        <StatusTag v-if="fields.status" :status="fields.status" />
        <template #editor><SelectInput v-model="draft.status" :options="choices.status ?? []" /><UnavailableMoves :issue="id" /></template>
      </InlineEdit>
      <InlineEdit v-if="part === 'first' && fields.resolution" :label="t('results.resolution')"><bdi>{{ name('resolution', fields.resolution.name) }}</bdi></InlineEdit>
      <InlineEdit v-if="part === 'rest' && (fields.security || metadata?.order.includes('security'))" :label="t('issue.security')"
        :hint="t(draft.security ? 'security.restricted' : 'security.everyone')" :save="canEdit && metadata?.order.includes('security') ? saveSecurity : undefined"
        @start="draft.security = fields.security?.id ?? ''">
        <SecurityTag v-if="fields.security" :name="fields.security.name" />
        <span v-else>{{ t('security.open') }}</span>
        <template #editor><SearchInput v-model="draft.security" :options="metadata?.security ?? []" /></template>
      </InlineEdit>
      <InlineEdit v-if="part === 'rest'" :label="t('issue.type')" :hint="choiceHint('issuetype')" :save="canEdit ? (() => saveListed('issuetype')) : undefined" @start="startListed('issuetype')">
        <TypeName :type="fields.issuetype" />
        <template #editor>
          <SelectInput v-model="draft.issuetype" :options="choices.issuetype ?? []" />
          <FormField v-if="typeStatuses.length" :label="t('issue.status')"><SelectInput v-model="typeStatus" :options="typeStatuses" /></FormField>
        </template>
      </InlineEdit>
      <ScreenTabs :fields="visible[part]" v-slot="{ includes }">
      <template v-for="(f, n) in visible[part].filter(row => includes(row.key))" :key="f.key">
        <InlineEdit v-if="f.key === 'description'" :class="n > 0 && 'mt-6'" :label="t('issue.description') + (f.required ? ' *' : '')" :save="f.edit && canEdit && editable ? saveDescription : undefined" @start="description = fields.description ?? null">
          <template #heading><h2 class="flex min-h-11 items-center text-lg">{{ t('issue.description') }}{{ f.required ? ' *' : '' }}</h2></template>
          <RichText v-if="fields.description" :doc="fields.description" />
          <p v-else class="text-muted">{{ t('issue.none') }}</p>
          <p v-if="!editable" class="mt-3 text-sm text-muted">{{ t('issue.descriptionLocked') }}</p>
          <template #editor><RichTextEditor v-model="description" :place="{ issueKey: id }" /></template>
        </InlineEdit>
        <InlineEdit v-else-if="f.key === 'assignee'" :label="t('issue.assignee') + (f.required ? ' *' : '')" :hint="choiceHint('assignee')" :save="f.edit && can('ASSIGN_ISSUES') ? saveAssignee : undefined" @start="startAssignee()">
          <template v-if="fields.assignee"><PersonPicture :person="fields.assignee" /><bdi>{{ fields.assignee.displayName }}</bdi></template>
          <span v-else class="text-muted">{{ t('issue.nobody') }}</span>
          <template #editor><SearchInput v-model="draft.assignee" people :options="choices.assignee ?? []" /></template>
        </InlineEdit>
        <InlineEdit v-else-if="f.key === 'priority'" :label="t('issue.priority') + (f.required ? ' *' : '')" :hint="choiceHint('priority')" :save="f.edit && canEdit ? (() => saveListed('priority')) : undefined" @start="startListed('priority')">
          <PriorityName :priority="fields.priority" />
          <template #editor>
            <PriorityName v-if="choicePriority('priority')" :priority="choicePriority('priority')" class="mb-2" />
            <SelectInput v-model="draft.priority" :options="choices.priority ?? []" />
          </template>
        </InlineEdit>
        <InlineEdit v-else-if="f.key === 'labels'" :label="t('issue.labels') + (f.required ? ' *' : '')" :hint="t('issue.labelsHint')" :save="f.edit && canEdit ? saveLabels : undefined" @start="draft.labels = (fields.labels ?? []).join(' ')">
          <span v-if="fields.labels?.length" class="flex flex-wrap gap-1"><bdi v-for="label in fields.labels" :key="label" class="rounded bg-tag px-2">{{ label }}</bdi></span>
          <span v-else class="text-muted">{{ t('issue.none') }}</span>
          <template #editor><TextInput v-model="draft.labels" dir="auto" autocomplete="off" /></template>
        </InlineEdit>
        <InlineEdit v-else-if="isPartField(f.key)" :label="t(partLabels[f.key]) + (f.required ? ' *' : '')" :save="f.edit && canEdit ? (() => saveParts(f.key as PartField)) : undefined" @start="chosen[f.key as PartField] = partOptions(fields[f.key as PartField])">
          <span v-if="fields[f.key]?.length" class="flex flex-wrap gap-1"><bdi v-for="c in fields[f.key]" :key="c.id" class="rounded bg-tag px-2">{{ c.name }}</bdi></span>
          <span v-else class="text-muted">{{ t('issue.none') }}</span>
          <template #editor><CustomControl :model-value="chosen[f.key] ?? []" :field="partField(f.key, metadata?.parts[f.key] ?? [])" :members="[]" @update:model-value="chosen[f.key as PartField] = $event as Option[]" /></template>
        </InlineEdit>
        <div v-else-if="f.key === 'timetracking'" class="grid min-w-0 gap-2">
          <InlineEdit v-for="key in estimates" :key="key" :label="t(key === 'originalEstimate' ? 'work.originalEstimate' : 'work.remainingEstimate')" :hint="t('work.hint')"
            :save="f.edit && canEdit ? () => saveEstimate(key) : undefined" @start="draft[key] = fields.timetracking?.[key] ?? ''">
            <bdi>{{ duration(fields.timetracking?.[key === 'originalEstimate' ? 'originalEstimateSeconds' : 'remainingEstimateSeconds']) || t('issue.none') }}</bdi>
            <template #editor><TextInput v-model="draft[key]" dir="ltr" /></template>
          </InlineEdit>
          <p class="text-sm text-muted">{{ t('work.timeSpent') }}</p>
          <bdi>{{ duration(fields.timetracking?.timeSpentSeconds ?? 0) }}</bdi>
        </div>
        <InlineEdit v-else-if="f.key === 'duedate'" :label="t('issue.dueDate') + (f.required ? ' *' : '')" :save="f.edit && canEdit ? saveDueDate : undefined" @start="draft.duedate = fields.duedate ?? ''">
          <template v-if="fields.duedate">{{ formatDate(fields.duedate) }}</template>
          <span v-else class="text-muted">{{ t('issue.none') }}</span>
          <template #editor><TextInput v-model="draft.duedate" type="date" /></template>
        </InlineEdit>
        <InlineEdit v-else-if="f.key === 'reporter'" :label="t('issue.reporter') + (f.required ? ' *' : '')" :hint="choiceHint('reporter')" :save="f.edit && canEdit ? saveReporter : undefined" @start="startReporter">
          <PersonPicture :person="fields.reporter" /><bdi>{{ fields.reporter?.displayName }}</bdi>
          <template #editor><SearchInput v-model="draft.reporter" people :options="choices.reporter ?? []" /></template>
        </InlineEdit>
        <CustomField v-else-if="f.field" :class="part === 'text' && n > 0 && 'mt-6'" :field="f.field" :required="f.required" :value="fields[f.key]" :members="members" :place="{ issueKey: id }" :save="f.edit && canEdit ? save : undefined" />
      </template>
      </ScreenTabs>
      <IssueParent v-if="part === 'first' && level < levels.epic" :fields="fields" :save="canEdit && metadata?.order.includes('parent') ? save : undefined" />
      <Watchers v-if="part === 'first' && fields.watches" :key="id" :issue="id" :summary="fields.watches" :fixed="!!archive" :refresh="refresh" @missing="status = 'missing'" />
      <Votes v-if="part === 'first' && fields.votes" :key="'votes-' + id" :issue="id" :summary="fields.votes" :resolved="!!fields.resolution || !!archive" :refresh="refresh" @missing="status = 'missing'" />
      <IssueAttachments v-if="part === 'text'" class="mt-8" :issue="id" :files="fields.attachment ?? []" :can="can" @changed="refresh" />
      <IssueChildren v-if="part === 'text' && level > levels.subtask" :key="level" class="mt-8" :issue="id" :fields="fields" :can-create="can('CREATE_ISSUES')" :refresh="refreshAfterMove" />
      <IssueLinks v-if="part === 'text'" class="mt-8" :issue="id" :links="fields.issuelinks ?? []" :can-link="can('LINK_ISSUES')" :refresh="refreshAfterMove" />
      <ProgramCards v-if="part === 'text'" :key="'cards-' + id" :issue="id" />
      <Development v-if="part === 'text'" :key="'development-' + id" :issue="id" />
      <IssueActivity v-if="part === 'text'" ref="activity" class="issue-activity" :issue="id" :fields="fields" :can="can" @changed="refresh" />
      <template v-if="part === 'rest'">
        <SprintField :issue="id" :in-backlog="inBacklog" :fields="fields" :allowed="can('SCHEDULE_ISSUES') && level > levels.subtask" :refresh="refreshAfterMove" />
        <InlineEdit :label="t('issue.project')"><RouterLink :to="`/projects/${fields.project?.key}`" class="text-accent underline hover:text-accent-hover"><bdi>{{ fields.project?.name }}</bdi></RouterLink></InlineEdit>
        <InlineEdit :label="t('issue.created')">{{ fields.created && formatTime(fields.created) }}</InlineEdit>
        <InlineEdit :label="t('issue.updated')">{{ fields.updated && formatTime(fields.updated) }}</InlineEdit>
        <EmptyState v-if="metaFailed" :title="t('issue.choicesFailed')"><AppButton @click="loadMetadata">{{ t('error.retry') }}</AppButton></EmptyState>
        <LoadingSpinner v-else-if="!metadata" />
        <AppButton v-if="empty && !showEmpty" data-show-empty @click="reveal">{{ t('custom.show') }}</AppButton>
      </template>
    </component>
    <TransitionDialog ref="moveDialog" />
    <ArchiveDialog v-model:open="archiving" :title="t(away ? 'archive.startIssue' : 'archive.restoreIssue')" :away="away" :run="() => archiveIssue(id, away)" @done="archived">
      <p>{{ t(away ? 'archive.startIssueText' : 'archive.restoreIssueText') }}</p>
      <p v-if="away && fields.sprint">{{ t('archive.leavesSprint') }} <bdi class="font-bold">{{ fields.sprint.name }}</bdi></p>
      <p v-if="fields.subtasks?.length">{{ t('archive.subtasks', { count: fields.subtasks.length }) }}</p>
    </ArchiveDialog>
    <IssueDialog v-if="canEdit" v-model:open="editingAll" :issue="{ metadata: editMetadata, key: id, fields, save, canAssign: can('ASSIGN_ISSUES') }" />
  </article>
</template>

<style>
/* On a phone: summary, main details, description, the rest, activity. On a wide
   window the details are a column at the end. */
.issue-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 1.5rem 2.5rem;
}
@media (width < 64rem) {
  .issue-text {
    display: contents;
  }
  .issue-activity {
    order: 1;
    min-width: 0;
  }
}
@media (width >= 64rem) {
  .issue-activity {
    margin-block-start: 2.5rem;
  }
  .issue-layout {
    grid-template-columns: minmax(0, 1fr) 17rem;
    grid-template-rows: auto auto 1fr;
  }
  .issue-main {
    grid-column: 1;
    grid-row: 1;
  }
  .issue-first {
    grid-column: 2;
    grid-row: 1 / span 2;
  }
  .issue-text {
    grid-column: 1;
    grid-row: 2 / span 2;
  }
  .issue-rest {
    grid-column: 2;
    grid-row: 3;
  }
}
</style>
