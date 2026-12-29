<script lang="ts">
type Uploaded = { id?: string; urls?: Record<string, string> }
/** How the pictures uploaded to an owner are listed, added and deleted. */
export interface Pictures {
  list: () => Promise<{ data?: { custom?: Uploaded[] } }>
  send: (file: File) => Promise<{ data?: Uploaded; response: Response }>
  remove: (id: number) => Promise<{ response: Response }>
}
</script>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from './AppButton.vue'
import type { IconName } from './AppIcon.vue'
import FileButton from './FileButton.vue'
import IconChoice from './IconChoice.vue'

type Option = { value: number; label: string; icon?: IconName; text?: string }

// Chooses a picture: one of the fixed options, or one uploaded to the owner. With
// pictures, more can be uploaded and the chosen upload deleted. An upload becomes the
// choice, and saving shows it. The uploads come after the first option.
// upload: the one that the owner shows, offered while the others load.
// uploading: true while a picture is on its way, so that the form can wait for it.
// removed: an upload was deleted. If the owner showed it, it shows option 1 now.
const props = defineProps<{ label: string; options: Option[]; upload?: { id: number; url?: string }; pictures?: Pictures }>()
const emit = defineEmits<{ removed: [id: number] }>()
const model = defineModel<number>({ required: true })
const { t } = useI18n()
/** The server takes 2 MB at most; a larger file is refused here at once. */
const largest = 2 * 1024 * 1024
/** How many uploads the server keeps for each owner. */
const most = 20
const uploads = ref<{ id: number; url?: string }[]>([])
const busy = defineModel<boolean>('uploading', { default: false })
onBeforeUnmount(() => { busy.value = false })
const problem = ref('')
const asking = ref(false)
const area = useTemplateRef('area')
const own = computed(() => uploads.value.some((u) => u.id === model.value))
watch(model, () => { asking.value = false })

const read = (u: Uploaded) => ({ id: Number(u.id), url: u.urls?.['48x48'] })
watch(() => props.pictures, async (pictures) => {
  uploads.value = props.upload ? [props.upload] : []
  problem.value = ''
  asking.value = false
  if (!pictures) return
  try {
    const { data } = await pictures.list()
    if (pictures !== props.pictures) return
    if (!data) throw new Error()
    const listed = (data.custom ?? []).map(read)
    // One uploaded meanwhile may be missing in the answer.
    uploads.value = [...listed, ...uploads.value.filter((u) => u.id !== props.upload?.id && !listed.some((l) => l.id === u.id))]
  } catch {
    if (pictures === props.pictures) problem.value = t('project.picturesFailed')
  }
}, { immediate: true })

const choices = computed(() => [
  ...props.options.slice(0, 1),
  ...uploads.value.map((u, i) => ({ value: u.id, label: uploads.value.length > 1 ? t('project.pictureUploadedNumber', { number: i + 1 }) : t('project.pictureUploaded'), image: u.url })),
  ...props.options.slice(1),
])

async function choose([file]: File[]) {
  if (!file || busy.value || !props.pictures) return
  problem.value = ''
  if (file.size > largest) {
    problem.value = t('project.pictureTooLarge')
    return
  }
  busy.value = true
  try {
    const { data, response } = await props.pictures.send(file)
    if (data && Number.isInteger(Number(data.id))) {
      const added = read(data)
      uploads.value = [...uploads.value, added]
      model.value = added.id
    } else problem.value = t(response.status === 413 ? 'project.pictureTooLarge' : response.status === 400 ? 'project.pictureWrong' : 'project.pictureFailed')
  } catch {
    problem.value = t('project.pictureFailed')
  }
  busy.value = false
}

/** Deletes the chosen upload at once: it isn't part of what the form saves. */
async function remove() {
  const id = model.value
  if (busy.value || !props.pictures || !own.value) return
  problem.value = ''
  busy.value = true
  try {
    const { response } = await props.pictures.remove(id)
    if (!response.ok && response.status !== 404) throw new Error()
    uploads.value = uploads.value.filter((u) => u.id !== id)
    model.value = props.options[0]!.value
    emit('removed', id)
    // The buttons are gone, so the new choice takes the focus.
    await nextTick()
    area.value?.querySelector<HTMLElement>('input:checked')?.focus()
  } catch {
    problem.value = t('project.pictureDeleteFailed')
  }
  busy.value = false
}

async function ask(yes: boolean) {
  asking.value = yes
  await nextTick()
  area.value?.querySelector<HTMLElement>(yes ? '[data-really]' : '[data-delete]')?.focus()
}
</script>

<template>
  <div ref="area">
    <IconChoice v-model="model" :label="label" :options="choices" />
    <div v-if="pictures" class="grid justify-items-start gap-1 pb-4" :aria-busy="busy">
      <template v-if="own">
        <AppButton v-if="!asking" data-delete @click="ask(true)">{{ t('project.pictureDelete') }}</AppButton>
        <div v-else role="group" :aria-label="t('project.pictureDelete')" class="grid gap-2 rounded border border-hair p-3">
          <p>{{ t('project.pictureDeleteText') }}</p>
          <div class="flex flex-wrap gap-2">
            <AppButton data-really variant="danger" :disabled="busy" @click="remove">{{ t('action.delete') }}</AppButton>
            <AppButton @click="ask(false)">{{ t('action.cancel') }}</AppButton>
          </div>
        </div>
      </template>
      <p v-if="uploads.length >= most">{{ t('project.pictureFull') }}</p>
      <template v-else>
        <FileButton single accept="image/png,image/jpeg,image/gif" :aria-busy="busy" @choose="choose">{{ t('project.pictureUpload') }}</FileButton>
        <p class="text-muted">{{ t('project.pictureUploadHint') }}</p>
      </template>
      <p role="alert" class="font-bold text-accent">{{ problem }}</p>
    </div>
  </div>
</template>
