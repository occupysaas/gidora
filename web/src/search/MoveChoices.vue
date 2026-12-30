<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import CustomControl from '../issues/CustomControl.vue'
import { useChoices, type Lists, type Option } from '../issues/choices'
import { draftFor, encode, isPartField, type Custom, type Draft } from '../issues/customFields'
import { useNames } from '../issues/names'
import { isBlank, type Doc } from '../richtext/doc'
import AppButton from '../ui/AppButton.vue'
import { seconds } from '../issues/duration'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { moved, settable } from './bulk'

// Where selected issues go, and what the new project needs to know about them.
/** `below` has the security levels of its sub-tasks. */
type Issue = { id: string; fields: Record<string, any>; below: string[] }
type Kind = { id: string; name: string; subtask: boolean; statuses: Schemas['StatusDetails'][] }
const props = defineProps<{ ids: string[] }>()
const { t, locale } = useI18n()
const { projects, forProject, people } = useChoices()
const name = useNames()

const issues = shallowRef<Issue[]>([])
const places = ref<{ value: string; label: string }[]>([])
const project = ref('')
const kinds = shallowRef<Kind[]>([])
/** What new issues of each type need. */
const forms = shallowRef<Record<string, Lists>>({})
const members = ref<Option[]>([])
const types = reactive<Record<string, string>>({})
const statuses = reactive<Record<string, string>>({})
const drafts = reactive<Record<string, Draft>>({})
const levels = reactive<Record<string, string>>({})
const errors = ref<Record<string, string>>({})
const busy = ref(true)
const failed = ref(false)
const controller = new AbortController()
const { signal } = controller
onBeforeUnmount(() => controller.abort())

async function read(ids: string[], fields: string[]) {
  const all: Omit<Issue, 'below'>[] = []
  for (let n = 0; n < ids.length; n += 100) {
    const { data } = await api.POST('/rest/api/3/issue/bulkfetch', { signal, body: { issueIdsOrKeys: ids.slice(n, n + 100), fields } })
    if (!data?.issues) throw new Error()
    all.push(...data.issues as typeof all)
  }
  return all
}

let version = 0
/** Runs the newest request only, and says so while it runs. */
async function load(work: (current: () => boolean) => Promise<void>) {
  const mine = ++version
  busy.value = true
  failed.value = false
  try {
    await work(() => mine === version && !signal.aborted)
  } catch {
    if (mine === version) failed.value = true
  } finally {
    if (mine === version) busy.value = false
  }
}
const start = () => load(async (current) => {
  const [found, all] = await Promise.all([read(props.ids, ['issuetype', 'status', 'parent', 'project', 'security', 'subtasks']), projects()])
  const children = found.flatMap(i => (i.fields.subtasks ?? []) as { id: string }[]).map(c => c.id)
  const levelOf = new Map((children.length ? await read(children, ['security']) : []).map(c => [c.id, c.fields.security?.id as string | undefined]))
  if (!current()) return
  if (!all) throw new Error()
  // Sub-tasks come with their parent, so nobody has to say where they go.
  const chosen = new Set(found.map(i => i.id))
  issues.value = found.filter(i => !i.fields.issuetype.subtask || !chosen.has(i.fields.parent?.id))
    .map(i => ({ ...i, below: ((i.fields.subtasks ?? []) as { id: string }[]).map(c => levelOf.get(c.id) ?? '').filter(Boolean) }))
  const from = new Set(issues.value.map(i => i.fields.project.id))
  places.value = all.filter(p => from.size > 1 || !from.has(p.value))
})
onMounted(start)

const oldTypes = computed(() => [...new Map(issues.value.map(i => [i.fields.issuetype.id as string, i.fields.issuetype as { id: string; name: string }])).values()])
const newTypes = computed(() => kinds.value.filter(k => !k.subtask).map(k => ({ value: k.id, label: name('type', k.name) })))
const targets = computed(() => project.value && kinds.value.length ? [...new Set(oldTypes.value.map(o => types[o.id]!))].filter(Boolean) : [])
const goingTo = (target: string) => issues.value.filter(i => types[i.fields.issuetype.id] === target)

