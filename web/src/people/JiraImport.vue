<script setup lang="ts">
import { lower } from '../i18n'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import { cloudSite, edits, percent, totals } from './jira'

const path = '/rest/gidora/1/jira-import'
const { t } = useI18n()
const name = useNames()
const prefix = 'jira.'
const message = (code: string) => t(prefix + code, { task: name('type', 'Task'), medium: name('priority', 'Medium') })
const run = ref<Schemas['JiraRun']>()
const step = computed(() => run.value?.step ?? '')
const running = computed(() => ['checking', 'importing'].includes(step.value))
const action = computed(() => ({ idle: 'list', choose: 'check', checked: 'start', failed: 'resume', paused: 'resume' })[step.value])
const site = ref('')
const email = ref('')
const token = ref('')
const keys = ref<string[]>([])
const filter = ref('')
const matches = (text: string) => lower(text).includes(lower(filter.value.trim()))
const projects = computed(() => run.value?.projects.filter((p) => matches(p.key + ' ' + p.name)) ?? [])
const people = computed(() => run.value?.people.filter((p) => matches(p.name + ' ' + p.id + ' ' + p.email)) ?? [])
const addresses = computed(() => edits(run.value?.people ?? []))
const reviewed = ref(true)
const count = computed(() => totals(run.value?.projects ?? []))
// Watchers and links take most of an import: Jira gives them for one issue at a time.
const progress = computed(() => {
  const all = run.value?.projects ?? []
  const sum = (of: (p: Schemas['JiraProject']) => number) => all.reduce((total, p) => total + of(p), 0)
  return step.value === 'importing' ? percent(sum(p => p.issues + 9 * p.complete), 10 * sum(p => p.estimate)) : percent(count.value.issues, sum(p => p.estimate))
})
const failed = ref('')
const busy = ref(false)
const wrong = ref<Record<string, string>>({})
const error = ref('')
const dialog = ref('')
const groups = ['notes', 'comes', 'changes', 'behind']
useUnsaved(() => !!(token.value || keys.value.length || Object.keys(addresses.value).length || (step.value === 'idle' && (site.value || email.value))))

let timer: number | undefined
let request = 0
function poll() {
  window.clearTimeout(timer)
  if (running.value && !document.hidden && !failed.value && !busy.value) timer = window.setTimeout(load, 2000)
}
onMounted(() => {
  document.addEventListener('visibilitychange', poll)
  void load()
})
onUnmounted(() => {
  request++
  document.removeEventListener('visibilitychange', poll)
  window.clearTimeout(timer)
})

function show(data: Schemas['JiraRun']) {
  const changed = data.step !== step.value
  run.value = data
  error.value = ''
  wrong.value = {}
  if (changed) {
    filter.value = token.value = ''
    site.value = data.site
    email.value = data.email
    keys.value = []
    reviewed.value = true
    void catchFocus(() => document.querySelector('#jira-step'))
  }
}

async function load() {
  const id = ++request
  if (failed.value) run.value = undefined
  failed.value = ''
  try {
    const { data, response } = await api.GET(path)
    if (id !== request) return
    if (data) show(data)
    else failed.value = response.status === 404 ? 'notFound' : 'error'
  } catch {
    if (id === request) failed.value = 'error'
  }
  if (id === request) poll()
}

