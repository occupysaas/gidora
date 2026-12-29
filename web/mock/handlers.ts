import languages from '../src/locales/languages.json' with { type: 'json' }
import { fieldSchemes } from './fieldSchemes.ts'
// One handler for each operation in the API contract. The types come from the
// contract, so a missing handler or a wrong shape fails type checking.
import { issueOperations, historyOf } from './issueOperations.ts'
import { administrationHandlers } from './administration.ts'
import { archiveHandlers, archiveOf } from './archive.ts'
import { bulkHandlers, submit } from './bulk.ts'
import { lastNumber, moveHandlers } from './moving.ts'
import { act } from './actions.ts'
import { activeFields, customChanges, customMeta, defaults, details, fieldHandlers, setCustom } from './fields.ts'
import { chooseComponents, componentAssignee, componentChanges, componentHandlers, componentsOf, shortComponent } from './components.ts'
import { chooseVersions, shortVersion, versionChanges, versionHandlers, versionsOf } from './versions.ts'
import { screenOperations, catalogue, changeScreens, checkScreen, screen } from './screens.ts'
import { estimateField, estimateHandlers, estimates } from './estimates.ts'
import { createHash, randomUUID } from 'node:crypto'
import type { components } from '../src/api/schema'
import { isBlank } from '../src/richtext/doc.ts'
import type { OperationId, Reply, RequestBody } from './contract.ts'
import type { Doc, Flow, MockBoard, MockComment, MockFile, MockIssue, MockProject, State } from './data.ts'
import { levelInfo, securityHandlers } from './security.ts'
import { securityOf, seesComment, seesIssue, isFound, canWatch, roleOf, rolesOf, visibleUsers, visibleVoters, watcherIds, categoryOf, groupsOf, inGroup, projectGroups, typesOf, typeScheme, visibleTypes, prioritiesOf, defaultPriorityOf, visiblePriorities, statusCategories } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { chooseNotifications, notificationSchemeHandlers } from './notificationSchemes.ts'
import { forget, groupReaders, mentionable, mentioned, notificationHandlers, notify } from './notifications.ts'
import { countHandlers } from './counts.ts'
import { dashboardHandlers } from './dashboards.ts'
import { filterHandlers } from './filters.ts'
import { findGroup, groupHandlers } from './groups.ts'
import { managerOf, provisioningHandlers } from './provisioning.ts'
import { reportHandlers } from './reports.ts'
import { roleHandlers } from './roles.ts'
import { schemeHandlers } from './schemes.ts'
import { boardHandlers, boardIn, boardName, boardOf, fitsBoard, fromFilter, readableQuick } from './boards.ts'
import { catalog, mockSearch, parse } from './jql.ts'
import { reference, suggestions } from './suggestions.ts'
import { operationPage, can, findProject, getAllPermissions, getBulkPermissions, mine, refuseArchived, requireAccess } from './permissions.ts'
import { boardType, activeSprint, hasSprints, isIn, isListed, setSprint, sprintHandlers, sprintOf, type Place } from './sprints.ts'
import { jira } from './jira.ts'
import { linkHandlers } from './links.ts'
import { duration } from '../src/issues/duration.ts'
import { setEstimates, workHandlers } from './worklogs.ts'
import { webLinkHandlers } from './webLinks.ts'
import { deleteFamily, epicHandlers, familyOf, follows, levelOf, parentChanges, setParent, takeParent } from './parents.ts'
import { draftHandlers } from './drafts.ts'
import { workflowSchemeHandlers } from './workflowSchemes.ts'
import { workflowHandlers, flowOf, offered, unavailable, columns } from './workflows.ts'
import { issueTypeHandlers } from './issueTypes.ts'
import { priorityHandlers } from './priorities.ts'
import { chooseCategory, mayShow, projectDetailHandlers, seen } from './projectDetails.ts'
import { forgetProjectProperties, forgetProperties, propertyHandlers } from './properties.ts'
import { presentResolution, resolutionHandlers, resolutionOf, settle } from './resolutions.ts'
import { forgetProject, keyTaken, purge, trash, trashHandlers } from './trash.ts'
import { fileHandlers, room } from './files.ts'
import { checkPictures } from './pictures.ts'
import { automationHandlers } from './automation.ts'
import { cardHandlers } from './cards.ts'
import { developmentHandlers } from './development.ts'
import { programHandlers } from './oauth.ts'
import { webhookHandlers } from './webhooks.ts'
import { pictureTypes } from '../src/richtext/pictures.ts'
import { readers, type Views } from './views.ts'
import { activePeople, peopleOperations, permissionKeys } from './peopleOperations.ts'

export interface Context<Id extends OperationId> {
  state: State
  view: Views
  params: Record<string, string>
  query: URLSearchParams
  body: RequestBody<Id>
  files?: Omit<MockFile, 'id' | 'author' | 'created'>[]
}
type MoveOperation = 'moveIssuesToBacklog' | 'rankIssues' | 'moveIssuesToBacklogForBoard' | 'moveIssuesToBoard' | 'moveIssuesToSprintAndRank'
export type Handlers = { [Id in OperationId]: (c: Context<Id>) => Reply<Id> | (Id extends MoveOperation | 'getAnnouncement' | 'createOrUpdateRemoteIssueLink' | 'getNews' | 'startOidc' | 'finishOidc' | 'finishOidcAt' | 'finishSignOut' | 'getAttachmentContent' | 'getAttachmentThumbnail' | 'getAvatarImageByType' | 'getAvatarImageByID' | 'getAvatarImageByOwner' ? Response : Id extends 'signOut' ? undefined | Response : never) }

type Any = Pick<Context<OperationId>, 'state' | 'params' | 'query'>
const newId = (state: State) => String(state.nextId++)
const now = () => new Date().toISOString()

function page<T>(query: URLSearchParams, all: T[]) {
  const startAt = Math.max(0, Number(query.get('startAt')) || 0)
  const maxResults = Math.min(100, Math.max(1, Number(query.get('maxResults')) || 50))
  const values = all.slice(startAt, startAt + maxResults)
  return { startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length, values }
}
function tokenPage(all: MockIssue[], token: string | null | undefined, max: number | string | null | undefined) {
  if (token && !/^\d+$/.test(token)) throw new ApiError(400, 'Invalid page token.')
  const start = Number(token) || 0
  const size = Math.min(100, Math.max(1, Number(max) || 50))
  const next = start + size
  return { issues: all.slice(start, next), isLast: next >= all.length, ...(next < all.length && { nextPageToken: String(next) }) }
}
const matches = (text: string | null, ...values: string[]) => values.some((v) => v.toLowerCase().includes((text ?? '').toLowerCase()))
const list = (query: URLSearchParams, name: string) => query.getAll(name).flatMap((v) => v.split(',')).filter(Boolean)

function setRole(state: State, project: string, id: string, role: number) {
  userOf(state, id)
  if (findProject(state, project).leadAccountId === id && role !== 1) throw new ApiError(400, 'The lead must be an administrator.')
  for (const r of state.roles) state.roleMembers.delete(`${project}/${r.id}/${id}`)
  state.roleMembers.add(`${project}/${role}/${id}`)
}
function admin(state: State) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only administrators can manage accounts.')
}
const hash = (text: string) => createHash('sha256').update(text).digest('hex')
function passwordsAllowed(state: State) {
  if (!state.signInSettings.passwords) throw new ApiError(403, 'Passwords are turned off. Sign in through your provider.')
}
const findProvider = (state: State, id?: string | null) => id ? state.providers.find((p) => p.id === id) : state.providers[0]
function linksOf(state: State, id: string) {
  const links = state.oidcLinks.get(id) ?? new Set<string>()
  state.oidcLinks.set(id, links)
  return links
}
/** Checks the password of an account that has one that works, and says if it has. */
function confirmed(state: State, current = '') {
  const saved = state.passwords.get(state.me)
  if (!state.signInSettings.passwords || saved === '') return false
  if (!current || (saved !== undefined && saved !== hash(current))) throw new ApiError(400, '', { current: 'Enter your current password.' })
  return true
}
function finishLink(state: State, id: string) {
  if (!state.providers.some((p) => p.id === id)) return redirect('/sign-in?error=oidc-unavailable')
  const mine = state.signedIn && state.linking === id
  state.linking = ''
  if (!mine) return redirect('/sign-in?error=oidc-expired')
  linksOf(state, state.me).add(id)
  return redirect('/account')
}
function link(state: State, id: string) {
  if (!userOf(state, id).active || !userOf(state, id).emailAddress) throw notFound('The person')
  const token = randomUUID()
  state.links.set(id, { hash: hash(token), until: Date.now() + 7 * 86400000 })
  return { token }
}
function setPassword(state: State, id: string, password: string) {
  if ([...password].length < 12 || [...password].length > 128) throw new ApiError(400, 'Use 12 to 128 characters.')
  state.passwords.set(id, hash(password))
  state.links.delete(id)
}
function addUser(state: State, displayName: string, emailAddress: string) {
  admin(state)
  emailAddress = emailAddress.trim().toLowerCase()
  if (!displayName.trim() || !/^\S+@\S+$/.test(emailAddress) || state.users.some((u) => u.emailAddress === emailAddress)) throw new ApiError(400, 'Check the name and email address.')
  const user = { accountId: `user-${newId(state)}`, displayName, emailAddress, active: true }
  state.users.push(user)
  state.passwords.set(user.accountId, '')
  return user
}

const projectOf = ({ state, params }: Any) => findProject(state, params.projectIdOrKey)
export function findIssue(state: State, value: string) {
  const key = value.toUpperCase()
  const match = /^([A-Z][A-Z0-9]*)-(\d{1,9})$/.exec(key)
  const project = match && state.projects.find((p) => p.key === match[1] || p.formerKeys?.includes(match[1]!))
  const found = state.issues.find((i) => (match ? i.key === `${project?.key}-${Number(match[2])}` : i.id === key))
    ?? (match && state.issues.find((i) => i.former?.some((f) => f.project === project?.id && f.number === Number(match[2]))))
  return found && seesIssue(state, found) ? found : undefined
}
function issueOf({ state, params }: Any) {
  const i = findIssue(state, String(params.issueIdOrKey))
  if (!i) throw notFound('The issue')
  return i
}
function autoWatch(state: State, issue: MockIssue, id: string | null) {
  if (id && !issue.watches.has(id) && state.autoWatch.get(id) !== false && seesIssue(state, issue, id)) issue.watches.set(id, true)
}
function changeWatcher(c: Any, id: unknown, watching: boolean) {
  const issue = issueOf(c)
  refuseArchived(c.state, issue.projectId, issue)
  if (typeof id !== 'string' || !id.trim() || [...id].length > 128 || id.includes('\0')) throw new ApiError(400, 'Send one account ID.')
  if (id !== c.state.me) requireAccess(c.state, issue.projectId, 'MANAGE_WATCHERS', issue)
  if (!seesIssue(c.state, issue, id)) throw new ApiError(400, '', { accountId: 'Choose someone who can see this issue.' })
  issue.watches.set(id, watching)
  return undefined
}
function commentOf(c: Any) {
  const issue = issueOf(c)
  const found = issue.comments.find((x) => x.id === c.params.id)
  if (!found || !seesComment(c.state, issue, found)) throw notFound('The comment')
  return found
}
function fileOf({ state, params }: Any) {
  for (const issue of state.issues) {
    const file = issue.files.find((f) => f.id === params.id)
    if (file && seesIssue(state, issue)) return { issue, file }
  }
  throw notFound('The attachment')
}
function userOf(state: State, accountId: string | null | undefined) {
  const u = state.users.find((x) => x.accountId === accountId)
  if (!u) throw notFound('The user')
  return u
}

