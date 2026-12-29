<script setup lang="ts">
import Announcement from './people/Announcement.vue'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import NavLinks from './app/NavLinks.vue'
import { pageTitle } from './app/title'
import { hasUnsaved } from './app/unsaved'
import { collator, languages, type Locale } from './i18n'
import { followSession } from './notifications/device'
import NotificationBell from './notifications/NotificationBell.vue'
import { useLocaleStore } from './stores/locale'
import { useSessionStore } from './stores/session'
import { themes, useThemeStore } from './stores/theme'
import AppButton from './ui/AppButton.vue'
import AppDialog from './ui/AppDialog.vue'
import ChoiceMenu from './ui/ChoiceMenu.vue'
import EmptyState from './ui/EmptyState.vue'
import IconButton from './ui/IconButton.vue'

const { t } = useI18n()
const route = useRoute()
const locale = useLocaleStore()
const theme = useThemeStore()
const session = useSessionStore()
const signedIn = computed(() => session.status === 'signedIn')
followSession()
const reload = () => location.reload()
const language = computed<Locale>({ get: () => locale.locale, set: locale.choose })
const languageOptions = computed(() => languages.map((l) => ({ value: l.code, label: l.name, lang: l.code }))
  .sort((a, b) => collator.value.compare(a.label, b.label)))
const themeNames = { system: 'theme.system', light: 'theme.light', dark: 'theme.dark' }
const themeOptions = computed(() => themes.map((value) => ({ value, label: t(themeNames[value]) })))
const menuOpen = ref(false)
const skip = () => document.getElementById('main')?.focus()

watch([() => route.meta.title, language, pageTitle], ([title, , own]) => {
  document.title = own || title ? `${own || t(title)} · Gidora` : 'Gidora'
}, { immediate: true, flush: 'post' })

const router = useRouter()
// When the session ends, ask to sign in and then come back here.
watch(() => session.status, (status) => {
  if (status === 'signedOut' && route.matched.length > 0 && !route.meta.public) void router.push({ path: '/sign-in', query: { to: route.fullPath } })
})

// Creating an issue works on every page. Its form is fetched on first use.
const IssueDialog = defineAsyncComponent(() => import('./issues/IssueDialog.vue'))
const creating = ref(false)
const createUsed = ref(false)
function create() {
  menuOpen.value = false
  createUsed.value = creating.value = true
}
const currentProject = computed(() => (typeof route.params.key === 'string' ? route.params.key.replace(/-\d+$/, '') : undefined))

// Ask before unsaved changes are lost, by going to another page or closing the tab.
const leaving = ref(false)
let answer: ((leave: boolean) => void) | undefined
router.beforeEach((to, from) => {
  if (to.path === from.path || !hasUnsaved()) return
  answer?.(false)
  leaving.value = true
  return new Promise<boolean>((resolve) => (answer = resolve))
})
function reply(leave: boolean) {
  answer?.(leave)
  answer = undefined
  leaving.value = false
}
watch(leaving, (isOpen) => !isOpen && reply(false))
const onUnload = (event: BeforeUnloadEvent) => hasUnsaved() && event.preventDefault()
addEventListener('beforeunload', onUnload)
onBeforeUnmount(() => removeEventListener('beforeunload', onUnload))

// After moving to another page, start keyboards and screen readers at its heading.
router.afterEach(async (to, from, failure) => {
  menuOpen.value = false
  // The first page can still be on its way when someone opens the dialog.
  if (!failure && from.matched.length && to.path !== from.path) creating.value = false
  if (!failure && to.path !== from.path) pageTitle.value = ''
  if (failure || from.matched.length === 0 || to.path === from.path) return
  await nextTick()
  requestAnimationFrame(() => document.querySelector<HTMLElement>('main h1')?.focus({ preventScroll: true }))
})
</script>

<template>
  <div class="flex min-h-dvh flex-col">
    <!-- Not through the address, which may hold a password link's secret. -->
    <a href="#main" class="sr-only z-20 bg-bg font-bold text-accent focus:not-sr-only focus:absolute focus:p-3" @click.prevent="skip">{{ t('nav.skip') }}</a>
    <header class="flex min-h-16 items-center gap-2 max-[26rem]:gap-0 border-b-4 border-rule bg-black px-2 text-white sm:px-4">
      <IconButton v-if="signedIn" class="lg:hidden" icon="menu" :label="t('nav.open')" @click="menuOpen = true" />
      <RouterLink to="/" class="px-2 text-xl leading-11 font-bold tracking-wide max-[26rem]:px-0 max-[26rem]:text-sm" dir="ltr" translate="no">GID<span class="text-brand">ORA</span></RouterLink>
      <div class="ms-auto flex items-center gap-1 max-[26rem]:gap-0">
        <template v-if="signedIn">
          <AppButton class="me-2 max-sm:hidden" variant="primary" @click="create">{{ t('issue.create') }}</AppButton>
          <IconButton class="max-[23rem]:hidden sm:hidden" icon="plus" :label="t('issue.create')" @click="create" />
        </template>
        <ChoiceMenu class="max-[26rem]:[&_[role=menu]]:-end-8" v-model="theme.theme" icon="theme" :label="t('theme.label')" :options="themeOptions" />
        <ChoiceMenu v-model="language" icon="globe" :label="t('language.label')" :options="languageOptions" />
        <NotificationBell v-if="signedIn" />
        <IconButton v-if="signedIn" to="/account" icon="account" :label="t('account.title')" />
      </div>
    </header>
    <p v-if="locale.failed" role="alert" class="p-4 font-bold text-accent">{{ t('language.failed') }}</p>
    <Announcement />
    <div class="flex grow">
      <nav v-if="signedIn" :aria-label="t('nav.label')" class="hidden w-60 shrink-0 border-e-4 border-rule py-4 lg:block"><NavLinks /></nav>
      <main id="main" tabindex="-1" class="min-w-0 grow px-4 py-6 outline-none sm:px-8">
        <EmptyState v-if="session.status === 'failed' && !route.meta.public" :title="t('error.title')" :text="t('error.text')"><AppButton @click="reload">{{ t('error.retry') }}</AppButton></EmptyState>
        <RouterView v-else />
      </main>
    </div>
    <AppDialog v-model:open="menuOpen" side :title="t('nav.label')">
      <!-- The narrowest phones have no room for it in the header. -->
      <AppButton class="mb-4 w-full min-[23rem]:hidden" variant="primary" @click="create">{{ t('issue.create') }}</AppButton>
      <nav :aria-label="t('nav.label')"><NavLinks /></nav>
    </AppDialog>
    <IssueDialog v-if="createUsed" v-model:open="creating" :project="currentProject" />
    <AppDialog v-model:open="leaving" :title="t('dialog.discardQuestion')">
      <p>{{ t('dialog.leaveText') }}</p>
      <template #footer>
        <AppButton @click="reply(false)">{{ t('dialog.keepEditing') }}</AppButton>
        <AppButton variant="danger" @click="reply(true)">{{ t('dialog.discard') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
