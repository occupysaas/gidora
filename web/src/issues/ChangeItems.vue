<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import AppIcon from '../ui/AppIcon.vue'
import { isolate } from './attachments'
import { useNames, type Kind } from './names'
import PriorityName from './PriorityName.vue'

// What changed on an issue: each field with its value before and after.
type Item = Schemas['ChangeDetails']
const props = defineProps<{ items: readonly Item[] }>()
const { t } = useI18n()
const { formatDate, formatMoment } = useDates()
const name = useNames()
const priorities = ref<Schemas['Priority'][]>([])
onMounted(async () => {
  if (!props.items.some((item) => item.fieldId === 'priority')) return
  try {
    const { data } = await api.GET('/rest/api/3/priority/search', { params: { query: { maxResults: '50' } } })
    priorities.value = data?.values ?? []
  } catch {
    // The names are still in the history.
  }
})

const labels: Record<string, string> = {
  Key: 'project.key',
  timeSpent: 'work.timeSpent',
  originalEstimate: 'work.originalEstimate',
  remainingEstimate: 'work.remainingEstimate',
  security: 'issue.security',
  summary: 'issue.summary',
  description: 'issue.description',
  issuetype: 'issue.type',
  status: 'issue.status',
  resolution: 'results.resolution',
  location: 'backlog.location',
  sprint: 'sprint.title',
  priority: 'issue.priority',
  assignee: 'issue.assignee',
  labels: 'issue.labels',
  components: 'issue.components',
  versions: 'issue.versions',
  fixVersions: 'issue.fixVersions',
  duedate: 'issue.dueDate',
  reporter: 'issue.reporter',
  attachment: 'attachment.title',
  archived: 'archive.entry',
  Link: 'links.entry',
  RemoteIssueLink: 'web.entry',
  parent: 'parent.title',
}
const kinds: Record<string, Kind> = { issuetype: 'type', status: 'status', resolution: 'resolution', priority: 'priority' }
const label = (item: Item) => (labels[item.fieldId ?? ''] ? t(labels[item.fieldId!]!) : item.field)
// Only a field with a date and a time has this in place of an ID.
const exact = /^\d{4}-\d\d-\d\dT[\d:.]+\+0000$/
function value(item: Item, text?: string, id?: string) {
  if (!text) return ''
  if (item.fieldId?.startsWith('customfield_') && id && exact.test(id)) return formatMoment(id)
  // Such as "blocks DEMO-2". The ID is the key of the other issue.
  if (item.fieldId === 'Link' && id && text.endsWith(' ' + id)) return `${name('link', text.slice(0, -id.length - 1))} ${isolate(id)}`
  if (item.fieldId === 'location') return t(text === 'Backlog' ? 'nav.backlog' : 'nav.board')
  if (item.fieldId === 'archived') return t('archive.archived')
  if (item.fieldId === 'duedate') return formatDate(text)
  const kind = kinds[item.fieldId ?? '']
  return kind ? name(kind, text) : text
}
const priorityOf = (id?: string) => (id ? priorities.value.find((p) => p.id === id) : undefined)
/** Before and after. `toString` is also a method, so it can't be read blindly. */
const sides = (item: Item) => [
  { title: t('history.before'), text: value(item, item.fromString, item.from), priority: item.fieldId === 'priority' ? priorityOf(item.from) : undefined },
  { title: t('history.after'), text: value(item, Object.hasOwn(item, 'toString') ? item.toString as unknown as string : '', item.to), priority: item.fieldId === 'priority' ? priorityOf(item.to) : undefined },
]
</script>

<template>
  <dl class="grid gap-1">
    <div v-for="(item, n) in items" :key="n" class="flex flex-wrap gap-x-3">
      <dt class="min-w-0 wrap-anywhere text-muted"><bdi>{{ label(item) }}</bdi></dt>
      <dd v-if="item.fieldId === 'description'">{{ t('history.descriptionChanged') }}</dd>
      <dd v-else class="flex min-w-0 flex-wrap items-center gap-x-2 wrap-anywhere">
        <template v-for="(side, end) in sides(item)" :key="end">
          <AppIcon v-if="end === 1" name="arrow" class="text-muted" />
          <span class="min-w-0">
            <span class="sr-only">{{ side.title }}: </span>
            <PriorityName v-if="side.priority" :priority="side.priority" />
            <bdi v-else-if="side.text">{{ side.text }}</bdi>
            <span v-else class="text-muted">{{ item.fieldId === 'assignee' ? t('issue.nobody') : t('issue.none') }}</span>
          </span>
        </template>
      </dd>
    </div>
  </dl>
</template>
