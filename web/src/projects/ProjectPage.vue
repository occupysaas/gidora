<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import ArchiveDialog from '../archive/ArchiveDialog.vue'
import ArchiveNotice from '../archive/ArchiveNotice.vue'
import { archiveProject } from '../archive/archive'
import { catchFocus, focusError } from '../app/focus'
import { pageTitle } from '../app/title'
import { useChoices } from '../issues/choices'
import { avatarOf } from './avatars'
import { useCategories } from './categories'
import { useMembers } from './members'
import { usePermissions } from './permissions'
import ProjectFiles from './ProjectFiles.vue'
import ProjectGroups from './ProjectGroups.vue'
import ProjectMembers from './ProjectMembers.vue'
import ProjectPicture from './ProjectPicture.vue'
import ProjectTypes from './ProjectTypes.vue'
import ProjectNotificationScheme from '../notifications/ProjectNotificationScheme.vue'
import PersonPicture from '../people/PersonPicture.vue'
import ProjectPriorities from './ProjectPriorities.vue'
import ProjectPermissions from '../permissions/ProjectPermissions.vue'
import ProjectSecurity from '../permissions/ProjectSecurity.vue'
import ProjectWorkflow from '../workflows/ProjectWorkflow.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { isKey, isName } from './rules'

// A project's settings. Administrators change them, members can read them.
const PATH = '/rest/api/3/project/{projectIdOrKey}'
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { person } = useChoices()

type Status = 'loading' | 'ready' | 'missing' | 'failed'
const status = ref<Status>('loading')
const project = ref<Schemas['Project']>({})
const projectId = () => status.value === 'ready' ? project.value.id : undefined
const { roles, groups, members, failed, missing, loadMembers } = useMembers(projectId)
const { can, failed: permissionsFailed, missing: gone, loadPermissions } = usePermissions('projectId', projectId)
watch([missing, gone], ([missing, gone]) => {
  if (missing || gone) status.value = 'missing'
})
function reload() {
  void loadMembers()
  void loadPermissions()
}
const manage = computed(() => can('ADMINISTER_PROJECTS'))
const wanted = computed(() => String(route.params.key))
let latest = 0
async function load(quiet = false) {
  const mine = ++latest
  if (!quiet) status.value = 'loading'
  let result: Status = 'failed'
  try {
    const { data, response } = await api.GET(PATH, { params: { path: { projectIdOrKey: wanted.value } } })
    if (mine !== latest) return
    if (data) {
      project.value = data
      result = 'ready'
    } else if (response.status === 404) result = 'missing'
  } catch {
    if (mine !== latest) return
  }
  status.value = result
  if (result === 'ready') await followKey()
}
/** Keeps the address on the current key, after a change or an old link. */
async function followKey() {
  if (project.value.key && project.value.key !== wanted.value) await router.replace(`/projects/${project.value.key}`)
}
watch(wanted, (key) => {
  if (status.value !== 'ready' || key !== project.value.key) void load()
}, { immediate: true })

watch([status, () => project.value.name, () => route.path], () => {
  pageTitle.value = status.value === 'ready' ? (project.value.name ?? '') : ''
})
// The heading had focus while the page was loading. Its replacement takes it.
watch(status, async () => {
  const hadFocus = document.activeElement?.tagName === 'H1'
  await nextTick()
  if (hadFocus) document.querySelector<HTMLElement>('main h1')?.focus({ preventScroll: true })
})

