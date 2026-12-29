<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { focusError } from '../app/focus'
import CustomControl from '../issues/CustomControl.vue'
import { useChoices, type Lists, type Option } from '../issues/choices'
import { draftFor, encode, isPartField, type Custom, type Draft } from '../issues/customFields'
import { useNames } from '../issues/names'
import RichText from '../richtext/RichText'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { commonMoves, edits, settable, type Mode } from './bulk'
import MoveChoices from './MoveChoices.vue'

const props = defineProps<{ ids: string[] }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const bulkText = (key: string) => {
  const message = `bulk.${key}`
  return t(message)
}
const router = useRouter()
const { forIssue, people } = useChoices()
const { formatDate, formatTime } = useDates()
const name = useNames()
const step = ref(0)
const action = ref('fields')
const actions = ['fields', 'transition', 'move', 'watch', 'unwatch', 'archive', 'delete']
const choices = (ids: string[]) => ids.map(value => ({ value, label: bulkText(value) }))
const notify = ref(true)
const mode = ref<Mode>('ADD')
const moves = ref<Option[]>([])
const move = ref('')
const lists = ref<Lists>()
const members = ref<Option[]>([])
const key = ref('')
const draft = ref<Draft>(null)
const error = ref('')
const failed = ref('')
const busy = ref(false)
const form = ref<HTMLElement>()
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())
const withValues = computed(() => ['fields', 'transition', 'move'].includes(action.value))
const places = ref<InstanceType<typeof MoveChoices>>()
const plan = ref<Schemas['IssueBulkMovePayload']['targetToSourcesMapping']>()
const multiple = computed(() => key.value === 'labels' || isPartField(key.value))
const fields = computed<Custom[]>(() => {
  const l = lists.value
  if (!l) return []
  return settable(l, t)
})
const field = computed(() => fields.value.find(f => f.key === key.value))
watch(key, () => {
  draft.value = field.value ? draftFor(field.value, null) : null
  error.value = ''
  mode.value = 'ADD'
})
const encoded = computed(() => field.value ? encode(field.value, draft.value, locale.value) : {})
const preview = computed(() => {
  if (Array.isArray(draft.value)) return draft.value.map(v => v.label).join(', ')
  if (typeof draft.value !== 'string' || !draft.value) return ''
  if (field.value?.kind === 'datepicker') return formatDate(draft.value)
  if (field.value?.kind === 'datetime') return formatTime(String(encoded.value.value))
  return draft.value
})

async function show(n: number) {
  step.value = n
  error.value = failed.value = ''
  await nextTick()
  form.value?.querySelector<HTMLElement>('h3')?.focus()
}

async function advance() {
  if (busy.value) return
  if (step.value === 2) return submit()
  if (step.value === 1 && action.value === 'move') {
    plan.value = places.value?.plan()
    return plan.value ? show(2) : focusError(form.value ?? null)
  }
  if (step.value === 1) {
    const required = ['priority', 'issuetype', 'summary', 'reporter'].includes(key.value) || field.value?.kind === 'datetime'
    if (action.value === 'transition') error.value = move.value ? '' : t('screens.missing')
    else if (encoded.value.error) error.value = t(encoded.value.error)
    else if (key.value === 'labels' && preview.value.split(/\s+/).some(v => [...v].length > 255)) error.value = t('issue.labelTooLong')
    else if (!field.value || ((required || multiple.value) && !preview.value.trim())) error.value = t('screens.missing')
    else error.value = ''
    if (error.value) return focusError(form.value ?? null)
    return show(2)
  }
  if (!withValues.value) return show(2)
  if (action.value === 'move') return show(1)
  busy.value = true
  failed.value = ''
  try {
    const requested = action.value
    if (requested === 'fields') {
      const first = props.ids[0]!
      const [meta, users] = await Promise.all([forIssue(first), people('', null, first)])
      if (!meta || !users) throw new Error()
      lists.value = meta
      members.value = users.filter(o => o.value)
      key.value = fields.value[0]?.key ?? ''
    } else {
      moves.value = (await commonMoves(props.ids, controller.signal)).map(o => ({ ...o, label: name('status', o.label) }))
      if (!moves.value.length) { failed.value = 'bulk.noMoves'; return }
      move.value = moves.value[0]!.value
    }
    if (action.value === requested && open.value) await show(1)
  } catch {
    failed.value = 'issue.loadChoicesFailed'
  } finally {
    busy.value = false
  }
}

