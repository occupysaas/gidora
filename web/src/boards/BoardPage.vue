<script setup lang="ts">
import { collator } from '../i18n'
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import TicketDialog from '../issues/TicketDialog.vue'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import { useChanges } from '../app/changes'
import { hasUnsaved } from '../app/unsaved'
import { useNames } from '../issues/names'
import { usePermissions } from '../projects/permissions'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import { listBoards, type Board } from './boards'
import BoardCards from './BoardCards.vue'
import SprintDialog from './SprintDialog.vue'
import SprintHeader from './SprintHeader.vue'
import type { EstimateField, Sums } from './estimates'
import { openSprints, sprintActions, type Sprint, type SprintAction } from './sprints'
import { everything, type Card, type Column, type Status } from './moves'

const { t } = useI18n()
const name = useNames()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const LAST = 'gidora.project'
const LAST_BOARD = 'gidora.board'
const boards = shallowRef<Board[]>([])
/** The boards of a project, its first one first. */
const boardsOf = (key: string) => boards.value.filter((b) => b.key === key).sort((a, b) => a.id - b.id)
const projects = computed(() => [...new Map(boards.value.map((b) => [b.key, { value: b.key, label: `${b.project} (${b.key})` }])).values()]
  .sort((a, b) => collator.value.compare(a.label, b.label)))
const columns = shallowRef<Column[]>([])
const issues = shallowRef<Card[]>([])
const transitionIds = shallowRef(new Set<string>())
const backlog = computed(() => route.meta.title === 'nav.backlog')
const title = computed(() => t(route.meta.title))
const boardId = ref(0)
// Up to this many issues a board loads at once. A larger one has pages in each column.
const limit = 1000
// By column. A backlog without sprints and a small board have one list, under the ID of `everything`.
const next = ref<Record<string, string | undefined>>({})
const large = ref(false)
/** How many cards came for each list. */
const shown = ref<Record<string, number>>({})
// Issues on the server by status. Only a large board needs them.
const counts = shallowRef<Record<string, number>>({})
const outside = shallowRef<Status[]>([])
const loadingMore = ref<Record<string, boolean>>({})
const moreFailed = ref<Record<string, boolean>>({})
const sprints = shallowRef<Sprint[]>([])
const hasSprints = ref(false)
const withoutFinished = ref(false)
const estimate = shallowRef<EstimateField>()
// Empty when they couldn't be read again, because old ones would be wrong.
const sums = shallowRef<Sums>()
const active = computed(() => sprints.value.find((s) => s.state === 'active'))
let signal: AbortSignal
const status = ref<'loading' | 'ready' | 'empty' | 'missing' | 'noBoard' | 'failed'>('loading')
const wanted = computed(() => String(route.query.project ?? ''))
// Only an address of another board than the first one has its ID.
const asked = computed(() => String(route.query.board ?? ''))
const selection = computed(() => String(route.query.quick ?? ''))
const quick = shallowRef<Schemas['BoardQuickFilter'][]>([])
const selected = shallowRef<number[]>([])
const quickFailed = ref(false)
// The ticket in the dialog over this page.
const ticket = computed(() => String(route.query.issue ?? ''))
const openTicket = (key: string) => router.push({ query: { ...route.query, issue: key } })
async function ticketClosed(changed: boolean) {
  const key = ticket.value || lastTicket
  if (ticket.value) {
    const query = { ...route.query, issue: undefined, activity: undefined }
    // Go back to the entry before it, or a second Back would open it again.
    if (history.state?.back === router.resolve({ query }).fullPath) router.back()
    else await router.replace({ query })
  }
  const card = `[data-card] a[href="/browse/${CSS.escape(key)}"]`
  if (changed) {
    after = { notice: '', id: 0, card }
    retry.value++
  } else void catchFocus(() => document.querySelector<HTMLElement>(card) ?? document.querySelector<HTMLElement>('main h1'))
}
let lastTicket = ''
watch(ticket, (key) => { if (key) lastTicket = key }, { immediate: true })
let restoreFocus = ''
function toggle(id: number) {
  restoreFocus = '#quick-toggle-' + id
  const ids = selected.value.includes(id) ? selected.value.filter((x) => x !== id) : [...selected.value, id]
  void router.push({ query: { ...route.query, quick: ids.join(',') || undefined } })
}
const siblings = computed(() => boardsOf(wanted.value))
const of = computed(() => asked.value && !backlog.value ? { boardId: Number(asked.value) } : {})
/** For other pages about this board. */
const thisBoard = computed(() => siblings.value.length > 1 ? { board: boardId.value } : {})
/** What the filter of the board came to, if it has one. */
const filter = ref<'works' | 'unknown' | 'slow'>()
const retry = ref(0)
const { can, failed, pending, missing: gone, loadPermissions } = usePermissions('projectKey', () => status.value === 'ready' ? wanted.value : undefined)
watch(gone, (removed) => {
  if (removed) projectGone()
})

