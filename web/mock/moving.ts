import type { components } from '../src/api/schema'
import { isBlank } from '../src/richtext/doc.ts'
import { categoryOf, defaultPriorityOf, prioritiesOf, seesComment, seesIssue, typesOf, type Doc, type Flow, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context, Handlers } from './handlers.ts'
import { familyOf, levelOf } from './parents.ts'
import { can, findProject, requireAccess } from './permissions.ts'

type Target = components['schemas']['targetToSourcesMapping']
type Tools = {
  find: (state: State, idOrKey: string) => MockIssue | undefined
  record: (state: State, issue: MockIssue, before: MockIssue) => void
  toTheEnd: (state: State, issues: MockIssue[]) => void
  submit: (c: Context<'submitBulkMove'>, ids: string[], apply: (c: Pick<Context<'getIssue'>, 'state' | 'params'>, index: number) => void) => { taskId: string }
  flowOf: (state: State, project: string, type?: string) => Flow
  required: (state: State, project: string, type: string) => string[]
  setFields: (state: State, issue: MockIssue, input: Record<string, unknown>) => void
}
const invalid = () => new ApiError(400, 'Choose issues and supply the values for the selected action.')
/** Its message is the reason in the list of failures. */
const cannot = (reason: string) => new ApiError(400, reason, { move: reason })

export const lastNumber = (state: State, project: string) => Math.max(0, ...state.issues.flatMap(i => [
  ...(i.projectId === project ? [Number(i.key.split('-')[1])] : []),
  ...(i.former ?? []).filter(f => f.project === project).map(f => f.number),
]))

