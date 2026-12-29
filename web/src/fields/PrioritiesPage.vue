<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useNames } from '../issues/names'
import PriorityName from '../issues/PriorityName.vue'
import { priorityIcons } from '../issues/priorityIcons'
import { neutralColour } from '../issues/priorityColours'
import { ownPictures, uploadedPicture } from '../issues/uploads'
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
import PrioritiesInTheWay from './PrioritiesInTheWay.vue'

type Priority = Schemas['PriorityInUse']
const { t } = useI18n()
const names = useNames()
const data = ref<Schemas['PriorityCatalogue']>()
const failed = ref(false)
const open = ref(false)
const chosen = ref<Priority>()
const removing = ref(false)
const name = ref('')
const description = ref('')
const colour = ref(neutralColour)
const icon = ref(1)
const replacement = ref('')
const errors = ref<Record<string, string>>({})
const error = ref('')
const trash = ref('')
/** Schemes that would have no priority left. */
const alone = ref('')
/** The priority whose button failed. */
const failedPriority = ref('')
const count = ref(0)
const title = computed(() => 'priorities.' + (removing.value ? 'delete' : chosen.value ? 'edit' : 'add'))
/** A picture is on its way. Saving waits, or it would be left out. */
const uploading = ref(false)
const dirty = computed(() => removing.value ? !!replacement.value
  : uploading.value || name.value !== (chosen.value?.name ?? '') || description.value !== (chosen.value?.description ?? '') || colour.value !== (chosen.value?.statusColor ?? neutralColour) || icon.value !== (chosen.value?.avatarId ?? 1))
const icons = computed(() => priorityIcons.map((x, i) => ({ value: i + 1, label: t(x.label), icon: x.icon })))
/** The picture uploaded for the priority being edited, offered beside the drawings. */
const upload = computed(() => {
  const id = chosen.value?.avatarId
  const url = uploadedPicture('priority', id)
  return url ? { id: id!, url } : undefined
})
/** The pictures of the one being edited; a new one gets some once it is saved. */
const chosenId = computed(() => chosen.value?.id)
const pictures = computed(() => chosenId.value === undefined ? undefined : ownPictures('priority', chosenId.value))
/** The one being edited may have shown the deleted picture, and then shows drawing 1. */
function pictureRemoved(id: number) {
  if (chosen.value?.avatarId === id) chosen.value = { ...chosen.value, avatarId: 1 }
  void load()
}
const alternatives = computed(() => (data.value?.priorities ?? []).filter((p) => p.id !== chosen.value?.id).map((p) => ({ value: p.id, label: names('priority', p.name) })))
const stuck = computed(() => removing.value && !!chosen.value?.inUse && !alternatives.value.length)
let busy = false

async function load() {
  failed.value = false
  try {
    const { data: found, response } = await api.GET('/rest/gidora/1/priorities')
    if (!found) throw response
    data.value = found
  } catch {
    data.value = undefined
    failed.value = true
  }
}
void load()

function start(priority?: Priority, remove = false) {
  if (busy) return
  error.value = trash.value = alone.value = replacement.value = failedPriority.value = ''
  errors.value = {}
  count.value = 0
  chosen.value = priority
  removing.value = remove
  name.value = priority?.name ?? ''
  description.value = priority?.description ?? ''
  colour.value = priority?.statusColor ?? neutralColour
  icon.value = priority?.avatarId ?? 1
  open.value = true
}

