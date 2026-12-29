<script setup lang="ts">
// Original line icons on a 24 by 24 grid. Decorative: the control or text
// beside an icon carries its name.
const paths = {
  lock: 'M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3M12 14v3',
  globe: 'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M3 12h18M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18',
  theme: 'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M12 3v18M12 7l5 0M12 12h9M12 17h5',
  menu: 'M4 6h16M4 12h16M4 18h16',
  more: 'M5 11.5a.5.5 0 1 0 0 1a.5.5 0 1 0 0-1M12 11.5a.5.5 0 1 0 0 1a.5.5 0 1 0 0-1M19 11.5a.5.5 0 1 0 0 1a.5.5 0 1 0 0-1',
  close: 'M5 5l14 14M19 5L5 19',
  bell: 'M5 15V10a7 7 0 0 1 14 0v5l2 3H3zM10 21h4',
  account: 'M12 4a4 4 0 1 0 0 8a4 4 0 1 0 0-8M4 21c0-4 3-6 8-6s8 2 8 6',
  edit: 'M4 20l1-5L16 4l4 4L9 19zM13 7l4 4',
  plus: 'M12 5v14M5 12h14',
  bold: 'M7 4v16M7 4h6a4 4 0 0 1 0 8H7M7 12h7a4 4 0 0 1 0 8H7',
  italic: 'M10 4h8M6 20h8M14 4l-4 16',
  strike: 'M4 12h16M17 7c-1-4-10-4-10 1 0 2 2 3 5 4M7 17c1 4 10 4 10-1 0-1 0-2-1-3',
  code: 'M8 7l-5 5 5 5M16 7l5 5-5 5',
  link: 'M10 14a4 4 0 0 0 6 0l4-4a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-4 4a4 4 0 0 0 6 6l1-1',
  bullets: 'M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01',
  numbers: 'M10 6h10M10 12h10M10 18h10M4 4l1-1v6M3 14c0-2 3-2 3 0 0 1-3 2-3 4h3',
  indent: 'M4 5h16M12 12h8M4 19h16M4 9l3 3-3 3',
  outdent: 'M4 5h16M12 12h8M4 19h16M7 9l-3 3 3 3',
  table: 'M4 5h16v14H4zM4 10h16M4 14.5h16M12 5v14',
  rowAbove: 'M4 13h16v7H4zM12 3v7M8.5 6.5h7',
  rowBelow: 'M4 4h16v7H4zM12 14v7M8.5 17.5h7',
  columnBefore: 'M13 4h7v16h-7zM3 12h7M6.5 8.5v7',
  columnAfter: 'M4 4h7v16H4zM14 12h7M17.5 8.5v7',
  headingRow: 'M4 4h16v16H4zM4 11h16M7.5 7.5h9',
  headingColumn: 'M4 4h16v16H4zM11 4v16M7.5 7.5v9',
  rowDelete: 'M4 4h16v7H4zM9 15l6 6M15 15l-6 6',
  columnDelete: 'M4 4h7v16H4zM15 9l6 6M21 9l-6 6',
  quote: 'M5 5v14M10 8h10M10 12h10M10 16h6',
  at: 'M12 8a4 4 0 1 0 0 8a4 4 0 1 0 0-8M16 8v5a2.500 2.500 0 0 0 5 0v-1a9 9 0 1 0-4 7.500',
  picture: 'M3 5h18v14H3zM3 16l5-5 4 4 3-3 6 5M15 9h.01',
  check: 'M4 13l5 5L20 6',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
  up: 'M12 20V4M6 10l6-6 6 6',
  down: 'M12 4v16M6 14l6 6 6-6',
  arrow: 'M4 12h16M14 6l6 6-6 6',
  task: 'M4 4h16v16H4zM8 12l3 3 5-6',
  bug: 'M8 9h8v6a4 4 0 0 1-8 0zM9 9V8a3 3 0 0 1 6 0v1M8 12H4M16 12h4M8 16l-3 3M16 16l3 3M8 9L5 6M16 9l3-3',
  bookmark: 'M6 4h12v16l-6-5-6 5z',
  star: 'M12 3l3 6 6 1-4 5 1 6-6-3-6 3 1-6-4-5 6-1z',
  flag: 'M6 21V4h12l-3 4 3 4H6',
  bolt: 'M13 3L5 13h6l-1 8 9-11h-6z',
  question: 'M4 4h16v13h-8l-4 4v-4H4zM10 8.500a2 2 0 1 1 2 2M12 13.500h.01',
  wrench: 'M15 4a5 5 0 0 0-5 7l-6 6 3 3 6-6a5 5 0 0 0 7-5l-3 3-4-1-1-4z',
  document: 'M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6',
  search: 'M10 4a6 6 0 1 0 0 12a6 6 0 1 0 0-12M15 15l5 5',
  bulb: 'M9 17c0-3-3-4-3-8a6 6 0 0 1 12 0c0 4-3 5-3 8zM10 21h4',
  subtask: 'M4 4h7v7H4zM7.5 11v6H13M13 13h7v7h-7z',
  shield: 'M12 3l8 3v6c0 5-4 8-8 9-4-1-8-4-8-9V6z',
  priority1: 'M4 13l8-8 8 8M4 20l8-8 8 8',
  priority2: 'M4 16l8-8 8 8',
  priority3: 'M5 9h14M5 15h14',
  priority4: 'M4 8l8 8 8-8',
  priority5: 'M4 4l8 8 8-8M4 11l8 8 8-8',
  priority6: 'M12 3l8 9-8 9-8-9z',
}
export type IconName = keyof typeof paths
// These point along the line of text, so they turn around in Hebrew.
const mirrored = new Set<IconName>(['bullets', 'indent', 'outdent', 'quote', 'arrow', 'columnBefore', 'columnAfter', 'headingColumn', 'columnDelete'])
defineProps<{ name: IconName }>()
</script>

<template>
  <svg :class="{ 'rtl:-scale-x-100': mirrored.has(name) }" viewBox="0 0 24 24" class="size-5 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path :d="paths[name]" />
  </svg>
</template>