const now = () => ({
  name: project.value.name ?? '', key: project.value.key ?? '', description: project.value.description ?? '', lead: project.value.lead?.accountId ?? '',
  avatar: avatarOf(project.value.avatarUrls), category: project.value.projectCategory?.id ?? '',
})
const { categories, failed: categoriesFailed, loadCategories } = useCategories()
const categoryChoices = computed(() => {
  const known = categories.value ?? []
  const shown = project.value.projectCategory
  // The project's category stays a choice while the list is missing or behind.
  const all = shown?.id && !known.some((c) => c.id === shown.id) ? [...known, shown] : known
  return [{ value: '', label: t('category.none') }, ...all.map((c) => ({ value: c.id ?? '', label: c.name ?? '' }))]
})
/** The upload the project shows, which stays a choice. */
const upload = computed(() => {
  const id = avatarOf(project.value.avatarUrls)
  return id > 13 ? { id, url: project.value.avatarUrls?.['48x48'] } : undefined
})
const editing = ref(false)
const draft = ref(now())
let before = draft.value
/** A picture is on its way. Saving waits, or it would be left out. */
const uploading = ref(false)
const dirty = computed(() => uploading.value || JSON.stringify(draft.value) !== JSON.stringify(before))
/** The project may have shown the deleted picture, and then shows drawing 1. */
function pictureRemoved(id: number) {
  if (avatarOf(project.value.avatarUrls) !== id) return
  project.value = { ...project.value, avatarUrls: undefined }
  before = { ...before, avatar: 1 }
}
const errors = ref<{ name?: string; key?: string; category?: string }>({})
const error = ref('')
let busy = false
function edit() {
  if (busy) return
  before = now()
  draft.value = { ...before }
  errors.value = {}
  error.value = ''
  editing.value = true
  void loadCategories()
}
async function save() {
  if (busy) return
  error.value = ''
  const name = draft.value.name.trim(), key = draft.value.key.trim().toUpperCase()
  errors.value = { ...(name !== before.name && !isName(name) && { name: t('project.nameWrong') }), ...(key !== before.key && !isKey(key) && { key: t('project.keyWrong') }) }
  if (errors.value.name || errors.value.key) return focusError('#project-details')
  const { description, lead, avatar, category } = draft.value
  const body: Schemas['UpdateProjectDetails'] = {
    ...(name !== before.name && { name }), ...(key !== before.key && { key }),
    ...(description !== before.description && { description }), ...(lead !== before.lead && { leadAccountId: lead }),
    ...(avatar !== before.avatar && { avatarId: avatar }),
    // null takes the category away; the contract's type has no null.
    ...(category !== before.category && { categoryId: (category ? Number(category) : null) as number }),
  }
  if (!Object.keys(body).length) {
    editing.value = false
    return
  }
  busy = true
  try {
    const { data, error: refusal } = await api.PUT(PATH, { params: { path: { projectIdOrKey: project.value.id ?? '' } }, body })
    if (data) {
      project.value = data
      editing.value = false
      if (body.leadAccountId) reload()
      await followKey()
      return
    }
    const refused = (refusal as { errors?: Record<string, string> } | undefined)?.errors
    if (refused?.projectKey) errors.value.key = t('project.keyTaken')
    else if (refused?.categoryId) errors.value.category = t('category.gone')
    else error.value = t('issue.saveFailed')
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy = false
  }
  void focusError('#project-details')
}

const leads = computed(() => members.value?.filter(m => m.active || m.accountId === project.value.lead?.accountId).map(person) ?? [])
const archiving = ref(false)
const away = ref(true)
function startArchiving(put: boolean) {
  away.value = put
  archiving.value = true
}
async function archived() {
  await load(true)
  void loadPermissions()
  void catchFocus(() => document.querySelector<HTMLElement>('[data-archived]') ?? document.querySelector<HTMLElement>('main h1'))
}
</script>