function search(state: State, jql: string | null | undefined) {
  return mockSearch(state, jql ?? '').filter((i) => can(state, 'BROWSE_PROJECTS', i.projectId))
}

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null
/** Reads { id } or { name } and checks it against a fixed list. */
function choose(value: unknown, from: { id: string; name: string }[], field: string, fallback: string) {
  if (value === undefined || value === null) return fallback
  const found = isObject(value) && from.find((x) => x.id === String(value.id) || x.name === value.name)
  if (!found) throw new ApiError(400, '', { [field]: 'Choose one of the listed values.' })
  return found.id
}
/** Adds what is different from before to the issue's history, as one entry, and returns it. */
function record(state: State, issue: MockIssue, before: MockIssue) {
  if (before.assignee !== issue.assignee) autoWatch(state, issue, issue.assignee)
  if (before.reporter !== issue.reporter) autoWatch(state, issue, issue.reporter)
  const nameOf = (list: { id: string; name: string }[], id: string) => list.find((x) => x.id === id)!.name
  const read: Record<string, (i: MockIssue) => string> = {
    security: i => securityOf(state, i.projectId)?.levels.find(l => l.id === i.level)?.name ?? '',
    summary: (i) => i.summary,
    issuetype: (i) => nameOf(state.types, i.typeId),
    status: (i) => nameOf(state.statuses, i.statusId),
    resolution: (i) => resolutionOf(state, i)?.name ?? '',
    archived: (i) => i.archived ? 'Archived' : '',
    Key: (i) => i.key,
    location: (i) => i.inBacklog && !hasSprints(state, i.projectId) ? 'Backlog' : 'Board',
    sprint: (i) => state.sprints.find((s) => s.id === i.sprintId)?.name ?? '',
    priority: (i) => nameOf(state.priorities, i.priorityId),
    reporter: (i) => state.users.find((u) => u.accountId === i.reporter)?.displayName ?? '',
    assignee: (i) => state.users.find((u) => u.accountId === i.assignee)?.displayName ?? '',
    labels: (i) => i.labels.join(' '),
    originalEstimate: (i) => duration(i.original),
    remainingEstimate: (i) => duration(i.remaining),
    duedate: (i) => i.duedate ?? '',
  }
  settle(state, issue)
  const items = Object.entries(read).map(([field, text]) => ({
    field, from: text(before), to: text(issue),
    ...(field === 'security' && { fromId: before.level, toId: issue.level }),
    ...(field === 'resolution' && { fromId: before.resolutionId, toId: issue.resolutionId }),
    ...(field === 'priority' && { fromId: before.priorityId, toId: issue.priorityId }),
    ...(field === 'sprint' && { fromId: String(before.sprintId ?? ''), toId: String(issue.sprintId ?? '') }),
  })).filter((x) =>
    x.from !== x.to || (x.field === 'assignee' && before.assignee !== issue.assignee) || (x.field === 'sprint' && before.sprintId !== issue.sprintId))
  if (JSON.stringify(issue.description) !== JSON.stringify(before.description)) items.push({ field: 'description', from: '', to: '' })
  items.push(...customChanges(state, before, issue), ...parentChanges(state, before, issue), ...componentChanges(state, before, issue), ...versionChanges(state, before, issue))
  if (items.length > 0) issue.changes.push({ id: newId(state), author: state.me, created: now(), items })
  return items as MockIssue['changes'][number]['items']
}
/** The people that the description and the long text fields mention and didn't before, each once. */
function newlyMentioned(state: State, issue: MockIssue, before?: MockIssue) {
  const long = activeFields(state).filter((f) => f.kind === 'textarea')
  const text = (of: MockIssue | undefined, field: string) => of?.custom?.[field]?.[0] as Doc | undefined
  return [...new Set([...mentioned(issue.description, before?.description), ...long.flatMap((f) => mentioned(text(issue, f.id), text(before, f.id)))])]
}
/** Tells people about an edit. Changing a workflow stays quiet. */
function announce(state: State, issue: MockIssue, before: MockIssue, changes: ReturnType<typeof record>, comment?: MockComment) {
  const assignee = before.assignee !== issue.assignee ? issue.assignee : null
  const people = newlyMentioned(state, issue, before)
  for (const id of people) autoWatch(state, issue, id)
  const finished = (i: MockIssue) => state.statuses.find((s) => s.id === i.statusId)?.category === 3
  const updated = changes.some((x) => !x.linked && !['status', 'resolution', 'assignee', 'location'].includes(x.field))
  notify(state, issue, { assignee, unassigned: !!before.assignee && !issue.assignee, updated, finished: finished(issue) && !finished(before), reopened: finished(before) && !finished(issue),
    mentioned: people, status: before.statusId !== issue.statusId, changeId: issue.changes.at(-1)?.id,
    commentId: comment?.id, inComment: mentioned(comment?.body) })
}
function applyFields(state: State, before: MockIssue, input: Record<string, unknown> = {}, update: components['schemas']['IssueUpdateDetails']['update'] = {}, creating = false, move?: Flow['transitions'][number], comment?: NewComment) {
  const issue = { ...before }
  const screenId = move?.transitionScreen?.parameters.screenId
  if (move) {
    const sent = { ...input, ...update }
    if (!screenId && Object.keys(sent).length) throw new ApiError(400, '', { transition: 'This move does not accept field changes.' })
    if ('assignee' in sent && !can(state, 'ASSIGN_ISSUES', issue.projectId, state.me, before)) throw new ApiError(400, '', { assignee: 'You cannot assign this issue.' })
    if ('reporter' in sent && !state.admins.has(state.me)) throw new ApiError(400, '', { reporter: 'You cannot change the reporter.' })
    issue.statusId = move.toStatusReference
    issue.inBacklog = false
  }
  if (!move && ('resolution' in input || (update && 'resolution' in update))) throw new ApiError(400, '', { resolution: 'This field cannot be set.' })
  input = { ...input }
  update = { ...update }
  const parent = move ? undefined : takeParent(input, update)
  chooseComponents(state, issue, input, update)
  chooseVersions(state, issue, input, update)
  for (const [key, ops] of Object.entries(update ?? {})) {
    if (move && (!Array.isArray(ops) || !ops.length || ops.some(op => !isObject(op) || Object.keys(op).length !== 1))) throw new ApiError(400, '', { [key]: 'Invalid update.' })
    if (key !== 'security' && !key.startsWith('customfield_')) {
      if (key in input || !Array.isArray(ops)) throw new ApiError(400, '', { [key]: 'Use one update.' })
      for (const op of ops) {
        if (!isObject(op)) throw new ApiError(400, '', { [key]: 'Invalid update.' })
        if ('set' in op) input[key] = op.set
        else if (key === 'labels' && ('add' in op || 'remove' in op)) {
          if (typeof ('add' in op ? op.add : op.remove) !== 'string') throw new ApiError(400, '', { labels: 'Use a label.' })
          const labels = ('labels' in input ? input.labels ?? [] : issue.labels) as string[]
          if (!Array.isArray(labels)) throw new ApiError(400, '', { labels: 'Use a list.' })
          input.labels = 'add' in op ? [...new Set([...labels, op.add])] : labels.filter(l => l !== op.remove)
        } else throw new ApiError(400, '', { [key]: 'Invalid update.' })
      }
      continue
    }
    if (key in input || !Array.isArray(ops) || ops.length !== 1 || !isObject(ops[0]) || !('set' in ops[0]) || Object.keys(ops[0]).length !== 1) throw new ApiError(400, '', { [key]: 'Use one set operation.' })
    input[key] = ops[0].set
  }
  if ('timetracking' in input) setEstimates(state, issue, input.timetracking)
  if ('votes' in input) throw new ApiError(400, '', { votes: 'This field cannot be set.' })
  if ('watches' in input) throw new ApiError(400, '', { watches: 'This field cannot be set.' })
  if ('reporter' in input) {
    const id = isObject(input.reporter) && (input.reporter.accountId ?? input.reporter.id)
    if (typeof id !== 'string' || (!state.admins.has(state.me) && id !== issue.reporter) || !state.users.some((u) => u.accountId === id)) throw new ApiError(400, '', { reporter: 'Choose a reporter.' })
    issue.reporter = id
  }
  if ('summary' in input) {
    const summary = typeof input.summary === 'string' ? input.summary.trim() : ''
    if (!summary) throw new ApiError(400, '', { summary: 'Enter a summary.' })
    if (summary.length > 255) throw new ApiError(400, '', { summary: 'Use 255 characters or fewer.' })
    issue.summary = summary
  }
  if ('description' in input) {
    const d = input.description
    if (d !== null && !(isObject(d) && d.type === 'doc' && Array.isArray(d.content))) throw new ApiError(400, '', { description: 'Use the rich text document format.' })
    checkPictures(issue, 'description', d as Doc | null, before.description)
    issue.description = d as Doc | null
  }
  if ('issuetype' in input && input.issuetype == null) throw new ApiError(400, '', { issuetype: 'Choose an issue type.' })
  if ('issuetype' in input) issue.typeId = choose(input.issuetype, typesOf(state, issue.projectId), 'issuetype', issue.typeId)
  if (creating || before.typeId !== issue.typeId) {
    const f = flowOf(state, issue.projectId, issue.typeId)
    const initial = f.transitions.find(t => t.type === 'INITIAL')!.toStatusReference
    if (creating) issue.statusId = initial
    else if (!f.statuses.some(x => x.statusReference === issue.statusId)) {
      const choice = (input.issuetype as { statusId?: string }).statusId
      issue.statusId = choice || f.statuses.find(x => categoryOf(state, x.statusReference).key === categoryOf(state, issue.statusId).key)?.statusReference || initial
      if (!f.statuses.some(x => x.statusReference === issue.statusId)) throw new ApiError(400, 'Choose a status.')
      if (categoryOf(state, issue.statusId).key !== 'new') issue.inBacklog = false
    }
  }
  if (!move) setParent(state, issue, before, parent, creating, findIssue, record)
  if (creating) issue.custom = defaults(state, issue)
  setCustom(state, issue, input, (id) => state.users.some((u) => u.accountId === id && u.active) && can(state, 'ASSIGNABLE_USER', issue.projectId, id))
  if ('priority' in input) issue.priorityId = choose(input.priority, prioritiesOf(state, issue.projectId), 'priority', defaultPriorityOf(state, issue.projectId).id)
  const levels = securityOf(state, issue.projectId)?.levels ?? []
  if ('security' in input) {
    requireAccess(state, issue.projectId, 'SET_ISSUE_SECURITY', creating ? undefined : before)
    const value = input.security
    issue.level = value === null ? undefined : String(isObject(value) && value.id)
    if (value !== null && !levels.some(l => l.id === issue.level)) throw new ApiError(400, '', { security: 'Choose a level.' })
  } else if (creating) issue.level = (follows(state, issue) && state.issues.find(i => i.id === issue.parent)?.level) || levels.find(l => l.isDefault)?.id
  if ('assignee' in input) {
    requireAccess(state, issue.projectId, 'ASSIGN_ISSUES', creating ? undefined : before)
    const person = input.assignee
    const id = isObject(person) ? ('accountId' in person ? person.accountId : person.id) : person
    if (person !== null && (!isObject(person) || (id !== null && typeof id !== 'string') || id === '')) throw new ApiError(400, '', { assignee: 'Choose a person.' })
    assign(state, issue, id === '-1' ? null : id as string | null)
  }
  if (creating && (!('assignee' in input) || (isObject(input.assignee) && (input.assignee.accountId ?? input.assignee.id) === '-1'))) issue.assignee = componentAssignee(state, issue)
  if ('labels' in input) {
    if (input.labels === null) input.labels = []
    if (!Array.isArray(input.labels) || input.labels.some((l) => typeof l !== 'string' || !l || [...l].length > 255 || /\s/.test(l))) throw new ApiError(400, '', { labels: 'Labels can’t contain spaces.' })
    issue.labels = [...new Set(input.labels as string[])]
  }
  if ('duedate' in input) {
    const date = input.duedate
    if (date != null && date !== '' && (typeof date !== 'string' || !/^\d{4}-\d\d-\d\d$/.test(date) ||
      !Number.isFinite(Date.parse(date)) || new Date(date).toISOString().slice(0, 10) !== date)) throw new ApiError(400, '', { duedate: 'Use a date.' })
    issue.duedate = date || null
  }
  if ((creating || 'security' in input) && !seesIssue(state, issue)) throw new ApiError(400, '', { security: 'Choose a level you belong to.' })
  if (!move || screenId) checkScreen(state, issue, before, input, creating, screenId, comment?.body)
  if ('resolution' in input) {
    if (categoryOf(state, issue.statusId).key !== 'done') throw new ApiError(400, '', { resolution: 'This move does not finish the issue.' })
    issue.resolutionId = choose(input.resolution, state.resolutions, 'resolution', '')
  }
  if (comment) checkPictures(issue, 'comment', comment.body)
  act(state, issue, move?.actions ?? (creating ? flowOf(state, issue.projectId, issue.typeId).transitions.find((t) => t.type === 'INITIAL')?.actions : undefined), creating)
  issue.updated = now()
  const added = comment && addComment(state, issue, comment)
  const changes = record(state, issue, before)
  if (!creating) announce(state, issue, before, changes, added)
  const joins = !creating && before.parent !== issue.parent
  Object.assign(before, issue)
  if (joins) joinFamily(state, before)
}
/** The caller tells people about it. */
function addComment(state: State, issue: MockIssue, { body, limit }: NewComment) {
  const time = now()
  const comment: MockComment = { id: newId(state), author: state.me, body, created: time, updated: time, limit: limit ?? undefined }
  for (const id of [state.me, ...mentioned(body)]) if (seesComment(state, issue, comment, id)) autoWatch(state, issue, id)
  issue.comments = [...issue.comments, comment]
  return comment
}
function toTheEnd(state: State, family: MockIssue[]) {
  const last = state.issues.filter((i) => i.projectId === family[0]!.projectId && !family.includes(i)).at(-1)
  if (last) place(state, family, last, false)
}
function assign(state: State, issue: MockIssue, accountId: string | null) {
  if (issue.assignee === accountId) return
  if (accountId && !seesIssue(state, { ...issue, assignee: accountId }, accountId)) throw new ApiError(400, '', { assignee: 'Choose someone who can see the issue.' })
  const next = accountId ? state.users.find((u) => u.accountId === accountId && u.active) : undefined
  if (accountId && (!next || !can(state, 'ASSIGNABLE_USER', issue.projectId, accountId))) throw new ApiError(400, '', { assignee: 'Choose someone who can be assigned.' })
  issue.assignee = next?.accountId ?? null
  issue.updated = now()
}
const step = 1_000_000_000
const rankOf = (i: MockIssue) => i.rank ?? Number(i.key.split('-')[1]) * step