const readColumns = (key: string, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/project/{projectIdOrKey}/board-columns', { signal, params: { path: { projectIdOrKey: key }, query: of.value } })

const readEstimates = (key: string, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/project/{projectIdOrKey}/backlog-estimates', { signal, params: { path: { projectIdOrKey: key } } })

function changed() {
  if (backlog.value && selected.value.length) {
    // A sprint or estimate change can change which cards match.
    const card = document.activeElement?.closest<HTMLElement>('[data-card]')?.dataset.card
    restoreFocus = card ? `[data-card="${CSS.escape(card)}"] a` : 'main h1'
    retry.value++
  } else if (estimate.value || selected.value.length) void recount()
}

let refresh = 0
async function refreshMoves() {
  if (backlog.value) return
  void loadPermissions()
  await recount()
}

/** Reads what can change with a move: the sums and, on the board, which cards can move. */
async function recount() {
  const current = signal
  const request = ++refresh
  let fresh: Sums | undefined
  try {
    const board = backlog.value ? undefined : await readColumns(wanted.value, current)
    const { data, response } = board ?? await readEstimates(wanted.value, current)
    if (current.aborted || refresh !== request) return
    if (response.status === 404) return missing()
    if (board?.data) {
      transitionIds.value = new Set(board.data.transitionIssueIds)
      if (selected.value.length) counts.value = board.data.counts
    }
    fresh = data?.estimates?.sums
  } catch {
    // Keep the cards, the message and queued moves. The server checks each move.
    if (current.aborted || refresh !== request) return
  }
  sums.value = fresh
}

/** Reads everything. With `held`, nothing changes on the page if that says so
 * afterwards, and the answer is false. */
async function load(key: string, signal: AbortSignal, quiet = false, held?: () => boolean): Promise<boolean | void> {
  if (!quiet) status.value = 'loading'
  if (!boards.value.length) {
    const all = await listBoards(signal)
    if (signal.aborted) return
    boards.value = all
  }
  const project = key || localStorage.getItem(LAST)
  let match = boards.value.find((b) => b.key === project)
  if (!match && project) {
    // A bookmark or the last choice can still have a former project key.
    const found = await listBoards(signal, project)
    if (signal.aborted) return
    match = boards.value.find((b) => b.id === found[0]?.id)
    // Only its own address opens an archived project, whose boards aren't in the list.
    if (!match && key && found.length) {
      boards.value = [...boards.value, ...found.map((b) => ({ ...b, archived: true }))]
      match = boards.value.find((b) => b.id === found[0]!.id)
    }
  }
  if (!key) match = boards.value.find((b) => String(b.id) === asked.value) ?? match ?? boards.value[0]
  if (!match) {
    status.value = key ? 'missing' : 'empty'
    return
  }
  const all = boardsOf(match.key)
  const last = all.find((b) => !key && String(b.id) === localStorage.getItem(LAST_BOARD))
  // The backlog is shared, but the quick filters belong to a board.
  const board = asked.value ? all.find((b) => String(b.id) === asked.value) : last ?? all[0]
  const id = board === all[0] ? '' : board ? String(board.id) : asked.value
  if (key !== match.key || id !== asked.value) {
    await router.replace({ query: { project: match.key, ...(id && { board: id }), ...(selection.value && { quick: selection.value }), ...(ticket.value && { issue: ticket.value }) } })
    return
  }
  localStorage.setItem(LAST, key)
  if (!board) {
    status.value = 'noBoard'
    return
  }
  if (!backlog.value) localStorage.setItem(LAST_BOARD, String(board.id))
  boardId.value = board.id
  const path = { boardId: board.id }
  const { data: current, response } = await api.GET('/rest/agile/1.0/board/{boardId}', { signal, params: { path } })
  if (signal.aborted) return
  if (response.status === 404) return missing()
  if (!current) throw new Error()
  const planned = (current as { type?: string }).type === 'scrum'
  const [open, settings, estimates, choices] = await Promise.all([
    planned ? openSprints(board.id, signal) : [],
    backlog.value ? api.GET('/rest/gidora/1/project/{projectIdOrKey}/backlog-settings', { signal, params: { path: { projectIdOrKey: key } } }) : undefined,
    backlog.value ? readEstimates(key, signal) : undefined,
    api.GET('/rest/agile/1.0/board/{boardId}/quickfilter', { signal, params: { path } }).catch(() => undefined),
  ])
  if (signal.aborted) return
  if (settings?.response.status === 404) return missing()
  if (settings && !settings.data || estimates && !estimates.data) throw new Error()
  if (choices?.response.status === 404) return missing()
  if (held?.()) return false
  if (held && !choices?.data) throw new Error()
  quick.value = (choices?.data?.values ?? []) as Schemas['BoardQuickFilter'][]
  const requested = selection.value ? selection.value.split(',') : []
  selected.value = quick.value.filter((f) => f.jql && requested.includes(String(f.id))).map((f) => f.id)
  quickFailed.value = !choices?.data || selected.value.length !== requested.length
  let counted = estimates?.data?.estimates
  let lists: Column[] = [everything]
  let many = false
  let without: Status[] = []
  let totals: Record<string, number> = {}
  let works: typeof filter.value
  if (backlog.value) {
    if (planned) lists = [...open, { id: 0, name: t('nav.backlog') }].map(({ id, name }) => ({ id: `sprint-${id}`, name, statuses: [], place: id }))
  } else {
    const { data, response } = await readColumns(key, signal)
    if (signal.aborted) return
    if (response.status === 404) return missing()
    if (!data?.columns.length) throw new Error()
    transitionIds.value = new Set(data.transitionIssueIds)
    counted = data.estimates
    works = data.filter
    totals = data.counts
    many = Object.values(totals).reduce((sum, count) => sum + count, 0) > limit
    without = data.statuses.filter((s) => !data.columns.some((c) => c.statuses.includes(s.id!)))
    lists = data.columns.map(({ name, statuses, min, max }, index) => {
      const held = data.statuses.filter((s) => statuses.includes(s.id!))
      return { id: held[0]?.id ?? `empty-${index}`, name, statuses: held, min, max }
    })
  }
  const paged = backlog.value ? lists : many ? lists.filter((c) => c.statuses.length) : [everything]
  // Without its filter, a board has nothing to show.
  const loadPages = () => Promise.all((works === 'unknown' || works === 'slow' ? [] : paged).map((column) => read(column, signal, undefined, counted?.field, held && shown.value[column.id])))
  const pages = await loadPages().catch((error) => {
    if (signal.aborted || error !== failedQuick) throw error
    quickFailed.value = true
    selected.value = []
    return loadPages()
  })
  if (signal.aborted) return
  const found = pages.filter((page) => page !== undefined)
  if (found.length < pages.length) {
    // On a board with sprints, one of them may have been deleted just now.
    if (planned) throw new Error()
    return missing()
  }
  if (held?.()) return false
  refresh++
  const cards = unique(found.flatMap((page) => page.cards))
  // Without the same lists as before, everything in them starts anew.
  const same = !!held && !!view.value && hasSprints.value === planned && large.value === many && !filter.value === !works
    && columns.value.map((c) => c.id).join() === lists.map((c) => c.id).join()
  filter.value = works
  estimate.value = counted?.field
  sums.value = counted?.sums
  hasSprints.value = planned
  sprints.value = open
  withoutFinished.value = settings?.data?.withoutFinished ?? false
  columns.value = lists
  large.value = many
  counts.value = totals
  outside.value = without
  next.value = Object.fromEntries(found.map((page) => [page.id, page.token]))
  loadingMore.value = {}
  moreFailed.value = {}
  shown.value = Object.fromEntries(found.map((page) => [page.id, page.cards.length]))
  if (same) await view.value!.renew(cards)
  else {
    if (held && document.activeElement?.closest('[data-column]')) restoreFocus = 'main h1'
    issues.value = cards
    version.value++
  }
  status.value = 'ready'
  if (restoreFocus && held) void refocus()
}

// What others change. The page waits while someone is in the middle of something.
const view = useTemplateRef('view')
const held = () => status.value !== 'ready' || pending.value || busy.value || acting.value || !!ticket.value || !!view.value?.busy()
  || Object.values(loadingMore.value).some(Boolean) || hasUnsaved() || !!document.querySelector('dialog[open]')
useChanges(
  ({ project }) => ['ready', 'noBoard'].includes(status.value) && project === siblings.value[0]?.projectId,
  held,
  async () => {
    const current = signal
    const steps = view.value?.steps()
    const done = await load(wanted.value, current, true, () => current.aborted || held() || view.value?.steps() !== steps)
    return done !== false || current.aborted
  },
)
function refocus() {
  const target = restoreFocus
  restoreFocus = ''
  return catchFocus(() => document.querySelector<HTMLElement>(target) ?? document.querySelector<HTMLElement>('main h1'))
}
watch([status, pending], ([state, waiting]) => {
  if (restoreFocus && state === 'ready' && !waiting) void refocus()
})
const failedQuick = new Error()
const unique = (cards: Card[]) => [...new Map(cards.map((card) => [card.id, card])).values()]

/** Reads the next page of a list, or nothing if it's gone. With `count`, it reads
 * pages until there are that many. */
async function read({ id, place, statuses }: Column, signal: AbortSignal, token?: string, field = estimate.value, count = 0) {
  const endpoint = backlog.value ? '/rest/software/1.0/board/{boardId}/backlog' : '/rest/software/1.0/board/{boardId}/issue'
  const cards: Card[] = []
  let nextPageToken = token
  do {
    const query = { nextPageToken, maxResults: 100 }
    // The contract types fields as empty objects. Send the names as a comma-separated list.
    const querySerializer = () => {
      const params = new URLSearchParams({ maxResults: String(query.maxResults), fields: 'summary,status,issuetype,priority,assignee,security,parent' + (field ? `,${field.id}` : '') })
      for (const filter of selected.value) params.append('quickFilterId', String(filter))
      if (place && selected.value.length) params.set('boardId', String(boardId.value))
      if (query.nextPageToken) params.set('nextPageToken', query.nextPageToken)
      if (!backlog.value) for (const status of statuses) params.append('status', status.id!)
      if (!backlog.value && id && asked.value) params.set('boardId', asked.value)
      return params.toString()
    }
    const { data, response } = place
      ? await api.GET('/rest/software/1.0/sprint/{sprintId}/issue', { signal, params: { path: { sprintId: place }, query }, querySerializer })
      : !backlog.value && id
        ? await api.GET('/rest/gidora/1/project/{projectIdOrKey}/board-issues', { signal, params: { path: { projectIdOrKey: wanted.value }, query: { ...query, status: [] } }, querySerializer })
        : await api.GET(endpoint, { signal, params: { path: { boardId: boardId.value }, query }, querySerializer })
    if (signal.aborted || response.status === 404) return
    if (selected.value.length && [400, 503].includes(response.status)) throw failedQuick
    if (!data?.issues) throw new Error()
    cards.push(...data.issues.map((card) => ({ ...card, place })))
    if (!data.isLast && (!data.issues.length || !data.nextPageToken || nextPageToken === data.nextPageToken)) throw new Error()
    nextPageToken = data.isLast ? undefined : data.nextPageToken
  } while ((!backlog.value && !id || cards.length < count) && nextPageToken)
  return { id, cards, token: nextPageToken }
}

/** Whether the filter of the board finds the card now. */
async function fits(card: Card) {
  const { data } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/board-issues', {
    params: { path: { projectIdOrKey: wanted.value }, query: { ...of.value, quickFilterId: selected.value, status: [card.fields!.status!.id!], issueId: Number(card.id), maxResults: 1, fields: ['summary'] } },
  })
  if (!data?.issues) throw new Error()
  return data.issues.length > 0
}

