<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { usePart } from '../app/changes'
import { useDates } from '../app/dates'
import { catchFocus, showMore, pageHeading } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { webHost } from './webLinks'

const props = defineProps<{ issue: string }>()
const { t } = useI18n()
const { formatTime } = useDates()
// Commits come last, because there can be many.
const groups = ['pullRequests', 'builds', 'deployments', 'branches', 'commits'] as const
function message(key: string) {
  const name = `development.${key}`
  return t(name)
}
const icons: Record<string, string> = {
  OPEN: '○', MERGED: '✓', DECLINED: '×', UNKNOWN: '?',
  pending: '◷', in_progress: '▶', successful: '✓', failed: '×', cancelled: '⊘', rolled_back: '↶', unknown: '?',
}
const section = ref<HTMLElement>()
const result = ref<Schemas['IssueDevelopment']>()
const visible = computed(() => groups.filter(key => result.value?.[key].length))
const busy = ref(false)
const failure = ref('')
onMounted(load)

async function load() {
  if (busy.value) return
  busy.value = true
  const startAt = result.value?.commits.length ?? 0
  try {
    const { data, response } = await api.GET('/rest/gidora/1/issue/{issueIdOrKey}/development', {
      params: { path: { issueIdOrKey: props.issue }, query: { startAt } },
    })
    if (data) {
      if (result.value) data.commits = result.value.commits.concat(data.commits)
      result.value = data
      failure.value = ''
    } else failure.value = response.status === 404 ? 'issue.notFound' : 'development.error'
  } catch {
    failure.value = 'development.error'
  } finally {
    busy.value = false
    if (failure.value) {
      result.value = undefined
      void catchFocus(() => section.value?.querySelector('button'))
    }
  }
}

/** The newest again. Commits of later pages stay, after those that are new. */
async function renew() {
  const before = result.value
  if (busy.value || !before) return
  const { data } = await api.GET('/rest/gidora/1/issue/{issueIdOrKey}/development', {
    params: { path: { issueIdOrKey: props.issue }, query: { startAt: 0 } },
  }).catch(() => ({ data: undefined }))
  if (!data || busy.value || result.value !== before) return
  const known = new Set(data.commits.map((c) => c.url))
  if (before.commits.length > data.commits.length) data.commits.push(...before.commits.filter((c) => !known.has(c.url)))
  result.value = data
}
usePart(renew)

async function retry() {
  await load()
  await catchFocus(() => section.value?.querySelector('h2') ?? pageHeading())
}
</script>

<template>
  <section v-if="busy || failure || visible.length" ref="section" data-development class="mt-8 min-w-0 wrap-anywhere">
    <h2 tabindex="-1" class="text-lg">{{ t('development.title') }}</h2>
    <EmptyState v-if="failure" :title="t(failure)"><AppButton @click="retry">{{ t('error.retry') }}</AppButton></EmptyState>
    <template v-for="key in visible" :key="key">
      <h3 class="mt-4 font-bold">{{ message(key) }} <span v-if="key === 'commits'">({{ result?.totalCommits }})</span></h3>
      <ul :data-group="key">
        <li v-for="(item, index) in result?.[key]" :key="index" class="border-b border-hair pb-2">
          <a v-if="webHost(item.url)" class="flex min-h-11 items-center text-accent underline hover:text-accent-hover"
            :href="item.url" target="_blank" rel="noopener noreferrer"><bdi>{{ item.title }}</bdi></a>
          <bdi v-else>{{ item.title }}</bdi>
          <div class="flex flex-wrap items-center gap-x-3 text-sm text-muted">
            <span v-if="item.state" class="font-bold"><span aria-hidden="true">{{ icons[item.state] }}</span> {{ message(item.state.toLowerCase()) }}</span>
            <bdi v-if="item.detail">{{ item.detail }}</bdi>
            <bdi v-if="item.author">{{ item.author }}</bdi>
            <bdi>{{ formatTime(item.updated) }}</bdi>
            <bdi>{{ webHost(item.url) }}</bdi>
          </div>
        </li>
      </ul>
      <AppButton v-if="key === 'commits' && result && result.commits.length < result.totalCommits" class="mt-2"
        @click="showMore(() => section?.querySelector('[data-group=commits]'), load)">{{ t('development.more') }}</AppButton>
    </template>
    <LoadingSpinner v-if="busy" />
  </section>
</template>