function place(state: State, moving: MockIssue[], anchor: MockIssue, before: boolean) {
  const rest = state.issues.filter((i) => !moving.includes(i))
  rest.splice(rest.indexOf(anchor) + (before ? 0 : 1), 0, ...moving)
  const project = rest.filter((i) => i.projectId === anchor.projectId)
  const at = project.indexOf(moving[0]!)
  const low = at ? rankOf(project[at - 1]!) : 0
  const next = project[at + moving.length]
  const high = next ? rankOf(next) : low + step
  const gap = Math.floor((high - low) / (moving.length + 1))
  if (gap) moving.forEach((i, n) => { i.rank = low + gap * (n + 1) })
  else project.forEach((i, n) => { i.rank = (n + 1) * step })
  state.issues = rest
}

/** Puts a sub-task after its parent and the others. */
function joinFamily(state: State, issue: MockIssue) {
  const parent = follows(state, issue) && state.issues.find((i) => i.id === issue.parent)
  if (parent) place(state, [issue], familyOf(state, parent).filter((i) => i !== issue).at(-1)!, false)
}

function rankIssues(c: Context<MoveOperation>, to?: Place) {
  const { state, body, query } = c
  const withoutBoard = to === 'backlog' && !c.params.boardId
  const board = to === undefined || withoutBoard ? undefined : typeof to === 'object' ? to : boardOf(c)
  const { issues, rankBeforeIssue: before, rankAfterIssue: after } = (body ?? {}) as RequestBody<'rankIssues'>
  const target = before ?? after
  const ranked = target !== undefined
  if (query.size || !Array.isArray(issues) || !issues.length || issues.length > 50 || Object.keys(body).length !== (ranked ? 2 : 1)
    || (withoutBoard ? ranked : !board && !ranked) || (ranked && (typeof target !== 'string' || !target)) || issues.some((key) => typeof key !== 'string' || !key)) {
    throw new ApiError(400, 'Send 1 to 50 issues and at most one anchor.')
  }
  const anchor = target ? findIssue(state, target) : undefined
  if (ranked && !anchor) throw notFound('The issue')
  // Other issues go before or after a whole family.
  const root = anchor && follows(state, anchor) ? state.issues.find((i) => i.id === anchor.parent) : anchor
  const moved = issues.map((key) => findIssue(state, key)).filter((i): i is MockIssue => !!i)
  if (withoutBoard && moved.length !== issues.length) throw notFound('The issue')
  const project = board?.projectId ?? anchor?.projectId ?? moved[0]?.projectId
  if ((anchor && (anchor.projectId !== project || moved.includes(root!))) || new Set(moved).size !== moved.length || moved.some((i) => i.projectId !== project)) {
    throw new ApiError(400, 'Choose distinct issues in the same project.')
  }
  if (!moved.length) throw notFound('The issue')
  if (moved.some((i) => follows(state, i))) throw new ApiError(400, '', { issues: 'A sub-task stays with its parent.' })
  const sprints = hasSprints(state, project!)
  const sprint = typeof to === 'object' ? to : to === 'board' ? activeSprint(state, project!) : undefined
  if (sprints && to === 'board' && !sprint) throw new ApiError(400, 'The board shows the active sprint, and there is none. Start a sprint first.')
  if (sprint?.state === 'closed') throw new ApiError(400, 'A closed sprint can’t take issues.')
  const backlog = to === 'backlog'
  if (!sprints && backlog && moved.some((i) => categoryOf(state, i.statusId).key !== 'new')) throw new ApiError(400, '', { issues: 'Only To Do issues can move to the backlog.' })
  requireAccess(state, project!, 'SCHEDULE_ISSUES')
  for (const i of anchor ? [anchor, ...moved] : moved) refuseArchived(state, project!, i)
  if (anchor) {
    const near = familyOf(state, root!)
    place(state, moved.flatMap((i) => familyOf(state, i)), before ? near[0]! : near.at(-1)!, !!before)
  }
  for (const issue of moved) {
    if (sprints && to) setSprint(state, issue, sprint, record)
    if (sprints || !to || issue.inBacklog === backlog) continue
    const old = { ...issue }
    issue.inBacklog = backlog
    issue.updated = now()
    record(state, issue, old)
  }
  if (moved.length === issues.length) return undefined
  const entries = issues.map((issue) => ({ issue, status: findIssue(state, issue) ? 204 : 404 }))
  return Response.json({ entries }, { status: 207 })
}

function boardIssues(c: Any, place: Place, statuses?: string[], count = false) {
  const board = typeof place === 'object' ? place : statuses ? boardIn(c) : boardOf(c)
  const only = statuses && c.query.get('issueId')
  if (only && !/^[1-9]\d*$/.test(only)) throw new ApiError(400, 'issueId must be the ID of an issue.')
  const ids = c.query.getAll('quickFilterId')
  const selected = typeof place !== 'object' ? board as MockBoard : c.params.boardId ? boardOf(c)
    : ids.length ? boardOf({ state: c.state, params: { boardId: c.query.get('boardId') ?? '' } }) : undefined
  if (selected && selected.projectId !== board.projectId) throw notFound('The sprint')
  const queries: string[] = []
  if (selected?.jql && (place === 'board' || c.params.sprintId && c.params.boardId)) queries.push(selected.jql)
  if (c.query.has('jql')) {
    if (!count && !(c.params.sprintId && c.params.boardId)) throw new ApiError(400, 'Board issues cannot be filtered with jql yet.')
    if (c.query.get('jql')) queries.push(c.query.get('jql')!)
  }
  if (new Set(ids).size !== ids.length || ids.length > 20) throw new ApiError(400, 'Choose distinct filters.')
  for (const id of ids) {
    const f = selected?.quick?.find((x) => String(x.id) === id)
    if (!f) throw new ApiError(400, 'Choose a quick filter on this board.')
    queries.push(f.jql)
  }
  const fits = fitsBoard(c.state, { jql: queries[0] ?? '' }, queries.slice(1))
  if (c.query.has('startAt')) throw new ApiError(400, 'Use nextPageToken instead of startAt for board issues.')
  const token = c.query.get('nextPageToken')
  const max = c.query.get('maxResults')
  if (max !== null && (!/^\d+$/.test(max) || Number(max) < 1)) throw new ApiError(400, 'Use a positive whole number.')
  if (token !== null && (c.query.getAll('nextPageToken').length !== 1 || !/^[1-9]\d{0,18}\.[1-9]\d{0,18}$/.test(token)
    || token.split('.').some((part) => BigInt(part) > 9223372036854775807n))) throw new ApiError(400, 'Invalid page token.')
  const [rank, id] = (token ?? '0.0').split('.').map(Number)
  const size = Math.min(100, Number(max ?? 50))
  const found = c.state.issues.filter((i) => i.projectId === board.projectId && seesIssue(c.state, i) && isIn(c.state, i, place) && (place === 'board' || !follows(c.state, i)) && fits(i) && (!only || i.id === only) && (!statuses || statuses.includes(i.statusId)) && (rankOf(i) > rank! || rankOf(i) === rank && Number(i.id) > id!))
  const issues = count ? found : found.slice(0, size)
  const last = issues.at(-1)
  return { issues, isLast: found.length <= size, ...(last && found.length > size && { nextPageToken: `${rankOf(last)}.${last.id}` }) }
}

const schema = (type: string, system: string, items?: string) => ({ type, system, ...(items && { items }) })
function editableFields(state: State, view: Views, types: { id: string }[], level?: number, parts: components['schemas']['ProjectComponent'][] = [], shipped: components['schemas']['Version'][] = [], project?: string) {
  const list = project ? prioritiesOf(state, project) : visiblePriorities(state)
  const usual = project ? defaultPriorityOf(state, project) : prioritiesOf(state, '1')[0] ?? visiblePriorities(state)[0]!
  return [
    { key: 'summary', name: 'Summary', required: true, operations: ['set'], schema: schema('string', 'summary') },
    { key: 'issuetype', name: 'Issue type', required: true, operations: ['set'], schema: schema('issuetype', 'issuetype'), allowedValues: types.map((t) => view.issueType(t.id)) },
    ...(level === 1 ? [] : [{ key: 'parent', name: 'Parent', required: level === -1, operations: ['set'], schema: schema('issuelink', 'parent') }]),
    { key: 'description', name: 'Description', required: false, operations: ['set'], schema: schema('string', 'description') },
    { key: 'priority', name: 'Priority', required: false, operations: ['set'], schema: schema('priority', 'priority'), allowedValues: list.map((p) => view.priority(p.id, p.id === usual.id)), hasDefaultValue: true, defaultValue: view.priority(usual.id, true) },
    { key: 'assignee', name: 'Assignee', required: false, operations: ['set'], schema: schema('user', 'assignee') },
    { key: 'labels', name: 'Labels', required: false, operations: ['add', 'set', 'remove'], schema: schema('array', 'labels', 'string') },
    { key: 'timetracking', name: 'Time tracking', required: false, operations: ['set'], schema: schema('timetracking', 'timetracking') },
    { key: 'components', name: 'Components', required: false, operations: ['add', 'set', 'remove'], schema: schema('array', 'components', 'component'), allowedValues: parts },
    { key: 'versions', name: 'Affected versions', required: false, operations: ['add', 'set', 'remove'], schema: schema('array', 'versions', 'version'), allowedValues: shipped },
    { key: 'fixVersions', name: 'Fix versions', required: false, operations: ['add', 'set', 'remove'], schema: schema('array', 'fixVersions', 'version'), allowedValues: shipped },
    { key: 'duedate', name: 'Due date', required: false, operations: ['set'], schema: schema('date', 'duedate') },
  ]
}
const readOnlyFields = [
  { key: 'security', name: 'Security level', schema: schema('securitylevel', 'security') },
  { key: 'attachment', name: 'Attachments', schema: schema('array', 'attachment', 'attachment') },
  { key: 'issuelinks', name: 'Linked issues', schema: schema('array', 'issuelinks', 'issuelinks') },
  { key: 'subtasks', name: 'Sub-tasks', schema: schema('array', 'subtasks', 'issuelinks') },
  { key: 'timespent', name: 'Time spent', schema: schema('number', 'timespent') },
  { key: 'timeestimate', name: 'Remaining estimate', schema: schema('number', 'timeestimate') },
  { key: 'timeoriginalestimate', name: 'Original estimate', schema: schema('number', 'timeoriginalestimate') },
  { key: 'votes', name: 'Votes', schema: schema('votes', 'votes') },
  { key: 'watches', name: 'Watchers', schema: schema('watches', 'watches') },
  { key: 'sprint', name: 'Sprint', schema: schema('sprint', 'sprint') },
  { key: 'closedSprints', name: 'Closed sprints', schema: schema('sprints', 'closedSprints') },
  { key: 'project', name: 'Project', schema: schema('project', 'project') },
  { key: 'status', name: 'Status', schema: schema('status', 'status') },
  { key: 'resolution', name: 'Resolution', schema: schema('resolution', 'resolution') },
  { key: 'reporter', name: 'Reporter', schema: schema('user', 'reporter') },
  { key: 'created', name: 'Created', schema: schema('datetime', 'created') },
  { key: 'updated', name: 'Updated', schema: schema('datetime', 'updated') },
]