function wrong() {
  const found: Record<string, string> = {}
  if (removing.value) {
    if (chosen.value!.inUse && !replacement.value) found.replacement = t('priorities.replacementRequired')
    return found
  }
  const text = name.value.trim()
  const taken = data.value?.priorities.some((x) => x.id !== chosen.value?.id && x.name.toLowerCase() === text.toLowerCase())
  if (!text || [...text].length > 60 || /^\d+$/.test(text) || taken) found.name = t('priorities.invalid')
  if ([...description.value.trim()].length > 255) found.description = t('resolution.tooLong')
  if (!/^#([0-9a-f]{3}|[0-9a-f]{6})$/i.test(colour.value.trim())) found.statusColor = t('priorities.colourInvalid')
  return found
}

async function submit() {
  if (busy || stuck.value) return
  errors.value = wrong()
  if (Object.keys(errors.value).length) return focusError('#priority-form')
  busy = true
  error.value = trash.value = alone.value = ''
  count.value = 0
  const body = { name: name.value.trim(), description: description.value.trim(), statusColor: colour.value.trim(), avatarId: icon.value }
  try {
    const { response, error: problem } = await (removing.value
      ? api.DELETE('/rest/api/3/priority/{id}', { params: { path: { id: chosen.value!.id }, query: { replaceWith: replacement.value || undefined } } as never })
      : chosen.value ? api.PUT('/rest/api/3/priority/{id}', { params: { path: { id: chosen.value.id } }, body })
        : api.POST('/rest/api/3/priority', { body }))
    if (response.ok || response.status === 303) {
      await load()
      open.value = false
      void catchFocus(() => document.getElementById('priority-' + chosen.value?.id) ?? document.querySelector('main h1'))
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    trash.value = trashed(problem)
    alone.value = refused.schemes ?? ''
    count.value = Number(refused.issues ?? 0)
    if (refused.name) errors.value.name = t('priorities.invalid')
    if (refused.description) errors.value.description = t('resolution.tooLong')
    if (refused.statusColor) errors.value.statusColor = t('priorities.colourInvalid')
    if (refused.replaceWith || refused.projects) errors.value.replacement = t('priorities.noReplacement')
    if (Object.keys(errors.value).length) void focusError('#priority-form')
    else if (!trash.value && !alone.value && !count.value) error.value = failure(response.status)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

async function act(send: () => Promise<{ response: Response; error?: unknown }>, priority: Priority) {
  if (busy) return
  busy = true
  error.value = trash.value = alone.value = failedPriority.value = ''
  count.value = 0
  const button = document.activeElement
  try {
    const { response, error: problem } = await send()
    if (response.ok) {
      await load()
      if (button instanceof HTMLElement && button.isConnected) button.focus()
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    trash.value = trashed(problem)
    count.value = Number(refused.issues ?? 0)
    failedPriority.value = priority.id
    if (trash.value || count.value) {
      if (count.value) void catchFocus(() => document.getElementById('priority-' + priority.id))
    } else error.value = failure(response.status)
  } catch {
    failedPriority.value = priority.id
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

const order = () => data.value!.priorities.map((p) => p.id)
function move(p: Priority, i: number, by: -1 | 1) {
  const ids = order()
  const after = ids[by < 0 ? i - 2 : i + 1]
  const body = after ? { ids: [p.id], after } : { ids: [p.id], position: 'First' as const }
  void act(() => api.PUT('/rest/api/3/priority/move', { body }), p)
}
const makeDefault = (p: Priority) => act(() => api.PUT('/rest/api/3/priority/default', { body: { id: p.id } }), p)
</script>

<template>
  <PageHeader :title="t('fields.priorities')">
    <AppButton v-if="data" @click="start()">{{ t('priorities.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!data" />
  <div v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('priorities.explanation') }}</p>
    <p class="mb-4 max-w-prose text-muted">{{ t('priorities.orderShared') }}</p>
    <ul>
      <li v-for="(priority, i) in data.priorities" :key="priority.id" class="border-t border-hair py-4">
        <PriorityName :id="'priority-' + priority.id" class="font-bold" tabindex="-1" :priority="priority" />
        <span v-if="priority.isDefault"> · {{ t('priorities.defaultPriority') }}</span>
        <p v-if="priority.description" class="whitespace-pre-wrap"><bdi>{{ priority.description }}</bdi></p>
        <p class="text-muted">{{ t('types.issues', { count: priority.issues }) }}</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <AppButton :aria-describedby="'priority-' + priority.id" @click="start(priority)">{{ t('priorities.edit') }}</AppButton>
          <AppButton v-if="!priority.isDefault" :aria-describedby="'priority-' + priority.id" @click="makeDefault(priority)">{{ t('resolution.makeDefault') }}</AppButton>
          <AppButton v-if="i" :aria-describedby="'priority-' + priority.id" @click="move(priority, i, -1)">{{ t('fields.up') }}</AppButton>
          <AppButton v-if="i + 1 < data.priorities.length" :aria-describedby="'priority-' + priority.id" @click="move(priority, i, 1)">{{ t('fields.down') }}</AppButton>
          <AppButton v-if="data.priorities.length > 1" :aria-describedby="'priority-' + priority.id" @click="start(priority, true)">{{ t('action.delete') }}</AppButton>
        </div>
        <template v-if="failedPriority === priority.id">
          <p role="alert" class="text-accent">{{ error && t(error) }}</p>
          <PrioritiesInTheWay :count="count" :jql="'priority = ' + priority.id" />
          <TrashNotice :projects="trash" />
        </template>
      </li>
    </ul>
  </div>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form v-if="open" id="priority-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <template v-if="removing">
        <p class="mb-2 font-bold"><PriorityName :priority="chosen" /></p>
        <p v-if="!chosen?.inUse">{{ t('priorities.unused') }}</p>
        <p v-else-if="stuck">{{ t('priorities.noReplacement') }}</p>
        <template v-else>
          <p class="mb-4">{{ t('priorities.replace') }}</p>
          <FormField :label="t('priorities.replacement') + ' *'" :error="errors.replacement">
            <SelectInput v-model="replacement" :options="[{ value: '', label: t('actions.choosePriority') }, ...alternatives]" />
          </FormField>
        </template>
      </template>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="description" /></FormField>
        <FormField :label="t('priorities.colour') + ' *'" :hint="t('priorities.colourHint')" :error="errors.statusColor"><TextInput v-model="colour" dir="ltr" autocomplete="off" /></FormField>
        <PictureChoice v-model="icon" v-model:uploading="uploading" :label="t('types.icon')" :options="icons" :upload="upload" :pictures="pictures" @removed="pictureRemoved" />
        <p v-if="!chosen">{{ t('priorities.next') }}</p>
      </template>
      <p role="alert" class="text-accent">
        {{ error && t(error) }}
        <template v-if="alone">{{ t('priorities.alone') }} <bdi>{{ alone }}</bdi></template>
      </p>
      <PrioritiesInTheWay v-if="removing && count" :count="count" :jql="'priority = ' + chosen?.id" />
      <TrashNotice :projects="trash" />
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="!stuck" type="submit" form="priority-form" :disabled="uploading" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
