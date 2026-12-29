<script setup lang="ts">
import { onBeforeUnmount, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import PersonPicture from '../people/PersonPicture.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

const props = defineProps<{ issue: string; summary: Schemas['Votes']; resolved: boolean; refresh: () => Promise<boolean> }>()
const emit = defineEmits<{ missing: [] }>()
const { t } = useI18n()
const path = '/rest/api/3/issue/{issueIdOrKey}/votes'
const params = { path: { issueIdOrKey: props.issue } }
const root = useTemplateRef<HTMLElement>('root')
const open = ref(false)
const list = ref<Schemas['Votes']>()
const saving = ref(false)
const failed = ref(false)
const listFailed = ref(false)
const message = ref('')
let latest = 0
onBeforeUnmount(() => { latest++ })

async function show() {
  if (saving.value) return
  open.value = true
  const mine = ++latest
  list.value = undefined
  listFailed.value = false
  try {
    const { data, response } = await api.GET(path, { params })
    if (mine !== latest || !open.value) return
    if (response.status === 404) emit('missing')
    else if (data?.voters) list.value = data
    else listFailed.value = true
  } catch {
    if (mine === latest) listFailed.value = true
  }
}

async function change() {
  if (saving.value) return
  const mine = ++latest
  saving.value = true
  message.value = ''
  try {
    if (!failed.value) {
      const remove = props.summary.hasVoted
      const { response } = remove ? await api.DELETE(path, { params }) : await api.POST(path, { params })
      if (mine !== latest) return
      if (response.ok) message.value = remove ? 'vote.removed' : 'vote.added'
      else if (response.status === 413) message.value = 'vote.limit'
      else if (![400, 404].includes(response.status)) {
        failed.value = true
        return
      }
    }
    // Another tab may have changed the vote or resolved the issue.
    failed.value = !(await props.refresh())
    if (props.resolved) void catchFocus(() => root.value?.querySelector('button'))
  } catch {
    failed.value = true
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div ref="root" class="flex min-w-0 flex-wrap items-center gap-2 wrap-anywhere">
    <span v-if="resolved && !failed">{{ t(summary.hasVoted ? 'vote.mine' : 'vote.total', { count: summary.votes }) }}</span>
    <AppButton v-else class="max-w-full" :aria-busy="saving" @click="change">
      {{ failed ? t('error.retry') : t(summary.hasVoted ? 'vote.remove' : 'vote.add', { count: summary.votes }) }}
    </AppButton>
    <AppButton class="max-w-full" @click="show">{{ t('vote.people') }}</AppButton>
    <p role="status" :class="{ 'sr-only': message !== 'vote.limit' }">{{ message && t(message) }}</p>
    <p v-if="failed" role="alert" class="font-bold text-accent">{{ t('error.text') }}</p>
    <AppDialog v-model:open="open" :title="t('vote.people')">
      <EmptyState v-if="listFailed" :title="t('error.title')">
        <AppButton @click="show">{{ t('error.retry') }}</AppButton>
      </EmptyState>
      <LoadingSpinner v-else-if="!list?.voters" />
      <EmptyState v-else-if="!list.votes" :title="t('vote.empty')" />
      <template v-else>
        <p v-if="list.votes > list.voters.length">{{ t('vote.private') }}</p>
        <ul v-if="list.voters.length" class="grid gap-2 wrap-anywhere">
          <li v-for="person in list.voters" :key="person.accountId"><PersonPicture :person="person" /><bdi>{{ person.displayName }}</bdi></li>
        </ul>
      </template>
    </AppDialog>
  </div>
</template>
