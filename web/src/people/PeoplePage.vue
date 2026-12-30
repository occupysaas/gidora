<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError, showMore } from '../app/focus'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import ManagedBy from './ManagedBy.vue'
import SendEmail from './SendEmail.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import PersonPicture from './PersonPicture.vue'
import { personByEmail } from './invitation'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const session = useSessionStore()
const path = '/rest/gidora/1/people'
const query = computed(() => String(route.query.q ?? ''))
const typed = ref(query.value)
watch(typed, (q) => {
  if (q !== query.value) void router.replace({ query: q ? { q } : {} })
})
type Person = Schemas['Person']
const found = ref<Person[]>()
const hasMore = ref(false)
const isProgram = (p: Person) => p.user.accountType === 'app'
const list = useTemplateRef<HTMLElement>('list')
const failed = ref(false)
let latest = 0

/** Whether people sign in with a password here. Without an answer the page
 * offers password links, which the server refuses while passwords are off. */
const passwords = ref(true)
async function readPasswords() {
  try {
    passwords.value = (await api.GET('/rest/gidora/1/oidc')).data?.passwords ?? true
  } catch {
    // It stays as it is.
  }
}
const passwordsRead = readPasswords()

async function load(more = false) {
  const mine = ++latest
  failed.value = false
  if (!more) found.value = undefined
  const previous = found.value ?? []
  try {
    const { data } = await api.GET(path, { params: { query: { query: query.value, startAt: previous.length, maxResults: 21 } } })
    // A row offers a password link or an invitation, so it waits to know which.
    await passwordsRead
    if (mine !== latest) return
    if (data) {
      hasMore.value = data.length > 20
      found.value = previous.concat(data.slice(0, 20))
    } else failed.value = true
  } catch {
    if (mine === latest) failed.value = true
  }
}
watch(query, (q) => {
  typed.value = q
  void load()
}, { immediate: true })

const open = ref(false)
const name = ref('')
const email = ref('')
const level = ref('user')
const link = ref('')
const address = computed(() => chosen.value?.user.emailAddress ?? email.value)
const busy = ref(false)
const error = ref('')
const chosen = ref<Person>()
const action = ref('')
const dirty = computed(() => action.value === 'people.add' && !link.value && !!(name.value || email.value || level.value !== 'user'))

// Without passwords the account is all that someone needs. An invitation takes the link's place.
const offer = computed(() => !passwords.value && session.email ? 'people.invite' : 'people.reset')
/** The account that the dialog offers to invite. */
const invited = computed(() => action.value === 'people.invite' ? chosen.value?.user.accountId : undefined)

function start(key: string, person?: Person) {
  if (busy.value) return
  action.value = key
  chosen.value = person
  name.value = email.value = link.value = error.value = ''
  level.value = 'user'
  open.value = true
}
watch(open, (value) => {
  // What was shown and sent is over when the dialog closes.
  if (!value) link.value = action.value = ''
})

/** After adding someone who got no password link: offers the invitation, or closes if none can be sent. */
async function offerInvitation() {
  passwords.value = false // the server has just shown it
  const added = session.email ? await personByEmail(email.value) : undefined
  if (!open.value) return
  if (!added) {
    open.value = false
    return
  }
  chosen.value = added
  action.value = 'people.invite'
  await nextTick()
  document.querySelector<HTMLElement>('[data-invitation]')?.focus()
}

