import type { components } from '../src/api/schema'
import { seconds, duration } from '../src/issues/duration.ts'
import { seesComment, seesIssue, type Doc, type MockIssue, type MockWork, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context, Handlers } from './handlers.ts'
import { forgetWork, notify } from './notifications.ts'
import { can } from './permissions.ts'
import { checkPictures } from './pictures.ts'
import { readers } from './views.ts'

type Operations = 'getSharedTimeTrackingConfiguration' | 'setSharedTimeTrackingConfiguration'
  | 'addWorklog' | 'getIssueWorklog' | 'getWorklog' | 'updateWorklog' | 'deleteWorklog'
  | 'getIdsOfWorklogsModifiedSince' | 'getIdsOfWorklogsDeletedSince' | 'getWorklogsForIds' | 'getWorklogsByIssueIdAndWorklogId'
type Call = Context<Operations>
type Work = components['schemas']['Worklog']
const options = { workingHoursPerDay: 8, workingDaysPerWeek: 5, defaultUnit: 'minute', timeFormat: 'pretty' } as const

export function visibleWork(state: State, issue: MockIssue, deleted = false) {
  return (issue.work ?? []).filter(w => !!w.deleted === deleted && seesComment(state, issue, w))
}

export function tracking(state: State, i: MockIssue) {
  const timespent = visibleWork(state, i).reduce((sum, w) => sum + w.seconds, 0) || undefined
  return {
    timespent, timeoriginalestimate: i.original, timeestimate: i.remaining,
    timetracking: {
      timeSpent: duration(timespent) || undefined, timeSpentSeconds: timespent,
      originalEstimate: duration(i.original) || undefined, originalEstimateSeconds: i.original,
      remainingEstimate: duration(i.remaining) || undefined, remainingEstimateSeconds: i.remaining,
    },
  }
}

export function setEstimates(state: State, issue: MockIssue, input: unknown) {
  if (!can(state, 'EDIT_ISSUES', issue.projectId, state.me, issue)) throw new ApiError(403)
  if (input === null) {
    issue.original = issue.remaining = undefined
    return
  }
  const bad = new ApiError(400, '', { timetracking: 'Enter an estimate.' })
  if (!input || typeof input !== 'object' || !Object.keys(input).length) throw bad
  for (const [key, value] of Object.entries(input)) {
    const n = typeof value === 'string' ? seconds(value) : undefined
    if (value !== null && n == null) throw bad
    if (key === 'originalEstimate') issue.original = n
    else if (key === 'remainingEstimate') issue.remaining = n
    else throw bad
  }
  if (!('remainingEstimate' in input)) issue.remaining ??= issue.original
}

function present({ view, state }: Call, i: MockIssue, w: MockWork): Work {
  const person = (id: string) => view.userDetails(state.users.find(u => u.accountId === id)!)
  return {
    self: `${view.api}/issue/${i.id}/worklog/${w.id}`, id: w.id, issueId: i.id, author: person(w.author), updateAuthor: person(w.editor),
    started: w.started, created: w.created, updated: w.updated, comment: w.body, timeSpent: duration(w.seconds),
    timeSpentSeconds: w.seconds, visibility: w.limit && readers(state, w.limit),
  }
}

function all(state: State, deleted = false) {
  return state.issues.filter(i => seesIssue(state, i)).flatMap(i => visibleWork(state, i, deleted).map(w => ({ i, w })))
}

function changed({ state, query, view }: Call, deleted: boolean) {
  const since = Number(query.get('since'))
  if (!query.has('since') || !Number.isSafeInteger(since) || since < 0) throw new ApiError(400)
  const values = all(state, deleted).map(({ w }) => ({ updatedTime: Date.parse(w.updated), worklogId: Number(w.id) }))
    .filter(v => v.updatedTime >= since).sort((a, b) => a.updatedTime - b.updatedTime)
  let end = Math.min(1000, values.length)
  while (end < values.length && values[end]!.updatedTime === values[end - 1]!.updatedTime) end++
  const until = values[end - 1]?.updatedTime ?? since
  const url = view.api + '/worklog/' + (deleted ? 'deleted' : 'updated')
  return { values: values.slice(0, end), lastPage: end === values.length, since, until, self: url + '?since=' + since,
    ...(end < values.length && { nextPage: url + '?since=' + (until + 1) }) }
}