const choose = () => load(async (current) => {
  kinds.value = []
  members.value = []
  forms.value = {}
  errors.value = {}
  for (const list of [types, statuses, drafts, levels]) for (const key of Object.keys(list)) delete list[key]
  const projectIdOrKey = project.value
  if (!projectIdOrKey) return
  const { data } = await api.GET('/rest/api/3/project/{projectIdOrKey}/statuses', { signal, params: { path: { projectIdOrKey } } })
  if (!current()) return
  if (!data) throw new Error()
  kinds.value = data as Kind[]
  for (const old of oldTypes.value) types[old.id] = newTypes.value.find(k => k.value === old.id)?.value ?? newTypes.value[0]?.value ?? ''
  await needs(current)
})
watch(project, choose)

async function needs(current: () => boolean) {
  const known = { ...forms.value }
  for (const target of targets.value) {
    const form = known[target] ?? await forProject(project.value, () => target)
    if (!form) throw new Error()
    known[target] = form
  }
  const keys = [...new Set(targets.value.flatMap(target => known[target]!.required))].filter(k => !['project', 'issuetype', 'summary', 'parent', 'reporter', 'priority'].includes(k))
  const values = keys.length ? new Map((await read(issues.value.map(i => i.id), keys)).map(i => [i.id, i.fields])) : undefined
  const users = keys.length && !members.value.length ? await people(project.value) : members.value
  if (!current()) return
  if (!users) throw new Error()
  if (values) issues.value = issues.value.map(i => ({ ...i, fields: { ...i.fields, ...values.get(i.id) } }))
  members.value = users.filter(o => o.value)
  forms.value = known
}
function retype(old: string, target: string) {
  types[old] = target
  void load(needs)
}

/** The old statuses that the new workflow lacks. */
const missing = computed(() => targets.value.flatMap((target) => {
  const here = kinds.value.find(k => k.id === target)?.statuses ?? []
  const old = new Map(goingTo(target).map(i => [i.fields.status.id as string, i.fields.status as Schemas['StatusDetails']]))
  return [...old.values()].filter(s => !here.some(h => h.id === s.id)).map(s => ({
    key: target + ':' + s.id, target, old: s,
    options: here.map(h => ({ value: h.id!, label: name('status', h.name) })),
    usual: (here.find(h => h.statusCategory?.key === s.statusCategory?.key) ?? here[0])?.id ?? '',
  }))
}))
const empty = (i: Issue, f: Custom) => {
  const value = i.fields[f.key]
  // Whoever can't be assigned there is removed.
  if (f.key === 'assignee') return !members.value.some(m => m.value === value?.accountId)
  if (f.key === 'timetracking') return !value?.originalEstimate && !value?.remainingEstimate
  const offered = (name: string) => f.options.some(o => o.label.toLowerCase() === name.toLowerCase())
  if (isPartField(f.key)) return !(value as { name: string }[] ?? []).some(v => offered(v.name))
  // A choice that the project lacks is set aside.
  if (f.key.startsWith('customfield_') && ['select', 'multiselect'].includes(f.kind)) return ![value ?? []].flat().some((v: { value: string }) => offered(v.value))
  return value == null || value === '' || (Array.isArray(value) && !value.length) || (value.type === 'doc' && isBlank(value as Doc))
}
const asked = computed(() => targets.value.flatMap((target) => {
  const form = forms.value[target]
  if (!form) return []
  const estimate = { key: 'timetracking', name: t('work.originalEstimate'), kind: 'textfield', options: [] }
  return [...settable(form, t), estimate].filter(f => form.required.includes(f.key) && !['summary', 'issuetype', 'reporter', 'priority'].includes(f.key) && goingTo(target).some(i => empty(i, f)
      // Levels can hide the issue from its assignee, and only the server knows.
      || f.key === 'assignee' && form.security?.some(o => o.value)))
    .map(field => ({ key: target + ':' + field.key, target, field }))
}))
const lostLevels = computed(() => targets.value.flatMap((target) => {
  const form = forms.value[target]
  const options = form?.security ?? []
  // With a level that new issues get, there is nothing to ask.
  return form && !form.defaultLevel && goingTo(target).some(i => [i.fields.security?.id, ...i.below].some(level => level && !options.some(o => o.value === level)))
    ? [{ target, options, usual: options.find(o => o.value)?.value ?? '' }] : []
}))
watch([missing, asked, lostLevels], () => {
  for (const m of missing.value) statuses[m.key] ??= m.usual
  for (const a of asked.value) if (drafts[a.key] === undefined) drafts[a.key] = draftFor(a.field, null)
  for (const l of lostLevels.value) levels[l.target] ??= l.usual
}, { immediate: true, flush: 'sync' })