async function more(column: Column) {
  const { id } = column
  if (loadingMore.value[id]) return
  const current = signal
  loadingMore.value[id] = true
  moreFailed.value[id] = false
  try {
    const page = await read(column, current, next.value[id])
    if (current.aborted) return
    if (!page) {
      if (!column.place) return missing()
      throw new Error()
    }
    next.value[id] = page.token
    shown.value[id] = (shown.value[id] ?? 0) + page.cards.length
    issues.value = unique(page.cards)
  } catch (error) {
    if (current.aborted) return
    if (error === failedQuick) {
      retry.value++
      return
    }
    moreFailed.value[id] = true
    // "Show more" is gone. "Try again" comes after the last issue.
    void catchFocus(() => document.querySelector<HTMLElement>(`[data-column="${id}"] li:last-child a`))
  } finally {
    if (!current.aborted) loadingMore.value[id] = false
  }
}

const version = ref(0)
const notice = ref('')
const reportOf = (id: number) => `/projects/${wanted.value}/sprints/${id}`
/** The sprint that was completed just now. */
const completed = ref(0)
const acting = ref(false)
const action = ref<SprintAction>('create')
const chosen = shallowRef<Sprint>()
const mayManage = computed(() => can('MANAGE_SPRINTS_PERMISSION'))
function act(what: SprintAction, sprint?: Sprint) {
  action.value = what
  chosen.value = sprint
  acting.value = true
}
// Every list may be different now. Read them all, but leave the page as it is until then.
let after: { notice: string; id: number; step?: number; completed?: boolean; card?: string } | undefined
function acted(what: SprintAction, { id, name }: { id: number; name: string }) {
  after = { notice: t(sprintActions[what].done, { name }), id, completed: what === 'complete' }
  retry.value++
}

