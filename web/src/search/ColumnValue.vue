<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { duration } from '../issues/duration'
import { isPartField } from '../issues/customFields'
import CustomValue from '../issues/CustomValue.vue'
import { otherEnd } from '../issues/links'
import { useNames } from '../issues/names'
import TypeName from '../issues/TypeName.vue'
import PriorityName from '../issues/PriorityName.vue'
import RichText from '../richtext/RichText'
import type { Doc } from '../richtext/doc'
import type { Column } from './columns'

const props = defineProps<{ column: Column; issue: Schemas['IssueBean'] }>()
const { t, n } = useI18n()
const { formatTime, formatDate } = useDates()
const name = useNames()
const fields = computed(() => props.issue.fields)

const text = computed(() => {
  const f = fields.value
  switch (props.column.id) {
    case 'status': return name('status', f?.status?.name)
    case 'priority': return name('priority', f?.priority?.name)
    case 'resolution': return name('resolution', f?.resolution?.name)
    case 'assignee': return f?.assignee?.displayName ?? t('issue.nobody')
    case 'reporter': return f?.reporter?.displayName
    case 'project': return f?.project?.name
    case 'created': return f?.created && formatTime(f.created)
    case 'updated': return f?.updated && formatTime(f.updated)
    case 'duedate': return f?.duedate && formatDate(f.duedate)
    case 'sprint': return f?.sprint?.name
    case 'parent': return f?.parent?.key
    case 'security': return f?.security?.name
    case 'attachment': return n(f?.attachment?.length ?? 0)
    case 'watches': return n(f?.watches?.watchCount ?? 0)
    case 'timeoriginalestimate': return duration(f?.timeoriginalestimate)
    case 'timeestimate': return duration(f?.timeestimate)
    case 'timespent': return duration(f?.timespent ?? 0)
    case 'votes': return n(f?.votes?.votes ?? 0)
  }
})
const list = computed(() => props.column.id === 'labels' ? fields.value?.labels
  : isPartField(props.column.id) ? fields.value?.[props.column.id]?.map((c) => c.name)
  : props.column.id === 'subtasks' ? fields.value?.subtasks?.map((i) => i.key)
  : props.column.id === 'closedSprints' ? fields.value?.closedSprints?.map((s) => s.name)
    : props.column.id === 'issuelinks' ? [...new Set(fields.value?.issuelinks?.map((l) => otherEnd(l).key))] : undefined)
</script>

<template>
  <CustomValue v-if="column.custom" :field="column.custom" :value="fields?.[column.id]" />
  <RichText v-else-if="column.id === 'description' && fields?.description" :doc="fields.description as Doc" />
  <TypeName v-else-if="column.id === 'issuetype' && fields?.issuetype" :type="fields.issuetype" />
  <PriorityName v-else-if="column.id === 'priority' && fields?.priority" :priority="fields.priority" />
  <span v-else-if="list?.length" class="flex min-w-0 flex-wrap gap-1">
    <bdi v-for="(item, index) in list" :key="index" class="min-w-0 rounded bg-tag px-2">{{ item }}</bdi>
  </span>
  <bdi v-else-if="text">{{ text }}</bdi>
  <span v-else class="text-muted">{{ t('issue.none') }}</span>
</template>
