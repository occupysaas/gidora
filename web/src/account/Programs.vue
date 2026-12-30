<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { permissions, validReturn } from './programs'

const apps = '/rest/gidora/1/oauth/apps'
const grants = '/rest/gidora/1/oauth/grants'
type Program = Schemas['Program']
type Entry = Program | Schemas['ProgramGrant']
const props = defineProps<{ personal?: boolean }>()
const { t } = useI18n()
const { formatTime } = useDates()
const section = useTemplateRef<HTMLElement>('section')
const entries = ref<Entry[]>()
const failed = ref(false)
async function load() {
  failed.value = false
  try {
    entries.value = props.personal ? (await api.GET(grants)).data : (await api.GET(apps)).data
    failed.value = !entries.value
  } catch {
    failed.value = true
  }
}
void load()

const blank = (): Program => ({ id: '', name: '', description: '', active: true, confidential: true, redirects: [], scopes: [] })
const form = ref(blank())
const addresses = ref('')
const open = ref(false)
const action = ref('')
const errors = ref<Record<string, string>>({})
const problem = ref('')
const secret = ref('')
const ownAccount = ref(false)
const keepOld = ref(false)
let busy = false
let before = ''
const snapshot = () => JSON.stringify([form.value, addresses.value, ownAccount.value])
const editing = computed(() => ['oauth.add', 'oauth.edit'].includes(action.value))
const dirty = computed(() => open.value && !secret.value && editing.value && snapshot() !== before)

function start(kind: string, entry?: Entry) {
  if (busy) return
  action.value = kind
  ownAccount.value = keepOld.value = false
  form.value = { ...blank(), ...entry, scopes: [...entry?.scopes ?? []] }
  addresses.value = form.value.redirects.join('\n')
  errors.value = {}
  secret.value = problem.value = ''
  before = snapshot()
  open.value = true
}
/** Whether the program has an account of its own, or gets one now. */
const own = computed(() => !!form.value.accountId || (form.value.confidential && ownAccount.value))
function toggle(scope: string, on: boolean) {
  const list = form.value.scopes
  form.value.scopes = on ? [...list, scope] : list.filter((s) => s !== scope)
}
async function save() {
  if (busy) return
  problem.value = ''
  const { id, name, description, active, scopes, confidential } = form.value
  const redirects = addresses.value.split('\n').map((a) => a.trim()).filter(Boolean)
  const body = { name, description, active, scopes, confidential, redirects, ownAccount: own.value || undefined }
  const params = { path: { clientId: id } }
  const bad: Record<string, string> = {}
  if (editing.value) {
    if (!name.trim() || [...name.trim()].length > 100) bad.name = t('tokens.nameError')
    if ([...description].length > 1000) bad.description = t('oauth.long')
    if ((!redirects.length && !own.value) || redirects.length > 10 || new Set(redirects).size !== redirects.length || redirects.some((a) => !validReturn(a))) bad.redirects = t('oauth.addressError')
    if (!scopes.length) bad.scopes = t('oauth.choose')
  }
  errors.value = bad
  busy = true
  try {
    if (Object.keys(bad).length) return
    const result = editing.value
      ? id ? await api.PUT(`${apps}/{clientId}`, { params, body }) : await api.POST(apps, { body })
      : props.personal ? await api.DELETE(`${grants}/{clientId}`, { params })
        : action.value === 'oauth.renew' ? await api.POST(`${apps}/{clientId}/secret`, { params: { ...params, query: { keepOld: keepOld.value } } })
          : await api.DELETE(`${apps}/{clientId}`, { params })
    if (!result.response.ok) {
      const fields = (result.error as Schemas['ErrorCollection'] | undefined)?.errors
      if (fields?.redirects) errors.value.redirects = t('oauth.addressError')
      else if (fields?.name) errors.value.name = t('tokens.nameError')
      else if (fields?.description) errors.value.description = t('oauth.long')
      else if (fields?.scopes) errors.value.scopes = t('oauth.choose')
      else problem.value = result.response.status === 404 ? 'notFound.title' : 'error.title'
      return
    }
    secret.value = result.data?.secret ?? ''
    open.value = !!secret.value
    if (secret.value) {
      await nextTick()
      document.querySelector<HTMLInputElement>('#program-secret input')?.select()
    }
    await load()
    if (!secret.value) void catchFocus(() => section.value?.querySelector('button, h2'))
  } catch {
    problem.value = 'error.title'
  } finally {
    busy = false
    await nextTick()
    document.querySelector<HTMLElement>('#program-form :is([aria-invalid=true], [data-wrong] input)')?.focus()
  }
}
</script>