// Changes without a dialog. The page is busy until it shows the result, so that
// a second click can't act on the old order.
const busy = ref(false)
const failure = ref('')
async function change(send: () => Promise<{ response: Response }>, done: typeof after) {
  if (busy.value) return
  const current = signal
  busy.value = true
  failure.value = ''
  let code = 0
  try {
    code = (await send()).response.status
  } catch {
    // Reported below.
  }
  if (current.aborted) return
  if (code === 204) {
    after = done
    retry.value++
    return
  }
  busy.value = false
  failure.value = t(code === 403 ? 'sprint.denied' : code >= 400 && code < 500 ? 'sprint.failed' : 'error.text')
}
const showFinished = (show: boolean) => change(
  () => api.PUT('/rest/gidora/1/project/{projectIdOrKey}/backlog-settings', { params: { path: { projectIdOrKey: wanted.value } }, body: { withoutFinished: !show } }),
  { notice: t(show ? 'backlog.finishedShown' : 'backlog.finishedHidden'), id: 0 },
)

/** The sprint that s swaps places with when it goes one step up or down. */
function neighbour(s: Sprint, step: number) {
  const other = sprints.value[sprints.value.indexOf(s) + step]
  return s.state === 'future' && other?.state === 'future' ? other : undefined
}
const steps = (s: Sprint) => ([-1, 1] as const).filter((step) => mayManage.value && neighbour(s, step))
function move(s: Sprint, step: number) {
  const other = neighbour(s, step)
  if (!other) return
  void change(
    () => api.POST('/rest/agile/1.0/sprint/{sprintId}/swap', { params: { path: { sprintId: s.id } }, body: { sprintToSwapWith: other.id } }),
    { notice: t(step < 0 ? 'sprint.movedUp' : 'sprint.movedDown', { name: s.name }), id: s.id, step },
  )
}

