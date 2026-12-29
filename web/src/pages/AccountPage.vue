<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import ChangePassword from '../account/ChangePassword.vue'
import DeviceList from '../account/DeviceList.vue'
import EmailSchedule from '../account/EmailSchedule.vue'
import NotificationSettings from '../account/NotificationSettings.vue'
import OidcLinks from '../account/OidcLinks.vue'
import PersonalPicture from '../account/PersonalPicture.vue'
import PersonalSwitch from '../account/PersonalSwitch.vue'
import ProjectNotifications from '../account/ProjectNotifications.vue'
import ApiTokens from '../account/ApiTokens.vue'
import Programs from '../account/Programs.vue'
import { forget } from '../notifications/device'
import PersonPicture from '../people/PersonPicture.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import PageHeader from '../ui/PageHeader.vue'

const { t } = useI18n()
const session = useSessionStore()
const route = useRoute()
const router = useRouter()
const failed = ref(false)
const linkProblem = ref('')
const passwords = ref<boolean>()
onMounted(async () => {
  // Linking a provider that didn't work ends here.
  const { error, ...query } = route.query
  if (error !== undefined) {
    linkProblem.value = error === 'oidc-taken' ? 'oidc.taken' : 'oidc.linkFailed'
    void router.replace({ query, hash: route.hash })
  }
  try {
    passwords.value = (await api.GET('/rest/gidora/1/oidc')).data?.passwords ?? true
  } catch {
    passwords.value = true
  }
})
async function signOut() {
  const { done, url } = await session.signOut()
  failed.value = !done
  if (!done) return
  await forget()
  if (url) location.assign(url)
}
</script>

<template>
  <PageHeader :title="t('account.title')">
    <RouterLink v-if="session.administrator" to="/people" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('people.title') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/fields" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.title') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/screens" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('screens.title') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/issue-types" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.types') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/priorities" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.priorities') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/priority-schemes" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('priorities.schemes') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/resolutions" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('resolution.title') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/link-types" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('linkTypes.title') }}</RouterLink>
    <RouterLink v-if="session.administrator" to="/workflows" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('workflow.title') }}</RouterLink>
    <AppButton @click="signOut">{{ t('account.signOut') }}</AppButton>
  </PageHeader>
  <div role="alert">
    <p v-if="linkProblem" class="mb-4 font-bold text-accent">{{ t(linkProblem) }}</p>
    <p v-if="failed" class="mb-4 font-bold text-accent">{{ t('error.connection') }}</p>
  </div>
  <div class="grid max-w-3xl gap-8">
    <div v-if="session.user" class="min-w-0 wrap-anywhere">
      <p class="text-lg font-bold"><PersonPicture :person="session.user" /><bdi>{{ session.user.displayName }}</bdi></p>
      <p class="text-muted"><bdi>{{ session.user.emailAddress }}</bdi></p>
      <p class="text-muted">{{ t('account.id') }} · <bdi>{{ session.user.accountId }}</bdi></p>
    </div>
    <PersonalPicture v-if="session.user" />
    <PersonalSwitch path="/rest/gidora/1/auto-watch" :words="{ title: 'watch.auto', text: 'watch.explanation', on: 'watch.enable', off: 'watch.disable' }" />
    <NotificationSettings />
    <ProjectNotifications />
    <PersonalSwitch v-if="session.email" path="/rest/gidora/1/email-notifications" :words="{ title: 'email.notifications', text: 'email.explanation', on: 'email.enable', off: 'email.disable' }" />
    <DeviceList v-if="session.push" />
    <EmailSchedule v-if="session.email || session.push" />
    <OidcLinks :passwords />
    <ChangePassword v-if="passwords" />
    <ApiTokens />
    <Programs personal />
  </div>
</template>
