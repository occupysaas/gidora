import { inGroup, projectGroups, securityOf, seesComment, seesIssue, type MockIssue, type MockNotification, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { throughScheme } from './recipients.ts'
import { findProject } from './permissions.ts'
import type { components } from '../src/api/schema'
import { nodes, type Doc, type Node } from '../src/richtext/doc.ts'

type Event = {
  assignee?: string | null; unassigned?: boolean; status?: boolean; finished?: boolean; reopened?: boolean; created?: boolean; updated?: boolean
  changeId?: string; commentId?: string; workId?: string; mentioned?: string[]; inComment?: string[]; edited?: boolean
}

const mentions = (doc: Doc | null | undefined) => {
  const read = (parts: Node[]): string[] => parts.flatMap((n) => [...(n.type === 'mention' && typeof n.attrs?.id === 'string' ? [n.attrs.id] : []), ...read(n.content ?? [])])
  return new Set(doc ? read(nodes(doc)) : [])
}
/** The people that a text mentions and the one before it didn't. */
export function mentioned(doc: Doc | null | undefined, before?: Doc | null) {
  const old = mentions(before)
  return [...mentions(doc)].filter((id) => !old.has(id))
}

/** How many people one mention of a group tells at most: MostTold in internal/notifications. */
const mostTold = 50
type Group = State['groups'][number]
/** The groups that a text in a project can mention: those with a role there, but not the one that everyone is in. */
export const mentionable = (state: State, project: string) => projectGroups(state, project).map((x) => x.group).filter((g) => g.groupId !== 'group-everyone')
/** The members of a group who see the text, or undefined if there are more than a mention tells. */
export function groupReaders(state: State, group: Group, sees: (id: string) => boolean) {
  const all = state.users.filter((u) => u.emailAddress).map((u) => u.accountId).filter((id) => inGroup(state, group, id) && sees(id))
  return all.length > mostTold ? undefined : all
}

const seesCommentOf = (state: State, issue: MockIssue, commentId: string | undefined, id: string) => {
  const comment = commentId && issue.comments.find((c) => c.id === commentId)
  return !comment || seesComment(state, issue, comment, id)
}
const seesWorkOf = (state: State, issue: MockIssue, workId: string | undefined, id: string) => {
  const work = workId && issue.work?.find((w) => w.id === workId)
  return !workId || (!!work && !work.deleted && seesComment(state, issue, work, id))
}
/** Lets the open pages read again. */
const tell = (state: State) => state.news.forEach((send) => send())

/** Deletes the messages about a comment for those who can't see it. */
export function forget(state: State, issue: MockIssue, commentId: string) {
  issue.notifications = issue.notifications.filter((n) => n.commentId !== commentId || seesCommentOf(state, issue, commentId, n.recipient))
  tell(state)
}

/** Does the same for an entry of work, also after its deletion. */
export function forgetWork(state: State, issue: MockIssue, workId: string) {
  issue.notifications = issue.notifications.filter((n) => n.workId !== workId || seesWorkOf(state, issue, workId, n.recipient))
  tell(state)
}

/** The people that mentions tell. A person stands for themselves, and a group that the text can mention for
 * its members who see the text. One that is too large stands for nobody, and so does any other ID. */
function peopleTold(state: State, issue: MockIssue, ids: string[] = [], commentId?: string) {
  const groups = mentionable(state, issue.projectId)
  const sees = (id: string) => seesIssue(state, issue, id) && seesCommentOf(state, issue, commentId, id)
  return ids.flatMap((id) => {
    const group = groups.find((g) => g.groupId === id)
    return group ? groupReaders(state, group, sees) ?? [] : [id]
  })
}

/** Who doesn't want to hear about this kind of event in the project. */
const muted = (state: State, issue: MockIssue, id: string, kind: MockNotification['kind']) =>
  (state.projectNotify.get(`${id} ${issue.projectId}`)?.[kind] ?? state.notify.get(id)?.[kind]) === 'none'

/** What a change means for people through the scheme of the project: the published event and the kind, the most important first. */
const news = (event: Event) => [
  !!event.status && { id: event.finished ? 4 : event.reopened ? 7 : 13, kind: 'status' as const },
  !!event.commentId && !event.edited && { id: 6, kind: 'comment' as const },
  !!event.created && { id: 1, kind: 'update' as const, what: 'created' as const },
  (!!event.assignee || !!event.unassigned) && { id: 3, kind: 'update' as const, what: 'assigned' as const },
  !!event.workId && { id: 10, kind: 'update' as const, what: 'workLogged' as const },
  !!event.commentId && !!event.edited && { id: 14, kind: 'update' as const, what: 'commentEdited' as const },
  !!event.updated && { id: 2, kind: 'update' as const, what: 'updated' as const },
].filter((n) => !!n)

export function notify(state: State, issue: MockIssue, event: Event) {
  const mentioned = peopleTold(state, issue, event.mentioned)
  const inComment = peopleTold(state, issue, event.inComment, event.commentId)
  const about = news(event)
  const told = throughScheme(state, issue, about.map((n) => n.id))
  const recipients = new Set([...told.map((t) => t.id), ...mentioned, ...inComment])
  recipients.delete(state.me)
  const created = new Date().toISOString()
  for (const recipient of recipients) {
    if (!seesIssue(state, issue, recipient)) continue
    const allowed = seesCommentOf(state, issue, event.commentId, recipient)
    const hears = (id: number) => told.some((t) => t.event === id && t.id === recipient)
    const mine = recipient === event.assignee && hears(3)
    const here = allowed && inComment.includes(recipient)
    // Each person hears about the first of these that they didn't turn off.
    const found = [
      mine && { kind: 'assignment' as const },
      here && { kind: 'mention' as const, commentId: event.commentId },
      mentioned.includes(recipient) && { kind: 'mention' as const },
      ...about.map((n) => {
        if (!hears(n.id) || (n.id === 3 && mine)) return false
        const { kind, what } = n
        if ((kind === 'comment' || what === 'commentEdited') && !allowed) return false
        if (what === 'workLogged' && !seesWorkOf(state, issue, event.workId, recipient)) return false
        return { kind, event: what, ...((kind === 'comment' || what === 'commentEdited') && { commentId: event.commentId }), ...(what === 'workLogged' && { workId: event.workId }) }
      }),
    ].find((n) => n && !muted(state, issue, recipient, n.kind))
    if (!found) continue
    const before = found.kind === 'mention' && event.edited && issue.notifications.find((n) => n.commentId === event.commentId && n.recipient === recipient && n.kind !== 'update')
    if (before) {
      if (before.kind !== 'mention') Object.assign(before, { kind: 'mention', created, read: false })
      continue
    }
    issue.notifications.push({ id: String(state.nextId++), recipient, actor: state.me, created, read: false, changeId: event.changeId, ...found })
  }
  if (recipients.size) tell(state)
}

/** Puts a message that someone wrote about the issue in the inboxes of those who can see it. */
export function send(state: State, issue: MockIssue, targets: string[], message: string) {
  const created = new Date().toISOString()
  for (const recipient of targets) {
    if (!seesIssue(state, issue, recipient) || muted(state, issue, recipient, 'message')) continue
    issue.notifications.push({ id: String(state.nextId++), recipient, actor: state.me, created, read: false, kind: 'message', message })
  }
  tell(state)
}

function visible(state: State) {
  const cutoff = Date.now() - 90 * 86400000
  return state.issues.flatMap((issue) => {
    if (!seesIssue(state, issue, state.me)) return []
    issue.notifications = issue.notifications.filter((n) => Date.parse(n.created) >= cutoff)
    return issue.notifications.filter((n) => n.recipient === state.me && seesCommentOf(state, issue, n.commentId, state.me) && seesWorkOf(state, issue, n.workId, state.me)).map((n) => ({ n, issue }))
  }).sort((a, b) => Date.parse(b.n.created) - Date.parse(a.n.created) || Number(b.n.id) - Number(a.n.id))
}

function item(state: State, issue: MockIssue, n: MockNotification) {
  const { accountId, displayName } = state.users.find((user) => user.accountId === n.actor)!
  const status = n.kind === 'status' && issue.changes.find((c) => c.id === n.changeId)?.items.find((i) => i.field === 'status')
  return {
    securityLevel: securityOf(state, issue.projectId)?.levels.find(l => l.id === issue.level)?.name,
    id: n.id, issueKey: issue.key, summary: issue.summary, kind: n.kind, created: n.created, read: n.read,
    bulkIds: n.bulkIds?.filter(id => state.issues.some(i => i.id === id && seesIssue(state, i))),
    actor: { accountId, displayName }, commentId: n.commentId,
    ...(n.kind === 'rule' && { ruleName: n.ruleName, projectKey: n.projectKey, message: n.message }),
    ...(n.kind === 'message' && { message: n.message }), ...(n.kind === 'update' && { event: n.event ?? 'updated' }),
    ...(status && { fromStatus: status.from, toStatus: status.to }),
  }
}

const invalid = () => new ApiError(400, 'Invalid notification request.')
const positive = (s: unknown): s is string => typeof s === 'string' && /^[1-9]\d{0,18}$/.test(s) && BigInt(s) <= 9223372036854775807n
const micros = (n: MockNotification) => Date.parse(n.created) * 1000

const events = ['assignment', 'mention', 'status', 'comment', 'update', 'message', 'rule']
type Choice = 'all' | 'app' | 'none'
type Schedule = components['schemas']['EmailSchedule']
const days = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']

function checkSchedule({ timeZone, daily, quiet }: Schedule) {
  const fields: Record<string, string> = {}
  const time = /^([01]\d|2[0-3]):[03]0$/
  try {
    new Intl.DateTimeFormat('en', { timeZone })
    if (!timeZone) throw new RangeError()
  } catch {
    fields.timeZone = 'Send a time zone, such as Europe/Berlin.'
  }
  if (daily !== undefined && !time.test(daily)) fields.daily = 'Send a full or half hour, such as 08:30.'
  if (quiet && (!time.test(quiet.from) || !time.test(quiet.to) || quiet.from === quiet.to || !quiet.days?.length
    || new Set(quiet.days).size !== quiet.days.length || quiet.days.some((d) => !days.includes(d)))) fields.quiet = 'Send two different times and at least one day.'
  if (Object.keys(fields).length) throw new ApiError(400, '', fields)
}

// Any P-256 key will do, since nothing is ever sent.
const serverKey = 'BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4'

function admin(state: State) {
  if (!state.admins.has(state.me)) throw new ApiError(403, 'Only server administrators can manage alerts for this server.')
}

export const notificationHandlers = {
  getNews({ state }: { state: State }) {
    const text = new TextEncoder()
    let end = () => {}
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        const send = (event: string) => controller.enqueue(text.encode(`event: ${event}\ndata: 1\n\n`))
        const me = state.me
        const news = () => {
          if (state.signedIn && state.me === me) return send('news')
          end()
          controller.close()
        }
        const beat = setInterval(() => send('beat'), 25_000)
        end = () => {
          clearInterval(beat)
          state.news.delete(news)
        }
        state.news.add(news)
        send('news')
      },
      cancel: () => end(),
    })
    return new Response(body, { headers: { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store, no-transform' } })
  },
  getDevices: ({ state }: { state: State }) => ({
    ...(state.push && { key: serverKey }),
    devices: state.devices.filter((d) => d.accountId === state.me).map(({ id, name, created, current }) => ({ id, name, created, current })),
  }),
  setDevice({ state, body }: { state: State; body: components['schemas']['NewDevice'] }) {
    if (!body.name?.trim() || !body.endpoint?.startsWith('https://')) throw new ApiError(400, '', { endpoint: 'Send the subscription that the browser returned.' })
    const others = state.devices.filter((d) => !d.current)
    if (!state.push || others.filter((d) => d.accountId === state.me).length >= 10) throw new ApiError(409, 'Alerts are off, or there are 10 devices.')
    state.devices = [{ id: String(state.nextId++), accountId: state.me, name: body.name.trim(), created: new Date().toISOString(), current: true }, ...others]
    return undefined
  },
  removeDevice({ state, params }: { state: State; params: Record<string, string> }) {
    const found = state.devices.find((d) => d.id === params.id && d.accountId === state.me)
    if (!found) throw notFound('The device')
    state.devices = state.devices.filter((d) => d !== found)
    return undefined
  },
  getDeviceSettings({ state }: { state: State }) {
    admin(state)
    return { enabled: state.push }
  },
  setDeviceSettings({ state, body }: { state: State; body: components['schemas']['DeviceSettings'] }) {
    admin(state)
    if (typeof body.enabled !== 'boolean') throw new ApiError(400, '', { enabled: 'Send true or false.' })
    state.push = body.enabled
    return undefined
  },
  getNotificationSettings: ({ state }: { state: State }) => ({ assignment: 'all' as const, mention: 'all' as const, status: 'all' as const, comment: 'all' as const, update: 'all' as const, message: 'all' as const, rule: 'all' as const, ...state.notify.get(state.me) }),
  setNotificationSettings({ state, body }: { state: State; body: Record<string, 'all' | 'app' | 'none'> }) {
    if (Object.entries(body).some(([kind, choice]) => !events.includes(kind) || !['all', 'app', 'none'].includes(choice))) throw new ApiError(400, 'Send all, app or none for each event.')
    state.notify.set(state.me, { ...state.notify.get(state.me), ...body })
    return undefined
  },
  getProjectNotificationSettings: ({ state }: { state: State }) => state.projects.flatMap((p) => {
    const choices = state.projectNotify.get(`${state.me} ${p.id}`)
    try {
      findProject(state, p.id)
    } catch {
      return []
    }
    if (!choices || !Object.keys(choices).length) return []
    return [{ id: p.id, key: p.key, name: p.name, choices: { assignment: 'general' as const, mention: 'general' as const, status: 'general' as const, comment: 'general' as const, rule: 'general' as const, ...choices } }]
  }).sort((a, b) => a.name.localeCompare(b.name)),
  setProjectNotificationSettings({ state, params, body }: { state: State; params: Record<string, string>; body: Record<string, Choice | 'general'> }) {
    const key = `${state.me} ${findProject(state, params.projectIdOrKey).id}`
    if (Object.entries(body).some(([kind, choice]) => !events.includes(kind) || !['general', 'all', 'app', 'none'].includes(choice))) throw new ApiError(400, 'Send general, all, app or none for each event.')
    const all = Object.entries({ ...state.projectNotify.get(key), ...body })
    state.projectNotify.set(key, Object.fromEntries(all.filter((entry): entry is [string, Choice] => entry[1] !== 'general')))
    return undefined
  },
  getEmailSchedule: ({ state }: { state: State }): Schedule => state.schedules.get(state.me) ?? { timeZone: 'UTC' },
  setEmailSchedule({ state, body }: { state: State; body: Schedule }) {
    checkSchedule(body)
    state.schedules.set(state.me, body)
    return undefined
  },
  getNotifications({ state, query }: { state: State; query: URLSearchParams }) {
    for (const key of query.keys()) {
      if (!['unread', 'maxResults', 'cursor'].includes(key) || query.getAll(key).length !== 1) throw invalid()
    }
    const unread = query.get('unread') ?? 'false'
    const max = query.get('maxResults') ?? '50'
    if (!['true', 'false'].includes(unread) || !positive(max)) throw invalid()
    const size = Math.min(100, Number(max))
    let rows = visible(state).filter(({ n }) => unread === 'false' || !n.read)
    if (query.has('cursor')) {
      const parts = query.get('cursor')!.split('.')
      const [time, id] = parts
      if (parts.length !== 2 || !positive(time) || !positive(id) || BigInt(time) > 253402300799999999n) throw invalid()
      rows = rows.filter(({ n }) => micros(n) < Number(time) || (micros(n) === Number(time) && Number(n.id) < Number(id)))
    }
    const values = rows.slice(0, size).map(({ issue, n }) => item(state, issue, n))
    const last = rows[size - 1]?.n
    return { values, ...(last && rows.length > size && { nextCursor: `${micros(last)}.${last.id}` }) }
  },
  getNotificationCount({ state }: { state: State }) {
    return { count: Math.min(100, visible(state).filter(({ n }) => !n.read).length) }
  },
  setNotificationRead({ state, params, body }: { state: State; params: Record<string, string>; body: unknown }) {
    if (!body || typeof body !== 'object' || !('read' in body) || typeof body.read !== 'boolean') throw invalid()
    const found = visible(state).find(({ n }) => n.id === params.id)
    if (!found) throw notFound('The notification')
    found.n.read = body.read
    tell(state)
    return undefined
  },
  readNotifications({ state, body }: { state: State; body: unknown }) {
    if (!body || typeof body !== 'object' || !('through' in body) || !positive(body.through)) throw invalid()
    const rows = visible(state)
    const index = rows.findIndex(({ n }) => n.id === body.through)
    if (index < 0) throw notFound('The notification')
    for (const { n } of rows.slice(index)) n.read = true
    tell(state)
    return undefined
  },
}