function form(state: State, view: Views, project: string, type: string, mode: 'create' | 'edit', screenId?: string, issue?: MockIssue, finishes = false) {
  const level = levelOf(state, type)
  const all = [...editableFields(state, view, typesOf(state, project), level, componentsOf(state, project).map((c) => shortComponent(view.api, c)),
    versionsOf(state, project).filter((v) => !v.archived).map((v) => shortVersion(view.api, v)), project), ...customMeta(state, view.api, project, type),
    { key: 'project', name: 'Project', operations: mode === 'create' ? ['set'] : [], schema: schema('project', 'project') },
    { key: 'reporter', name: 'Reporter', operations: ['set'], hasDefaultValue: true, schema: schema('user', 'reporter') },
    { key: 'comment', name: 'Comment', operations: ['add'], schema: schema('comments-page', 'comment') },
    { key: 'resolution', name: 'Resolution', operations: ['set'], hasDefaultValue: true, schema: schema('resolution', 'resolution'),
      defaultValue: presentResolution(view.api, state.resolutions.find((r) => r.default)), allowedValues: state.resolutions.map((r) => presentResolution(view.api, r)) }]
  const fixed = ['project', 'issuetype', 'summary'].map(key => ({ key, required: true }))
  if (level < 1) fixed.push({ key: 'parent', required: level === -1 })
  const rest = screen(state, project, type, screenId, mode).filter(f => f[mode] && (!screenId || f.key !== 'assignee' || can(state, 'ASSIGN_ISSUES', project, state.me, issue)) && (f.key !== 'reporter' || state.admins.has(state.me)))
  const comments = can(state, 'ADD_COMMENTS', project, state.me, issue)
  if (screenId && !rest.some((f) => f.key === 'comment')) rest.push({ key: 'comment', tab: rest[0]?.tab ?? '', create: false, edit: true, page: false, required: false })
  const fields = (screenId ? rest.filter((f) => (f.key !== 'comment' || comments) && (f.key !== 'resolution' || finishes)) : [...fixed, ...rest]).map(f => ({ ...all.find(x => x.key === f.key)!, ...('tab' in f && f.tab ? { configuration: { tab: f.tab } } : {}), required: f.required }))
  const levels = securityOf(state, project)?.levels
  if (screenId || !levels?.length || !can(state, 'SET_ISSUE_SECURITY', project, state.me, issue)) return fields
  const choices = levels.filter(l => seesIssue(state, { projectId: project, reporter: issue?.reporter ?? state.me, assignee: issue?.assignee ?? null, level: l.id }))
  const def = !issue && choices.find(l => l.isDefault)
  return [...fields, { key: 'security', name: 'Security level', schema: schema('securitylevel', 'security'), required: false,
    operations: ['set'], allowedValues: choices.map(l => levelInfo(view.api, l)), hasDefaultValue: !issue && levels.some(l => l.isDefault), defaultValue: def ? levelInfo(view.api, def) : undefined }]
}

const redirect = (Location: string) => new Response(null, { status: 302, headers: { Location } })

const session = ({ state, view }: Pick<Context<OperationId>, 'state' | 'view'>) =>
  state.signedIn ? { signedIn: true, administrator: state.admins.has(state.me), user: view.user(userOf(state, state.me)), language: state.languages.get(state.me) ?? '', email: !!state.emails.server, push: state.push } : { signedIn: false, administrator: false }

const emailing = (state: State) => {
  admin(state)
  if (!state.emails.server) throw new ApiError(409, 'Email isn’t set up.')
}

const columnNames = ({ state, view }: Pick<Context<OperationId>, 'state' | 'view'>) => new Map([
  ['issuekey', 'Key'], ...[...editableFields(state, view, []), ...readOnlyFields].map((f) => [f.key, f.name] as const), ...activeFields(state).map((f) => [f.id, f.name] as const),
])