async function submit() {
  if (busy.value) return
  const person = chosen.value
  if (!person && !name.value.trim()) {
    error.value = 'people.nameError'
    return focusError('#person')
  }
  const accountId = person?.user.accountId ?? ''
  const params = { path: { accountId } }
  busy.value = true
  error.value = ''
  try {
    if (!person || action.value === 'people.reset') {
      const { data, response } = person
        ? await api.POST('/rest/gidora/1/people/{accountId}/link', { params })
        : await api.POST(path, { body: { name: name.value, email: email.value, administrator: level.value === 'admin' } })
      if (data) {
        if (!person) void load()
        if (!open.value) return
        // There is no link while passwords are turned off.
        if (!data.token) return await offerInvitation()
        link.value = location.origin + '/password#' + data.token
        await nextTick()
        document.querySelector<HTMLInputElement>('[data-password-link]')?.focus()
      } else error.value = response.status === 400 ? 'people.emailError' : person && response.status === 403 ? 'signIn.passwordsOff' : 'issue.saveFailed'
    } else if (action.value === 'oidc.remove') {
      const { response } = await api.DELETE('/rest/gidora/1/people/{accountId}/oidc-link', { params })
      if (response.ok || response.status === 404) {
        person.oidcLinked = false
        open.value = false
        void catchFocus(() => document.getElementById('person-' + accountId))
      } else error.value = 'issue.saveFailed'
    } else if (action.value === 'people.release') {
      const { response } = await api.DELETE('/rest/gidora/1/people/{accountId}/provider', { params })
      // 404: someone else was faster, or the provider gave it up.
      if (response.ok || response.status === 404) {
        person.managedBy = person.deactivatedByProvider = undefined
        open.value = false
        void catchFocus(() => document.getElementById('person-' + accountId))
      } else error.value = 'issue.saveFailed'
    } else {
      const body = ['people.activate', 'people.deactivate'].includes(action.value)
        ? { active: !person.user.active }
        : { administrator: !person.administrator }
      const { response } = await api.PUT('/rest/gidora/1/people/{accountId}', { params, body })
      if (response.ok) {
        open.value = false
        // Changed in place, so the list stays and the button keeps the focus.
        if (body.active !== undefined) person.user = { ...person.user, active: body.active }
        else person.administrator = body.administrator
        if (session.user?.accountId === accountId) {
          await session.load()
          if (!session.administrator) await router.replace('/')
        }
      } else error.value = response.status === 400 ? 'people.last' : response.status === 409 ? 'people.ended' : 'issue.saveFailed'
    }
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (error.value) void focusError('#person')
}
</script>

<template>
  <PageHeader :title="t('people.title')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/groups">{{ t('groups.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/roles">{{ t('roles.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/permissions">{{ t('schemes.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/notifications">{{ t('told.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/security">{{ t('security.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/sign-in">{{ t('signIn.settings') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/email">{{ t('email.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/device-alerts">{{ t('device.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/jira-import">{{ t('jira.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/webhooks">{{ t('webhook.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/programs">{{ t('oauth.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/audit">{{ t('audit.title') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/server">{{ t('audit.settings') }}</RouterLink>
    <AppButton @click="start('people.add')">{{ t('people.add') }}</AppButton>
  </PageHeader>
  <div class="max-w-3xl">
    <FormField :label="t('people.find')">
      <TextInput type="search" dir="auto" v-model="typed" />
    </FormField>
    <ul v-if="found?.length" ref="list">
      <li v-for="p in found" :key="p.user.accountId" class="border-t border-hair py-4 wrap-anywhere">
        <p class="font-bold"><PersonPicture :person="p.user" /><bdi tabindex="-1" :id="`person-${p.user.accountId}`">{{ p.user.displayName }}</bdi> · {{ t(isProgram(p) ? 'people.program' : p.administrator ? 'people.admin' : 'people.user') }} · {{ t(p.user.active ? 'people.active' : 'people.inactive') }}</p>
        <RouterLink v-if="isProgram(p)" class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/programs">{{ t('oauth.title') }}</RouterLink>
        <p v-else><bdi :id="`email-${p.user.accountId}`">{{ p.user.emailAddress }}</bdi></p>
        <template v-if="p.managedBy">
          <i18n-t v-if="p.deactivatedByProvider" keypath="people.endedBy" tag="p"><template #name><bdi>{{ p.managedBy.name }}</bdi></template></i18n-t>
          <ManagedBy v-else :provider="p.managedBy.name" />
        </template>
        <div v-if="!isProgram(p)" class="mt-2 flex flex-wrap gap-2">
          <AppButton v-for="(key, n) in [p.user.active ? 'people.deactivate' : p.deactivatedByProvider ? 'people.release' : 'people.activate', p.administrator ? 'people.demote' : 'people.promote']" :key="n" :aria-describedby="`person-${p.user.accountId} email-${p.user.accountId}`" @click="start(key, p)">{{ t(key) }}</AppButton>
          <AppButton v-if="p.user.active" :data-invite="offer === 'people.invite' || undefined" :aria-describedby="`person-${p.user.accountId} email-${p.user.accountId}`" @click="start(offer, p)">{{ t(offer) }}</AppButton>
          <AppButton v-if="p.managedBy && (p.user.active || !p.deactivatedByProvider)" :aria-describedby="`person-${p.user.accountId} email-${p.user.accountId}`" @click="start('people.release', p)">{{ t('people.release') }}</AppButton>
          <AppButton v-if="p.oidcLinked && p.user.accountId !== session.user?.accountId" :aria-describedby="`person-${p.user.accountId} email-${p.user.accountId}`" @click="start('oidc.remove', p)">{{ t('oidc.remove') }}</AppButton>
        </div>
      </li>
    </ul>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load(!!found)">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!found" />
    <EmptyState v-else-if="!found.length" :title="t('people.empty')" />
    <AppButton v-else-if="hasMore" @click="showMore(() => list, () => load(true))">{{ t('activity.more') }}</AppButton>
  </div>
  <AppDialog v-model:open="open" :title="link ? t('people.link') : action && t(action)" :dirty="dirty">
    <template v-if="link">
      <FormField :label="t('people.link')" :hint="t('people.linkHint')"><TextInput data-password-link :model-value="link" readonly dir="ltr" @focus="($event.target as HTMLInputElement).select()" /></FormField>
      <SendEmail v-if="session.email" class="mt-3" :address :token="link.split('#')[1]!" />
    </template>
    <template v-else-if="invited && chosen">
      <p class="wrap-anywhere"><bdi>{{ chosen.user.displayName }}</bdi> · <bdi>{{ chosen.user.emailAddress }}</bdi></p>
      <p data-invitation tabindex="-1" class="mt-3">{{ t('people.inviteText') }}</p>
      <SendEmail class="mt-3" :address :account="invited" />
    </template>
    <form v-else id="person" novalidate @submit.prevent="submit">
      <p v-if="chosen" class="wrap-anywhere"><bdi>{{ chosen.user.displayName }}</bdi> · <bdi>{{ chosen.user.emailAddress }}</bdi></p>
      <template v-else>
        <FormField :label="t('project.name')" :error="error === 'people.nameError' ? t(error) : ''"><TextInput v-model="name" dir="auto" /></FormField>
        <FormField :label="t('signIn.email')" :error="error === 'people.emailError' ? t(error) : ''"><TextInput v-model="email" type="email" dir="ltr" /></FormField>
        <FormField :label="t('people.level')"><SelectInput v-model="level" :options="['user', 'admin'].map(value => ({ value, label: t(value === 'admin' ? 'people.admin' : 'people.user') }))" /></FormField>
      </template>
      <p v-if="action === 'oidc.remove'" class="mt-3">{{ t('oidc.adminWarning') }}</p>
      <p v-if="action === 'people.release'" class="mt-3">{{ t('people.releaseText') }}</p>
      <p role="alert" class="text-accent">{{ ['people.last', 'people.ended', 'issue.saveFailed', 'signIn.passwordsOff'].includes(error) ? t(error) : '' }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton v-if="link || invited" @click="open = false">{{ t('action.close') }}</AppButton>
      <template v-else>
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="person" variant="primary">{{ action && t(action) }}</AppButton>
      </template>
    </template>
  </AppDialog>
</template>
