<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import PersonPicture from '../people/PersonPicture.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

const props = defineProps<{ issue: string; summary: Schemas['Watchers']; fixed?: boolean; refresh: () => Promise<boolean> }>()
const emit = defineEmits<{ missing: [] }>()
const session = useSessionStore()
const { t } = useI18n()
const path = '/rest/api/3/issue/{issueIdOrKey}/watchers'
const params = { path: { issueIdOrKey: props.issue } }
const open = ref(false)
const people = ref<Schemas['UserDetails'][]>()
const saving = ref(false)
const failed = ref(false)
const listFailed = ref(false)
let latest = 0
onBeforeUnmount(() => { latest++ })

async function show() {
  if (saving.value) return
  open.value = true
  const mine = ++latest
  people.value = undefined
  listFailed.value = false
  try {
    const { data, response } = await api.GET(path, { params })
    if (mine !== latest || !open.value) return
    if (response.status === 404) emit('missing')
    else if (data?.watchers) people.value = data.watchers
    else listFailed.value = true
  } catch {
    if (mine === latest) listFailed.value = true
  }
}

async function change() {
  const accountId = session.user?.accountId
  if (!accountId || saving.value) return
  const mine = ++latest
  saving.value = true
  try {
    if (!failed.value) {
      const { response } = props.summary.isWatching
        ? await api.DELETE(path, { params: { ...params, query: { accountId } } })
        : await api.POST(path, { params, body: accountId })
      if (mine !== latest) return
      if (response.status === 404) return emit('missing')
      if (!response.ok) {
        failed.value = true
        return
      }
    }
    failed.value = !(await props.refresh())
  } catch {
    failed.value = true
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="flex min-w-0 flex-wrap gap-2 wrap-anywhere">
    <AppButton v-if="!fixed" class="max-w-full" :aria-busy="saving" @click="change">
      {{ failed ? t('error.retry') : t(summary.isWatching ? 'watch.stop' : 'watch.start', { count: summary.watchCount }) }}
    </AppButton>
    <AppButton class="max-w-full" @click="show">{{ t('watch.people') }}</AppButton>
    <p v-if="failed" role="alert" class="font-bold text-accent">{{ t('error.text') }}</p>
    <AppDialog v-model:open="open" :title="t('watch.people')">
      <EmptyState v-if="listFailed" :title="t('error.title')">
        <AppButton @click="show">{{ t('error.retry') }}</AppButton>
      </EmptyState>
      <LoadingSpinner v-else-if="!people" />
      <EmptyState v-else-if="!people.length" :title="t('watch.empty')" />
      <ul v-else class="grid gap-2 wrap-anywhere">
        <li v-for="person in people" :key="person.accountId"><PersonPicture :person="person" /><bdi>{{ person.displayName }}</bdi></li>
      </ul>
    </AppDialog>
  </div>
</template>
