<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { typeIcons } from '../issues/typeIcons'
import { usePicturesStore } from '../people/pictures'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import IconChoice from '../ui/IconChoice.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

// The picture beside the person's name, here and in programs: the first letter of the
// name (programs show drawing 1), or one of the other drawings.
// A choice is saved at once, and one made meanwhile right after it. If that fails,
// the last saved one comes back.
const { t } = useI18n()
const session = useSessionStore()
const pictures = usePicturesStore()
const shown = ref<number>()
const failed = ref(false)
const saveFailed = ref(false)
const busy = ref(false)
const options = computed(() => [
  { value: 1, label: t('project.pictureLetter'), text: [...(session.user?.displayName ?? '').trim()][0]?.toLocaleUpperCase() ?? '?' },
  ...typeIcons.slice(1).map((x, i) => ({ value: i + 2, label: t(x.label), icon: x.icon })),
])

async function load() {
  failed.value = false
  const accountId = session.user?.accountId
  if (!accountId) return
  try {
    // The published description leaves people out of the types; the server has them.
    const { data } = await api.GET('/rest/api/3/universal_avatar/type/{type}/owner/{entityId}', {
      params: { path: { type: 'user' as never, entityId: accountId } },
    })
    const id = Number(data?.system?.find((a) => a.isSelected)?.id ?? 1)
    if (data) shown.value = Number.isInteger(id) && id >= 1 && id <= typeIcons.length ? id : 1
    else failed.value = true
  } catch {
    failed.value = true
  }
}

const choice = computed({
  get: () => shown.value ?? 1,
  set: (id: number) => void save(id),
})

async function save(id: number) {
  let saved = shown.value
  shown.value = id
  if (busy.value) return
  saveFailed.value = false
  busy.value = true
  try {
    while (saved !== shown.value) {
      const next = shown.value
      const { response } = await api.PUT('/rest/gidora/1/avatar', { body: { id: String(next) } })
      if (!response.ok) throw new Error()
      saved = next
      if (next && session.user?.accountId) pictures.set(session.user.accountId, next)
    }
  } catch {
    shown.value = saved
    saveFailed.value = true
  } finally {
    busy.value = false
  }
}
onMounted(load)
</script>

<template>
  <section class="grid min-w-0 gap-3 wrap-anywhere" :aria-busy="busy">
    <h2 class="text-lg">{{ t('account.picture') }}</h2>
    <p>{{ t('account.pictureText') }}</p>
    <IconChoice v-if="shown !== undefined" v-model="choice" :label="t('account.pictureChoice')" :options="options" />
    <AppButton v-else-if="failed" class="max-w-full justify-self-start" @click="load">{{ t('error.retry') }}</AppButton>
    <LoadingSpinner v-else />
    <p role="alert" class="font-bold text-accent">{{ failed ? t('error.text') : saveFailed ? t('account.pictureFailed') : '' }}</p>
  </section>
</template>