export function moveHandlers({ find, record, toTheEnd, submit, flowOf, required, setFields }: Tools) {
  /** A list of strings, as an edit takes the field. */
  function value(state: State, id: string, v: components['schemas']['MovedFieldValue']) {
    if (v.type === 'adf') return v.value
    const list = v.value as string[]
    if (!Array.isArray(list) || list.some(x => typeof x !== 'string')) throw invalid()
    const kind = state.fields.find(f => f.id === id)?.kind ?? ''
    if (id === 'labels') return list
    if (['components', 'versions', 'fixVersions'].includes(id) || kind === 'multiselect') return list.map(x => ({ id: x }))
    if (kind === 'multiuserpicker') return list.map(accountId => ({ accountId }))
    if (['assignee', 'reporter'].includes(id) || kind === 'userpicker') return { accountId: list[0] }
    if (['priority', 'security'].includes(id) || kind === 'select') return list[0] === '-1' ? null : { id: list[0] }
    return kind === 'float' ? Number(list[0]) : list[0]
  }

  function moveOne(state: State, id: string, place: string, source: Target) {
    const issue = find(state, id)
    if (!issue) throw notFound('The issue')
    const [name, type, above] = place.split(',')
    const project = findProject(state, name)
    requireAccess(state, issue.projectId, 'MOVE_ISSUES', issue)
    if (!can(state, 'CREATE_ISSUES', project.id)) throw new ApiError(403)
    const level = levelOf(state, type!)
    const leaving = issue.projectId !== project.id
    const family = leaving ? familyOf(state, issue) : [issue]
    if (family.some(i => !seesIssue(state, i) || i.comments.some(c => !seesComment(state, i, c)))) throw cannot('hidden')
    if (level !== levelOf(state, issue.typeId) && familyOf(state, issue).length > 1) throw cannot('type')
    const parent = find(state, above || issue.parent || '')
    const fits = parent && parent.projectId === project.id && levelOf(state, parent.typeId) === level + 1
    if (level === -1 && !fits) throw cannot('parent')
    const children = state.issues.filter(i => i.parent === issue.id && !family.includes(i) && leaving)
    const before = family.map(i => ({ ...i }))
    const names = (all: { id: string; name: string; projectId: string }[], ids: string[]) => {
      const old = all.filter(x => ids.includes(x.id)).map(x => x.name.toLowerCase())
      return all.filter(x => x.projectId === project.id && old.includes(x.name.toLowerCase())).map(x => x.id)
    }
    try {
      for (const one of family) {
        const sub = one !== issue
        const types = typesOf(state, project.id)
        one.typeId = sub ? (types.find(t => t.id === one.typeId) ?? types.find(t => t.level === -1))?.id ?? '' : type!
        if (!types.some(t => t.id === one.typeId)) throw cannot('type')
        const flow = flowOf(state, project.id, one.typeId)
        const known = (status?: string) => flow.statuses.some(s => s.statusReference === status)
        if (!known(one.statusId)) {
          const chosen = source.targetStatus?.flatMap(s => Object.entries(s?.statuses ?? {})).find(([, old]) => old.includes(one.statusId))?.[0]
          const first = flow.transitions.find(t => t.type === 'INITIAL')!.toStatusReference
          if (known(chosen)) one.statusId = chosen!
          else if (sub || source.inferStatusDefaults) one.statusId = first
          else throw cannot('status')
        }
        if (leaving) {
          one.former = [...one.former ?? [], { project: one.projectId, number: Number(one.key.split('-')[1]) }]
          const back = one.former.find(f => f.project === project.id)
          one.former = one.former.filter(f => f !== back)
          one.key = `${project.key}-${back?.number ?? lastNumber(state, project.id) + 1}`
          one.projectId = project.id
          Object.assign(one, { sprintId: undefined, components: names(state.components, one.components), versions: names(state.versions, one.versions), fixVersions: names(state.versions, one.fixVersions) })
          if (one.assignee && !can(state, 'ASSIGNABLE_USER', project.id, one.assignee)) one.assignee = null
        }
        if (!prioritiesOf(state, project.id).some(p => p.id === one.priorityId)) one.priorityId = defaultPriorityOf(state, project.id).id
        one.inBacklog &&= categoryOf(state, one.statusId).key === 'new'
        one.updated = new Date().toISOString()
      }
      issue.parent = fits ? parent.id : undefined
      const lacks = (key: string) => {
        const v = key.startsWith('customfield_') ? issue.custom?.[key]?.[0] : issue[key as keyof MockIssue]
        return v == null || v === '' || (Array.isArray(v) && !v.length) || (typeof v === 'object' && 'type' in v && v.type === 'doc' && isBlank(v as Doc))
      }
      const given = source.targetMandatoryFields?.flatMap(f => Object.entries(f?.fields ?? {})) ?? []
      const input = Object.fromEntries(given.filter(([key, v]) => v.retain === false || lacks(key)).map(([key, v]) => [key, value(state, key, v)]))
      if (Object.keys(input).length) setFields(state, issue, input)
      if (required(state, project.id, type!).some(lacks)) throw cannot('required')
    } catch (e) {
      family.forEach((one, n) => Object.assign(one, { former: undefined, parent: undefined }, before[n]))
      throw e
    }
    for (const child of children) {
      const old = { ...child }
      child.parent = undefined
      record(state, child, old)
    }
    if (leaving) toTheEnd(state, family)
    family.forEach((one, n) => record(state, one, before[n]!))
  }

  return {
    submitBulkMove: (c) => {
      const groups = Object.entries(c.body.targetToSourcesMapping ?? {})
      const all = groups.flatMap(([place, source]) => {
        const [name, type, above, ...more] = place.split(',')
        let known
        try { known = findProject(c.state, name) } catch { throw new ApiError(400, '', { project: 'Choose a project.' }) }
        if (!typesOf(c.state, known.id).some(t => t.id === type)) throw new ApiError(400, '', { issuetype: 'Choose an issue type.' })
        if (more.length || !source.issueIdsOrKeys?.length || (above && !find(c.state, above))) throw invalid()
        if ((source.inferStatusDefaults && source.targetStatus?.length) || (source.inferFieldDefaults && source.targetMandatoryFields?.length) || source.targetClassification?.length) throw invalid()
        return source.issueIdsOrKeys.map(id => ({ id, place, source, level: levelOf(c.state, find(c.state, id)?.typeId ?? ''), parent: find(c.state, id)?.parent }))
      }).sort((a, b) => b.level - a.level)
      if (!all.length || all.length > 1000) throw invalid()
      return submit(c, all.map(x => x.id), ({ state, params }, n) => {
        const { place, source, parent } = all[n]!
        const issue = find(state, params.issueIdOrKey!)
        // An epic that moved with this job takes its issues along.
        const left = issue && parent && !issue.parent && find(state, parent)?.projectId !== issue.projectId
        if (left) issue.parent = parent
        try {
          moveOne(state, params.issueIdOrKey!, place, source)
        } catch (e) {
          if (left) issue.parent = undefined
          throw e
        }
      })
    },
  } satisfies Partial<Handlers>
}