function send() {
  const selected = { selectedIssueIdsOrKeys: props.ids }
  const sendBulkNotification = notify.value
  switch (action.value) {
    case 'fields': {
      const editedFieldsInput = edits(field.value!, draft.value, encoded.value.value, mode.value)
      return api.POST('/rest/api/3/bulk/issues/fields', { body: { ...selected, sendBulkNotification, selectedActions: [key.value], editedFieldsInput } })
    }
    case 'transition': {
      const bulkTransitionInputs = [{ ...selected, transitionId: move.value }]
      return api.POST('/rest/api/3/bulk/issues/transition', { body: { sendBulkNotification, bulkTransitionInputs } })
    }
    case 'move': return api.POST('/rest/api/3/bulk/issues/move', { body: { sendBulkNotification, targetToSourcesMapping: plan.value! } })
    case 'archive': return api.POST('/rest/gidora/1/bulk/archive', { body: { ...selected, sendBulkNotification: false } })
    case 'delete': return api.POST('/rest/api/3/bulk/issues/delete', { body: { ...selected, sendBulkNotification: false } })
    case 'watch': return api.POST('/rest/api/3/bulk/issues/watch', { body: selected })
    default: return api.POST('/rest/api/3/bulk/issues/unwatch', { body: selected })
  }
}

async function submit() {
  busy.value = true
  failed.value = ''
  try {
    const result = await send()
    if (!result.data?.taskId) { failed.value = result.response.status === 409 ? 'bulk.conflict' : 'issue.saveFailed'; return }
    if (!open.value) return
    open.value = false
    await nextTick()
    await router.push('/bulk/' + result.data.taskId)
  } catch {
    failed.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t('bulk.start')" :dirty="!!draft || (step > 0 && withValues)">
    <form id="bulk-change" ref="form" class="grid gap-3 wrap-anywhere" novalidate @submit.prevent="advance">
      <h3 tabindex="-1">{{ t(['bulk.what', 'bulk.values', 'bulk.review'][step]!) }}</h3>
      <FormField v-if="step === 0" :label="t('bulk.action')">
        <SelectInput v-model="action" :options="choices(actions)" @update:model-value="failed = ''" />
      </FormField>
      <MoveChoices v-if="step && action === 'move'" v-show="step === 1" ref="places" :ids="ids" />
      <CheckBox v-if="step === 1 && action === 'move'" v-model="notify" :label="t('bulk.notify')" />
      <template v-else-if="step === 1">
        <FormField v-if="action === 'transition'" :label="t('bulk.transition')" :error="error">
          <SelectInput v-model="move" :options="moves" />
        </FormField>
        <template v-else>
          <p>{{ t('bulk.first') }}</p>
          <FormField :label="t('bulk.field')">
            <SearchInput v-model="key" :options="fields.map(f => ({ value: f.key, label: f.name }))" />
          </FormField>
          <FormField v-if="multiple" :label="t('bulk.mode')">
            <SelectInput :model-value="mode" @update:model-value="mode = $event as Mode" :options="choices(['ADD', 'REMOVE', 'REPLACE'])" />
          </FormField>
          <FormField v-if="field" :key="key" :label="field.name" :error="error" :hint="key === 'labels' ? t('issue.labelsHint') : undefined">
            <CustomControl v-model="draft" :field="field" :members="members" />
          </FormField>
        </template>
        <CheckBox v-model="notify" :label="t('bulk.notify')" />
      </template>
      <template v-if="step === 2">
        <p class="font-bold">{{ bulkText(action) }}</p>
        <p>{{ t(action === 'delete' ? 'bulk.confirm' : 'bulk.selected', { count: ids.length }) }}</p>
        <p v-if="action === 'archive'">{{ t('archive.bulkText') }}</p>
        <template v-if="action === 'fields' && field">
          <p><bdi>{{ field.name }}</bdi> {{ multiple ? bulkText(mode) : '' }}</p>
          <RichText v-if="draft && typeof draft === 'object' && !Array.isArray(draft)" :doc="draft" />
          <bdi v-else>{{ preview || t('issue.none') }}</bdi>
        </template>
        <dl v-if="action === 'move'" class="grid gap-2">
          <div v-for="[label, value] in places?.review" :key="label"><dt class="font-bold"><bdi>{{ label }}</bdi></dt><dd><bdi>{{ value }}</bdi></dd></div>
        </dl>
        <bdi v-if="action === 'transition'">{{ moves.find(o => o.value === move)?.label }}</bdi>
        <p v-if="withValues">{{ t(notify ? 'bulk.notify' : 'bulk.silent') }}</p>
      </template>
      <LoadingSpinner v-if="busy" />
      <p v-if="failed" role="alert" class="text-accent">{{ t(failed) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="step" @click="!busy && show(step === 2 && withValues ? 1 : 0)">{{ t('bulk.back') }}</AppButton>
      <AppButton type="submit" form="bulk-change" :variant="step === 2 && action === 'delete' ? 'danger' : 'primary'">
        {{ t(step === 2 ? (action === 'delete' ? 'action.delete' : 'bulk.apply') : 'bulk.next') }}
      </AppButton>
    </template>
  </AppDialog>
</template>
