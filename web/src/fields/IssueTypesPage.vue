<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useNames } from '../issues/names'
import { levels } from '../issues/levels'
import { typeIcons } from '../issues/typeIcons'
import { ownPictures, uploadedPicture } from '../issues/uploads'
import TypeName from '../issues/TypeName.vue'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import PictureChoice from '../ui/PictureChoice.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { failure } from './fields'
import IssueTypeSchemes from './IssueTypeSchemes.vue'

type Type = Schemas['IssueTypeInUse']
const { t } = useI18n()
const names = useNames()
const data = ref<Schemas['IssueTypeCatalogue']>()
const failed = ref(false)
const open = ref(false)
const chosen = ref<Type>()
const removing = ref(false)
const name = ref('')
const description = ref('')
const icon = ref(1)
const level = ref('0')
const levelTexts: Record<string, string> = { [levels.epic]: 'types.levelEpic', [levels.standard]: 'types.levelStandard', [levels.subtask]: 'types.levelSubtask' }
const levelChoices = computed(() => [levels.standard, levels.epic, levels.subtask].map((x) => ({ value: String(x), label: t(levelTexts[x]!) })))
const replacement = ref('')
/** What can replace the type to delete. Every project with its issues offers these. */
const alternatives = ref<{ value: string; label: string }[]>([])
const errors = ref<Record<string, string>>({})
const error = ref('')
const trash = ref('')
/** Schemes that offer nothing else than the type to delete. */
const alone = ref('')
/** The type whose button failed. */
const failedType = ref('')
const title = computed(() => 'types.' + (removing.value ? 'delete' : chosen.value ? 'edit' : 'add'))
/** A picture is on its way. Saving waits, or it would be left out. */
const uploading = ref(false)
const dirty = computed(() => removing.value ? !!replacement.value
  : uploading.value || name.value !== (chosen.value?.name ?? '') || description.value !== (chosen.value?.description ?? '') || icon.value !== (chosen.value?.avatarId ?? 1) || level.value !== String(chosen.value?.hierarchyLevel ?? 0))
const icons = computed(() => typeIcons.map((x, i) => ({ value: i + 1, label: t(x.label), icon: x.icon })))
/** The picture uploaded for the type being edited, offered beside the drawings. */
const upload = computed(() => {
  const id = chosen.value?.avatarId
  const url = uploadedPicture('issuetype', id)
  return url ? { id: id!, url } : undefined
})
/** The pictures of the one being edited; a new one gets some once it is saved. */
const chosenId = computed(() => chosen.value?.id)
const pictures = computed(() => chosenId.value === undefined ? undefined : ownPictures('issuetype', chosenId.value))
/** The one being edited may have shown the deleted picture, and then shows drawing 1. */
function pictureRemoved(id: number) {
  if (chosen.value?.avatarId === id) chosen.value = { ...chosen.value, avatarId: 1 }
  void load()
}
const stuck = computed(() => removing.value && !!chosen.value?.inUse && !alternatives.value.length)
let busy = false

async function load() {
  failed.value = false
  try {
    const { data: found, response } = await api.GET('/rest/gidora/1/issue-types')
    if (!found) throw response
    data.value = found
  } catch {
    data.value = undefined
    failed.value = true
  }
}
void load()

async function start(type?: Type, remove = false) {
  if (busy) return
  error.value = trash.value = alone.value = replacement.value = failedType.value = ''
  errors.value = {}
  if (type && remove && type.inUse) {
    busy = true
    try {
      const { data: found, response } = await api.GET('/rest/api/3/issuetype/{id}/alternatives', { params: { path: { id: type.id } } })
      if (!found) error.value = failure(response.status)
      else alternatives.value = found.map((x) => ({ value: x.id!, label: names('type', x.name) }))
    } catch {
      error.value = 'issue.saveFailed'
    } finally {
      busy = false
    }
    if (error.value) {
      failedType.value = type.id
      return
    }
  }
  chosen.value = type
  removing.value = remove
  name.value = type?.name ?? ''
  description.value = type?.description ?? ''
  icon.value = type?.avatarId ?? 1
  level.value = String(type?.hierarchyLevel ?? 0)
  open.value = true
}

