<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { typeIcons } from '../issues/typeIcons'
import { projectPictures } from '../issues/uploads'
import PictureChoice from '../ui/PictureChoice.vue'

// Chooses a project's picture: the first letter of the name (drawing 1), another
// drawing, or one uploaded to the project, which also needs the project.
const props = defineProps<{ name: string; upload?: { id: number; url?: string }; project?: string }>()
const emit = defineEmits<{ removed: [id: number] }>()
const model = defineModel<number>({ required: true })
const uploading = defineModel<boolean>('uploading', { default: false })
const { t } = useI18n()
const options = computed(() => [
  { value: 1, label: t('project.pictureLetter'), text: [...props.name.trim()][0]?.toLocaleUpperCase() ?? '?' },
  ...typeIcons.slice(1).map((x, i) => ({ value: i + 2, label: t(x.label), icon: x.icon })),
])
const pictures = computed(() => props.project === undefined ? undefined : projectPictures(props.project))
</script>

<template>
  <PictureChoice v-model="model" v-model:uploading="uploading" :label="t('project.picture')" :options="options" :upload="upload" :pictures="pictures" @removed="emit('removed', $event)" />
</template>
