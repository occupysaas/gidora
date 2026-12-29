<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { usePart } from '../app/changes'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import IconButton from '../ui/IconButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import TextInput from '../ui/TextInput.vue'
import { webHost, webTitle } from './webLinks'

type Link = Schemas['RemoteIssueLink']
const props = defineProps<{ issue: string; canLink: boolean; refresh: () => Promise<unknown> }>()
const { t } = useI18n()
const path = '/rest/api/3/issue/{issueIdOrKey}/remotelink'
const one = '/rest/api/3/issue/{issueIdOrKey}/remotelink/{linkId}'
const params = { path: { issueIdOrKey: props.issue } }
const heading = useTemplateRef<HTMLElement>('heading')
const links = ref<Link[]>()
const failure = ref('')

onMounted(load)
async function load() {
  failure.value = ''
  try {
    const { data, response } = await api.GET(path, { params })
    if (Array.isArray(data) && data.every((l) => l.object && l.id != null)) {
      links.value = data
      return
    }
    failure.value = response.status === 404 ? 'issue.notFound' : 'error.title'
  } catch {
    failure.value = 'error.title'
  }
  links.value = undefined
}

usePart(async () => {
  const before = links.value
  if (!before) return
  const { data } = await api.GET(path, { params }).catch(() => ({ data: undefined }))
  if (Array.isArray(data) && data.every((l) => l.object && l.id != null) && links.value === before && !open.value) links.value = data
})

const open = ref(false)
const removing = ref(false)
const chosen = ref<Link>()
const title = ref('')
const address = ref('')
const errors = ref<Record<string, string>>({})
const error = ref('')
const dirty = computed(() => !removing.value && (title.value !== (chosen.value?.object?.title ?? '') || address.value !== (chosen.value?.object?.url ?? '')))
let busy = false

function start(link?: Link, remove = false) {
  if (busy) return
  chosen.value = link
  removing.value = remove
  title.value = link?.object?.title ?? ''
  address.value = link?.object?.url ?? ''
  errors.value = {}
  error.value = ''
  open.value = true
}

async function save() {
  if (busy) return
  error.value = ''
  errors.value = {}
  const old = chosen.value
  const object = { ...old?.object, title: title.value, url: address.value }
  if (!removing.value) {
    if (!webTitle(object.title)) errors.value.title = t('web.titleWrong')
    if (!webHost(object.url)) errors.value.url = t('web.urlWrong')
    if (errors.value.title || errors.value.url) return focusError('#web-form')
  }
  const body = { application: old?.application, relationship: old?.relationship, globalId: old?.globalId, object }
  const target = { path: { ...params.path, linkId: String(old?.id) } }
  busy = true
  try {
    const { response, error: refused } = removing.value ? await api.DELETE(one, { params: target })
      : old ? await api.PUT(one, { params: target, body }) : await api.POST(path, { params, body })
    if (!response.ok) {
      const fields = (refused as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
      if (fields['object.url']) errors.value.url = t('web.urlWrong')
      if (fields['object.title']) errors.value.title = t('web.titleWrong')
      if (errors.value.title || errors.value.url) return focusError('#web-form')
      error.value = fields.links ? 'web.limit' : response.status === 404 ? 'web.missing' : 'issue.saveFailed'
      if (response.status === 404) await load()
      return
    }
    await Promise.all([load(), props.refresh()])
    open.value = false
    void catchFocus(() => heading.value)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <h3 ref="heading" tabindex="-1" class="mt-4 flex min-h-11 items-center font-bold tracking-normal normal-case">{{ t('web.heading') }}</h3>
  <EmptyState v-if="failure" :title="t(failure)"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!links" />
  <template v-else>
    <EmptyState v-if="!links.length" quiet :title="t('web.empty')" />
    <ul v-else>
      <li v-for="link in links" :key="link.id" class="flex items-center gap-1 border-b border-hair py-2">
        <a v-if="webHost(link.object!.url)" :id="`web-${link.id}`" class="flex min-h-11 min-w-0 grow flex-col justify-center wrap-anywhere" :href="link.object!.url" target="_blank" rel="noopener noreferrer">
          <bdi class="text-accent underline">{{ link.object!.title }}</bdi>
          <bdi dir="ltr" class="text-sm text-muted">{{ webHost(link.object!.url) }}</bdi>
        </a>
        <p v-else :id="`web-${link.id}`" class="min-w-0 grow wrap-anywhere">
          <bdi>{{ link.object!.title }}</bdi> <bdi>{{ link.object!.url }}</bdi>
        </p>
        <template v-if="canLink">
          <IconButton icon="edit" :label="t('web.edit')" :aria-describedby="`web-${link.id}`" @click="start(link)" />
          <IconButton icon="trash" :label="t('web.remove')" :aria-describedby="`web-${link.id}`" @click="start(link, true)" />
        </template>
      </li>
    </ul>
    <AppButton v-if="canLink" class="mt-2" @click="start()">{{ t('web.add') }}</AppButton>
  </template>

  <AppDialog v-model:open="open" :title="t(removing ? 'web.confirm' : chosen ? 'web.edit' : 'web.add')" :dirty="dirty">
    <p v-if="removing" class="wrap-anywhere"><bdi>{{ title }}</bdi> <bdi>{{ address }}</bdi></p>
    <form v-else-if="open" id="web-form" class="grid gap-3 wrap-anywhere" novalidate @submit.prevent="save">
      <FormField :label="t('web.title') + ' *'" :error="errors.title"><TextInput v-model="title" dir="auto" /></FormField>
      <FormField :label="t('web.url') + ' *'" :error="errors.url"><TextInput v-model="address" dir="auto" inputmode="url" /></FormField>
    </form>
    <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="removing" variant="danger" @click="save">{{ t('web.remove') }}</AppButton>
      <AppButton v-else type="submit" form="web-form" variant="primary">{{ t('action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