/** Saves a new type in two steps, because it can't be created with an icon. */
async function save() {
  const body = { name: name.value.trim(), description: description.value.trim() }
  if (!chosen.value) {
    const created = await api.POST('/rest/api/3/issuetype', { body: { ...body, hierarchyLevel: Number(level.value) } })
    if (!created.data) return created
    // If the icon fails, trying again must not create another one.
    chosen.value = { id: created.data.id!, ...body, avatarId: 1, hierarchyLevel: Number(level.value), issues: 0, inUse: false }
    if (icon.value === 1) return created
  }
  return api.PUT('/rest/api/3/issuetype/{id}', { params: { path: { id: chosen.value.id } }, body: { ...body, avatarId: icon.value } })
}
const remove = (id: string) =>
  api.DELETE('/rest/api/3/issuetype/{id}', { params: { path: { id }, query: { alternativeIssueTypeId: replacement.value || undefined } } })

function wrong() {
  const found: Record<string, string> = {}
  if (removing.value) {
    if (chosen.value!.inUse && !replacement.value) found.replacement = t('issue.typeMissing')
    return found
  }
  const text = name.value.trim()
  const taken = data.value?.types.some((x) => x.id !== chosen.value?.id && x.name.toLowerCase() === text.toLowerCase())
  if (!text || [...text].length > 60 || /^\d+$/.test(text) || taken) found.name = t('types.invalid')
  if ([...description.value.trim()].length > 255) found.description = t('resolution.tooLong')
  return found
}

async function submit() {
  if (busy || stuck.value) return
  errors.value = wrong()
  if (Object.keys(errors.value).length) return focusError('#type-form')
  busy = true
  error.value = trash.value = alone.value = ''
  try {
    const { response, error: problem } = await (removing.value ? remove(chosen.value!.id) : save())
    if (response.ok) {
      await load()
      open.value = false
      void catchFocus(() => document.getElementById('type-' + chosen.value?.id) ?? document.querySelector('main h1'))
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    trash.value = trashed(problem)
    alone.value = refused.schemes ?? ''
    if (refused.name) errors.value.name = t('types.invalid')
    if (refused.description) errors.value.description = t('resolution.tooLong')
    if (Object.keys(errors.value).length) void focusError('#type-form')
    else if (!trash.value && !alone.value) error.value = failure(response.status)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <PageHeader :title="t('fields.types')">
    <AppButton v-if="data" @click="start()">{{ t('types.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!data" />
  <div v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('types.explanation') }}</p>
    <ul>
      <li v-for="type in data.types" :key="type.id" class="border-t border-hair py-4">
        <TypeName :id="'type-' + type.id" class="font-bold" tabindex="-1" :type="type" />
        <p v-if="type.description" class="whitespace-pre-wrap"><bdi>{{ type.description }}</bdi></p>
        <p v-if="type.hierarchyLevel">{{ t(levelTexts[type.hierarchyLevel]!) }}</p>
        <p class="text-muted">{{ t('types.issues', { count: type.issues }) }}</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <AppButton :aria-describedby="'type-' + type.id" @click="start(type)">{{ t('types.edit') }}</AppButton>
          <AppButton v-if="data.types.length > 1" :aria-describedby="'type-' + type.id" @click="start(type, true)">{{ t('action.delete') }}</AppButton>
        </div>
        <p role="alert" class="text-accent">{{ failedType === type.id && error ? t(error) : '' }}</p>
      </li>
    </ul>
    <IssueTypeSchemes :types="data.types" :schemes="data.schemes" :load="load" />
  </div>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form v-if="open" id="type-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <template v-if="removing">
        <p class="mb-2 font-bold"><TypeName :type="chosen" /></p>
        <p v-if="!chosen?.inUse">{{ t('types.unused') }}</p>
        <p v-else-if="stuck">{{ t('types.noReplacement') }}</p>
        <template v-else>
          <p class="mb-4">{{ t('types.replace') }}</p>
          <FormField :label="t('types.replacement') + ' *'" :error="errors.replacement">
            <SelectInput v-model="replacement" :options="[{ value: '', label: t('issue.typeMissing') }, ...alternatives]" />
          </FormField>
        </template>
      </template>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="description" /></FormField>
        <FormField v-if="!chosen" :label="t('types.level') + ' *'" :hint="t('types.levelStays')"><SelectInput v-model="level" :options="levelChoices" /></FormField>
        <PictureChoice v-model="icon" v-model:uploading="uploading" :label="t('types.icon')" :options="icons" :upload="upload" :pictures="pictures" @removed="pictureRemoved" />
        <p v-if="!chosen">{{ t('types.next') }}</p>
      </template>
      <p role="alert" class="text-accent">
        {{ error && t(error) }}
        <template v-if="alone">{{ t('types.alone') }} <bdi>{{ alone }}</bdi></template>
      </p>
      <TrashNotice :projects="trash" />
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="!stuck" type="submit" form="type-form" :disabled="uploading" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