const typeName = (id: string) => newTypes.value.find(k => k.value === id)?.label ?? ''
/** Two new types can have fields and statuses with the same name. */
const labelled = (text: string, target: string) => targets.value.length > 1 ? `${text} (${typeName(target)})` : text

/** The groups to move, or nothing while an answer is missing. */
function plan() {
  errors.value = {}
  if (busy.value || failed.value) return
  if (!project.value) errors.value.project = t('screens.missing')
  const groups: Schemas['IssueBulkMovePayload']['targetToSourcesMapping'] = {}
  for (const target of targets.value) {
    const fields: Record<string, Schemas['MovedFieldValue']> = {}
    for (const { key, field } of asked.value.filter(a => a.target === target)) {
      const { value, error } = encode(field, drafts[key] ?? null, locale.value)
      const result = moved(field.key, value)
      if (error) errors.value[key] = t(error)
      else if (field.key === 'timetracking' && value && seconds(String(value)) == null) errors.value[key] = t('work.invalid')
      else if (Array.isArray(result.value) ? !result.value.some(v => v.trim()) : isBlank(result.value as Doc)) errors.value[key] = t('screens.missing')
      fields[field.key] = result
    }
    if (lostLevels.value.some(l => l.target === target)) fields.security = { value: [levels[target] || '-1'], retain: true }
    const chosen: Record<string, string[]> = {}
    for (const m of missing.value.filter(m => m.target === target)) (chosen[statuses[m.key]!] ??= []).push(m.old.id!)
    groups[`${project.value},${target}`] = {
      issueIdsOrKeys: goingTo(target).map(i => i.id), inferSubtaskTypeDefault: true, inferClassificationDefaults: true,
      inferStatusDefaults: false, inferFieldDefaults: false, targetStatus: [{ statuses: chosen }], targetMandatoryFields: [{ fields }],
    }
  }
  if (!Object.keys(errors.value).length && targets.value.length) return groups
}
/** What was chosen, as labels and values. */
const review = computed(() => [
  [t('bulk.moveProject'), places.value.find(p => p.value === project.value)?.label ?? ''],
  ...oldTypes.value.filter(o => types[o.id] && types[o.id] !== o.id).map(o => [t('bulk.moveType', { name: name('type', o.name) }), typeName(types[o.id]!)]),
  ...missing.value.map(m => [t('bulk.moveStatus', { name: labelled(name('status', m.old.name), m.target) }), m.options.find(o => o.value === statuses[m.key])?.label ?? '']),
] as [label: string, value: string][])
defineExpose({ plan, review })
</script>

<template>
  <div class="grid gap-3" :aria-busy="busy">
    <p>{{ t('bulk.moveText') }}</p>
    <p v-if="!busy && !failed && !places.length" role="alert">{{ t('bulk.moveNone') }}</p>
    <FormField v-if="places.length" :label="t('bulk.moveProject')" :error="errors.project">
      <SearchInput v-model="project" :options="places" />
    </FormField>
    <template v-if="project && newTypes.length">
      <FormField v-for="old in oldTypes" :key="old.id" :label="t('bulk.moveType', { name: name('type', old.name) })">
        <SelectInput :model-value="types[old.id]" :options="newTypes" @update:model-value="retype(old.id, $event ?? '')" />
      </FormField>
      <FormField v-for="m in missing" :key="m.key" :label="t('bulk.moveStatus', { name: labelled(name('status', m.old.name), m.target) })">
        <SelectInput v-model="statuses[m.key]" :options="m.options" />
      </FormField>
      <FormField v-for="a in asked" :key="a.key" :label="labelled(a.field.name, a.target)" :hint="t('bulk.moveFields')" :error="errors[a.key]">
        <CustomControl :model-value="drafts[a.key] ?? null" :field="a.field" :members="members" @update:model-value="drafts[a.key] = $event" />
      </FormField>
      <FormField v-for="l in lostLevels" :key="l.target" :label="labelled(t('issue.security'), l.target)">
        <SelectInput v-model="levels[l.target]" :options="l.options" />
      </FormField>
    </template>
    <LoadingSpinner v-if="busy" />
    <div v-if="failed" role="alert">
      <p class="text-accent">{{ t('issue.loadChoicesFailed') }}</p>
      <AppButton @click="project ? choose() : start()">{{ t('error.retry') }}</AppButton>
    </div>
  </div>
</template>
