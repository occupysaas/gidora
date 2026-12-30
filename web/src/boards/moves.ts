import { computed, shallowRef, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useUnsaved } from '../app/unsaved'
import { levels } from '../issues/levels'
import { useNames } from '../issues/names'
import { readIssue, transition, type Fields } from '../issues/useIssue'

/** `place` is the ID of the sprint that has the card, or 0 for the backlog. */
export type Card = Schemas['SoftwareIssueBean'] & { place?: number }
export type Status = Schemas['StatusDetails']
/** With a place, the column is a sprint or the backlog and takes any status. */
export type Column = { id: string; name: string; statuses: Status[]; place?: number; min?: number; max?: number }
/** The backlog's only list. It has issues of every To Do status. */
export const everything: Column = { id: '', name: '', statuses: [] }
/** Without a status, the card keeps the one it has, or takes the column's first. */
export type Move = { card: Card; column: Column; index: number; status?: Status; transfer?: boolean; keepRank?: boolean }

export const isSubtask = (card: Card) => card.fields?.issuetype?.hierarchyLevel === levels.subtask
/** A sub-task keeps next to its parent, so both have the same family. */
const family = (card: Card) => (isSubtask(card) && card.fields?.parent?.id) || card.id

export const holds = (column: Column, card: Card) => column.place !== undefined ? column.place === card.place
  : column.statuses.some((s) => s.id === card.fields?.status?.id)

export function inColumn(cards: Card[], column: Column) {
  return column.id ? cards.filter((card) => holds(column, card)) : cards
}

/** The status that a move leads to, if that is another one. */
function change(card: Card, { column, status }: Move) {
  if (column.place !== undefined) return
  const to = status ?? (holds(column, card) ? undefined : column.statuses[0])
  return to?.id === card.fields?.status?.id ? undefined : to
}

// Keep the project order too. A transition alone leaves the rank unchanged.
export function place(cards: Card[], move: Move) {
  const { column, index } = move
  if (move.transfer) return { saved: cards, ordered: cards.filter((c) => c.id !== move.card.id) }
  const from = cards.findIndex((card) => card.id === move.card.id)
  const card = cards[from]!
  const to = change(card, move)
  const saved = cards.slice()
  if (column.place !== undefined) saved[from] = { ...card, place: column.place }
  if (to) saved[from] = { ...card, fields: { ...card.fields, status: to } }
  if (move.keepRank || inColumn(cards, column).indexOf(card) === index) return { to, saved, ordered: saved }
  // Like on the server, sub-tasks move along, and nothing gets between them and their parent.
  const moving = [saved[from]!, ...saved.filter((c) => c.id !== card.id && family(c) === card.id)]
  const ordered = saved.filter((c) => !moving.includes(c))
  const others = inColumn(saved.filter((c) => c.id !== card.id), column)
  const stands = (c: Card) => !moving.includes(c)
  const before = others.slice(index).find(stands)
  const anchor = before ?? others.findLast(stands)
  if (!anchor) return { to, saved, ordered: saved }
  const near = (c: Card) => family(c) === family(anchor)
  const at = before ? ordered.findIndex(near) : ordered.findLastIndex(near) + 1
  ordered.splice(at, 0, ...moving)
  const rank = before ? { rankBeforeIssue: anchor.id } : { rankAfterIssue: anchor.id }
  return { to, saved, ordered, rank }
}

/** The moves that the project's workflow offers this issue now. */
export async function offered(issueIdOrKey: string) {
  const { data, response } = await api.GET('/rest/api/3/issue/{issueIdOrKey}/transitions', { params: { path: { issueIdOrKey } } })
  return { code: response.status, moves: data?.transitions ?? [] }
}