<template>
  <template v-if="status !== 'ready'">
    <PageHeader :title="status === 'missing' ? t('project.notFound') : wanted" />
    <LoadingSpinner v-if="status === 'loading'" />
    <p v-else-if="status === 'missing'" class="max-w-prose">{{ t('project.notFoundText') }}</p>
    <EmptyState v-else :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
  </template>

  <article v-else class="grid max-w-3xl gap-4">
    <p v-if="route.query.accessLost === '1'" role="status" class="font-bold">{{ t('security.lost') }}</p>
    <ArchiveNotice v-if="project.archived" :at="project.archivedDate" :by="project.archivedBy?.displayName" :can-restore="project.properties?.canRestore === true" @restore="startArchiving(false)">
      {{ t('archive.projectReadOnly') }}
    </ArchiveNotice>
    <PageHeader plain :title="project.name ?? ''">
      <AppButton v-if="manage" @click="edit">{{ t('project.edit') }}</AppButton>
    </PageHeader>
    <div class="flex flex-wrap gap-x-6">
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/board', query: { project: project.key } }">{{ t('nav.board') }}</RouterLink>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/components`">{{ t('issue.components') }}</RouterLink>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/versions`">{{ t('version.title') }}</RouterLink>
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/archived`">{{ t('archive.issues') }}</RouterLink>
      <RouterLink v-if="manage" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project.key}/rules`">{{ t('automation.title') }}</RouterLink>
    </div>
    <dl class="grid min-w-0 gap-3 wrap-anywhere">
      <div><dt class="font-bold">{{ t('project.key') }}</dt><dd><bdi>{{ project.key }}</bdi></dd></div>
      <div><dt class="font-bold">{{ t('project.lead') }}</dt><dd><PersonPicture :person="project.lead" /><bdi>{{ project.lead?.displayName }}</bdi></dd></div>
      <div><dt class="font-bold">{{ t('category.label') }}</dt><dd v-if="project.projectCategory" dir="auto">{{ project.projectCategory.name }}</dd><dd v-else class="text-muted">{{ t('category.none') }}</dd></div>
      <div>
        <dt class="font-bold">{{ t('issue.description') }}</dt>
        <dd v-if="project.description" dir="auto" class="whitespace-pre-line">{{ project.description }}</dd>
        <dd v-else class="text-muted">{{ t('issue.none') }}</dd>
      </div>
    </dl>
    <ProjectTypes v-if="project.id" :key="'types-' + project.id" :types="project.issueTypes ?? []" :project="project.id" :fixed="project.archived" @changed="project = { ...project, issueTypes: $event }" />
    <ProjectPriorities v-if="project.id" :key="'priorities-' + project.id" :project="project.id" />
    <ProjectWorkflow v-if="project.id" :key="project.id" :project="project.id" :fixed="project.archived" @missing="status = 'missing'" />
    <ProjectPermissions v-if="project.id && manage" :key="project.id" :project="project.id" @changed="reload" />
    <ProjectSecurity v-if="project.id && manage" :key="'security-' + project.id" :project="project.id" />
    <ProjectNotificationScheme v-if="project.id && manage" :key="'notifications-' + project.id" :project="project.id" />
    <ProjectFiles v-if="project.id && manage" :key="'files-' + project.id" :project="project.id" />
    <EmptyState v-if="failed || permissionsFailed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="reload">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!members" />
    <template v-else>
      <ProjectMembers :all="roles" :project="project.id ?? ''" :lead="project.lead?.accountId" :members="members" :manage="manage" @changed="reload" />
      <ProjectGroups :all="roles" :project="project.id ?? ''" :groups="groups" :manage="manage" @changed="reload" />
    </template>
    <div v-if="manage && !project.archived" class="mt-4"><AppButton @click="startArchiving(true)">{{ t('archive.startProject') }}</AppButton></div>
    <AppDialog v-model:open="editing" :title="t('project.edit')" :dirty="dirty">
      <form v-if="editing" id="project-details" novalidate @submit.prevent="save">
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('project.key') + ' *'" :hint="t('project.keyChangeHint')" :error="errors.key"><TextInput v-model="draft.key" dir="ltr" autocomplete="off" autocapitalize="characters" /></FormField>
        <FormField v-if="members" :label="t('project.lead')" :hint="t('project.leadHint')"><SearchInput v-model="draft.lead" people :options="leads" /></FormField>
        <FormField :label="t('issue.description')"><TextArea v-model="draft.description" /></FormField>
        <FormField :label="t('category.label')" :hint="categoriesFailed ? t('issue.loadChoicesFailed') : undefined" :error="errors.category"><SelectInput v-model="draft.category" :options="categoryChoices" /></FormField>
        <ProjectPicture v-model="draft.avatar" v-model:uploading="uploading" :name="draft.name" :upload="upload" :project="project.id" @removed="pictureRemoved" />
        <p role="alert" class="font-bold text-accent">{{ error }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="project-details" variant="primary" :disabled="uploading">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
    <ArchiveDialog v-model:open="archiving" :title="t(away ? 'archive.startProject' : 'archive.restoreProject')" :away="away" :run="() => archiveProject(project.id ?? '', away)" @done="archived">
      <p><bdi class="font-bold">{{ project.name }}</bdi> · <bdi>{{ project.key }}</bdi></p>
      <p>{{ t(away ? 'archive.startProjectText' : 'archive.restoreProjectText') }}</p>
    </ArchiveDialog>
  </article>
</template>
