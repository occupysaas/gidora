<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { showMore } from '../app/focus'
import PersonPicture from '../people/PersonPicture.vue'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import ChangeItems from './ChangeItems.vue'
import { usePaged } from './paged'
import { useRuleMark } from './ruleMark'
import type { Fields } from './useIssue'

const props = defineProps<{ issue: string; fields: Fields }>()
const { t } = useI18n()
const { formatTime } = useDates()
const ruleMark = useRuleMark()

const { items, total, failed, load } = usePaged<Schemas['Changelog']>(async (startAt) => {
  const { data } = await api.GET('/rest/api/3/issue/{issueIdOrKey}/changelog', { params: { path: { issueIdOrKey: props.issue }, query: { startAt, maxResults: 50 } } })
  return data
})
const list = useTemplateRef<HTMLElement>('list')
onMounted(() => load())
// After a change, the next page is what's new. With older ones still to come,
// "Show more" gets there.
// A link to an issue that not everyone here sees leaves the time alone.
watch(() => [props.fields.updated, ...(props.fields.issuelinks ?? []).map((l) => l.id)].join(), () => {
  if (!items.value || items.value.length >= total.value) void load()
})
</script>

<template>
  <LoadingSpinner v-if="!items && !failed" />
  <ol v-if="items" ref="list" class="mb-4">
    <li class="border-b border-hair pb-3">
      <p class="wrap-anywhere"><PersonPicture :person="fields.reporter" /><bdi class="font-bold">{{ fields.reporter?.displayName }}</bdi><span class="ms-2 text-sm text-muted">{{ fields.created && formatTime(fields.created) }}</span></p>
      <p>{{ t('history.created') }}</p>
    </li>
    <li v-for="entry in items" :key="entry.id" class="border-b border-hair py-3">
      <p class="wrap-anywhere"><PersonPicture :person="entry.author" /><bdi class="font-bold">{{ entry.author?.displayName }}</bdi><span class="ms-2 text-sm text-muted">{{ formatTime(entry.created!) }}</span></p>
      <p v-if="entry.historyMetadata" data-by-rule class="text-sm wrap-anywhere">{{ ruleMark(entry.historyMetadata) }}</p>
      <ChangeItems :items="entry.items ?? []" />
    </li>
  </ol>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
  <AppButton v-else-if="items && items.length < total" @click="showMore(() => list, load)">{{ t('activity.more') }}</AppButton>
</template>
