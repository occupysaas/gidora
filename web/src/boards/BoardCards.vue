<script setup lang="ts">
import SecurityTag from '../issues/SecurityTag.vue'
import { computed, nextTick, onMounted, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { catchFocus } from '../app/focus'
import TransitionDialog from '../issues/TransitionDialog.vue'
import { useNames } from '../issues/names'
import TypeName from '../issues/TypeName.vue'
import PriorityName from '../issues/PriorityName.vue'
import PersonPicture from '../people/PersonPicture.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import { useDrag } from './drag'
import EstimateDialog from './EstimateDialog.vue'
import { estimateOf, useEstimates, type EstimateField, type Sums } from './estimates'
import { holds, inColumn, isSubtask, useMoves, type Card, type Column, type Move, type Status } from './moves'

const props = defineProps<{ issues: Card[]; columns: Column[]; boardId: number; backlog: boolean; filtered?: boolean; counts?: Record<string, number>; outside: Status[]; sprints: boolean; hasMore: Record<string, boolean>; schedule: boolean; transitionAll: boolean; transitionIds: Set<string>; notice?: string; estimate?: EstimateField; sums?: Sums; mayEstimate?: boolean; fits?: (card: Card) => Promise<boolean> }>()
const emit = defineEmits<{ refresh: []; changed: []; open: [key: string] }>()
const canMove = (card: Card) => props.backlog ? props.schedule : props.transitionAll || props.transitionIds.has(card.id!)
/** On the board, a sub-task has the place of its parent. In the backlog there are only those that lost theirs. */
const stays = (card: Card) => !props.backlog && isSubtask(card)
defineSlots<{ header?(props: { column: Column; count: string; estimate?: string }): unknown; after?(props: { column: Column }): unknown }>()
const { t } = useI18n()
const name = useNames()
const { show, showSum } = useEstimates()
const board = useTemplateRef<HTMLElement>('board')
const lists = useTemplateRef<HTMLElement>('lists')
// The backlog page has a section for each sprint, one below the other.
const sections = computed(() => props.backlog && props.sprints)
const active = ref(props.columns[0]!.id)
const moveDialog = useTemplateRef('moveDialog')
const { cards, append, replace, submit: enqueue, choices, moving, steps, message, error } = useMoves(
  props.issues, props.boardId, props.backlog, props.sprints, focus,
  (key, fields, move) => moveDialog.value!.show(key, fields, move),
  () => emit('refresh'), () => emit('changed'), props.fits,
)
function submit(move: Move) {
  if (!canMove(move.card) || (move.transfer && !props.schedule)) {
    error.value = t('board.failed', { key: move.card.key, reason: t('board.denied') })
    return focus(move)
  }
  enqueue({ ...move, keepRank: !props.schedule || stays(move.card) })
}
// Say what just happened to the sprint. A status is only read out when it changes.
onMounted(() => requestAnimationFrame(() => (message.value ||= props.notice ?? '')))
// The counts of a large board are from when the page loaded. Only loaded cards can
// move here, so what hasn't come yet is still in the column that it was in then.
const came = ref<Record<string, number>>({})
function arrived(page: Card[]) {
  if (!props.counts) return
  for (const { fields } of page) came.value[fields!.status!.id!] = (came.value[fields!.status!.id!] ?? 0) + 1
}
arrived(props.issues)
const missing = (statuses: Status[]) => statuses.reduce((sum, { id }) => sum + Math.max(0, (props.counts?.[id!] ?? 0) - (came.value[id!] ?? 0)), 0)
const groups = computed(() => props.columns.map((column, index) => {
  const held = inColumn(cards.value, column)
  // At the last page, nothing is left that could still come.
  const total = column.statuses.reduce((sum, s) => sum + (props.counts?.[s.id!] ?? 0), 0)
  const count = props.filtered && !props.backlog ? total : held.length + (props.hasMore[column.id] ? Math.max(1, missing(column.statuses)) : 0)
  const { min, max } = column
  const warning = min !== undefined && count < min ? t('board.below') : max !== undefined && count > max ? t('board.above') : ''
  const label = [
    props.filtered && !props.backlog ? t('quick.count', { shown: held.length, total }) : String(count) + (props.backlog && props.hasMore[column.id] ? '+' : ''),
    min !== undefined && t('board.minimum', { min }),
    max !== undefined && t('board.maximum', { max }),
    warning,
  ].filter(Boolean).join(' · ')
  const estimate = props.sums && showSum(props.sums, props.backlog ? column.place ?? 0 : index)
  return { ...column, cards: held, count, label, warning, estimate }
}))
// These issues exist, so say where they are.
const hidden = computed(() => props.backlog ? [] : cards.value.filter((card) => !props.columns.some((c) => holds(c, card))))
const hiddenCount = computed(() => hidden.value.length + missing(props.outside))
const hiddenIn = computed(() => [...new Set([...props.outside.filter((s) => missing([s])), ...hidden.value.map((card) => card.fields?.status)].map((s) => name('status', s?.name)))])

watch(() => props.issues, (page) => {
  const added = append(page)
  arrived(added)
  const first = added[0]
  if (first) void focusCard(first)
})

/** Shows what others changed. What has the focus keeps it, or its place does. */
async function renew(all: Card[]) {
  const at = document.activeElement
  const inside = at instanceof HTMLElement && at !== board.value && !!board.value?.contains(at)
  const card = at?.closest<HTMLElement>('[data-card]')?.dataset.card
  replace(all)
  came.value = {}
  arrived(all)
  estimated.value = {}
  await nextTick()
  if (!inside || document.activeElement === at) return
  // Moving an element takes the focus from it.
  if (at.isConnected && at.checkVisibility()) return at.focus({ preventScroll: true })
  const again = card && board.value?.querySelector<HTMLElement>(`[data-card="${CSS.escape(card)}"] a`)
  ;(again || board.value)?.focus({ preventScroll: true })
}

async function focusCard(card?: Card) {
  await nextTick()
  const link = card && board.value?.querySelector<HTMLElement>(`[data-card="${CSS.escape(card.id!)}"] a`)
  const target = link ?? board.value
  target?.focus()
}

function focus(move: Move) {
  const group = home(move.card)
  if (group) {
    active.value = group.id
    void focusCard(move.card)
  } else if (move.transfer) {
    const remaining = groups.value.find((g) => g.id === move.column.id)?.cards
    void focusCard(remaining?.[move.index] ?? remaining?.at(-1))
  } else void catchFocus(() => board.value) // The card has left this board.
}

function transfer(card: Card) {
  const group = home(card)
  if (group) submit({ card, column: group, index: group.cards.findIndex((c) => c.id === card.id), transfer: true })
}

const open = ref(false)
const selected = shallowRef<Card>()
const target = ref('')
const position = ref('top')
const initial = ref('')
const allowed = shallowRef(new Set<string>())
const choosing = ref<string>()
const home = (card: Card) => groups.value.find((g) => g.cards.some((c) => c.id === card.id))
const same = computed(() => !!selected.value && target.value === (sections.value ? home(selected.value)?.id : selected.value.fields?.status?.id))
const destinations = computed(() => {
  if (sections.value) return props.columns.map((c) => ({ value: c.id, label: c.name }))
  const options = props.columns.flatMap((c) => c.statuses.filter((s) => allowed.value.has(s.id!)).map((s) => {
    const [status, column] = [name('status', s.name), name('status', c.name)]
    return { value: s.id!, label: status === column ? status : `\u2068${status}\u2069 · \u2068${column}\u2069` }
  }))
  if (props.schedule && !(selected.value && stays(selected.value)) && (props.sprints || selected.value?.fields?.status?.statusCategory?.key === 'new')) options.push({ value: 'backlog', label: t('nav.backlog') })
  return options
})
const whole = computed(() => {
  const column = groups.value.find((g) => sections.value ? g.id === target.value : g.statuses.some((s) => s.id === target.value))
  return props.backlog || !column || !props.hasMore[column.id]
})
const positions = computed(() => [
  { value: 'top', label: t('board.top') },
  ...(same.value ? [{ value: 'up', label: t('board.up') }, { value: 'down', label: t('board.down') }] : []),
  // Below the last loaded card is not the bottom.
  ...(whole.value ? [{ value: 'bottom', label: t('board.bottom') }] : []),
])

async function choose(card: Card) {
  if (!props.backlog) {
    if (choosing.value) return
    choosing.value = card.id
    const found = await choices(card, props.columns.flatMap((c) => c.statuses), props.schedule && !stays(card))
    choosing.value = undefined
    if (!found.length || !canMove(card)) return focusCard(card)
    if (open.value || asking.value) return
    allowed.value = new Set(found.map((s) => s.id!))
  }
  selected.value = card
  const current = sections.value ? home(card)?.id : card.fields?.status?.id
  initial.value = props.schedule && !stays(card) ? current ?? '' : destinations.value[0]!.value
  target.value = initial.value
  position.value = 'top'
  open.value = true
}

async function apply() {
  const card = selected.value!
  if (target.value === 'backlog') {
    open.value = false
    await nextTick()
    return transfer(card)
  }
  const column = sections.value ? groups.value.find((g) => g.id === target.value)! : props.backlog ? groups.value[0]! : groups.value.find((g) => g.statuses.some((s) => s.id === target.value))!
  const status = column.statuses.find((s) => s.id === target.value)
  const current = column.cards.findIndex((c) => c.id === card.id)
  const last = column.cards.length - Number(current >= 0)
  const index = position.value === 'top' ? 0 : position.value === 'bottom' ? last
    : Math.max(0, Math.min(last, current + (position.value === 'up' ? -1 : 1)))
  open.value = false
  await nextTick()
  submit({ card, column, index, status })
}

// Dropping only says which column. Ask if several of its statuses are possible.
const asking = ref(false)
/** Drops whose statuses are being asked for. */
const paused = ref(0)
const waiting = shallowRef<Move>()
const possible = shallowRef<Status[]>([])
const answer = ref('')
async function dropped(move: Move) {
  const card = cards.value.find((c) => c.id === move.card.id)
  if (!card || !canMove(card) || ((!props.schedule || stays(card)) && holds(move.column, card))) return
  if (!move.column.id || move.column.place !== undefined || holds(move.column, card) || move.column.statuses.length === 1) return submit(move)
  if (!move.column.statuses.length) {
    error.value = t('board.failed', { key: card.key, reason: t('board.noStatus') })
    return
  }
  paused.value++
  const found = await choices(card, move.column.statuses).finally(() => paused.value--)
  if (found.length === 1) return submit({ ...move, status: found[0] })
  if (!found.length || open.value || asking.value) return
  waiting.value = move
  possible.value = found
  answer.value = found[0]!.id!
  asking.value = true
}
async function answered() {
  asking.value = false
  await nextTick()
  submit({ ...waiting.value!, status: possible.value.find((s) => s.id === answer.value) })
}

// The cards keep what the page loaded.
const estimated = ref<Record<string, number | null>>({})
const points = (card: Card) => props.estimate && (card.id! in estimated.value ? estimated.value[card.id!] : estimateOf(card, props.estimate))
const estimating = ref(false)
let estimatesSaved = 0
const toEstimate = shallowRef<{ id: string; key: string; value?: number | null }>()
function askEstimate(card: Card) {
  toEstimate.value = { id: card.id!, key: card.key!, value: points(card) }
  estimating.value = true
}
function saveEstimate(issue: { id: string; key: string }, value: number | null) {
  estimated.value[issue.id] = value
  estimatesSaved++
  error.value = ''
  message.value = t('estimate.changed', { key: issue.key })
  emit('changed')
}

/** A plain click opens the ticket over the board. Others, such as for a new tab, open its page. */
function openTicket(event: MouseEvent, card: Card) {
  event.preventDefault()
  emit('open', card.key!)
}

const { press, dragging, drop, before, start, track, finish, cancel, click, touch, menu } = useDrag(cards, groups, lists, dropped)

defineExpose({
  renew,
  /** Whether someone is in the middle of something here. */
  busy: () => moving() || !!press.value || open.value || asking.value || estimating.value || !!choosing.value || paused.value > 0,
  /** Changes whenever something was done here. */
  steps: () => steps() + estimatesSaved,
})
</script>

<template>
  <div ref="board" tabindex="-1" @pointermove="track" @pointerup="finish" @pointercancel="cancel" @lostpointercapture="cancel" @click.capture="click" @touchmove="touch" @contextmenu="menu">
    <p role="status" class="sr-only">{{ message }}</p>
    <p role="alert" class="sticky top-0 z-10 bg-bg font-bold text-accent wrap-anywhere">{{ error }}</p>
    <p v-if="hiddenCount" class="mb-4 border-s-4 border-rule ps-3 font-bold wrap-anywhere">
      {{ t('board.hidden', { count: hiddenCount }) }}
      <template v-for="(status, i) in hiddenIn" :key="status">{{ i ? ' · ' : '' }}<bdi>{{ status }}</bdi></template>
    </p>
    <p v-if="!backlog && !cards.length && !hiddenCount && (filtered || !groups.some((g) => g.count))" class="mb-4 text-muted">{{ t(fits ? 'board.noMatch' : sprints ? 'sprint.emptyBoard' : 'board.start') }}</p>
    <div v-if="!backlog" class="mb-4 flex flex-wrap gap-x-1 border-b border-rule md:hidden">
      <AppButton v-for="column in groups" :key="column.id" variant="tab" :data-column="column.id" :aria-pressed="active === column.id"
        :class="{ 'outline-4 outline-accent': drop?.column.id === column.id }"
        class="min-w-0 grow wrap-anywhere"
        @click="active = column.id"><bdi>{{ name('status', column.name) }}</bdi> ({{ column.label }})</AppButton>
    </div>
    <div ref="lists" class="grid gap-4" :class="{ 'md:-mx-2 md:-mt-2 md:auto-cols-[minmax(13rem,1fr)] md:grid-flow-col md:overflow-x-auto md:px-2 md:pt-2': !backlog }">
      <section v-for="column in groups" :key="column.id" :data-column="column.id" :class="{ 'max-md:hidden': !sections && column.id !== active, 'outline-4 outline-accent': !schedule && drop?.column.id === column.id }" class="min-w-0 pb-6">
        <slot v-if="column.place" name="header" :column="column" :count="column.label" :estimate="column.estimate" />
        <h2 v-else-if="!backlog || sections" tabindex="-1" class="mb-3 flex flex-wrap items-center justify-between gap-2 border-b-4 border-rule py-2">
          <bdi class="min-w-0 wrap-anywhere">{{ sections ? column.name : name('status', column.name) }}</bdi>
          <span class="min-w-0 rounded px-2 text-base wrap-anywhere" :class="column.warning ? 'border-2 border-accent text-accent' : 'bg-tag'">{{ column.label }}</span>
          <span v-if="column.estimate" class="min-w-0 basis-full text-base font-normal tracking-normal normal-case text-muted wrap-anywhere">{{ column.estimate }}</span>
        </h2>
        <EmptyState v-else-if="!cards.length && !hasMore[column.id]" :title="t(filtered ? 'search.none' : 'backlog.empty')" :text="filtered ? undefined : t('backlog.start')">
          <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/board', query: $route.query }">{{ t('nav.board') }}</RouterLink>
        </EmptyState>
        <p v-if="backlog && !sections && cards.length && column.estimate" class="mb-3 text-muted wrap-anywhere">{{ column.estimate }}</p>
        <EmptyState v-if="(!backlog || sections) && !column.cards.length && !hasMore[column.id]" quiet :title="t(filtered ? 'search.none' : !sections ? 'board.empty' : column.place ? 'sprint.empty' : 'backlog.empty')" />
        <ol v-if="column.cards.length" class="grid gap-3">
          <li v-for="card in column.cards" :key="card.id" :data-card="card.id"
            class="relative min-w-0 select-none rounded border border-hair hover:border-accent"
            :class="{ 'flex flex-wrap items-center': backlog, 'cursor-grab [-webkit-touch-callout:none]': canMove(card), 'opacity-50': dragging && press?.card.id === card.id }" @pointerdown="canMove(card) && start($event, card)">
            <span v-if="schedule && before === card" class="absolute inset-x-0 -top-2 border-t-4 border-accent"></span>
            <RouterLink :to="`/browse/${card.key}`" draggable="false" @click.capture.exact="openTicket($event, card)" class="group grid min-h-11 min-w-0 items-center gap-2 p-3 wrap-anywhere"
              :class="{ 'grow basis-96 lg:grid-cols-[7rem_2fr_1fr_1fr]': backlog }">
              <span class="font-bold text-accent group-hover:underline"><bdi>{{ card.key }}</bdi></span>
              <span class="text-lg font-bold leading-tight"><bdi>{{ card.fields?.summary }}</bdi><SecurityTag :name="card.fields?.security?.name" /></span>
              <span class="flex flex-wrap gap-2 text-sm">
                <span v-if="column.statuses.length > 1 || sections" class="rounded bg-tag px-2"><span class="sr-only">{{ t('issue.status') }} </span><bdi>{{ name('status', card.fields?.status?.name) }}</bdi></span>
                <span class="rounded bg-tag px-2"><span class="sr-only">{{ t('issue.type') }} </span><TypeName :type="card.fields?.issuetype" /></span>
                <span class="inline-flex items-center gap-1"><span class="sr-only">{{ t('issue.priority') }} </span><PriorityName :priority="card.fields?.priority" /></span>
                <span v-if="card.fields?.parent" class="min-w-0 rounded border border-rule px-2"><span class="sr-only">{{ t('parent.title') }} </span><bdi>{{ isSubtask(card) ? card.fields.parent.key : card.fields.parent.fields?.summary }}</bdi></span>
                <span v-if="points(card) != null" class="min-w-0 rounded bg-tag px-2">{{ show(points(card)!) }}</span>
              </span>
              <span class="text-muted"><span class="sr-only">{{ t('issue.assignee') }} </span><PersonPicture :person="card.fields?.assignee" /><bdi>{{ card.fields?.assignee?.displayName ?? t('issue.nobody') }}</bdi></span>
            </RouterLink>
            <!-- Cards are dragged. This is for keyboards and screen readers, and shows when it has the focus. -->
            <div v-if="canMove(card)" class="sr-only focus-within:not-sr-only">
              <div class="px-3 pb-3" :class="{ 'pt-3': backlog }">
                <AppButton data-move :aria-label="t('board.moveCard', { key: card.key })" @click="choose(card)">{{ t('board.move') }}</AppButton>
                <span v-if="choosing === card.id" role="status">{{ t('state.loading') }}</span>
              </div>
            </div>
            <div v-if="(backlog && !sprints && canMove(card)) || mayEstimate" class="flex min-w-0 flex-wrap gap-2 px-3 pb-3" :class="{ 'pt-3': backlog }">
              <AppButton v-if="backlog && !sprints && canMove(card)" :aria-label="t('backlog.moveCard', { key: card.key })" @click="transfer(card)">
                {{ t('backlog.toBoard') }}
              </AppButton>
              <AppButton v-if="mayEstimate" :aria-label="`${t('estimate.label')} · ${card.key}`" @click="askEstimate(card)">{{ t('estimate.label') }}</AppButton>
            </div>
          </li>
        </ol>
        <div v-if="schedule && drop?.column.id === column.id && !before" class="mt-1 -mb-2 border-t-4 border-accent"></div>
        <slot name="after" :column="column" />
      </section>
    </div>
  </div>
  <TransitionDialog ref="moveDialog" />
  <EstimateDialog v-if="estimate && mayEstimate" v-model:open="estimating" :issue="toEstimate" :field="estimate" :board-id="boardId" @saved="saveEstimate" />
  <AppDialog v-model:open="open" :title="t('board.moveCard', { key: selected?.key })" :dirty="target !== initial || position !== 'top'">
    <FormField v-if="!backlog || sections" :label="t(sections ? 'sprint.place' : 'issue.status')" :hint="target === 'backlog' ? t('backlog.keepsStatus') : undefined">
      <SelectInput v-model="target" :dir="sections ? 'auto' : undefined" :options="destinations" @update:model-value="position = 'top'" />
    </FormField>
    <FormField v-if="schedule && target !== 'backlog' && selected && !stays(selected)" :label="t('board.position')"><SelectInput v-model="position" :options="positions" /></FormField>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="primary" @click="apply">{{ t('board.move') }}</AppButton>
    </template>
  </AppDialog>
  <AppDialog v-model:open="asking" :title="t('board.moveCard', { key: waiting?.card.key })" :dirty="false">
    <FormField :label="t('issue.status')" :hint="t('board.which')">
      <SelectInput v-model="answer" dir="auto" :options="possible.map((s) => ({ value: s.id!, label: name('status', s.name) }))" />
    </FormField>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="primary" @click="answered">{{ t('board.move') }}</AppButton>
    </template>
  </AppDialog>
</template>
