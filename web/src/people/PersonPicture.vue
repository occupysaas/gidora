<script setup lang="ts">
import { computed, watchEffect } from 'vue'
import { typeIcons } from '../issues/typeIcons'
import AppIcon from '../ui/AppIcon.vue'
import { usePicturesStore } from './pictures'

// Stands beside a person's name: the drawing they chose, or the first letter of the
// name. Decorative, so the letter is no text that is read out, copied or searched.
const props = defineProps<{ person?: { accountId?: string; displayName?: string } | null }>()
const pictures = usePicturesStore()
watchEffect(() => pictures.want(props.person?.accountId))
const drawing = computed(() => typeIcons[(pictures.drawings.get(props.person?.accountId ?? '') ?? 1) - 1])
const letter = computed(() => [...(props.person?.displayName ?? '').trim()][0]?.toLocaleUpperCase() ?? '?')
</script>

<template>
  <span v-if="person" aria-hidden="true" data-picture class="me-2 inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-tag align-middle text-sm font-bold text-ink"
    :class="{ 'before:content-[attr(data-letter)]': !drawing || drawing === typeIcons[0] }" :data-letter="letter">
    <AppIcon v-if="drawing && drawing !== typeIcons[0]" :name="drawing.icon" />
  </span>
</template>