export function useMoves(
  initial: Card[], boardId: number, backlog: boolean, sprints: boolean, focus: (move: Move) => void,
  ask: (key: string, fields: Fields, move: string) => Promise<boolean>, refresh: () => void, changed: () => void,
  /** Whether the filter of the board still finds the card. Left out without a filter. */
  fits?: (card: Card) => Promise<boolean>,
) {
  const { t } = useI18n()
  const name = useNames()
  const saved = shallowRef(initial)
  const queue = shallowRef<Move[]>([])
  const paused = ref(false)
  const cards = computed(() => paused.value ? saved.value : queue.value.reduce((all, move) => place(all, move).ordered, saved.value))
  const message = ref('')
  const error = ref('')
  useUnsaved(() => queue.value.length > 0)

  let seen = new Set(initial.map((c) => c.id))
  /** Counts what happens here, so that a list read before it isn't shown after it. */
  let steps = 0
  function append(page: Card[]) {
    steps++
    const added = page.filter((c) => !seen.has(c.id))
    for (const card of added) seen.add(card.id)
    saved.value = saved.value.concat(added)
    return added
  }

  /** Shows what the server has now. Only while no move is waiting. */
  function replace(all: Card[]) {
    seen = new Set(all.map((c) => c.id))
    saved.value = all
  }

  /** Takes a card away that the board no longer shows. */
  function leave(id: string, why: string) {
    saved.value = saved.value.filter((c) => c.id !== id)
    if (why) message.value = why
  }

  let sending = Promise.resolve()
  function submit(move: Move) {
    if (!cards.value.some((c) => c.id === move.card.id)) return
    error.value = message.value = ''
    steps++
    queue.value = [...queue.value, move]
    focus(move)
    if (queue.value.length === 1) sending = send()
  }

  const reason = (code: number) => code === 404 ? t('issue.notFoundText') : code === 403 || code === 401 ? t('board.denied')
    : code === 400 || code === 409 ? t('board.stale') : t('error.text')
  const refuse = (card: Card, text: string) => { error.value = t('board.failed', { key: card.key, reason: text }) }

  /** The statuses that the workflow offers among the given destinations. */
  async function choices(card: Card, statuses: Status[], reorder = false): Promise<Status[]> {
    error.value = message.value = ''
    // Let people queue another placement while the first saves.
    if (!reorder) await sending
    try {
      const { code, moves } = await offered(card.id!)
      if (code !== 200) refuse(card, reason(code))
      else {
        const found = statuses.filter((s) => (reorder && s.id === card.fields?.status?.id) || moves.some((m) => m.to?.id === s.id))
        if (!found.length || !moves.length) refresh()
        if (!found.length) refuse(card, t('board.notOffered'))
        return found
      }
    } catch {
      refuse(card, t('error.text'))
    }
    refresh()
    return []
  }

  async function send() {
    let backlogChanged = false
    while (queue.value.length) {
      const move = queue.value[0]!
      const count = saved.value.length
      const { to, saved: transitioned, ordered, rank } = place(saved.value, move)
      const id = move.card.id!
      const key = move.card.key
      const destination = move.column.place
      const relocates = destination !== undefined && destination !== saved.value.find((c) => c.id === id)?.place
      let failed = false
      let partial = false
      let code = 0
      let notOffered = false
      let leaves = false
      try {
        if (relocates) {
          // One request, so that the issue can't get there without its position.
          const body = { issues: [id], ...rank }
          const { response } = destination
            ? await api.POST('/rest/agile/1.0/sprint/{sprintId}/issue', { params: { path: { sprintId: destination } }, body })
            : await api.POST('/rest/agile/1.0/backlog/{boardId}/issue', { params: { path: { boardId } }, body })
          code = response.status
          if (code !== 204) throw new Error()
        } else if (move.transfer) {
          const endpoint = backlog ? '/rest/agile/1.0/board/{boardId}/issue' : '/rest/agile/1.0/backlog/{boardId}/issue'
          const { response } = await api.POST(endpoint, { params: { path: { boardId } }, body: { issues: [id] } })
          code = response.status
          if (code !== 204) throw new Error()
        } else if (to) {
          // A move has its own ID, which isn't that of the status it leads to.
          const offer = await offered(id)
          code = offer.code
          if (code !== 200) throw new Error()
          const way = offer.moves.find((m) => m.to?.id === to.id)
          notOffered = !way?.id
          if (!way?.id) throw new Error()
          code = 0
          const params = { path: { issueIdOrKey: id } }
          if (way.hasScreen) {
            paused.value = true
            focus(move)
            const { data, response } = await api.GET('/rest/api/3/issue/{issueIdOrKey}', { params, parseAs: 'text' })
            code = response.status
            const issue = data && readIssue(data)
            if (!issue || !issue.fields) throw new Error()
            const changed = await ask(issue.key!, issue.fields, way.id)
            refresh()
            if (!changed) {
              message.value = t('board.cancelled', { key })
              queue.value = queue.value.slice(1)
              paused.value = false
              focus(move)
              continue
            }
            paused.value = false
            focus(move)
          } else {
            code = await transition(id, way.id)
            if (code !== 204) throw new Error()
          }
          // Its dialog or its actions may have changed the assignee, priority or estimate.
          const card = transitioned.find(c => c.id === id)!
          const fresh = await api.GET('/rest/api/3/issue/{issueIdOrKey}', { params }).catch(() => undefined)
          if (fresh?.response.status === 404) {
            // That can end our access, as a new assignee does.
            saved.value = saved.value.filter(c => c.id !== id)
            queue.value = queue.value.slice(1).filter(m => m.card.id !== id)
            message.value = t('security.lost')
            changed()
            focus(move)
            continue
          }
          if (fresh?.data?.fields) card.fields = fresh.data.fields
          else error.value = t('board.refreshFailed', { key })
          partial = true
          leaves = !!fits && !await fits(card).catch(() => {
            error.value = t('board.refreshFailed', { key })
            return true
          })
          code = 0
        }
        if (rank && !relocates) {
          const { response } = await api.PUT('/rest/agile/1.0/issue/rank', { body: { issues: [id], ...rank } })
          code = response.status
          if (code !== 204) throw new Error()
        }
        // Show more may have appended rows while this request was in flight.
        saved.value = ordered.concat(saved.value.slice(count))
        const position = inColumn(ordered, move.column).findIndex((c) => c.id === id) + 1
        if (move.transfer) message.value = t(backlog ? 'backlog.sentToBoard' : 'backlog.sentToBacklog', { key })
        else if (sprints && backlog) message.value = t('sprint.moved', { key, place: move.column.name, position })
        else if (backlog) message.value = t('backlog.reordered', { key, position })
        else message.value = t('board.moved', { key, status: name('status', to?.name ?? move.column.name), position })
        if (leaves) leave(id, t('board.left', { key, status: name('status', to!.name) }))
        if (backlog && (relocates || move.transfer)) backlogChanged = true
        else if (to || move.transfer) changed()
      } catch {
        paused.value = false
        failed = true
        if (partial) saved.value = transitioned.concat(saved.value.slice(count))
        const why = notOffered ? t('board.notOffered') : code === 400 && move.transfer && !backlog && !sprints ? t('backlog.onlyToDo')
          : code === 404 && destination ? t('board.stale') : reason(code)
        if (partial) error.value = t('board.partial', { key, reason: why })
        else refuse(move.card, why)
        if (leaves) leave(id, '')
        refresh()
      }
      queue.value = queue.value.slice(1).filter((m) => !leaves || m.card.id !== id)
      if (leaves || failed && !queue.value.length) focus(move)
    }
    // Refresh once the queue is empty. A quick filter can replace the lists.
    if (backlogChanged) changed()
  }
  const moving = () => queue.value.length > 0
  return { cards, append, replace, submit, choices, moving, steps: () => steps, message, error }
}