async function send(kind: string) {
  if (busy.value || !run.value) return
  dialog.value = error.value = ''
  const fields: Record<string, string> = {}
  const body: Schemas['JiraAction'] = { action: kind, id: run.value.id }
  if (kind === 'list' || kind === 'check') {
    body.site = site.value.trim()
    body.email = email.value.trim()
    if (!cloudSite(body.site)) fields.site = t('jira.siteHint')
    if (!/^[^\s@:]+@[^\s@]+$/.test(body.email)) fields.email = t('jira.badEmail')
    if (kind === 'check') {
      body.keys = keys.value
      if (!keys.value.length) fields.keys = t('jira.pick')
    }
  }
  if (kind === 'match' || kind === 'start') body.addresses = addresses.value
  if (kind === action.value) {
    if (!token.value.trim()) fields.token = t('jira.needToken')
    body.token = token.value
  }
  wrong.value = fields
  if (Object.keys(fields).length) return focusError('#jira')
  busy.value = true
  window.clearTimeout(timer)
  const id = ++request
  if (body.token) token.value = ''
  try {
    const { data, response, error: failure } = await api.POST(path, { body })
    if (id !== request) return
    if (data) {
      show(data)
      if (kind === 'match') reviewed.value = true
    } else {
      const details = failure as Schemas['ErrorCollection'] | undefined
      for (const field of Object.keys(details?.errors ?? {})) {
        if (field.startsWith('address.')) filter.value = ''
        wrong.value[field] = field === 'keys' ? t('jira.taken') : field === 'site' ? t('jira.siteHint') : field === 'token' ? t('jira.needToken') : t('jira.badEmail')
      }
      if (Object.keys(wrong.value).length) await focusError('#jira')
      else if (response.status === 409) failed.value = 'conflict'
      else {
        const code = details?.errorMessages?.[0] ?? ''
        error.value = message(['credentials', 'access'].includes(code) ? code : 'problem')
      }
    }
  } catch {
    error.value = t('jira.problem')
  } finally {
    busy.value = false
    if (id === request) poll()
  }
}

function discard() {
  if (busy.value) return
  if (step.value === 'choose') void load()
  else dialog.value = 'discard'
}

function submit() {
  if (!action.value || busy.value) return
  if (action.value === 'start' && !reviewed.value) return void send('match')
  if (action.value === 'start' && token.value.trim()) dialog.value = 'start'
  else void send(action.value)
}
</script>

