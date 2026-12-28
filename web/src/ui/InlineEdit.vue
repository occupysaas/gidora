<script setup lang="ts">
import { nextTick, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import AppButton from './AppButton.vue'
import AppIcon from './AppIcon.vue'
import FormField from './FormField.vue'
import IconButton from './IconButton.vue'

// A value that is edited where it stands. The default slot shows it and the
// `editor` slot holds its control. Normally the whole value is the button. With
// a `heading` slot, for long values, the button is a pencil beside the heading.
const props = defineProps<{
  label: string
  hint?: string
  /** Saves the change. Returns what is wrong, or nothing when it's saved.
   * Without it, the value can't be edited. */
  save?: () => Promise<string | undefined>
}>()
/** `start` comes before the editor opens, to fill in the current value.
 * `saved` comes after it has closed. */
const emit = defineEmits<{ start: []; saved: [] }>()
const { t } = useI18n()
const root = useTemplateRef<HTMLElement>('root')
const editing = ref(false)
const busy = ref(false)
const error = ref('')
const typed = ref(false)
useUnsaved(() => editing.value && typed.value)

async function start() {
  emit('start')
  error.value = ''
  typed.value = false
  editing.value = true
  await nextTick()
  // The text editor has tools before its text.
  const text = root.value?.querySelector<HTMLElement>('[contenteditable=true]')
  ;(text ?? root.value?.querySelector<HTMLElement>('input, select, textarea'))?.focus()
}
async function stop() {
  editing.value = false
  await nextTick()
  root.value?.querySelector<HTMLElement>('[data-edit]')?.focus()
}
async function submit() {
  if (busy.value || !props.save) return
  busy.value = true
  error.value = (await props.save()) ?? ''
  busy.value = false
  if (error.value) return focusError(root.value)
  await stop()
  emit('saved')
}
// Escape gives up a short value, but never a long text by accident.
function onEscape(event: KeyboardEvent) {
  if (root.value?.querySelector('[contenteditable=true], textarea') || event.defaultPrevented) return
  event.preventDefault() // or it would also close the dialog around it
  void stop()
}
</script>

<template>
  <div ref="root" class="min-w-0">
    <form v-if="editing" novalidate @submit.prevent="submit" @keydown.esc="onEscape" @input="typed = true">
      <FormField :label="label" :hint="hint" :error="error"><slot name="editor" /></FormField>
      <div class="flex flex-wrap gap-2 pb-2">
        <AppButton type="submit" variant="primary">{{ t('action.save') }}</AppButton>
        <AppButton @click="stop">{{ t('action.cancel') }}</AppButton>
      </div>
    </form>
    <template v-else-if="$slots.heading">
      <div class="flex items-start gap-2">
        <div class="min-w-0 grow"><slot name="heading" /></div>
        <IconButton v-if="save" data-edit class="-me-3" icon="edit" :label="t('issue.edit', { field: label })" @click="start" />
      </div>
      <slot />
    </template>
    <template v-else>
      <p class="text-sm text-muted wrap-anywhere"><bdi>{{ label }}</bdi></p>
      <div v-if="!save" class="flex min-h-11 items-center wrap-anywhere"><slot /></div>
      <button
        v-else
        type="button"
        data-edit
        class="group -mx-3 flex min-h-11 w-[calc(100%+1.5rem)] cursor-pointer items-center gap-2 rounded border border-transparent px-3 text-start wrap-anywhere hover:border-rule"
        @click="start"
      >
        <span class="sr-only">{{ t('issue.edit', { field: label }) }}</span>
        <span class="min-w-0 grow"><slot /></span>
        <AppIcon name="edit" class="text-muted" />
      </button>
    </template>
  </div>
</template>