export function workHandlers(issueOf: (c: Call) => MockIssue,
  limitOf: (state: State, issue: MockIssue, visibility: unknown, before?: MockWork) => MockWork['limit'] | null,
  commentBody: (input: { body?: unknown }) => Doc): Pick<Handlers, Operations> {
  function find(c: Call, i: MockIssue) {
    const item = visibleWork(c.state, i).find(w => w.id === c.params.id)
    if (!item) throw notFound('The worklog')
    return item
  }

  function change(c: Call, deleting = false) {
    const i = issueOf(c)
    const { state, query } = c
    const old = c.params.id ? find(c, i) : undefined
    const action = deleting ? 'DELETE' : 'EDIT'
    const may = (key: Parameters<typeof can>[1]) => can(state, key, i.projectId, state.me, i)
    if (old ? !may(`${action}_ALL_WORKLOGS`) && (old.author !== state.me || !may(`${action}_OWN_WORKLOGS`)) : !may('WORK_ON_ISSUES')) throw new ApiError(403)
    const input = (c.body ?? {}) as Work
    if (!deleting && (!Object.keys(input).length || Object.keys(input).some(k => !['timeSpent', 'timeSpentSeconds', 'started', 'comment', 'visibility'].includes(k)))) throw new ApiError(400)
    const n = deleting ? 0 : 'timeSpent' in input ? typeof input.timeSpent === 'string' && seconds(input.timeSpent) : input.timeSpentSeconds ?? old?.seconds
    if (typeof n !== 'number' || !Number.isInteger(n) || n > 2147483647 || (!deleting && n <= 0) || ('timeSpent' in input && 'timeSpentSeconds' in input)) throw new ApiError(400)
    const now = new Date().toISOString()
    const started = 'started' in input ? input.started : old?.started ?? now
    if (typeof started !== 'string' || !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:?\d\d)$/.test(started) || !Number.isFinite(Date.parse(started))) throw new ApiError(400)
    const limit = limitOf(state, i, input.visibility, old)
    const body = deleting || input.comment === null ? undefined : input.comment === undefined ? old?.body : commentBody({ body: input.comment })
    if (body && JSON.stringify(body).includes('\\u0000')) throw new ApiError(400)
    if (body) checkPictures(i, 'comment', body, old?.body)
    const mode = query.get('adjustEstimate') ?? 'auto'
    let delta = n - (old?.seconds ?? 0)
    const left = i.remaining
    if (mode === 'new' || mode === 'manual') {
      const amount = seconds(query.get(mode === 'new' ? 'newEstimate' : deleting ? 'increaseBy' : 'reduceBy') ?? '')
      if (amount == null || (mode === 'manual' && old && !deleting)) throw new ApiError(400)
      if (mode === 'new') i.remaining = amount
      delta = deleting ? -amount : amount
    } else if (mode !== 'auto' && mode !== 'leave') throw new ApiError(400)
    if (left != null && (mode === 'manual' || mode === 'auto')) {
      if (left - delta > 2147483647) throw new ApiError(400)
      i.remaining = Math.max(0, left - delta)
    }
    const w = { id: old?.id ?? String(state.nextId++), author: old?.author ?? state.me, editor: state.me, created: old?.created ?? now,
      updated: now, started, seconds: n, body, deleted: deleting, limit: limit === undefined ? old?.limit : limit ?? undefined }
    i.work = [...(i.work ?? []).filter(x => x !== old), w]
    if (old) forgetWork(state, i, w.id)
    else notify(state, i, { workId: w.id })
    if (!old?.limit && !w.limit) {
      i.updated = now
      const items = [
        { field: 'timeSpent', from: duration(old?.seconds ?? 0), to: duration(n) },
        { field: 'remainingEstimate', from: duration(left), to: duration(i.remaining) },
      ].filter(x => x.from !== x.to)
      if (items.length) i.changes.push({ id: String(state.nextId++), author: state.me, created: now, items })
    }
    return present(c, i, w)
  }

  return {
    getSharedTimeTrackingConfiguration: () => options,
    setSharedTimeTrackingConfiguration: ({ state, body }) => {
      if (!state.admins.has(state.me)) throw new ApiError(403)
      if (Object.entries(options).some(([k, v]) => body?.[k as keyof typeof options] !== v)) throw new ApiError(400)
      return options
    },
    addWorklog: c => change(c),
    updateWorklog: c => change(c),
    deleteWorklog: c => { change(c, true); return undefined },
    getWorklog: c => { const i = issueOf(c); return present(c, i, find(c, i)) },
    getIssueWorklog: c => {
      const i = issueOf(c)
      const q = c.query
      const startAt = Number(q.get('startAt') ?? 0)
      const maxResults = Math.min(100, Number(q.get('maxResults') ?? 100))
      if (![startAt, maxResults].every(n => Number.isSafeInteger(n) && n >= 0)) throw new ApiError(400)
      const list = visibleWork(c.state, i).filter(w => Date.parse(w.started) >= Number(q.get('startedAfter') ?? -Infinity) && Date.parse(w.started) < Number(q.get('startedBefore') ?? Infinity))
        .sort((a, b) => Date.parse(a.started) - Date.parse(b.started) || Number(a.id) - Number(b.id))
      return { startAt, maxResults, total: list.length, worklogs: list.slice(startAt, startAt + maxResults).map(w => present(c, i, w)) }
    },
    getIdsOfWorklogsModifiedSince: c => changed(c, false),
    getIdsOfWorklogsDeletedSince: c => changed(c, true),
    getWorklogsForIds: c => {
      const ids = c.body?.ids
      if (!Array.isArray(ids) || !ids.length || ids.length > 1000) throw new ApiError(400)
      return all(c.state).filter(({ w }) => ids.includes(Number(w.id))).map(({ i, w }) => present(c, i, w))
    },
    getWorklogsByIssueIdAndWorklogId: ({ body, state }) => {
      const pairs = body?.requests
      if (!Array.isArray(pairs) || !pairs.length || pairs.length > 1000) throw new ApiError(400)
      return { worklogs: all(state).map(({ i, w }) => ({ issueId: Number(i.id), worklogId: Number(w.id) }))
        .filter(k => pairs.some(p => p.issueId === k.issueId && p.worklogId === k.worklogId)) }
    },
  }
}