<template>
  <PageHeader :title="t('jira.title')" />
  <EmptyState v-if="failed === 'conflict'" :title="t('jira.retry')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <EmptyState v-else-if="failed" :title="t(failed + '.title')" :text="t(failed + '.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!run" />
  <form v-else id="jira" class="grid max-w-3xl gap-5 wrap-anywhere" novalidate @submit.prevent="submit">
    <h2 id="jira-step" tabindex="-1" class="text-xl" aria-live="polite" aria-atomic="true">
      {{ message(step) }} <span v-if="running && progress">{{ progress }}%</span>
    </h2>
    <FormRow v-if="step === 'idle'">
      <FormField :label="t('jira.site')" :hint="t('jira.siteHint')" :error="wrong.site"><TextInput v-model="site" dir="auto" :readonly="busy" /></FormField>
      <FormField :label="t('jira.email')" :error="wrong.email"><TextInput v-model="email" type="email" dir="auto" :readonly="busy" /></FormField>
    </FormRow>
    <p v-else class="text-muted"><bdi>{{ run.site }}</bdi> · <bdi>{{ run.email }}</bdi></p>
    <p v-if="run.problem" role="alert" class="font-bold text-accent">{{ message(run.problem) }}</p>
    <template v-if="step === 'choose'">
      <FormField v-if="run.projects.length > 10" :label="t('project.find')"><TextInput v-model="filter" type="search" dir="auto" /></FormField>
      <EmptyState v-if="!projects.length" :title="t('jira.empty')" />
      <div v-else>
        <CheckBox v-for="p in projects" :key="p.key" :model-value="keys.includes(p.key)" :label="p.key" :disabled="!!p.reason"
          :hint="p.reason ? message(p.reason) : undefined" @update:model-value="(on) => keys = on ? [...keys, p.key] : keys.filter((key) => key !== p.key)">
          <bdi>{{ p.key }}</bdi> · <bdi>{{ p.name }}</bdi>
        </CheckBox>
      </div>
      <p v-if="wrong.keys" role="alert" class="text-accent">{{ wrong.keys }}</p>
    </template>
    <template v-if="step === 'checked' || step === 'done'">
      <p>{{ t('jira.scope') }}</p>
      <p v-if="step === 'done'">{{ t('jira.latest') }}</p>
      <p v-if="step === 'done'" class="font-bold">{{ t('jira.totals', count) }}</p>
      <section v-for="p in run.projects" :key="p.key" class="grid gap-3 border-t-2 border-rule pt-4">
        <h3 class="text-lg">
          <RouterLink v-if="p.done" class="inline-flex min-h-11 items-center text-accent underline" :to="'/projects/' + p.key"><bdi>{{ p.key }}</bdi></RouterLink>
          <bdi v-else>{{ p.key }}</bdi> · <bdi>{{ p.name }}</bdi>
        </h3>
        <template v-for="group in groups" :key="group">
          <div v-if="p.findings.some((f) => f.group === group)">
            <h4 class="font-bold">{{ message(group) }}</h4>
            <ul class="list-disc ps-5">
              <li v-for="(f, index) in p.findings.filter((f) => f.group === group)" :key="index">
                <template v-if="f.code === 'summary'">{{ t('jira.summary', f.args) }}</template>
                <template v-else>
                  {{ message(f.code) }} <strong v-if="f.count">{{ f.count }}</strong>
                  <bdi v-for="(arg, n) in f.args" :key="n" class="ms-2 text-muted">{{ ['category', 'renamed'].includes(f.code) ? name('status', arg) : arg }}</bdi>
                </template>
              </li>
            </ul>
          </div>
        </template>
      </section>
      <RouterLink v-if="step === 'done'" class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people">{{ t('jira.activate') }}</RouterLink>
      <section v-else-if="run.people.length" class="border-t-2 border-rule pt-4">
        <h3 class="text-lg">{{ t('jira.hidden') }}</h3>
        <p class="mb-4">{{ t('jira.blank') }}</p>
        <FormField v-if="run.people.length > 10" :label="t('people.find')"><TextInput v-model="filter" type="search" dir="auto" /></FormField>
        <EmptyState v-if="!people.length" :title="t('people.empty')" />
        <div v-for="p in people" :key="p.id">
          <FormField :label="p.name ? p.name + ' (' + p.id + ')' : p.id" :error="wrong['address.' + p.id]">
            <TextInput v-model="p.email" type="email" dir="auto" autocomplete="off" :readonly="busy" @input="reviewed = false" />
          </FormField>
          <p v-if="reviewed && p.email" class="mb-3">{{ p.match ? t('jira.existing') : t('jira.new') }} <bdi>{{ p.match }}</bdi></p>
        </div>
        <AppButton @click="send('match')">{{ t('jira.match') }}</AppButton>
      </section>
    </template>
    <template v-else-if="running || step === 'paused' || step === 'failed'">
      <p v-for="p in run.projects" :key="p.key"><bdi class="font-bold">{{ p.key }}</bdi> · {{ t('jira.progress', p) }} <strong v-if="p.done">{{ t('jira.done') }}</strong></p>
      <AppButton v-if="running" class="justify-self-start" @click="send('stop')">{{ t('jira.stop') }}</AppButton>
    </template>
    <p v-if="error" role="alert" class="font-bold text-accent">{{ error }}</p>
    <FormRow v-if="action" :key="step">
      <FormField :label="t('jira.token')" :hint="t('jira.memory')" :error="wrong.token">
        <TextInput v-model="token" type="password" dir="ltr" autocomplete="off" :readonly="busy" />
      </FormField>
      <FormActions>
        <AppButton v-if="action !== 'start' || reviewed" type="submit" variant="primary">{{ message(action) }}</AppButton>
      </FormActions>
    </FormRow>
    <LoadingSpinner v-if="busy" />
    <AppButton v-if="!running && step !== 'idle'" class="justify-self-start" @click="discard">{{ t('jira.discard') }}</AppButton>
  </form>
  <AppDialog :open="!!dialog" :title="dialog ? message(dialog) : ''" @update:open="dialog = ''">
    <p>{{ dialog === 'start' ? t('jira.confirm') : t('jira.keep') }}</p>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="dialog" :variant="dialog === 'start' ? 'primary' : 'danger'" @click="send(dialog)">{{ message(dialog) }}</AppButton>
    </template>
  </AppDialog>
</template>