function projectGone() {
  boards.value = boards.value.filter((b) => b.key !== wanted.value)
  status.value = 'missing'
}

/** The project is gone, or only this board. */
async function missing() {
  const current = signal
  try {
    const all = await listBoards(current)
    if (current.aborted) return
    boards.value = all
    if (siblings.value.length) status.value = 'noBoard'
    else projectGone()
  } catch {
    if (!current.aborted) status.value = 'failed'
  }
}
const openFirst = () => asked.value ? router.push({ query: { project: wanted.value } }) : retry.value++

watch([wanted, retry, backlog, asked, selection], async ([key], _, cleanup) => {
  const controller = new AbortController()
  signal = controller.signal
  cleanup(() => controller.abort())
  const done = after
  after = undefined
  notice.value = done?.notice ?? ''
  completed.value = 0
  failure.value = ''
  try {
    await load(key, controller.signal, !!done)
    if (!done || controller.signal.aborted) return
    if (done.completed) completed.value = done.id
    await nextTick()
    // At the first or last place, the button that was used is gone.
    const section = `[data-column="sprint-${done.id}"]`
    void catchFocus(() => (done.card ? document.querySelector<HTMLElement>(done.card) : undefined) ?? document.querySelector<HTMLElement>(`${section} [data-step="${done.step}"]`) ?? document.querySelector<HTMLElement>(`${section} h2`) ?? document.querySelector<HTMLElement>('main h1'))
  } catch {
    if (!controller.signal.aborted) status.value = 'failed'
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}, { immediate: true })

watch([wanted, status, title, boardId], ([key, state, title, id]) => {
  const board = siblings.value.length > 1 && siblings.value.find((b) => b.id === id)
  pageTitle.value = !backlog.value && state === 'ready' ? `${board ? board.name : title} · ${key}` : ''
})
</script>

<template>
  <PageHeader :title="title">
    <RouterLink v-if="!backlog && status === 'ready' && can('ADMINISTER_PROJECTS')" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: `/projects/${wanted}/columns`, query: thisBoard }">{{ t('columns.title') }}</RouterLink>
    <RouterLink v-if="!backlog && status === 'ready' && can('ADMINISTER_PROJECTS')" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/boards`">{{ t('boards.title') }}</RouterLink>
    <RouterLink v-if="status === 'ready' && can('ADMINISTER_PROJECTS')" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/estimates`">{{ t('estimate.title') }}</RouterLink>
    <RouterLink v-if="backlog && status === 'ready' && hasSprints" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/sprints`">{{ t('sprint.closedTitle') }}</RouterLink>
    <RouterLink v-if="status === 'ready'" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/reports`">{{ t('progress.title') }}</RouterLink>
    <AppButton v-if="backlog && status === 'ready' && mayManage" @click="act('create')">{{ t('sprint.create') }}</AppButton>
  </PageHeader>
  <FormRow v-if="boards.length" class="max-w-4xl">
    <FormField class="max-w-md" :label="t('issue.project')">
      <SearchInput :model-value="wanted" :options="projects" @update:model-value="router.push({ query: { project: $event } })" />
    </FormField>
    <FormField v-if="siblings.length > 1" class="max-w-md" :label="t('nav.board')">
      <SearchInput :model-value="asked || String(siblings[0]!.id)" :options="siblings.map((b) => ({ value: String(b.id), label: b.name }))"
        @update:model-value="router.push({ query: { project: wanted, ...($event !== String(siblings[0]!.id) && { board: $event }) } })" />
    </FormField>
  </FormRow>
  <LoadingSpinner v-if="status === 'loading' || pending" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <EmptyState v-else-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'noBoard'" :title="t('boards.notFound')" :text="t('boards.notFoundText')">
    <AppButton @click="openFirst">{{ t('boards.openFirst') }}</AppButton>
  </EmptyState>
  <EmptyState v-else-if="status === 'empty'" :title="t('project.none')" :text="t(session.administrator ? 'project.noneAdmin' : 'project.noneMember')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/projects">{{ t('nav.projects') }}</RouterLink>
  </EmptyState>
  <template v-else>
    <div v-if="quick.length" role="group" :aria-label="t('quick.title')" class="mb-4 flex flex-wrap gap-2">
      <AppButton v-for="item in quick" :id="'quick-toggle-' + item.id" :key="item.id"
        :aria-pressed="selected.includes(item.id)" :disabled="!item.jql" :title="item.description || undefined"
        class="min-w-0 wrap-anywhere aria-pressed:border-selected-rule aria-pressed:bg-selected aria-pressed:text-selected-ink aria-pressed:underline"
        @click="toggle(item.id)"><bdi class="min-w-0">{{ item.name }}</bdi></AppButton>
    </div>
    <p v-if="quickFailed || quick.some((item) => !item.jql)" role="alert" class="mb-4 font-bold text-accent">
      {{ t('quick.broken') }}
      <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
    </p>
    <p v-if="boardsOf(wanted)[0]?.archived" class="mb-4 border-s-4 border-rule ps-3 font-bold">
      {{ t('archive.projectReadOnly') }}
      <RouterLink class="inline-flex min-h-11 items-center text-accent underline" :to="`/projects/${wanted}`">{{ t('issue.project') }}</RouterLink>
    </p>
    <p v-if="large" class="mb-4 border-s-4 border-rule ps-3 font-bold">
      {{ t('board.limit') }}
      <RouterLink class="inline-flex min-h-11 items-center text-accent underline" :to="{ path: '/search', query: { jql: `project = &quot;${wanted}&quot;` } }">{{ t('nav.search') }}</RouterLink>
    </p>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="loadPermissions">{{ t('error.retry') }}</AppButton></EmptyState>
    <p v-if="filter === 'works'" class="mb-4 max-w-prose text-muted">{{ t('board.filtered') }}</p>
    <p v-if="completed" class="mb-4 border-s-4 border-selected-rule ps-3 wrap-anywhere">
      {{ notice }}
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="reportOf(completed)">{{ t('report.title') }}</RouterLink>
    </p>
    <EmptyState v-if="filter === 'unknown' || filter === 'slow'" :title="t('board.filterFailed')" :text="t(filter === 'slow' ? 'board.filterSlow' : 'board.filterUnknown')">
      <RouterLink v-if="can('ADMINISTER_PROJECTS')" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/boards`">{{ t('boards.title') }}</RouterLink>
      <AppButton v-else @click="retry++">{{ t('error.retry') }}</AppButton>
    </EmptyState>
    <EmptyState v-else-if="!backlog && hasSprints && !active" :title="t('sprint.none')" :text="t('sprint.noneText')">
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/backlog', query: $route.query }">{{ t('nav.backlog') }}</RouterLink>
    </EmptyState>
    <template v-else>
      <SprintHeader v-if="!backlog && active" :sprint="active" :actions="mayManage ? ['complete'] : []" :report="reportOf(active.id)" @act="act($event, active)" />
      <div v-if="backlog && hasSprints && (withoutFinished || mayManage)" class="mb-4 flex flex-wrap items-center gap-3">
        <p v-if="withoutFinished" class="max-w-prose">{{ t('backlog.leftOut') }}</p>
        <AppButton v-if="mayManage" @click="showFinished(withoutFinished)">{{ t(withoutFinished ? 'backlog.showFinished' : 'backlog.leaveOut') }}</AppButton>
      </div>
      <p role="alert" class="font-bold text-accent">{{ failure }}</p>
      <BoardCards ref="view" :key="version" :issues="issues" :columns="columns" :board-id="boardId" :backlog="backlog" :counts="large || selected.length ? counts : undefined" :filtered="!!selected.length" :outside="outside" :sprints="hasSprints" :notice="notice"
        :has-more="Object.fromEntries(columns.map((c) => [c.id, !!next[c.id]]))"
        :schedule="can('SCHEDULE_ISSUES')" :transition-all="can('TRANSITION_ISSUES')" :transition-ids="transitionIds"
        :fits="!backlog && (filter || selected.length) ? fits : undefined" :estimate="estimate" :sums="sums" :may-estimate="backlog && !!estimate && can('EDIT_ISSUES')" @refresh="refreshMoves" @changed="changed" @open="openTicket">
        <template #header="{ column, count, estimate: sum }">
          <template v-for="s in sprints" :key="s.id">
            <SprintHeader v-if="s.id === column.place" :sprint="s" :count="count" :estimate="sum" :actions="mayManage ? [s.state === 'active' ? 'complete' : 'start', 'edit', 'delete'] : []" :steps="steps(s)" :report="s.state === 'active' ? reportOf(s.id) : undefined" @act="act($event, s)" @move="move(s, $event)" />
          </template>
        </template>
        <template #after="{ column }">
          <div v-if="next[column.id]" class="mt-4">
            <EmptyState v-if="moreFailed[column.id]" :title="t('error.title')" :text="t('error.text')">
              <AppButton @click="more(column)">{{ t('error.retry') }}</AppButton>
            </EmptyState>
            <AppButton v-else :aria-label="column.name ? `${t('activity.more')} · ${backlog ? column.name : name('status', column.name)}` : undefined" @click="more(column)">{{ t('activity.more') }}</AppButton>
            <LoadingSpinner v-if="loadingMore[column.id]" />
          </div>
        </template>
      </BoardCards>
    </template>
  </template>
  <SprintDialog v-model:open="acting" :action="action" :sprint="chosen" :sprints="sprints" :project="wanted" :board-id="boardId" :first="!hasSprints" :without-finished="withoutFinished" @done="acted" />
  <TicketDialog :ticket="ticket" @close="ticketClosed" />
</template>
