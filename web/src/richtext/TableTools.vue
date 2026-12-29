<script setup lang="ts">
import type { Command, EditorState } from 'prosemirror-state'
import { addColumnAfter, addColumnBefore, addRowAfter, addRowBefore, columnIsHeader, deleteColumn, deleteRow, deleteTable, rowIsHeader, selectedRect, toggleHeader } from 'prosemirror-tables'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { IconName } from '../ui/AppIcon.vue'
import IconButton from '../ui/IconButton.vue'
import { useToolbar } from './toolbar'

// What can be done with the table around the cursor.
const props = defineProps<{ state: EditorState }>()
const emit = defineEmits<{ run: [command: Command] }>()
const { t } = useI18n()

const tools = computed<{ icon: IconName; label: string; command: Command; pressed?: boolean; disabled?: boolean }[]>(() => {
  const { map, table } = selectedRect(props.state)
  return [
    { icon: 'rowAbove', label: t('editor.rowAbove'), command: addRowBefore },
    { icon: 'rowBelow', label: t('editor.rowBelow'), command: addRowAfter },
    { icon: 'columnBefore', label: t('editor.columnBefore'), command: addColumnBefore },
    { icon: 'columnAfter', label: t('editor.columnAfter'), command: addColumnAfter },
    { icon: 'headingRow', label: t('editor.headingRow'), command: toggleHeader('row'), pressed: rowIsHeader(map, table, 0) },
    { icon: 'headingColumn', label: t('editor.headingColumn'), command: toggleHeader('column'), pressed: columnIsHeader(map, table, 0) },
    // The package never deletes the last ones, so that is for "Delete table".
    { icon: 'rowDelete', label: t('editor.rowDelete'), command: deleteRow, disabled: !deleteRow(props.state) },
    { icon: 'columnDelete', label: t('editor.columnDelete'), command: deleteColumn, disabled: !deleteColumn(props.state) },
    { icon: 'trash', label: t('editor.tableDelete'), command: deleteTable },
  ]
})
const { current, stop, move } = useToolbar(tools)
</script>

<template>
  <div role="toolbar" :aria-label="t('editor.tableTools')" class="flex flex-wrap border-b border-hair p-1" @keydown="move">
    <IconButton
      v-for="(tool, i) in tools"
      :key="tool.icon"
      :icon="tool.icon"
      :label="tool.label"
      :aria-pressed="tool.pressed"
      :disabled="tool.disabled"
      :tabindex="i === stop ? 0 : -1"
      @mousedown.prevent
      @click="(current = i), emit('run', tool.command)"
    />
  </div>
</template>
