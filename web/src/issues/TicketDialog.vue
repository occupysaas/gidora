<script setup lang="ts">
import { nextTick, ref, useTemplateRef, watch } from 'vue'
import { onBeforeRouteUpdate } from 'vue-router'
import AppDialog from '../ui/AppDialog.vue'
import IssuePage from './IssuePage.vue'

// A ticket in a dialog over the board or the backlog. The page has it in its
// address, so that Back closes it and a link opens it again.
const props = defineProps<{ ticket: string }>()
/** `changed` says whether the ticket may look different on the board now. */
const emit = defineEmits<{ close: [changed: boolean] }>()
const dialog = useTemplateRef('dialog')
const open = ref(false)
const shown = ref('')
const dirty = ref(false)
let changed = false

watch(() => props.ticket, (key) => {
  open.value = !!key
  if (!key) return
  changed = dirty.value = false
  shown.value = key
}, { immediate: true })
watch(open, async (isOpen) => {
  if (isOpen) return
  // First the ticket goes, with what was discarded.
  shown.value = ''
  dirty.value = false
  await nextTick()
  emit('close', changed)
})
// Back asks like the X. Leaving for another page asks by itself.
onBeforeRouteUpdate((to) => {
  if (!props.ticket || to.query.issue === props.ticket || !dirty.value) return
  void dialog.value?.requestClose()
  return false
})
</script>

<template>
  <AppDialog ref="dialog" v-model:open="open" large page :title="shown || ticket" :dirty="dirty">
    <!-- To the ticket's own page. -->
    <template #title><RouterLink :to="`/browse/${shown || ticket}`" class="inline-flex min-h-11 items-center text-accent underline hover:text-accent-hover"><bdi>{{ shown || ticket }}</bdi></RouterLink></template>
    <IssuePage v-if="shown" :key="shown" v-model:dirty="dirty" :ticket="shown" @changed="changed = true" />
  </AppDialog>
</template>