export const handlers: Handlers = {
  ...administrationHandlers,
  getJiraRun: ({ state }) => { admin(state); return jira(state) },
  changeJiraRun: ({ state, body }) => { admin(state); return jira(state, body) },
  ...screenOperations(admin, page),
  ...fieldSchemes(admin, page, ({ state, view }) => [...editableFields(state, view, []), ...readOnlyFields].map(f => f.key), record, mockSearch),
  getScreenCatalogue: ({ state }) => { admin(state); return catalogue(state) },
  changeScreens: ({ state, body }) => { admin(state); changeScreens(state, body); return undefined },
  getEmailSettings: ({ state }) => {
    admin(state)
    return state.emails
  },
  changeEmailSettings: ({ state, body }) => {
    admin(state)
    if (typeof body?.commentText !== 'boolean') throw new ApiError(400, '', { commentText: 'Send true or false.' })
    state.emails.commentText = body.commentText
    return undefined
  },
  testEmail: ({ state }) => {
    emailing(state)
    return undefined
  },
  emailPasswordLink: ({ state, body }) => {
    emailing(state)
    if (![...state.links.values()].some((l) => l.hash === hash(body.token) && l.until > Date.now())) throw notFound('The password link')
    return undefined
  },
  emailInvitation: ({ state, params }) => {
    emailing(state)
    if (state.signInSettings.passwords) throw new ApiError(409, 'Passwords are turned on. Send a password link instead.')
    if (!state.users.some((u) => u.accountId === params.accountId && u.active && u.emailAddress)) throw notFound('The person')
    return undefined
  },
  getEmailNotifications: ({ state }) => !state.noEmails.has(state.me),
  setEmailNotifications: ({ state, body }) => {
    if (typeof body !== 'boolean') throw new ApiError(400, 'Send true or false.')
    if (body) state.noEmails.delete(state.me)
    else state.noEmails.add(state.me)
    return undefined
  },
  // The account ID is the secret here.
  stopEmails: ({ state, params }) => {
    if (!state.users.some((u) => u.accountId === params.token)) throw notFound('The link')
    state.noEmails.add(params.token!)
    return undefined
  },
  setLanguage: ({ state, body }) => {
    if (!languages.some((l) => l.code === body)) throw new ApiError(400, 'Send a language such as en or pt-BR.')
    state.languages.set(state.me, body)
    return undefined
  },
  ...notificationHandlers,
  ...programHandlers,
  ...developmentHandlers(findIssue),
  ...cardHandlers(findIssue),
  ...webhookHandlers,
  ...automationHandlers(record),
  ...workflowSchemeHandlers(findProject, record),
  ...workflowHandlers(findProject, record),
  ...issueOperations(findIssue, record),
  ...draftHandlers(record),
  getOidc: ({ state }) => ({ passwords: state.signInSettings.passwords, forgotten: state.signInSettings.passwords, providers: state.providers }),
  getSignInSettings: ({ state }) => {
    admin(state)
    const providers = state.providers.map((p) => ({ ...p, groupsClaim: 'groups', signOut: state.signsOutThere.has(p.id) }))
    return { ...state.signInSettings, providers, viaProvider: !!state.viaProvider }
  },
  changeSignInSettings: ({ state, body }) => {
    admin(state)
    const accountDomains = body.accountDomains.map(({ domain, provider }) => ({ domain: domain.trim().toLowerCase(), provider }))
      .filter((d, i, all) => all.findIndex((x) => x.domain === d.domain && x.provider === d.provider) === i)
    if (accountDomains.length > 100 || accountDomains.some((d) => !/^[^\s@*[\]]+\.[^\s@*[\]]+$/.test(d.domain))) throw new ApiError(400, '', { accountDomains: 'Enter domains such as example.com.' })
    if (state.signInSettings.passwords && !body.passwords && !state.viaProvider) throw new ApiError(409, 'Sign in through the provider first, to be sure that it works.')
    const { groups = state.signInSettings.groups, administratorGroups = state.signInSettings.administratorGroups, groupsProvider = state.signInSettings.groupsProvider, groupsSource = state.signInSettings.groupsSource } = body
    const known = [...state.providers.map((p) => p.id), ...state.signInSettings.accountDomains.map((d) => d.provider), state.signInSettings.groupsProvider]
    if (!known.includes(groupsProvider)) throw new ApiError(400, '', { groupsProvider: 'Choose a provider that is set up.' })
    if (!accountDomains.every((d) => known.includes(d.provider))) throw new ApiError(400, '', { accountDomains: 'Choose a provider that is set up.' })
    const { groupsProvider: before, groupsSource: way } = state.signInSettings
    if (groupsSource === 'scim' && !state.scimAccess.has(groupsProvider) && (before !== groupsProvider || way !== groupsSource)) throw new ApiError(400, '', { groupsSource: 'Make an access token for the provider first.' })
    const named = (name: string) => !!name.trim() && [...name].length <= 255
    if (groups.length > 500 || !groups.every((m) => named(m.providerGroup) && state.groups.some((g) => g.groupId === m.groupId && !g.builtIn))) throw new ApiError(400, '', { groups: "Choose groups that exist and aren't built in." })
    if (administratorGroups.length > 100 || !administratorGroups.every(named)) throw new ApiError(400, '', { administratorGroups: 'Enter groups with 1 to 255 characters.' })
    state.signInSettings = { passwords: body.passwords, accountDomains, groupsProvider, groupsSource, groups, administratorGroups }
    return undefined
  },
  // Every provider has Mei signed in.
  startOidc: ({ state, query }) => {
    const provider = findProvider(state, query.get('provider'))
    if (!provider) return redirect('/sign-in?error=oidc-unavailable')
    const dest = query.get('return') ?? '/'
    try {
      const decoded = decodeURIComponent(dest)
      if (!dest.startsWith('/') || decoded.startsWith('//') || /[\\\p{Cc}]/u.test(decoded)
        || new TextEncoder().encode(dest).length > 2500 || query.getAll('return').length > 1) return redirect('/sign-in?error=oidc-refused')
    } catch {
      return redirect('/sign-in?error=oidc-refused')
    }
    const mei = userOf(state, 'user-mei')
    const links = linksOf(state, mei.accountId)
    if (!links.has(provider.id)) {
      const inUse = state.passwords.get(mei.accountId) !== '' || state.admins.has(mei.accountId)
      if (links.size || provider.id !== 'main' && inUse) return redirect('/sign-in?error=oidc-no-account')
    }
    if (!mei.active) return redirect('/sign-in?error=oidc-inactive')
    links.add(provider.id)
    state.me = mei.accountId
    state.signedIn = true
    state.viaProvider = provider.id
    return redirect(dest)
  },
  finishOidc: ({ state }) => finishLink(state, 'main'),
  finishOidcAt: ({ state, params }) => finishLink(state, params.providerId!),
  // The way back from the provider, which isn't part of the mock.
  finishSignOut: ({ query }) => redirect(query.get('state') === 'mock' ? '/sign-in?signed-out' : '/sign-in'),
  getOidcLink: ({ state }) => ({
    hasPassword: state.passwords.get(state.me) !== '',
    links: [
      ...state.providers.map((p) => ({ ...p, linked: linksOf(state, state.me).has(p.id), available: true })),
      // The real server only knows the issuer of a former provider.
      ...[...linksOf(state, state.me)].filter((id) => !state.providers.some((p) => p.id === id)).map((id) => ({ id, name: id, linked: true, available: false })),
    ],
  }),
  linkOidc: ({ state, view, body }) => {
    const provider = findProvider(state, body.provider)
    if (!provider) throw notFound('The sign-in provider')
    confirmed(state, body.current)
    if (linksOf(state, state.me).has(provider.id)) throw new ApiError(409, 'The account is already linked to this provider.')
    state.linking = provider.id
    return { url: `${new URL(view.api).origin}/rest/gidora/1/oidc/callback${provider.id === 'main' ? '' : '/' + provider.id}?state=mock` }
  },
  unlinkOidc: ({ state, body }) => {
    const links = linksOf(state, state.me)
    const id = findProvider(state, body.provider)?.id ?? body.provider ?? ''
    if (!confirmed(state, body.current) && !state.providers.some((p) => p.id !== id && links.has(p.id))) {
      passwordsAllowed(state)
      throw new ApiError(409, 'Set a password before removing the link.')
    }
    if (!links.delete(id)) throw notFound('The sign-in link')
    return undefined
  },
  unlinkPersonOidc: ({ state, params }) => {
    admin(state)
    if (params.accountId === state.me) throw new ApiError(403)
    if (!linksOf(state, params.accountId!).size) throw notFound('The sign-in link')
    state.oidcLinks.delete(params.accountId!)
    return undefined
  },
  // Starts signed in. Any password works for a made-up person's email address.
  getSession: session,
  signIn: (c) => {
    passwordsAllowed(c.state)
    const found = c.state.users.find((u) => u.active && u.emailAddress && u.emailAddress === c.body.email.trim().toLowerCase())
    if (!found || !c.body.password || (c.state.passwords.has(found.accountId) && c.state.passwords.get(found.accountId) !== hash(c.body.password))) throw new ApiError(401, 'The email address or password is wrong.')
    Object.assign(c.state, { me: found.accountId, signedIn: true, viaProvider: '' })
    c.state.devices = c.state.devices.filter((d) => !d.current)
    return session(c)
  },
  signOut: ({ state }) => {
    state.signedIn = false
    state.devices = state.devices.filter((d) => !d.current)
    state.news.forEach((send) => send())
    const there = state.signsOutThere.has(state.viaProvider)
    state.viaProvider = ''
    return there ? Response.json({ url: '/rest/gidora/1/oidc/signed-out?state=mock' }) : undefined
  },
  getApiTokens: ({ state }) => state.tokens,
  createApiToken: ({ state, body }) => {
    if (!body.name?.trim()) throw new ApiError(400, '', { name: 'Enter a name of up to 100 characters.' })
    const id = newId(state)
    state.tokens.unshift({ id, name: body.name.trim(), created: now(), lastUsed: null })
    return { id, name: body.name.trim(), token: `gidora_MOCK${id}` }
  },
  deleteApiToken: ({ state, params }) => {
    if (!state.tokens.some((x) => x.id === params.tokenId)) throw notFound('The API token')
    state.tokens = state.tokens.filter((x) => x.id !== params.tokenId)
    return undefined
  },
  listPeople: ({ state, view, query }) => {
    admin(state)
    const all = state.users.filter((u) => matches(query.get('query'), u.displayName, u.emailAddress)).sort((a, b) => a.displayName.localeCompare(b.displayName))
    return page(query, all).values.map((u) => ({ user: view.user(u), administrator: state.admins.has(u.accountId), oidcLinked: linksOf(state, u.accountId).size > 0, ...managerOf(state, u.accountId) }))
  },
  invitePerson: ({ state, body }) => {
    const user = addUser(state, body.name, body.email)
    if (body.administrator) state.admins.add(user.accountId)
    return state.signInSettings.passwords ? link(state, user.accountId) : { token: '' }
  },
  passwordLink: ({ state, params }) => {
    admin(state)
    passwordsAllowed(state)
    return link(state, params.accountId!)
  },
  changeAccount: ({ state, params, body }) => {
    admin(state)
    const u = userOf(state, params.accountId)
    if (!u.emailAddress) throw new ApiError(400, 'This is the account of a program. Change the program instead.')
    const id = u.accountId
    const active = body.active ?? u.active
    const administrator = body.administrator ?? state.admins.has(id)
    if (!(active && administrator) && !state.users.some((v) => v.accountId !== id && v.active && state.admins.has(v.accountId))) throw new ApiError(400, 'Keep one active administrator.')
    if (body.active && state.managed.get(id)?.active === false) throw new ApiError(409, 'The sign-in provider deactivated this account. Manage it in Gidora first.')
    u.active = active
    if (administrator) state.admins.add(id)
    else state.admins.delete(id)
    if (!active) {
      state.links.delete(id)
      if (id === state.me) state.signedIn = false
    }
    return undefined
  },
  changePassword: ({ state, body }) => {
    passwordsAllowed(state)
    if (!body.current || (state.passwords.has(state.me) && state.passwords.get(state.me) !== hash(body.current))) throw new ApiError(400, 'Check your current password.')
    setPassword(state, state.me, body.password)
    return undefined
  },
  // The mock sends no emails, so it only checks the request.
  forgottenPassword: ({ state, body }) => {
    passwordsAllowed(state)
    if (!/^[^\s@]+@[^\s@]+$/.test(body.email.trim())) throw new ApiError(400, '', { email: 'Enter a valid email address.' })
    return undefined
  },
  resetPassword: ({ state, body }) => {
    passwordsAllowed(state)
    const id = [...state.links].find(([, v]) => v.hash === hash(body.token) && v.until > Date.now())?.[0]
    if (!id) throw new ApiError(400, 'Request another link.')
    setPassword(state, id, body.password)
    if (id === state.me) state.signedIn = false
    return undefined
  },
  getProjectMembers: (c) => {
    const { id } = projectOf(c)
    return c.state.users.flatMap((u) => {
      if (c.query.get('mine') === 'true' && u.accountId !== c.state.me) return []
      const role = roleOf(c.state, id, u.accountId)
      const groups = projectGroups(c.state, id).filter((x) => inGroup(c.state, x.group, u.accountId)).map((x) => ({ groupId: x.group.groupId, name: x.group.name, role: x.role.name }))
      return role || groups.length ? [{ ...c.view.user(u), accountId: u.accountId, displayName: u.displayName, active: u.active, role: role?.name ?? '', groups }] : []
    })
  },
  getProjectGroups: (c) => projectGroups(c.state, projectOf(c).id).map((x) => ({ groupId: x.group.groupId, name: x.group.name, role: x.role.name })),
  addProjectMember: (c) => {
    const { id } = projectOf(c)
    requireAccess(c.state, id)
    const account = c.params.accountId!
    const role = c.query.has('role') ? c.state.roles.find((r) => r.name === c.query.get('role')) : roleOf(c.state, id, account) ?? c.state.roles.find(r => r.default)
    if (!role) throw new ApiError(400, 'Choose a role.')
    setRole(c.state, id, account, role.id)
    return undefined
  },
  removeProjectMember: (c) => {
    requireAccess(c.state, projectOf(c).id)
    const { id, leadAccountId } = projectOf(c)
    if (c.params.accountId === leadAccountId) throw new ApiError(400, 'The project lead can’t be removed. Choose another lead first.')
    const theirs = [...c.state.roleMembers].filter((m) => m.startsWith(`${id}/`) && m.endsWith(`/${c.params.accountId}`))
    if (theirs.length === 0) throw notFound('The person')
    for (const m of theirs) c.state.roleMembers.delete(m)
    return undefined
  },

  getServerInfo: ({ view }) => ({
    baseUrl: view.api.replace('/rest/api/3', ''),
    version: '0.1.0',
    versionNumbers: [0, 1, 0],
    deploymentType: 'Cloud',
    serverTime: now(),
    serverTitle: 'Gidora (mock)',
  }),
  getCurrentUser: ({ state, view }) => view.user(userOf(state, state.me)),

  searchProjects: ({ state, view, query }) => {
    const key = query.get('action') === 'create' ? 'CREATE_ISSUES' : query.get('action') === 'edit' ? 'ADMINISTER_PROJECTS' : 'BROWSE_PROJECTS'
    const seen = (p: State['projects'][number]) => can(state, key, p.id) && matches(query.get('query'), p.name, p.key)
    const visible = state.projects.filter((p) => !p.archived && seen(p))
    const archived = state.projects.filter((p) => p.archived && seen(p))
    const wanted = query.has('status') ? query.getAll('status') : ['live']
    const deleted = !can(state, 'ADMINISTER') ? [] : state.trash.filter(({ project: p }) => matches(query.get('query'), p.name, p.key))
      .sort((a, b) => b.date.localeCompare(a.date))
      .map((x) => ({ ...view.project(x.project), deleted: true, deletedDate: x.date, deletedBy: view.user(userOf(state, x.by)) }))
    return page(query, [...(wanted.includes('live') ? visible.map(view.project) : []), ...(wanted.includes('archived') ? archived.map(view.project) : []), ...(wanted.includes('deleted') ? deleted : [])])
  },
  createProject: ({ state, view, body }) => {
    if (!can(state, 'CREATE_PROJECT')) throw new ApiError(403, 'Only an administrator can create a project.')
    const errors: Record<string, string> = {}
    if (!body.name?.trim()) errors.projectName = 'Enter a name.'
    if (!/^[A-Z][A-Z0-9]{1,9}$/.test(body.key ?? '')) errors.projectKey = 'Use 2 to 10 capital letters or digits, starting with a letter.'
    else if (keyTaken(state, body.key)) errors.projectKey = 'Another project uses this key.'
    if (Object.keys(errors).length > 0) throw new ApiError(400, '', errors)
    const lead = userOf(state, body.leadAccountId ?? state.me)
    const id = newId(state)
    state.projectSchemes.set(id, state.defaultScheme)
    chooseNotifications(state, id, body.notificationScheme)
    state.projectPrioritySchemes.set(id, '1')
    const created: MockProject = { id, key: body.key, name: body.name.trim(), description: body.description ?? '', leadAccountId: lead.accountId }
    chooseCategory(state, created, body.categoryId)
    if (body.avatarId !== undefined && !mayShow(state, 'project', id, Number(body.avatarId))) throw new ApiError(400, '', { avatarId: 'Choose one of the drawings.' })
    if (body.avatarId !== undefined) created.avatarId = Number(body.avatarId)
    state.projects.push(created)
    state.boards.push({ id: Number(newId(state)), projectId: id, jql: '' })
    state.roleMembers.add(`${id}/1/${lead.accountId}`)
    return { id: Number(id), key: body.key, self: `${view.api}/project/${id}` }
  },
  getProject: (c) => {
    const p = projectOf(c)
    seen(c.state, p.id)
    return { ...c.view.project(p), ...(p.archived && { properties: { canRestore: can(c.state, 'ADMINISTER_PROJECTS', p.id, c.state.me, undefined, true) } }) }
  },
  updateProject: (c) => {
    requireAccess(c.state, projectOf(c).id)
    const p = projectOf(c)
    chooseNotifications(c.state, p.id, c.body.notificationScheme)
    const { key } = c.body
    if (key && key !== p.key) {
      if (keyTaken(c.state, key, p.id)) throw new ApiError(400, '', { projectKey: 'Another project uses this key.' })
      p.formerKeys = [...(p.formerKeys ?? []).filter((k) => k !== key), p.key]
      p.key = key
      for (const i of c.state.issues) if (i.projectId === p.id) i.key = i.key.replace(/^[^-]+/, key)
    }
    if (c.body.name !== undefined) p.name = c.body.name
    if (c.body.description !== undefined) p.description = c.body.description
    if (c.body.leadAccountId) p.leadAccountId = userOf(c.state, c.body.leadAccountId).accountId
    chooseCategory(c.state, p, (c.body as { categoryId?: unknown }).categoryId)
    if (c.body.avatarId !== undefined) {
      if (!mayShow(c.state, 'project', p.id, Number(c.body.avatarId))) throw new ApiError(400, '', { avatarId: 'Choose one of the drawings, or a picture uploaded to this project.' })
      p.avatarId = Number(c.body.avatarId)
    }
    setRole(c.state, p.id, p.leadAccountId, 1)
    return c.view.project(p)
  },
  deleteProject: (c) => {
    const { state, params, query } = c
    const forever = query.get('enableUndo') === 'false'
    if (forever && state.trash.some((x) => x.project.id === params.projectIdOrKey)) {
      purge(state, params.projectIdOrKey)
      return undefined
    }
    if (!can(state, 'ADMINISTER_PROJECTS', projectOf(c).id, state.me, undefined, true)) requireAccess(state, projectOf(c).id)
    const gone = trash(state, projectOf(c))
    if (forever) {
      forgetProject(state, gone.project.id)
      forgetProjectProperties(state, gone)
    } else state.trash.push(gone)
    return undefined
  },

  createIssue: ({ state, view, body }) => {
    const { sprint, ...input } = body.fields ?? {}
    if (!isObject(input.project)) throw new ApiError(400, '', { project: 'Choose a project.' })
    const project = findProject(state, input.project.id ?? input.project.key)
    requireAccess(state, project.id, 'CREATE_ISSUES')
    if (!input.issuetype) throw new ApiError(400, '', { issuetype: 'Choose an issue type.' })
    const last = lastNumber(state, project.id)
    const time = now()
    const issue: MockIssue = {
      id: newId(state), key: `${project.key}-${last + 1}`, projectId: project.id, typeId: '1', statusId: flowOf(state, project.id).transitions.find((t) => t.type === 'INITIAL')!.toStatusReference, priorityId: defaultPriorityOf(state, project.id).id,
      summary: '', description: null, assignee: null, reporter: state.me, labels: [], components: [], versions: [], fixVersions: [], created: time, updated: time, duedate: null,
      inBacklog: false, notifications: [], comments: [], files: [], changes: [], watches: new Map(), voters: new Set(),
    }
    if (sprint !== undefined) {
      if (typeof sprint !== 'number' || !Number.isInteger(sprint) || sprint <= 0) throw new ApiError(400, '', { sprint: 'Choose a sprint by ID.' })
      requireAccess(state, project.id, 'SCHEDULE_ISSUES')
      const target = state.sprints.find(s => s.id === sprint && s.projectId === project.id)
      if (!target) throw notFound('The sprint')
      if (target.state === 'closed') throw new ApiError(400, '', { sprint: 'A closed sprint can’t take issues.' })
      issue.sprintId = sprint
    }
    applyFields(state, issue, { summary: '', ...input }, body.update, true)
    autoWatch(state, issue, issue.reporter)
    issue.changes = []
    const people = newlyMentioned(state, issue)
    for (const id of people) autoWatch(state, issue, id)
    notify(state, issue, { created: true, assignee: issue.assignee, mentioned: people })
    issue.rank = Math.max(0, ...state.issues.filter((i) => i.projectId === project.id).map(rankOf)) + step
    state.issues.push(issue)
    lastNumber(state, project.id)
    joinFamily(state, issue)
    return { id: issue.id, key: issue.key, self: `${view.api}/issue/${issue.id}` }
  },
  getAutoWatch: ({ state }) => state.autoWatch.get(state.me) ?? true,
  setAutoWatch: ({ state, body }) => {
    if (typeof body !== 'boolean') throw new ApiError(400, 'Send true or false.')
    state.autoWatch.set(state.me, body)
    return undefined
  },
  getVotes: (c) => {
    const issue = issueOf(c)
    const voters = visibleVoters(c.state, issue)
      .sort((a, b) => a.displayName.localeCompare(b.displayName) || a.accountId.localeCompare(b.accountId)).map(c.view.user)
    return { ...c.view.votes(issue), voters }
  },
  addVote: (c) => {
    const issue = issueOf(c)
    refuseArchived(c.state, issue.projectId, issue)
    if (issue.resolutionId || issue.voters.has(c.state.me)) throw new ApiError(400, 'You cannot vote on this issue.')
    if (issue.voters.size >= 50000) throw new ApiError(413, 'This issue has reached the vote limit.')
    issue.voters.add(c.state.me)
    return undefined
  },
  removeVote: (c) => {
    const issue = issueOf(c)
    refuseArchived(c.state, issue.projectId, issue)
    if (issue.resolutionId || !issue.voters.delete(c.state.me)) throw notFound('The vote')
    return undefined
  },
  getIssueWatchers: (c) => {
    const issue = issueOf(c)
    const ids = watcherIds(c.state, issue)
    const watchers = ids.map((id) => c.state.users.find((u) => u.accountId === id)!)
      .sort((a, b) => a.displayName.localeCompare(b.displayName)).map(c.view.userDetails)
    return { ...c.view.watches(issue), watchers }
  },
  addWatcher: (c) => changeWatcher(c, c.body, true),
  removeWatcher: (c) => changeWatcher(c, c.query.getAll('accountId').length === 1 && c.query.get('accountId'), false),
  getIssue: (c) => {
    const issue = issueOf(c)
    return { ...c.view.issue(issue, list(c.query, 'fields')), properties: { inBacklog: isIn(c.state, issue, 'backlog'), listed: isListed(c.state, issue), screen: screen(c.state, issue.projectId, issue.typeId), ...archiveOf(c.state, issue, c.view) } }
  },
  editIssue: (c) => {
    const issue = issueOf(c)
    const input = { ...c.body.fields }
    const keys = Object.keys({ ...input, ...c.body.update })
    requireAccess(c.state, issue.projectId, keys.length === 1 && keys[0] === 'assignee' ? 'ASSIGN_ISSUES' : 'EDIT_ISSUES', issue)
    applyFields(c.state, issue, input, c.body.update)
    if (seesIssue(c.state, issue) && c.query.get('returnIssue') === 'true') return Response.json({ ...c.view.issue(issue), properties: { inBacklog: isIn(c.state, issue, 'backlog'), listed: isListed(c.state, issue), screen: screen(c.state, issue.projectId, issue.typeId) } })
    return undefined
  },
  deleteIssue: (c) => {
    requireAccess(c.state, issueOf(c).projectId, 'DELETE_ISSUES', issueOf(c))
    deleteFamily(c.state, issueOf(c), c.query.get('deleteSubtasks') === 'true')
    return undefined
  },
  assignIssue: (c) => {
    requireAccess(c.state, issueOf(c).projectId, 'ASSIGN_ISSUES', issueOf(c))
    const issue = issueOf(c)
    const before = { ...issue }
    assign(c.state, issue, c.body.accountId ?? null)
    announce(c.state, issue, before, record(c.state, issue, before))
    return undefined
  },
  getEditIssueMeta: (c) => {
    const i = issueOf(c)
    return { fields: Object.fromEntries(form(c.state, c.view, i.projectId, i.typeId, 'edit', undefined, i).map((f) => [f.key, f])) }
  },
  getCreateIssueMetaIssueTypes: (c) => {
    const { id } = projectOf(c)
    const { values, startAt, maxResults, total } = page(c.query, typesOf(c.state, id).map((t) => c.view.issueType(t.id)))
    return { issueTypes: values, startAt, maxResults, total, defaultIssueTypeId: typeScheme(c.state, id).default ?? typesOf(c.state, id).find((t) => t.level > -1)!.id }
  },
  getCreateIssueMetaIssueTypeId: (c) => {
    const project = projectOf(c)
    if (!typesOf(c.state, project.id).some((t) => t.id === c.params.issueTypeId)) throw notFound('The issue type')
    const { values, startAt, maxResults, total } = page(c.query, form(c.state, c.view, project.id, c.params.issueTypeId!, 'create').map((f) => ({ ...f, fieldId: f.key })))
    return { fields: values, startAt, maxResults, total }
  },

  getAttachmentMeta: () => ({ enabled: true, uploadLimit: 25 << 20 }),
  addAttachment: (c) => {
    const issue = issueOf(c)
    requireAccess(c.state, issue.projectId, 'CREATE_ATTACHMENTS', issue)
    const files = c.files
    if (!files?.length) throw new ApiError(400, 'Send at least one file in a form field named file.')
    if (files.length > 20 || files.some(f => f.data.length > 25 << 20)) throw new ApiError(413, 'Send up to 20 files of at most 25 MiB each.')
    // Like the server, `room` says whether any is left. The web app reads it.
    const left = room(c.state, issue.projectId)
    if (left === 0) throw new ApiError(413, 'This project has no room for more files. Delete some, or ask a server administrator for more room.', { room: 'none' })
    if (left !== undefined && files.reduce((sum, f) => sum + f.data.length, 0) > left) throw new ApiError(413, 'These files don’t fit in the room that this project has left. Send fewer or smaller files, or ask a server administrator for more room.', { room: 'some' })
    const added = files.map((f) => ({ id: newId(c.state), author: c.state.me, created: now(), ...f }))
    issue.files.push(...added)
    issue.changes.push({ id: newId(c.state), author: c.state.me, created: now(), items: added.map((f) => ({ field: 'attachment', from: '', to: f.name, toId: f.id })) })
    issue.updated = now()
    return added.map(c.view.file)
  },
  getAttachment: (c) => {
    const { file } = fileOf(c)
    return { ...c.view.file(file), id: Number(file.id), author: c.view.user(c.state.users.find((u) => u.accountId === file.author)!) }
  },
  getAttachmentContent: (c) => {
    const { file } = fileOf(c)
    const image = pictureTypes.includes(file.type)
    return new Response(file.data as Uint8Array<ArrayBuffer>, { headers: {
      'Content-Type': image ? file.type : 'application/octet-stream',
      'Content-Disposition': `${image ? 'inline' : 'attachment'}; filename*=utf-8''${encodeURIComponent(file.name)}`,
    } })
  },
  // As large as the picture itself, because the mock has nothing to shrink it with.
  getAttachmentThumbnail: (c) => {
    const { file } = fileOf(c)
    if (!pictureTypes.includes(file.type)) throw new ApiError(404, 'This file has no thumbnail.')
    return new Response(file.data as Uint8Array<ArrayBuffer>, { headers: { 'Content-Type': file.type, 'Cache-Control': 'private, no-cache' } })
  },
  removeAttachment: (c) => {
    const { issue, file } = fileOf(c)
    if (!can(c.state, 'DELETE_ALL_ATTACHMENTS', issue.projectId, c.state.me, issue)) requireAccess(c.state, issue.projectId, file.author === c.state.me ? 'DELETE_OWN_ATTACHMENTS' : 'DELETE_ALL_ATTACHMENTS', issue)
    issue.files = issue.files.filter((f) => f !== file)
    issue.changes.push({ id: newId(c.state), author: c.state.me, created: now(), items: [{ field: 'attachment', from: file.name, to: '', fromId: file.id }] })
    issue.updated = now()
    return undefined
  },
  getComments: (c) => {
    const issue = issueOf(c)
    const seen = issue.comments.filter((x) => seesComment(c.state, issue, x))
    const { values, startAt, maxResults, total } = page(c.query, (c.query.get('orderBy') === '-created' ? seen.toReversed() : seen).map((x) => c.view.comment(issue, x)))
    return { comments: values, startAt, maxResults, total }
  },
  addComment: (c) => {
    const issue = issueOf(c)
    requireAccess(c.state, issue.projectId, 'ADD_COMMENTS', issue)
    const input = newComment(c.state, issue, c.body)
    checkPictures(issue, 'body', input.body)
    const comment = addComment(c.state, issue, input)
    notify(c.state, issue, { commentId: comment.id, inComment: mentioned(comment.body) })
    if (!comment.limit) issue.updated = comment.created
    return c.view.comment(issue, comment)
  },
  getComment: (c) => c.view.comment(issueOf(c), commentOf(c)),
  updateComment: (c) => {
    const issue = issueOf(c)
    const comment = commentOf(c)
    requireAccess(c.state, issue.projectId, 'EDIT_OWN_COMMENTS', issue)
    if (comment.author !== c.state.me) throw new ApiError(403, 'Only its author can edit a comment.')
    const { body, limit } = newComment(c.state, issue, c.body, comment)
    checkPictures(issue, 'body', body, comment.body)
    const people = mentioned(body, comment.body)
    const open = !comment.limit || limit === null
    comment.body = body
    if (limit !== undefined) {
      forget(c.state, issue, comment.id)
      comment.limit = limit ?? undefined
      forget(c.state, issue, comment.id)
    }
    for (const id of people) if (seesComment(c.state, issue, comment, id)) autoWatch(c.state, issue, id)
    notify(c.state, issue, { commentId: comment.id, inComment: people, edited: true })
    comment.updated = now()
    if (open) issue.updated = comment.updated
    return c.view.comment(issue, comment)
  },
  deleteComment: (c) => {
    const issue = issueOf(c)
    const comment = commentOf(c)
    if (!can(c.state, 'DELETE_ALL_COMMENTS', issue.projectId, c.state.me, issue)) requireAccess(c.state, issue.projectId, comment.author === c.state.me ? 'DELETE_OWN_COMMENTS' : 'DELETE_ALL_COMMENTS', issue)
    issue.comments = issue.comments.filter((x) => x !== comment)
    forgetProperties(c.state, `comment:${comment.id}`)
    issue.notifications = issue.notifications.filter((n) => n.commentId !== comment.id)
    if (!comment.limit) issue.updated = now()
    return undefined
  },
  getCommentVisibilityChoices: (c) => choices(c.state, issueOf(c)).map((limit) => readers(c.state, limit)),
  getChangeLogs: (c) => page(c.query, historyOf(c, issueOf(c))),

  getTransitions: (c) => {
    const issue = issueOf(c)
    for (const [key, value] of c.query) {
      if (c.query.getAll(key).length !== 1 || !(key === 'transitionId' || (key === 'expand' && value === 'transitions.fields')
        || (['skipRemoteOnlyCondition', 'sortByOpsBarAndStatus', 'includeUnavailableTransitions'].includes(key) && ['true', 'false'].includes(value)))) {
        throw new ApiError(400, 'Unsupported transition query.')
      }
    }
    return {
      transitions: offered(c.state, issue)
        .filter((s) => (!c.query.has('transitionId') || s.id === c.query.get('transitionId')))
        .map((s) => ({ id: s.id, name: s.name, to: c.view.status(s.toStatusReference), hasScreen: !!s.transitionScreen, isGlobal: s.type === 'GLOBAL', isInitial: false, isAvailable: true, isConditional: !!s.conditions, ...(c.query.has('expand') && {
          fields: s.transitionScreen ? Object.fromEntries(form(c.state, c.view, issue.projectId, issue.typeId, 'edit', s.transitionScreen.parameters.screenId, issue, categoryOf(c.state, s.toStatusReference).key === 'done').map(f => [f.key, f])) : {},
        }) })),
    }
  },
  getUnavailableMoves: (c) => ({
    moves: unavailable(c.state, issueOf(c)).map((m) => ({ id: m.id, name: m.name, to: c.view.status(m.toStatusReference), needs: m.needs })),
  }),
  doTransition: (c) => {
    const issue = issueOf(c)
    const { transition, ...rest } = c.body ?? {}
    if (typeof transition?.id !== 'string' || Object.entries(rest).some(([key, value]) => !['fields', 'update'].includes(key) || (value != null && (!isObject(value) || Array.isArray(value))))
      || (c.query.size && (c.query.size !== 1 || !['true', 'false'].includes(c.query.get('preferFieldAssociatedErrors') ?? '')))) {
      throw new ApiError(400, '', { transition: 'Send a transition ID and optional field changes.' })
    }
    requireAccess(c.state, issue.projectId, 'TRANSITION_ISSUES', issue)
    const next = offered(c.state, issue).find((s) => s.id === c.body.transition?.id)
    if (!next) throw new ApiError(400, '', { transition: 'Choose an available transition.' })
    const { comment: comments, ...update } = c.body.update ?? {}
    applyFields(c.state, issue, c.body.fields ?? {}, update, false, next, comments && commentOnMove(c.state, issue, comments))
    return undefined
  },

  parseJqlQueries: ({ body, state, query }) => {
    if (!body.queries?.length || body.queries.length > 100 || body.queries.includes('')) throw new ApiError(400, 'Invalid queries.')
    const validation = query.get('validation') ?? 'strict'
    if (!['strict', 'none', 'warn'].includes(validation)) throw new ApiError(400, 'Invalid validation mode.')
    const custom = catalog(state)
    return { queries: body.queries.map((query) => {
      if (validation === 'none') return { query, structure: parse(query, state, false, custom) }
      try {
        return { query, structure: parse(query, state, true, custom) }
      } catch (error) {
        if (validation !== 'warn' || !(error instanceof ApiError)) throw error
        return { query, structure: parse(query, state, false, custom), warnings: [error.message] }
      }
    }) }
  },
  getAutoComplete: ({ state }) => reference(state),
  getFieldAutoCompleteForQueryString: ({ state, query }) => suggestions(state, query),
  searchAndReconsileIssuesUsingJql: ({ state, view, query }) => {
    const { issues, ...rest } = tokenPage(search(state, query.get('jql')), query.get('nextPageToken'), query.get('maxResults'))
    const fields = list(query, 'fields')
    return { ...rest, issues: issues.map((i) => fields.length ? view.issue(i, fields) : { id: i.id }) }
  },
  searchAndReconsileIssuesUsingJqlPost: ({ state, view, body }) => {
    const { issues, ...rest } = tokenPage(search(state, body.jql), body.nextPageToken, body.maxResults)
    return { ...rest, issues: issues.map((i) => body.fields?.length ? view.issue(i, body.fields) : { id: i.id }) }
  },
  countIssues: ({ state, body }) => ({ count: search(state, body.jql).length }),

  ...countHandlers,
  ...dashboardHandlers,
  ...bulkHandlers,
  ...moveHandlers({
    find: findIssue, record, toTheEnd, flowOf, submit: (c, ids, apply) => submit(c, 'move', ids, apply, c.body.sendBulkNotification !== false),
    required: (state, project, type) => screen(state, project, type, undefined, 'create').filter(f => f.create && f.required).map(f => f.key),
    setFields: (state, issue, input) => applyFields(state, issue, input),
  }),
  ...archiveHandlers(findIssue, record, toTheEnd, (c, ids, apply) => submit(c, 'archive', ids, apply)),
  ...filterHandlers(columnNames),

  ...fieldHandlers((view, state) => [...editableFields(state, view, []), ...readOnlyFields].map((f) => ({
    id: f.key, key: f.key, name: f.name, schema: f.schema,
  }))),
  getFields: ({ view, state }) => [
    ...[...editableFields(state, view, []), ...readOnlyFields].map((f) => ({
      id: f.key, key: f.key, name: f.name, custom: false, navigable: true, schema: f.schema,
    })),
    ...activeFields(state).map(details),
  ],
  getIssueAllTypes: ({ state, view }) => visibleTypes(state).map((t) => view.issueType(t.id)),
  ...priorityHandlers(admin, page, record),
  ...issueTypeHandlers(admin, page, record),
  ...projectDetailHandlers,
  ...resolutionHandlers(admin, page, record),
  ...componentHandlers(record),
  ...workHandlers(issueOf, limitOf, commentBody),
  ...versionHandlers(record),
  ...webLinkHandlers(issueOf),
  ...propertyHandlers(findIssue),
  ...linkHandlers(findIssue, (state, issue, input) => {
    requireAccess(state, issue.projectId, 'ADD_COMMENTS', issue)
    const comment = addComment(state, issue, newComment(state, issue, input))
    notify(state, issue, { commentId: comment.id, inComment: mentioned(comment.body) })
  }),
  getStatuses: ({ state, view }) => state.statuses.map((s) => view.status(s.id)),
  getStatusCategories: ({ view }) => statusCategories.map((c) => view.category(c.id)),
  getAllStatuses: (c) => {
    const { id } = projectOf(c)
    return typesOf(c.state, id).map((t) => ({ id: t.id, name: t.name, self: `${c.view.api}/issuetype/${t.id}`, subtask: t.level === -1, statuses: flowOf(c.state, id, t.id).statuses.map(s => c.view.status(s.statusReference)) }))
  },
  getAllLabels: ({ state, query }) => page(query, [...new Set(state.issues.filter(i => isFound(state, i)).flatMap((i) => i.labels))].sort()),

  getUser: ({ state, view, query }) => {
    const person = visibleUsers(state).find((u) => u.accountId === query.get('accountId'))
    if (!person) throw notFound('The user')
    return view.user(person)
  },
  findUsers: ({ state, view, query }) => page(query, people(state, query)).values.map(view.user),
  findAssignableUsers: ({ state, view, query }) => {
    const issueIdOrKey = query.get('issueKey') || query.get('issueId')
    const issue = issueIdOrKey ? issueOf({ state, query, params: { issueIdOrKey } }) : undefined
    const project = issue?.projectId ?? findProject(state, query.get('project')).id
    const found = people(state, query).filter((u) => can(state, 'ASSIGNABLE_USER', project, u.accountId) && (!issue || seesIssue(state, { ...issue, assignee: u.accountId }, u.accountId)))
    return page(query, found).values.map(view.user)
  },
  findUsersWithBrowsePermission: ({ state, view, query }) => {
    const sees = mentionPlace(state, query)
    return page(query, people(state, query).filter((u) => u.emailAddress && sees(u.accountId))).values.map(view.user)
  },
  findGroupsToMention: ({ state, query }) => {
    const sees = mentionPlace(state, query)
    const found = mentionable(state, sees.project).filter((g) => matches(query.get('query'), g.name)).sort((a, b) => a.name.localeCompare(b.name))
    return page(query, found).values.map((g) => ({ groupId: g.groupId, name: g.name, tooLarge: !groupReaders(state, g, sees) }))
  },
  bulkGetUsers: ({ state, view, query }) => {
    const ids = query.getAll('accountId')
    if (!ids.length) throw new ApiError(400, 'accountId is missing.')
    const { values, ...rest } = page(query, visibleUsers(state).filter((u) => ids.includes(u.accountId)))
    return { ...rest, values: values.map(view.user) }
  },
  getAllUsers: ({ state, view, query }) => page(query, visibleUsers(state)).values.map(view.user),
  ...groupHandlers,
  ...provisioningHandlers,
  bulkGetGroups: ({ state, view, query }) => {
    const [ids, names] = [query.getAll('groupId'), query.getAll('groupName')]
    const wanted = state.groups.filter((g) => (!ids.length && !names.length) || ids.includes(g.groupId) || names.includes(g.name))
    return page(query, wanted.sort((a, b) => a.name.localeCompare(b.name)).map(view.group))
  },
  getUsersFromGroup: ({ state, view, query }) => {
    admin(state)
    const group = findGroup(state, query.get('groupId'), query.get('groupname'))
    const members = state.users.filter((u) => inGroup(state, group, u.accountId) || query.get('includeInactiveUsers') === 'true' && group.members.has(u.accountId))
    return page(query, members.filter((u) => u.active || query.get('includeInactiveUsers') === 'true').map(view.userDetails))
  },
  getAllPermissions,
  getBulkPermissions,
  getMyPermissions: ({ state, query }) => {
    const context = [...query].filter(([key]) => key !== 'permissions')
    if (!context.length) return mine(state, query)
    const [key, value] = context[0]!
    if (context.length !== 1 || !value) throw new ApiError(400, 'Choose one project or issue.')
    if (key === 'projectId' || key === 'projectKey') return mine(state, query, findProject(state, value.toUpperCase()).id)
    if (key === 'issueId' || key === 'issueKey') {
      const issue = issueOf({ state, query, params: { issueIdOrKey: value } })
      return mine(state, query, issue.projectId, issue)
    }
    throw new ApiError(400, 'Choose a project or issue.')
  },

  createUser: ({ state, view, body }) => {
    if (body.password !== undefined || !body.products) throw new ApiError(400, 'Send products and omit password.')
    return view.user(addUser(state, body.displayName ?? 'User', body.emailAddress))
  },
  ...roleHandlers,
  ...trashHandlers,
  ...fileHandlers,
  ...schemeHandlers,
  ...notificationSchemeHandlers,
  ...securityHandlers,
  ...peopleOperations,
  findUsersWithAllPermissions: ({ state, query, view }) => {
    if (query.has('issueKey') === query.has('projectKey')) throw new ApiError(400, 'Choose a project or issue.')
    const issue = query.has('issueKey') ? findIssue(state, query.get('issueKey')!) : undefined
    if (query.has('issueKey') && !issue) throw notFound('The issue')
    const id = issue?.projectId ?? findProject(state, query.get('projectKey')).id
    requireAccess(state, id)
    const need = permissionKeys((query.get('permissions') ?? '').split(','))
    const found = activePeople(state, query).filter(u => (!issue || seesIssue(state, issue, u.accountId)) && need.every(k => can(state, k, id, u.accountId, issue)))
    return operationPage(query, found.slice(0, 1000), 1000).values.map(view.user)
  },
  getProjectRoles: (c) => {
    const { id } = projectOf(c)
    return Object.fromEntries(c.state.roles.map((r) => [r.name, `${c.view.api}/project/${id}/role/${r.id}`]))
  },
  getProjectRole: (c) => c.view.role(projectOf(c).id, Number(c.params.id)),
  addActorUsers: (c) => {
    requireAccess(c.state, projectOf(c).id)
    const { id } = projectOf(c)
    const roleId = Number(c.params.id)
    c.view.role(id, roleId)
    const { user = [], group = [], groupId = [] } = c.body
    if (!user.length && !group.length && !groupId.length) throw new ApiError(400, 'Choose a person or a group.')
    const chosen = [...groupId.map((x) => findGroup(c.state, x)), ...group.map((x) => findGroup(c.state, null, x))]
    for (const accountId of user) {
      userOf(c.state, accountId)
      if (projectOf(c).leadAccountId === accountId && roleId !== 1) throw new ApiError(400, 'The lead must be an administrator.')
    }
    for (const accountId of user) setRole(c.state, id, accountId, roleId)
    for (const g of chosen) c.state.projectGroups.set(`${id}/${g.groupId}`, roleId)
    return c.view.role(id, roleId)
  },
  deleteActor: (c) => {
    requireAccess(c.state, projectOf(c).id)
    if (c.query.has('group') || c.query.has('groupId')) {
      const key = `${projectOf(c).id}/${findGroup(c.state, c.query.get('groupId'), c.query.get('group')).groupId}`
      if (c.state.projectGroups.get(key) !== Number(c.params.id)) throw notFound('The group')
      c.state.projectGroups.delete(key)
      return undefined
    }
    if (c.query.get('user') === projectOf(c).leadAccountId) throw new ApiError(400, 'Choose a person other than the lead.')
    if (!c.state.roleMembers.delete(`${projectOf(c).id}/${c.params.id}/${c.query.get('user')}`)) throw notFound('The role member')
    return undefined
  },

  getAllBoards: ({ state, view, query }) => {
    const wanted = query.get('projectKeyOrId')
    const projectId = (key: string) => state.projects.find((p) => p.key === key || p.id === key || p.formerKeys?.includes(key))?.id
    const project = wanted && projectId(wanted)
    const location = query.get('projectLocation')
    const located = location && projectId(location)
    const types = list(query, 'projectTypeLocation')
    const other = query.has('accountIdLocation') || (!!types.length && !types.includes('software'))
    const negate = query.get('negateLocationFiltering') === 'true' && !!(location || other || types.length)
    const order = query.get('orderBy')?.trim() || 'name'
    if (!['name', '+name', '-name'].includes(order)) throw new ApiError(400, 'Choose a board name order.')
    const found = state.boards.filter((b) => can(state, 'BROWSE_PROJECTS', b.projectId) && (wanted ? project === b.projectId : !state.projects.some((p) => p.id === b.projectId && p.archived))
      && ((!other && (!location || located === b.projectId)) !== negate) && matches(query.get('name'), boardName(state, b))
      && (!query.has('type') || query.get('type') === boardType(state, b)) && (!query.has('filterId') || fromFilter(state, b, query.get('filterId')!)))
    found.sort((a, b) => (order === '-name' ? -1 : 1) * boardName(state, a).localeCompare(boardName(state, b)) || a.id - b.id)
    return page(query, found.map(view.board))
  },
  ...boardHandlers,
  getBoardByFilterId: ({ state, view, params, query }) => {
    if (!/^[1-9]\d*$/.test(params.filterId!)) throw new ApiError(400, 'Choose a filter by ID.')
    const found = state.boards.filter((b) => can(state, 'BROWSE_PROJECTS', b.projectId) && !state.projects.some((p) => p.id === b.projectId && p.archived) && fromFilter(state, b, params.filterId!))
    return page(query, found.map(view.board).map(({ id, self, name }) => ({ id, self, name })).sort((a, b) => a.name.localeCompare(b.name) || a.id - b.id))
  },
  getAllQuickFilters: (c) => page(c.query, readableQuick(c)),
  getProjects: (c) => {
    const board = boardOf(c)
    const { id, key, name, self, simplified, projectTypeKey } = c.view.project(c.state.projects.find((p) => p.id === board.projectId)!)
    return page(c.query, [{ id, key, name, self, simplified, projectTypeKey }])
  },
  getProjectsFull: (c) => {
    const board = boardOf(c)
    return page(c.query, [{ ...c.view.project(c.state.projects.find((p) => p.id === board.projectId)!), isPrivate: true }])
  },
  getReportsForBoard: (c) => {
    const board = boardOf(c)
    const { self, location, type } = c.view.board(board)
    const base = self.split('/rest/')[0] + '/projects/' + location.projectKey
    const reports = [{ key: 'status-history', url: base + '/reports' }]
    if (type === 'scrum') reports.push({ key: 'velocity', url: base + '/reports' }, { key: 'sprint', url: base + '/sprints' })
    return { reports }
  },
  getFeaturesForBoard: (c) => {
    const b = boardOf(c)
    const keys = ['BOARD', 'BACKLOG', 'SPRINTS', 'REPORTS', 'ESTIMATION', 'RELEASES'] as const
    return { features: keys.map((key) => ({
      boardId: b.id, boardFeature: key, featureId: key, featureType: key === 'ESTIMATION' ? 'ESTIMATION' : 'BASIC', toggleLocked: true,
      state: key === 'SPRINTS' && !hasSprints(c.state, b.projectId) || key === 'ESTIMATION' && !estimateField(c.state, b.projectId) ? 'DISABLED' : 'ENABLED',
    })) }
  },
  getApproximateIssueCountForBoard: (c) => ({ count: boardIssues(c, 'board', undefined, true).issues.length }),
  getApproximateIssueCountForBacklog: (c) => ({ count: boardIssues(c, 'backlog', undefined, true).issues.length }),
  getBoardIssuesForSprintJSIS: (c) => {
    const { issues, ...rest } = boardIssues(c, sprintOf(c))
    return { ...rest, issues: issues.map((i) => c.view.issue(i, list(c.query, 'fields'))) }
  },
  moveIssuesToBacklog: (c) => rankIssues(c, 'backlog'),
  getBoard: (c) => c.view.board(boardOf(c)),
  getBoardColumns: (c) => {
    const { state, view } = c
    const board = boardIn(c)
    const id = board.projectId
    const counts: Record<string, number> = {}
    const all = can(state, 'TRANSITION_ISSUES', id)
    const ids: string[] = []
    const shown = boardColumns(state, board)
    const rest = { automatic: !board.columns, columns: shown, statuses: columns(state, id).map((x) => view.status(x.id)) }
    let fits: ReturnType<typeof fitsBoard>
    try {
      fits = fitsBoard(state, board)
    } catch {
      return { ...rest, counts, filter: 'unknown' as const }
    }
    const shows = (i: MockIssue) => isIn(state, i, 'board') && fits(i)
    for (const i of state.issues) {
      if (i.projectId !== id || !seesIssue(state, i) || !shows(i)) continue
      counts[i.statusId] = (counts[i.statusId] ?? 0) + 1
      if (!all && can(state, 'TRANSITION_ISSUES', id, state.me, i)) ids.push(i.id)
    }
    const sums = estimates(state, id, (i) => {
      const at = shows(i) ? shown.findIndex((x) => x.statuses.includes(i.statusId)) : -1
      return at < 0 ? undefined : String(at)
    })
    return { ...rest, counts, transitionIssueIds: ids.length ? ids : undefined, estimates: sums, ...(board.jql && { filter: 'works' as const }) }
  },
  getColumnIssues: (c) => {
    const statuses = c.query.getAll('status')
    if (!statuses.length || statuses.some((id) => !/^[1-9]\d*$/.test(id))) throw new ApiError(400, 'Name at least one status by its ID.')
    const { issues, ...rest } = boardIssues(c, 'board', statuses)
    return { ...rest, issues: issues.map((i) => c.view.issue(i, list(c.query, 'fields'))) }
  },
  setBoardColumns: (c) => {
    const { state, body } = c
    const board = boardIn(c)
    const id = board.projectId
    if (!can(state, 'ADMINISTER_PROJECTS', id)) throw new ApiError(403, 'You don’t have permission to make this change.')
    if (body.seen && (body.seen.automatic === !!board.columns || JSON.stringify(body.seen.columns.map((x) => [x.name, x.statuses, x.min, x.max]))
      !== JSON.stringify(boardColumns(state, board).map((x) => [x.name, x.statuses, x.min, x.max])))) throw new ApiError(409, 'The columns changed.')
    const names = body.columns.map((x) => x.name.trim().toLowerCase())
    const used = body.columns.flatMap((x) => x.statuses)
    const known = columns(state, id).map((x) => x.id)
    if (names.length > 50 || names.some((n) => !n || [...n].length > 60) || new Set(names).size < names.length
      || new Set(used).size < used.length || used.some((x) => !known.includes(x))) throw new ApiError(400, '', { columns: 'Check the names and statuses.' })
    for (const { min, max } of body.columns) {
      if (min != null && (!Number.isInteger(min) || min < 0 || min > 1000000)
        || max != null && (!Number.isInteger(max) || max < 1 || max > 1000000 || min != null && min > max)) {
        throw new ApiError(400, '', { columns: 'Check the column limits.' })
      }
    }
    board.columns = names.length ? body.columns.map((x) => ({ name: x.name.trim(), statuses: [...x.statuses], min: x.min ?? undefined, max: x.max ?? undefined })) : undefined
    return undefined
  },
  getConfiguration: (c) => {
    const board = boardOf(c)
    const { id, self, name, type, location } = c.view.board(board)
    const groups = boardColumns(c.state, board)
    const constraintType = groups.some((x) => x.min !== undefined || x.max !== undefined) ? 'issueCount' : 'none'
    const field = estimateField(c.state, board.projectId)
    const estimation = field ? { type: 'field', field: { fieldId: field.id, displayName: field.name } } : type === 'scrum' ? { type: 'none' } : undefined
    return {
      id, self, name, type, location: { type: 'project', projectKeyOrId: location.projectKey }, ...(estimation && { estimation }),
      columnConfig: { constraintType, columns: groups.map((x) => ({ ...x, statuses: x.statuses.map((id) => ({ id, self: `${c.view.api}/status/${id}` })) })) },
    }
  },
  getIssuesForBoardJSIS: (c) => {
    const { issues, ...rest } = boardIssues(c, 'board')
    return { ...rest, issues: issues.map((i) => c.view.issue(i, list(c.query, 'fields'))) }
  },
  getIssuesForBacklogJSIS: (c) => {
    const { issues, ...rest } = boardIssues(c, 'backlog')
    return { ...rest, issues: issues.map((i) => c.view.issue(i, list(c.query, 'fields'))) }
  },
  getIssuesForSprintJSIS: (c) => {
    const { issues, ...rest } = boardIssues(c, sprintOf(c))
    return { ...rest, issues: issues.map((i) => c.view.issue(i, list(c.query, 'fields'))) }
  },
  rankIssues: (c) => rankIssues(c),
  moveIssuesToBacklogForBoard: (c) => rankIssues(c, 'backlog'),
  moveIssuesToBoard: (c) => rankIssues(c, 'board'),
  moveIssuesToSprintAndRank: (c) => rankIssues(c, sprintOf(c)),
  ...sprintHandlers(record),
  ...reportHandlers,
  ...epicHandlers(findIssue, record, boardOf, (state, project) => state.issues.filter((i) => i.projectId === project).sort((a, b) => rankOf(a) - rankOf(b))),
  ...estimateHandlers(issueOf, applyFields),
}

