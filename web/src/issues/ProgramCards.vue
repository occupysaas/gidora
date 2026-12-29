<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { usePart } from '../app/changes'
import { useDates } from '../app/dates'
import { catchFocus, pageHeading } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import { webHost } from './webLinks'

const props = defineProps<{ issue: string }>()
const { t } = useI18n()
const { formatTime } = useDates()
const states = {
  good: { icon: '✓', text: 'cards.good' },
  inProgress: { icon: '▶', text: 'cards.inProgress' },
  attention: { icon: '!', text: 'cards.attention' },
  problem: { icon: '×', text: 'cards.problem' },
} as const
const section = ref<HTMLElement>()
const cards = ref<Schemas['IssueCard'][]>([])
const failed = ref(false)

let latest = 0
/** Reads the cards, unless a later call already did. */
async function read() {
  const call = ++latest
  const { data } = await api.GET('/rest/gidora/1/issue/{issueIdOrKey}/cards', { params: { path: { issueIdOrKey: props.issue } } }).catch(() => ({ data: undefined }))
  if (call !== latest) return true
  if (data) {
    cards.value = data.cards
    failed.value = false
  }
  return !!data
}
async function load() {
  if (!await read()) failed.value = true
}
onMounted(load)
// An error keeps what is shown, and the page tries again.
usePart(async () => {
  if (!await read() && !failed.value) throw new Error()
})
async function retry() {
  await load()
  await catchFocus(() => section.value?.querySelector('h2') ?? pageHeading())
}
</script>

<template>
  <section v-if="failed || cards.length" ref="section" data-cards class="mt-8 min-w-0 wrap-anywhere">
    <h2 tabindex="-1" class="text-lg">{{ t('cards.title') }}</h2>
    <EmptyState v-if="failed" :title="t('cards.error')"><AppButton @click="retry">{{ t('error.retry') }}</AppButton></EmptyState>
    <ul v-else class="mt-2 grid gap-3">
      <li v-for="card in cards" :key="card.programId" class="rounded border border-hair p-3">
        <h3 class="font-bold">
          <a v-if="card.url && webHost(card.url)" class="inline-flex min-h-11 items-center text-accent underline hover:text-accent-hover"
            :href="card.url" target="_blank" rel="noopener noreferrer"><bdi>{{ card.title }}</bdi></a>
          <bdi v-else>{{ card.title }}</bdi>
        </h3>
        <p v-if="card.state" class="font-bold"><span aria-hidden="true">{{ states[card.state].icon }}</span> {{ t(states[card.state].text) }}</p>
        <dl v-if="card.lines.length" class="mt-2 grid gap-x-4 gap-y-1 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
          <template v-for="(line, n) in card.lines" :key="n">
            <dt class="text-muted"><bdi>{{ line.name }}</bdi></dt>
            <dd><bdi>{{ line.value }}</bdi></dd>
          </template>
        </dl>
        <p class="mt-2 flex flex-wrap gap-x-3 text-sm text-muted">
          <bdi>{{ card.program }}</bdi>
          <bdi>{{ formatTime(card.updated) }}</bdi>
          <bdi v-if="card.url">{{ webHost(card.url) }}</bdi>
        </p>
      </li>
    </ul>
  </section>
</template>