<template>
  <section ref="section" class="space-y-4 wrap-anywhere">
    <h2 v-if="personal" tabindex="-1" class="text-lg">{{ t('oauth.allowed') }}</h2>
    <PageHeader v-else :title="t('oauth.title')">
      <AppButton @click="start('oauth.add')">{{ t('oauth.add') }}</AppButton>
    </PageHeader>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!entries" />
    <EmptyState v-else-if="!entries.length" :title="t(personal ? 'oauth.none' : 'oauth.empty')" />
    <ul v-else class="divide-y-2 divide-rule">
      <li v-for="entry in entries" :key="entry.id" class="space-y-2 py-4">
        <component :is="personal ? 'h3' : 'h2'" :id="'program-' + entry.id" class="font-bold"><bdi>{{ entry.name }}</bdi></component>
        <template v-if="'active' in entry">
          <p>{{ t('oauth.id') }} <bdi>{{ entry.id }}</bdi></p>
          <p v-if="!entry.active">{{ t('oauth.off') }}</p>
          <p v-if="entry.accountId">{{ t('oauth.hasAccount') }}</p>
          <p v-if="entry.oldSecretUntil">{{ t('oauth.oldSecret', { date: formatTime(entry.oldSecretUntil) }) }}</p>
          <p dir="auto">{{ entry.description }}</p>
          <p v-for="url in entry.redirects" :key="url" dir="ltr">{{ url }}</p>
        </template>
        <p v-else>{{ entry.lastUsed ? t('tokens.lastUsed', { date: formatTime(entry.lastUsed) }) : t('tokens.neverUsed') }}</p>
        <ul class="list-disc ps-5"><li v-for="scope in entry.scopes" :key="scope">{{ t(permissions[scope]!) }}</li></ul>
        <p v-if="entry.webhookCount">{{ t('oauth.webhooks', { total: entry.webhookCount }) }}</p>
        <div class="flex flex-wrap gap-2">
          <template v-if="'active' in entry">
            <AppButton :aria-describedby="'program-' + entry.id" @click="start('oauth.edit', entry)">{{ t('oauth.edit') }}</AppButton>
            <AppButton v-if="entry.confidential" :aria-describedby="'program-' + entry.id" @click="start('oauth.renew', entry)">{{ t('oauth.renew') }}</AppButton>
          </template>
          <AppButton :aria-describedby="'program-' + entry.id" @click="start(personal ? 'oauth.withdraw' : 'action.delete', entry)">{{ t(personal ? 'oauth.withdraw' : 'action.delete') }}</AppButton>
        </div>
      </li>
    </ul>

    <AppDialog v-model:open="open" :title="secret ? t('oauth.secret') : action ? t(action) : ''" :dirty="dirty">
      <div v-if="secret" id="program-secret">
        <FormField :label="t('oauth.secret')" :hint="t('oauth.once')"><TextInput :model-value="secret" readonly dir="ltr" /></FormField>
      </div>
      <form v-else-if="editing" id="program-form" class="space-y-3" @submit.prevent="save">
        <p v-if="form.id">{{ t('oauth.ends') }}</p>
        <FormField :label="t('tokens.name') + ' *'" :error="errors.name"><TextInput v-model="form.name" dir="auto" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="form.description" /></FormField>
        <CheckBox v-if="!form.id" v-model="form.confidential" :label="t('oauth.confidential')" />
        <CheckBox v-if="form.confidential && !form.accountId" v-model="ownAccount" :label="t('oauth.account')" :hint="t('oauth.accountHint')" />
        <FormField :label="t('oauth.addresses') + (own ? '' : ' *')" :hint="errors.redirects ? undefined : t(own ? 'oauth.addressesOptional' : 'oauth.addressError')" :error="errors.redirects"><TextArea v-model="addresses" dir="ltr" /></FormField>
        <CheckBox v-model="form.active" :label="t('oauth.active')" />
        <fieldset :data-wrong="errors.scopes || undefined">
          <legend class="font-bold">{{ t('oauth.choose') }}</legend>
          <p v-if="errors.scopes" role="alert" class="text-accent">{{ errors.scopes }}</p>
          <CheckBox v-for="(key, scope) in permissions" :key="scope" :model-value="form.scopes.includes(scope)" :label="t(key)" :hint="scope" @update:model-value="toggle(scope, $event)" />
        </fieldset>
      </form>
      <template v-else>
        <p class="wrap-anywhere"><bdi>{{ form.name }}</bdi><template v-if="!keepOld"> · {{ t(action === 'oauth.renew' ? 'oauth.replace' : 'oauth.stop') }}</template></p>
        <CheckBox v-if="action === 'oauth.renew'" v-model="keepOld" :label="t('oauth.keepOld')" />
      </template>
      <p v-if="action === 'oauth.withdraw'">{{ t('oauth.retained') }}</p>
      <p v-if="action === 'action.delete'">{{ t('oauth.removed') }}</p>
      <p v-if="action === 'action.delete' && form.accountId">{{ t('oauth.accountStays') }}</p>
      <p v-if="problem" role="alert" class="text-accent">{{ t(problem) }}</p>
      <template #footer="{ close }">
        <AppButton v-if="secret" @click="close">{{ t('action.close') }}</AppButton>
        <template v-else>
          <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
          <AppButton v-if="editing" variant="primary" form="program-form" type="submit">{{ t('action.save') }}</AppButton>
          <AppButton v-else-if="action" variant="danger" @click="save">{{ t(action) }}</AppButton>
        </template>
      </template>
    </AppDialog>
  </section>
</template>