function boardColumns(state: State, board: MockBoard): components['schemas']['BoardColumn'][] {
  const all = columns(state, board.projectId)
  return board.columns?.map((x) => ({ ...x, statuses: all.map((y) => y.id).filter((id) => x.statuses.includes(id)) }))
    ?? all.map((x) => ({ name: x.name, statuses: [x.id] }))
}

function commentBody({ body, ...rest }: { body?: unknown }): Doc {
  const other = Object.keys(rest)[0]
  if (other) throw new ApiError(400, '', { [other]: 'This field doesn’t exist or can’t be set.' })
  if (!isObject(body) || body.type !== 'doc' || !Array.isArray(body.content) || isBlank(body as unknown as Doc)) throw new ApiError(400, '', { body: 'Enter a comment.' })
  return body as unknown as Doc
}

type NewComment = { body: Doc; limit?: MockComment['limit'] | null }
/** What the viewer can limit a comment to. */
const choices = (state: State, issue: MockIssue) => [
  ...new Map(rolesOf(state, issue.projectId, state.me).map((r) => [r.id, { type: 'role' as const, value: String(r.id) }])).values(),
  ...groupsOf(state, state.me).map((g) => ({ type: 'group' as const, value: g.groupId })),
]
/** Reads a comment. Its limit is null for everyone, and undefined when nothing changes. */
function newComment(state: State, issue: MockIssue, { visibility, ...rest }: { body?: unknown; visibility?: unknown }, before?: MockComment): NewComment {
  return { body: commentBody(rest), limit: limitOf(state, issue, visibility, before) }
}

