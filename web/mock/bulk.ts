import type { components } from '../src/api/schema'
import type { MockNotification, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { findIssue, handlers, type Context, type Handlers } from './handlers.ts'
import type { OperationId } from './contract.ts'

type S = components['schemas']
type Request = Pick<Context<OperationId>, 'state' | 'params' | 'query' | 'view'>
const supported = (key: string) => key.startsWith('customfield_') || ['labels', 'components', 'versions', 'fixVersions', 'summary', 'description', 'issuetype', 'priority', 'duedate', 'assignee', 'reporter'].includes(key)
const invalid = new ApiError(400, 'Choose issues and an action.')
function names(list: string[], limit = 1000) {
  if (!Array.isArray(list) || !list.length || list.length > limit || list.some(id => typeof id !== 'string' || !id.trim() || id.includes('\0'))) throw invalid
  return list
}

function edit(f: S['JiraIssueFields']): S['IssueUpdateDetails'] {
  const fields: Record<string, unknown> = {}
  const update: Record<string, S['FieldUpdateOperation'][]> = {}
  if (f.priority) fields.priority = { id: f.priority.priorityId }
  if (f.issueType) fields.issuetype = { id: f.issueType.issueTypeId }
  for (const v of f.singleLineTextFields ?? []) fields[v.fieldId] = v.text
  for (const v of f.richTextFields ?? []) fields[v.fieldId] = v.richText.adfValue ?? null
  for (const v of f.datePickerFields ?? []) fields[v.fieldId] = v.date?.formattedDate ?? null
  for (const v of f.dateTimePickerFields ?? []) fields[v.fieldId] = v.dateTime.formattedDateTime
  for (const v of f.clearableNumberFields ?? []) fields[v.fieldId] = v.value ?? null
  for (const v of f.singleSelectClearableUserPickerFields ?? []) fields[v.fieldId] = v.user ?? null
  for (const v of f.multipleSelectClearableUserPickerFields ?? []) fields[v.fieldId] = v.users ?? []
  for (const v of f.singleSelectFields ?? []) fields[v.fieldId] = v.option.optionId ? { id: String(v.option.optionId) } : null
  for (const v of f.multipleSelectFields ?? []) fields[v.fieldId] = v.options.map(o => ({ id: String(o.optionId) }))
  function list(id: string, mode: string, values: unknown[]) {
    if (mode === 'REPLACE' || mode === 'REMOVE_ALL') fields[id] = mode === 'REMOVE_ALL' ? [] : values
    else if (mode === 'ADD' || mode === 'REMOVE') update[id] = values.map(v => ({ [mode.toLowerCase()]: v }))
    else throw invalid
  }
  for (const v of f.labelsFields ?? []) list('labels', v.bulkEditMultiSelectFieldOption, v.labels.map(l => l.name))
  const parts = f.multiselectComponents
  if (parts) list('components', parts.bulkEditMultiSelectFieldOption, parts.components.map(c => ({ id: String(c.componentId) })))
  for (const v of f.multipleVersionPickerFields ?? []) list(v.fieldId, v.bulkEditMultiSelectFieldOption, v.versions.map(x => ({ id: x.versionId })))
  return { fields, update }
}

export function submit(c: Request, action: string, ids: string[], apply: (one: Request, index: number) => void, notify = true) {
  const { state } = c
  const job: S['BulkJob'] = { id: String(state.nextId++), action, status: 'COMPLETE', done: 0, left: 0, failed: 0, failures: [] }
  const told = new Map<string, MockNotification>()
  const processed: string[] = []
  const seen = new Set<string>()
  names(ids, 10000).map(id => findIssue(state, id)).forEach((issue, n) => {
    if (!issue) {
      job.failures.push({ key: '', reason: 'missing' })
      return
    }
    if (seen.has(issue.id)) return
    seen.add(issue.id)
    const before = issue.notifications.length
    try {
      apply({ ...c, params: { issueIdOrKey: issue.id }, query: new URLSearchParams() }, n)
      const added = issue.notifications.splice(before)
      if (notify) for (const note of added) {
        const first = told.get(note.recipient)
        if (first) first.bulkIds!.push(issue.id)
        else {
          note.bulkIds = [issue.id]
          told.set(note.recipient, note)
          issue.notifications.push(note)
        }
      }
      processed.push(issue.id)
      job.done++
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      job.failures.push({ key: issue.key, reason: e.status === 409 ? e.message === 'withParent' ? 'withParent' : 'archived' : e.status === 403 ? 'permission' : action === 'transition' ? 'transition' : e.fields?.move ?? 'invalid' })
    }
  })
  job.failed = job.failures.length
  state.bulkJobs.unshift({ owner: state.me, job, created: Date.now(), processed })
  return { taskId: job.id }
}

function mine(state: State) {
  return state.bulkJobs.filter(j => j.owner === state.me && j.created >= Date.now() - 14 * 86400000).map(j => ({
    ...j, job: { ...j.job, failures: j.job.failures.map(f => {
      const i = findIssue(state, f.key)
      return i ? { key: i.key, reason: f.reason } : { key: '', reason: 'missing' }
    }) },
  }))
}

function task({ state, params }: Request) {
  const match = mine(state).find(j => j.job.id === params.taskId)
  if (!match) throw notFound('The task')
  return match
}

function visible(c: Request) {
  return names((c.query.get('issueIdsOrKeys') ?? '').split(',')).flatMap(id => {
    const issue = findIssue(c.state, id)
    return issue ? [{ ...c, params: { issueIdOrKey: issue.id }, query: new URLSearchParams(), body: undefined as never }] : []
  })
}

export const bulkHandlers = {
  submitBulkWatch: c => submit(c, 'watch', c.body.selectedIssueIdsOrKeys, one => handlers.addWatcher({ ...one, body: c.state.me })),
  submitBulkUnwatch: c => submit(c, 'unwatch', c.body.selectedIssueIdsOrKeys, one => handlers.removeWatcher({ ...one, query: new URLSearchParams({ accountId: c.state.me }), body: undefined as never })),
  submitBulkDelete: c => submit(c, 'delete', c.body.selectedIssueIdsOrKeys, one => handlers.deleteIssue({ ...one, body: undefined as never })),
  submitBulkEdit: c => {
    if (JSON.stringify(c.body).includes('\\u0000')) throw invalid
    const body = edit(c.body.editedFieldsInput ?? {})
    const keys = Object.keys({ ...body.fields, ...body.update })
    if (!keys.length || keys.length !== c.body.selectedActions?.length || keys.some(k => !c.body.selectedActions.includes(k) || !supported(k))) throw invalid
    return submit(c, 'fields', c.body.selectedIssueIdsOrKeys, one => handlers.editIssue({ ...one, body: structuredClone(body) }), c.body.sendBulkNotification !== false)
  },
  submitBulkTransition: c => {
    if (!c.body.bulkTransitionInputs?.length || c.body.bulkTransitionInputs.some(g => !g.transitionId || g.transitionId.includes('\0'))) throw invalid
    const moves = c.body.bulkTransitionInputs.flatMap(g => names(g.selectedIssueIdsOrKeys).map(id => ({ id, transition: { id: g.transitionId } })))
    return submit(c, 'transition', moves.map(m => m.id), (one, n) => handlers.doTransition({ ...one, body: { transition: moves[n]!.transition } }), c.body.sendBulkNotification !== false)
  },
  getBulkJobs: c => mine(c.state).slice(0, 20).map(j => j.job),
  getTask: c => {
    const { job, created } = task(c)
    return { id: job.id, status: 'COMPLETE', progress: 100, submittedBy: 0, submitted: created, lastUpdate: created, elapsedRuntime: 0, self: c.view.api + '/task/' + job.id, result: job }
  },
  cancelTask: c => { task(c); return {} },
  getBulkOperationProgress: c => {
    const { job, processed } = task(c)
    return { taskId: job.id, totalIssueCount: job.done + job.failed, status: 'COMPLETE', progressPercent: 100,
      processedAccessibleIssues: processed.filter(id => findIssue(c.state, id)).map(Number),
      failedAccessibleIssues: Object.fromEntries(job.failures.filter(f => f.key).map(f => [findIssue(c.state, f.key)!.id, [f.reason]])),
      invalidOrInaccessibleIssueCount: job.failures.filter(f => !f.key).length }
  },
  getAvailableTransitions: c => ({ availableTransitions: visible(c).map(one => ({
    issues: [one.params.issueIdOrKey], transitions: handlers.getTransitions(one).transitions?.map(m => ({
      transitionId: Number(m.id), transitionName: m.name, to: { statusId: Number(m.to?.id), statusName: m.to?.name },
    })),
  })) }),
  getBulkEditableFields: c => {
    const fields = new Map<string, S['IssueBulkEditField']>()
    for (const one of visible(c)) for (const [id, f] of Object.entries(handlers.getEditIssueMeta(one).fields ?? {})) {
      if (!supported(id)) continue
      if (!(id + ' ' + f.name).toLowerCase().includes((c.query.get('searchText') ?? '').toLowerCase())) continue
      fields.set(id, { id, name: f.name, type: f.schema?.custom?.split(':').pop() ?? id, isRequired: f.required,
        multiSelectFieldOptions: ['labels', 'components', 'versions', 'fixVersions'].includes(id) ? ['ADD', 'REMOVE', 'REPLACE', 'REMOVE_ALL'] : undefined })
    }
    return { fields: [...fields.values()] }
  },
  createIssues: c => {
    const updates = c.body.issueUpdates
    if (!updates?.length || updates.length > 50) throw invalid
    const issues: S['CreatedIssue'][] = []
    const errors: S['BulkOperationErrorResult'][] = []
    updates.forEach((body, failedElementNumber) => {
      try { issues.push(handlers.createIssue({ ...c, body })) }
      catch (e) {
        if (!(e instanceof ApiError)) throw e
        errors.push({ failedElementNumber, status: e.status, elementErrors: { errors: e.fields, errorMessages: e.message ? [e.message] : [] } })
      }
    })
    return { issues, errors }
  },
  bulkFetchIssues: c => {
    const issues: S['IssueBean'][] = []
    const issueErrors: S['IssueError'][] = []
    for (const id of names(c.body.issueIdsOrKeys, 100)) {
      const i = findIssue(c.state, id)
      if (!i) issueErrors.push({ errorMessage: 'Issue not found.' })
      else if (!issues.some(x => x.id === i.id)) issues.push(c.view.issue(i, c.body.fields))
    }
    return { issues: issues.sort((a, b) => Number(a.id) - Number(b.id)), issueErrors }
  },
  getIsWatchingIssueBulk: c => ({ issuesIsWatching: Object.fromEntries(names(c.body.issueIds).flatMap(id => {
    const i = findIssue(c.state, id)
    return i ? [[i.id, !!c.view.watches(i).isWatching]] : []
  })) }),
} satisfies Partial<Handlers>