function limitOf(state: State, issue: MockIssue, visibility: unknown, before?: Pick<MockComment, 'limit'>) {
  if (visibility === undefined) return
  if (visibility === null) return null
  const refuse = (message: string) => new ApiError(400, '', { visibility: message })
  if (!isObject(visibility) || !['role', 'group'].includes(String(visibility.type)) || Object.keys(visibility).some((k) => !['type', 'value', 'identifier'].includes(k))) throw refuse('Send a type with a value or an identifier.')
  const same = (limit: NonNullable<MockComment['limit']>) => {
    const has = readers(state, limit)
    const equal = (sent: unknown, own?: string | null) => !sent || String(sent).toLowerCase() === own?.toLowerCase()
    return has.type === visibility.type && equal(visibility.value, has.value) && equal(visibility.identifier, has.identifier) && (!!(visibility.value || visibility.identifier) || !has.value)
  }
  if (before?.limit && same(before.limit)) return
  const limit = choices(state, issue).find(same)
  if (!limit) throw refuse('Choose a role that you have or a group that you are in.')
  return limit
}

function commentOnMove(state: State, issue: MockIssue, operations: { add?: unknown }[]) {
  const refuse = (comment: string) => new ApiError(400, '', { comment })
  const add = Array.isArray(operations) && operations.length === 1 && operations[0]?.add
  if (!isObject(add)) throw refuse('Add one comment.')
  if (!can(state, 'ADD_COMMENTS', issue.projectId, state.me, issue)) throw refuse('You cannot comment on this issue.')
  try {
    return newComment(state, issue, add)
  } catch {
    throw refuse('Check the comment and who can read it.')
  }
}

/** Who can see the issue, or else the project, that a text is in. Only people who can see it themselves get an answer. */
function mentionPlace(state: State, query: URLSearchParams) {
  const issueIdOrKey = query.get('issueKey')
  if (!issueIdOrKey && !query.get('projectKey')) throw new ApiError(400, 'Send issueKey or projectKey.')
  const issue = issueIdOrKey ? issueOf({ state, query, params: { issueIdOrKey } }) : undefined
  const project = issue?.projectId ?? findProject(state, query.get('projectKey')).id
  return Object.assign((id: string) => (issue ? seesIssue(state, issue, id) : canWatch(state, project, id)), { project })
}
function people(state: State, query: URLSearchParams) {
  return visibleUsers(state).filter((u) => u.active && (!query.has('accountId') || u.accountId === query.get('accountId')) &&
    matches(query.get('query'), u.displayName, state.admins.has(state.me) ? u.emailAddress : ''))
}
