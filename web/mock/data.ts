import { initialLists } from './fieldSchemes.ts'
// Made-up data for the mock server. Everyone and everything here is invented.
import type { components } from '../src/api/schema'
import type { MockComponent } from './components.ts'
import type { MockVersion } from './versions.ts'
import { existsFor } from './contexts.ts'
import type { MockField } from './fields.ts'
import { initialScreens } from './screens.ts'
import type { Trashed } from './trash.ts'
import { initialRules } from './automation.ts'
import { initialAudit } from './administration.ts'
import { initialPrograms } from './oauth.ts'
import { initialWebhooks } from './webhooks.ts'

export interface MockUser {
  accountId: string
  displayName: string
  emailAddress: string
  active: boolean
}
export interface MockToken {
  id: string
  name: string
  created: string
  lastUsed: string | null
}
export interface MockProject {
  id: string
  key: string
  formerKeys?: string[]
  name: string
  description: string
  leadAccountId: string
  archived?: MockArchive
  /** A fixed drawing from 1, or an uploaded picture from 10000. Without one, 1. */
  avatarId?: number
  categoryId?: string
}
/** A picture uploaded to a project, issue type or priority, as it came. */
export type MockAvatar = { id: number; kind: string; owner: string; type: string; data: Uint8Array }
export type MockCategory = { id: string; name: string; description: string }
/** Who archived something, and when. */
export type MockArchive = { by: string; date: string }
export interface MockFile {
  id: string
  author: string
  name: string
  type: string
  created: string
  data: Uint8Array
}
export interface MockWork extends Omit<MockComment, 'body'> {
  body?: Doc
  editor: string
  started: string
  seconds: number
  deleted?: boolean
}
export interface MockComment {
  id: string
  author: string
  body: Doc
  created: string
  updated: string
  /** Without a value when its role or group was deleted. */
  limit?: { type: 'role' | 'group'; value?: string }
  /** The rule that wrote it. */
  rule?: string
}
export interface MockChange {
  id: string
  author: string
  created: string
  /** `linked` is the ID of another issue that the texts name. */
  items: { field: string; name?: string; from: string; to: string; fromId?: string; toId?: string; linked?: string }[]
  /** The rule that did it. */
  rule?: string
}
export interface MockDevice {
  id: string
  accountId: string
  name: string
  created: string
  current: boolean
}

export interface MockNotification {
  bulkIds?: string[]
  id: string
  recipient: string
  actor: string
  kind: 'assignment' | 'comment' | 'status' | 'mention' | 'rule' | 'message' | 'update'
  /** What happened, for the kind update. */
  event?: components['schemas']['GidoraNotification']['event']
  ruleName?: string
  projectKey?: string
  message?: string
  created: string
  read: boolean
  changeId?: string
  commentId?: string
  workId?: string
}
export interface MockIssue {
  webLinks?: (components['schemas']['RemoteIssueLinkRequest'] & { id: number; self: string })[]
  /** The IDs of its components. */
  work?: MockWork[]
  original?: number
  remaining?: number
  components: string[]
  /** The IDs of the versions that it affects. */
  versions: string[]
  /** The IDs of the versions that fix it. */
  fixVersions: string[]
  /** Its numbers in other projects, for old keys. */
  former?: { project: string; number: number }[]
  /** The ID of the issue above it. */
  parent?: string
  level?: string
  archived?: MockArchive
  notifications: MockNotification[]
  custom?: Record<string, unknown[]>
  /** Choices that later projects don't have, by the project that it had them in. */
  aside?: Record<string, Record<string, unknown[]>>
  rank?: number
  id: string
  key: string
  projectId: string
  typeId: string
  statusId: string
  resolutionId?: string
  priorityId: string
  summary: string
  description: Doc | null
  assignee: string | null
  voters: Set<string>
  watches: Map<string, boolean>
  reporter: string
  labels: string[]
  created: string
  updated: string
  duedate: string | null
  inBacklog: boolean
  sprintId?: number
  comments: MockComment[]
  files: MockFile[]
  changes: MockChange[]
}
/** With none of the three it is everyone signed in. */
export interface MockShare { id: number; project?: string; role?: number; group?: string }
export interface MockFilter {
  id: string
  name: string
  description: string
  jql: string
  owner: string
  stars: Set<string>
  shares: MockShare[]
  columns?: string[]
}
export interface MockDashboard extends Omit<MockFilter, 'jql' | 'columns'> {
  gadgets: components['schemas']['DashboardGadget'][]
  settings: Map<number, Map<string, unknown>>
}
export interface MockSprint {
  id: number
  projectId: string
  state: 'future' | 'active' | 'closed'
  name: string
  goal: string
  startDate?: string
  endDate?: string
  completeDate?: string
  /** When someone started it. */
  startedAt?: string
  /** Its place, if it swapped with another one. Otherwise that's its ID. */
  position?: number
  /** The board on which it was created. */
  boardId?: number
  /** What it had when it closed, and whether each issue was finished. */
  issues: Map<string, boolean>
}
export interface MockBoard {
  source?: string
  quick?: { id: number; boardId: number; name: string; jql: string; description: string; position: number }[]
  id: number
  /** Left out, it has that of its project. */
  name?: string
  projectId: string
  jql: string
  /** Left out, each status has a column. */
  columns?: components['schemas']['BoardColumn'][]
}
// A type rather than an interface, so that it fits the contract's open object.
export type Doc = {
  type: 'doc'
  version: number
  content: { [key: string]: unknown }[]
}

export const doc = (...paragraphs: string[]): Doc => ({
  type: 'doc',
  version: 1,
  content: paragraphs.map((text) => ({ type: 'paragraph', content: [{ type: 'text', text }] })),
})

export const statusCategories = [
  { id: 2, key: 'new', colorName: 'blue-gray', name: 'To Do' },
  { id: 4, key: 'indeterminate', colorName: 'yellow', name: 'In Progress' },
  { id: 3, key: 'done', colorName: 'green', name: 'Done' },
]
export const statuses = [
  { id: '1', name: 'To Do', category: 2 },
  { id: '2', name: 'In Progress', category: 4 },
  { id: '3', name: 'Done', category: 3 },
]
export const categoryOf = (state: State, statusId: string) => statusCategories.find((c) => c.id === state.statuses.find((s) => s.id === statusId)?.category)!
/** The icon is the number of a drawing. */
export type MockType = { id: string; name: string; description: string; icon: number; level: number }
/** The first type is the default, unless the scheme names another one. */
export type MockTypeScheme = { id: string; name: string; description: string; types: string[]; default?: string }
const issueTypes = (): MockType[] => [
  { id: '1', name: 'Task', description: 'A piece of work.', icon: 1, level: 0 },
  { id: '2', name: 'Bug', description: 'Something that is broken.', icon: 2, level: 0 },
  { id: '3', name: 'Story', description: 'Something a user wants to do.', icon: 3, level: 0 },
  { id: '4', name: 'Epic', description: 'Something larger that other issues belong to.', icon: 6, level: 1 },
  { id: '5', name: 'Sub-task', description: 'A part of the work on an issue.', icon: 13, level: -1 },
]
export const typeScheme = (state: State, project: string) => state.typeSchemes.find((s) => s.id === (state.projectTypeSchemes.get(project) ?? '1'))!
/** The types that a project offers, in their order. */
export const typesOf = (state: State, project: string) => typeScheme(state, project).types.map((id) => state.types.find((t) => t.id === id)!)
/** The types that someone may know: those of the projects they see. */
export function visibleTypes(state: State) {
  return state.types.filter((t) => state.admins.has(state.me) || state.projects.some((p) => canWatch(state, p.id, state.me) && typesOf(state, p.id).includes(t)))
}
/** The icon is the number of a drawing. */
export type MockPriority = { id: string; name: string; description: string; colour: string; icon: number; position: number }
/** The first priority is the default, unless the scheme names another one. */
export type MockPriorityScheme = { id: string; name: string; description: string; priorities: string[]; default?: string }
const initialPriorities = (): MockPriority[] => [
  { id: '1', name: 'Highest', description: '', colour: '#b42318', icon: 1, position: 1 },
  { id: '2', name: 'High', description: '', colour: '#c4320a', icon: 2, position: 2 },
  { id: '3', name: 'Medium', description: '', colour: '#b54708', icon: 3, position: 3 },
  { id: '4', name: 'Low', description: '', colour: '#175cd3', icon: 4, position: 4 },
  { id: '5', name: 'Lowest', description: '', colour: '#475467', icon: 5, position: 5 },
]
export const priorityScheme = (state: State, project: string) => state.prioritySchemes.find((s) => s.id === (state.projectPrioritySchemes.get(project) ?? '1')) ?? state.prioritySchemes[0]!
export const orderPriorities = (all: MockPriority[]) => [...all].sort((a, b) => a.position - b.position || Number(a.id) - Number(b.id))
/** The priorities that a project offers, in their order. */
export const prioritiesOf = (state: State, project: string) => orderPriorities(priorityScheme(state, project).priorities.map((id) => state.priorities.find((p) => p.id === id)!))
/** The priority a new issue starts with. */
export const defaultPriorityOf = (state: State, project: string) => {
  const scheme = priorityScheme(state, project)
  const all = prioritiesOf(state, project)
  return all.find((p) => p.id === scheme.default) ?? all[0]!
}
export const serverDefault = (state: State) => priorityScheme(state, '1').default
/** The priorities that someone may know: all for administrators, those of projects they see, and the default scheme's five. */
export function visiblePriorities(state: State) {
  const usual = state.prioritySchemes.find((s) => s.id === '1')
  return orderPriorities(state.priorities.filter((p) => state.admins.has(state.me) ||
    (usual?.priorities.includes(p.id) && Number(p.id) <= 5) ||
    state.projects.some((project) => canWatch(state, project.id, state.me) && prioritiesOf(state, project.id).includes(p))))
}
export type MockResolution = { id: string; name: string; description: string; default: boolean }
const resolutions = (): MockResolution[] => [
  { id: '1', name: 'Done', description: 'The work is finished.', default: true },
  { id: '2', name: 'Won’t do', description: 'The work will not happen.', default: false },
]
export type MockLinkType = { id: string; name: string; inward: string; outward: string }
export type MockLink = { id: string; typeId: string; source: string; destination: string }
const linkTypes = (): MockLinkType[] => [
  { id: '1', name: 'Blocks', inward: 'is blocked by', outward: 'blocks' },
  { id: '2', name: 'Duplicate', inward: 'is duplicated by', outward: 'duplicates' },
  { id: '3', name: 'Relates', inward: 'relates to', outward: 'relates to' },
  { id: '4', name: 'Causes', inward: 'is caused by', outward: 'causes' },
]
const member = ['BROWSE_PROJECTS', 'CREATE_ISSUES', 'EDIT_ISSUES', 'LINK_ISSUES', 'DELETE_ISSUES', 'MOVE_ISSUES', 'TRANSITION_ISSUES',
  'WORK_ON_ISSUES', 'EDIT_OWN_WORKLOGS', 'DELETE_OWN_WORKLOGS',
  'SCHEDULE_ISSUES', 'MANAGE_SPRINTS_PERMISSION', 'ASSIGN_ISSUES', 'ASSIGNABLE_USER', 'ADD_COMMENTS', 'EDIT_OWN_COMMENTS', 'DELETE_OWN_COMMENTS', 'CREATE_ATTACHMENTS', 'DELETE_OWN_ATTACHMENTS']
export const projectPermissions = [...member, 'EDIT_ALL_WORKLOGS', 'DELETE_ALL_WORKLOGS', 'DELETE_ALL_COMMENTS', 'DELETE_ALL_ATTACHMENTS', 'MANAGE_WATCHERS', 'ADMINISTER_PROJECTS', 'SET_ISSUE_SECURITY']
function initialRoles() {
  return [
    { id: 1, name: 'Administrator', admin: true, default: false },
    { id: 2, name: 'Member', admin: false, default: true },
    { id: 3, name: 'Viewer', admin: false, default: false },
  ].map(role => ({ ...role, description: '', version: 1 }))
}
export type Grant = { id: number; permission: string; type: string; value?: string }
export type Scheme = { id: number; name: string; description: string; version: number; grants: Grant[] }
function initialSchemes(): Scheme[] {
  const grants = [projectPermissions, member, ['BROWSE_PROJECTS']].flatMap((keys, n) => keys.map((permission) => ({ permission, type: 'projectRole', value: String(n + 1) })))
  return [{ id: 1, name: 'Default', description: '', version: 1, grants: grants.map((g, n) => ({ ...g, id: n + 1 })) }]
}
/** Who hears of an event. The value is the ID of a role, a group, a person or a field. */
export type NotificationScheme = {
  id: number; name: string; description: string; version: number
  lines: { id: number; event: number; kind: NonNullable<components['schemas']['EventNotification']['notificationType']>; value?: string }[]
}
const initialNotificationSchemes = (): NotificationScheme[] => [{ id: 1, name: 'Default', description: '', version: 1, lines: [
  { id: 1, event: 3, kind: 'CurrentAssignee' }, { id: 2, event: 4, kind: 'AllWatchers' }, { id: 3, event: 6, kind: 'AllWatchers' },
  { id: 4, event: 7, kind: 'AllWatchers' }, { id: 5, event: 13, kind: 'AllWatchers' },
] }]
type MockGroup = { groupId: string; name: string; builtIn: boolean; members: Set<string> }
const groups = (): MockGroup[] => [
  { groupId: 'group-everyone', name: 'gidora-users', builtIn: true, members: new Set() },
  { groupId: 'group-admins', name: 'gidora-administrators', builtIn: true, members: new Set() },
  { groupId: 'group-support', name: 'Customer support', builtIn: false, members: new Set(['user-mei', 'user-noam']) },
]

// Project, type, status, priority, person, backlog, labels, summary. The list
// has long, right-to-left and accented text on purpose, to try out layouts.
type Row = [string, string, string, string, string | null, boolean, string[], string]
const rows: Row[] = [
  ['DEMO', '3', '2', '2', 'user-ada', false, ['checkout'], 'Let shoppers save a basket for later'],
  ['DEMO', '2', '1', '1', 'user-noam', false, ['checkout', 'urgent'], 'Paying twice when the page is slow'],
  ['DEMO', '1', '1', '3', null, false, [], 'Write the returns page'],
  ['DEMO', '1', '3', '4', 'user-mei', false, ['docs'], 'List the delivery countries'],
  ['DEMO', '2', '2', '3', 'user-lucia', false, ['mobile'], 'The menu covers the search box on small phones when the keyboard is open and the person has made the text larger'],
  ['DEMO', '3', '1', '3', 'user-jonas', true, ['search'], 'Search by colour and size'],
  ['DEMO', '1', '1', '5', null, true, [], 'Replace the old favicon'],
  ['DEMO', '2', '1', '2', 'user-ada', true, ['email'], 'Receipts arrive without a subject'],
  ['DEMO', '3', '1', '4', null, true, ['search', 'mobile'], 'Remember recent searches'],
  ['DEMO', '1', '3', '3', 'user-noam', false, [], 'Renew the shop’s certificate'],
  ['LANG', '1', '1', '3', 'user-jonas', false, ['de'], 'Datenschutzgrundverordnungskonforme Einwilligungsverwaltung für Rechnungsempfängerinnen und Rechnungsempfänger einführen'],
  ['LANG', '2', '2', '2', 'user-noam', false, ['he'], 'התפריט נפתח בצד הלא נכון בגרסה 2.0'],
  ['LANG', '1', '3', '4', 'user-lucia', false, ['fr'], 'Vérifier l’affichage des accents : É, È, Ç et Œ'],
  ['LANG', '3', '1', '3', 'user-mei', true, ['pt-BR'], 'Permitir que a pessoa escolha o idioma antes de entrar'],
]

export type Condition = {
  operation: 'ANY' | 'ALL'
  conditions: { id: null; ruleKey: string; parameters: Record<string, string> }[]
  conditionGroups: Condition[]
}
export type Action = { id: string | null; ruleKey: string; parameters: Record<string, string> }
/** A fresh copy of all the data, so that a restart or a test starts clean. */
export type Flow = {
  id: string
  name: string
  description: string
  version: { id: string; versionNumber: number }
  statuses: { statusReference: string }[]
  transitions: { id: string; name: string; type: 'GLOBAL' | 'INITIAL' | 'DIRECTED'; toStatusReference: string; links?: { fromStatusReference: string }[]; conditions?: Condition; actions?: Action[]; transitionScreen?: { id?: string | null; ruleKey: string; parameters: { screenId: string } } }[]
}
export const defaultFlow = '00000000-0000-4000-8000-000000000001'
export function seed() {
  const users: MockUser[] = [
    { accountId: 'user-ada', displayName: 'Ada Bello', emailAddress: 'ada@example.com', active: true },
    { accountId: 'user-noam', displayName: 'נועם לוי', emailAddress: 'noam@example.com', active: true },
    { accountId: 'user-mei', displayName: 'Mei Tanaka', emailAddress: 'mei@example.com', active: true },
    { accountId: 'user-lucia', displayName: 'Lúcia Araújo', emailAddress: 'lucia@example.com', active: true },
    { accountId: 'user-jonas', displayName: 'Jonas Freiherr von Wolkenstein-Trostburg', emailAddress: 'jonas@example.com', active: true },
    { accountId: 'user-former', displayName: 'Sam Former', emailAddress: 'sam@example.com', active: false },
  ]
  const projects: MockProject[] = [
    { id: '10000', key: 'DEMO', name: 'Demo shop', description: 'A made-up online shop.', leadAccountId: 'user-ada' },
    { id: '10001', key: 'LANG', name: 'Languages', description: 'Issues in several languages.', leadAccountId: 'user-jonas' },
  ]
  const counters = new Map<string, number>()
  const issues: MockIssue[] = rows.map(([projectKey, typeId, statusId, priorityId, assignee, inBacklog, labels, summary], i) => {
    const number = (counters.get(projectKey) ?? 0) + 1
    counters.set(projectKey, number)
    const created = new Date(Date.UTC(2026, 10, 2 + i, 9, 30)).toISOString()
    return {
      id: String(20000 + i),
      key: `${projectKey}-${number}`,
      projectId: projects.find((p) => p.key === projectKey)!.id,
      typeId,
      statusId,
      resolutionId: statusId === '3' ? '1' : undefined,
      priorityId,
      summary,
      description: i % 3 === 2 ? null : doc('What happens now, and what should happen instead.', 'Made-up details for the demo.'),
      assignee,
      reporter: 'user-ada',
      notifications: [],
      voters: new Set(),
      watches: new Map(['user-ada', ...(assignee ? [assignee] : [])].map((id) => [id, true])),
      labels: [...labels],
      components: [],
      versions: [],
      fixVersions: [],
      created,
      updated: created,
      duedate: i % 4 === 0 ? '2027-01-15' : null,
      inBacklog,
      files: [],
      comments:
        i % 2 === 0
          ? [{ id: String(30000 + i), author: i % 4 === 0 ? 'user-ada' : 'user-mei', body: doc('I can look at this next week.'), created, updated: created, ...(i === 4 && { rule: '1' }) }]
          : [],
      changes: statusId === '1' ? [] : [{ id: String(40000 + i), author: 'user-ada', created, items: [{ field: 'status', from: 'To Do', to: statuses.find((s) => s.id === statusId)!.name }], ...(i === 4 && { rule: '1' }) }],
    }
  })
  // A small striped picture, and a log.
  const picture = Uint8Array.from(atob('iVBORw0KGgoAAAANSUhEUgAAAGAAAABACAIAAABqVuVZAAAAi0lEQVR42u3XIRXAMAxF0eKxgrJZmbEKrZIKmIOhgH/W+04UXJKkbX3WEAACBAgQIEDHAa1xxw4gQIAAAQIECJBDERAgQIAAARKgeqB+WIAAAcoCEiBAgAABcklnLm9AgAClAwkQIECAAAECBCivaz7lAwgQIECAAAECBAjQ/4G8GoAAAQIkQIAKegHuekooqwyJmwAAAABJRU5ErkJggg=='), (c) => c.charCodeAt(0))
  issues[0]!.files.push(
    { id: '58001', author: 'user-mei', name: 'Checkout.png', type: 'image/png', created: issues[0]!.created, data: picture },
    { id: '58002', author: 'user-ada', name: 'server.log', type: 'text/plain', created: issues[0]!.created, data: new TextEncoder().encode('Everything was fine until it was not.\n'.repeat(400)) },
  )
  const recent = (minutes: number) => new Date(Date.now() - minutes * 60000).toISOString()
  const recipient = 'user-ada'
  issues[0]!.notifications.push({ id: '59001', recipient, actor: 'user-mei', kind: 'assignment', created: recent(60), read: false })
  issues[2]!.notifications.push({ id: '59002', recipient, actor: 'user-mei', kind: 'comment', commentId: '30002', created: recent(30), read: false })
  issues[3]!.changes[0]!.author = 'user-noam'
  issues[3]!.notifications.push({ id: '59003', recipient, actor: 'user-noam', kind: 'status', changeId: '40003', created: recent(120), read: true })
  const filters: MockFilter[] = [
    { id: '50000', name: 'Open bugs', description: '', jql: 'type = Bug AND status != Done', owner: 'user-ada', stars: new Set(['user-ada']), shares: [] },
    { id: '50001', name: 'Mine', description: 'Assigned to me.', jql: 'assignee = currentUser()', owner: 'user-ada', stars: new Set(), shares: [], columns: ['issuekey', 'summary', 'duedate', 'priority'] },
  ]
  const boards: MockBoard[] = projects.map((p, i) => ({ id: i + 1, projectId: p.id, jql: '' }))
  /** Project ID, role ID and account ID, joined with a slash. */
  const roleMembers = new Set(projects.flatMap((p) => [`${p.id}/1/${p.leadAccountId}`, ...users.filter((u) => u.active && u.accountId !== p.leadAccountId).map((u) => `${p.id}/2/${u.accountId}`)]))
  const tokens: MockToken[] = [
    { id: '1', name: 'Build server', created: '2026-11-02T09:30:00.000Z', lastUsed: '2026-12-01T08:00:00.000Z' },
    { id: '2', name: 'סקריפט לדוחות', created: '2026-11-20T09:30:00.000Z', lastUsed: null },
  ]
  const workflows: Flow[] = [{
    id: defaultFlow, name: 'Default', description: '', version: { id: defaultFlow, versionNumber: 1 },
    statuses: statuses.map((s) => ({ statusReference: s.id })),
    transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: statuses[0]!.id },
      ...statuses.map(({ id, name }) => ({ id, name, type: 'GLOBAL' as const, toStatusReference: id })),
    ],
  }]
  return { fileLimit: null as number | null, fileLimits: new Map<string, number>(), types: issueTypes(), typeSchemes: [{ id: '1', name: 'Default issue type scheme', description: '', types: ['1', '2', '3', '4', '5'] }] as MockTypeScheme[], projectTypeSchemes: new Map<string, string>(),
    audit: initialAudit(),
    auditDays: 180,
    banner: { message: '', isEnabled: false, isDismissible: true, visibility: 'private', hashId: '1' } as components['schemas']['AnnouncementBannerConfiguration'],
    oauth: initialPrograms(),
    priorities: initialPriorities(), prioritySchemes: [{ id: '1', name: 'Default priority scheme', description: '', priorities: ['1', '2', '3', '4', '5'], default: '3' }] as MockPriorityScheme[],
    projectPrioritySchemes: new Map(projects.map((p) => [p.id, '1'])), nextPriority: 10000, nextPriorityScheme: 10000,
    webhooks: initialWebhooks(),
    rules: initialRules(),
    news: new Set<() => void>(),
    push: false,
    devices: [] as MockDevice[],
    trash: [] as Trashed[],
    components: [] as MockComponent[],
    versions: [] as MockVersion[],
    security: [] as SecurityScheme[],
    projectSecurity: new Map<string, number>(),
    sprints: [] as MockSprint[],
    withoutFinished: new Set<string>(),
    estimates: new Map<string, string>(),
    screens: initialScreens(),
    fieldLists: initialLists(),
    groups: groups(),
    projectGroups: new Map<string, number>(),
    roles: initialRoles(),
    schemes: initialSchemes(),
    defaultScheme: 1,
    notificationSchemes: initialNotificationSchemes(),
    /** The notification scheme of each project that doesn't use the default. */
    projectNotifications: new Map<string, number>(),
    /** When each person sent messages about issues. */
    messagesSent: new Map<string, number[]>(),
    projectSchemes: new Map(projects.map(p => [p.id, 1])),
    providers: [] as { id: string; name: string }[],
    signsOutThere: new Set<string>(),
    linking: '',
    viaProvider: '',
    signInSettings: { passwords: true, accountDomains: [] as { domain: string; provider: string }[], groupsProvider: 'main', groupsSource: 'signIn' as 'signIn' | 'scim', groups: [] as { providerGroup: string; groupId: string }[], administratorGroups: [] as string[] },
    oidcLinks: new Map<string, Set<string>>(),
    scimAccess: new Map<string, Pick<components['schemas']['Provisioning'], 'tokenCreated' | 'oldTokenUntil' | 'lastCall' | 'problem' | 'problemAt'>>(),
    managed: new Map<string, { provider: string; active: boolean }>(),
    workflows,
    workflowHistory: new Map<string, { version: number; writtenAt: string; document: components['schemas']['WorkflowHistoryReadResponseDTO'] }[]>(),
    drafts: new Map<string, components['schemas']['WorkflowDraft']>(),
    workflowSchemes: [{ id: '1', automatic: true, name: 'Default', description: '', version: 1, flow: defaultFlow, types: {} as Record<string, string> }],
    assignedSchemes: new Map<string, string>(),
    statuses: statuses.map((s) => ({ ...s, description: '' })),
    resolutions: resolutions(),
    linkTypes: linkTypes(),
    issueLinks: [] as MockLink[],
    nextWebLink: 1,
    autoWatch: new Map<string, boolean>(),
    emails: { server: 'smtp.example.com:587', from: 'Gidora <gidora@example.com>', commentText: false, signIn: 'password' as const },
    noEmails: new Set<string>(),
    notify: new Map<string, Record<string, 'all' | 'app' | 'none'>>(),
    projectNotify: new Map<string, Record<string, 'all' | 'app' | 'none'>>(),
    schedules: new Map<string, components['schemas']['EmailSchedule']>(),
    languages: new Map<string, string>(),
    fields: [] as MockField[],
    nextField: 10001,
    nextOption: 10001,
    admins: new Set(['user-ada']),
    links: new Map<string, { hash: string; until: number }>(),
    passwords: new Map<string, string>(),
    me: 'user-ada',
    /** Whether this request changes nothing. */
    reading: false,
    signedIn: true,
    tokens,
    nextId: 60000,
    bulkJobs: [] as { owner: string; job: components['schemas']['BulkJob']; created: number; processed: string[] }[],
    users,
    projects,
    issues,
    filters,
    dashboards: [{
      id: '51000', name: 'Overview', owner: 'user-ada', description: '', stars: new Set<string>(), shares: [],
      gadgets: [{ id: 51001, moduleKey: 'gidora:text', color: 'blue', title: 'Text', position: { column: 0, row: 0 } }],
      settings: new Map([[51001, new Map([['config', { text: 'Notes' }]])]]),
    }] as MockDashboard[],
    /** The dashboard that each person chose for their home page. */
    homes: new Map<string, string>(),
    /** Whose new filters are shared with everyone, unless they say otherwise. */
    sharing: new Set<string>(),
    usualColumns: undefined as string[] | undefined,
    boards,
    roleMembers,
    /** Values that programs keep next to things, by kind and ID. */
    properties: new Map<string, Map<string, unknown>>(),
    categories: [] as MockCategory[],
    nextCategory: 10000,
    avatars: [] as MockAvatar[],
    nextAvatar: 10000,
    /** The projects each person opened lately, newest first. */
    recentProjects: new Map<string, string[]>(),
    /** The drawing each person chose. Without one, 1. */
    userAvatars: new Map<string, number>(),
  }
}
export type State = ReturnType<typeof seed>

export function roleOf(state: State, project: string, id: string) {
  return state.roles.find((r) => state.roleMembers.has(`${project}/${r.id}/${id}`))
}

export function inGroup(state: State, g: MockGroup, id: string) {
  if (!state.users.some((u) => u.accountId === id && u.active)) return false
  return g.groupId === 'group-everyone' || (g.groupId === 'group-admins' ? state.admins.has(id) : g.members.has(id))
}
export const groupsOf = (state: State, id: string) => state.groups.filter((g) => inGroup(state, g, id))
export function projectGroups(state: State, project: string) {
  return state.groups.flatMap((g) => {
    const role = state.roles.find((r) => r.id === state.projectGroups.get(`${project}/${g.groupId}`))
    return role ? [{ group: g, role }] : []
  })
}
/** All roles that someone has in the project, directly or through a group. */
export function rolesOf(state: State, project: string, id: string) {
  const direct = roleOf(state, project, id)
  return [...(direct ? [direct] : []), ...projectGroups(state, project).filter((x) => inGroup(state, x.group, id)).map((x) => x.role)]
}

/** Whether someone who sees the issue can see the comment too. */
export function seesComment(state: State, issue: MockIssue, comment: Pick<MockComment, 'limit' | 'author'>, id = state.me) {
  const { limit } = comment
  if (!limit || comment.author === id || state.admins.has(id)) return true
  return limit.type === 'role' ? rolesOf(state, issue.projectId, id).some((r) => String(r.id) === limit.value) : groupsOf(state, id).some((g) => g.groupId === limit.value)
}
/** What is left of comments for a role or group that goes away. */
export function closeComments(state: State, type: 'role' | 'group', value: string) {
  for (const c of state.issues.flatMap((i) => [...i.comments, ...(i.work ?? [])])) if (c.limit?.type === type && c.limit.value === value) c.limit = { type }
}

export function visibleUsers(state: State) {
  return state.users.filter((u) => state.admins.has(state.me) || u.accountId === state.me ||
    state.projects.some((p) => canWatch(state, p.id, state.me) && holds(state, 'BROWSE_PROJECTS', p.id, u.accountId)))
}

type Reason = { permission: string; type: 'projectRole' | 'group' | 'user' | 'projectLead' | 'reporter' | 'assignee' | 'userCustomField'; role?: string; group?: string }
/** What the project's scheme grants someone, once for each reason. */
export function grantReasons(state: State, project: string, id: string, issue?: MockIssue): Reason[] {
  const scheme = state.schemes.find((s) => s.id === state.projectSchemes.get(project))
  const direct = roleOf(state, project, id)
  const through = projectGroups(state, project).filter((x) => inGroup(state, x.group, id))
  return (scheme?.grants ?? []).flatMap(({ permission, type, value }): Reason[] => {
    switch (type) {
      case 'projectRole': return [
        ...(String(direct?.id) === value ? [{ permission, type, role: direct!.name } as const] : []),
        ...through.filter((x) => String(x.role.id) === value).map((x) => ({ permission, type, role: x.role.name, group: x.group.name }) as const),
      ]
      case 'group': return groupsOf(state, id).filter((g) => g.groupId === value).map((g) => ({ permission, type, group: g.name }) as const)
      case 'user': return value === id ? [{ permission, type }] : []
      case 'projectLead': return state.projects.some((p) => p.id === project && p.leadAccountId === id) ? [{ permission, type }] : []
      case 'userCustomField': return value && issue?.custom?.[value]?.includes(id) && state.fields.some(f => f.id === value && !f.trashed && existsFor(f, issue)) ? [{ permission, type }] : []
      case 'reporter': return issue?.reporter === id ? [{ permission, type }] : []
      case 'assignee': return issue?.assignee === id ? [{ permission, type }] : []
    }
    return []
  })
}
export const holds = (state: State, key: string, project: string, id: string, issue?: MockIssue) =>
  grantReasons(state, project, id, issue).some((r) => r.permission === key)

/** Whether someone can see the project. */
export function canWatch(state: State, project: string, id: string) {
  return state.users.some((u) => u.accountId === id && u.active) && (state.admins.has(id) || holds(state, 'BROWSE_PROJECTS', project, id))
}

/** Whether nobody can change the issue, because it or its project is archived. */
export const isArchived = (state: State, issue: MockIssue) => !!issue.archived || state.projects.some((p) => p.id === issue.projectId && p.archived)
/** Whether searches find it for this person. */
export const isFound = (state: State, issue: MockIssue) => seesIssue(state, issue) && !isArchived(state, issue)

export function voterIds(state: State, issue: MockIssue) {
  return [...issue.voters].filter((id) => seesIssue(state, issue, id)).sort()
}

export function visibleVoters(state: State, issue: MockIssue) {
  const ids = voterIds(state, issue)
  return visibleUsers(state).filter((u) => ids.includes(u.accountId))
}

export function watcherIds(state: State, issue: MockIssue) {
  return [...issue.watches.keys()].filter((id) => issue.watches.get(id) && seesIssue(state, issue, id)).sort()
}

export type Level = { id: string; name: string; description: string; isDefault: boolean; members: Grant[] }
export type SecurityScheme = { id: number; name: string; description: string; version: number; levels: Level[] }
export function securityOf(state: State, project: string) {
  return state.security.find(s => s.id === state.projectSecurity.get(project))
}

type Candidate = Pick<MockIssue, 'projectId' | 'level' | 'reporter' | 'assignee'>
export function seesIssue(state: State, issue: Candidate, id = state.me) {
  const project = issue.projectId
  if (!canWatch(state, project, id)) return false
  if (!issue.level || state.admins.has(id)) return true
  const level = securityOf(state, project)?.levels.find(l => l.id === issue.level)
  return !!level?.members.some(({ type, value }) => {
    switch (type) {
      case 'user': return value === id
      case 'projectRole': return rolesOf(state, project, id).some(r => String(r.id) === value)
      case 'group': return groupsOf(state, id).some(g => g.groupId === value)
      case 'projectLead': return state.projects.some(p => p.id === project && p.leadAccountId === id)
      case 'reporter': return issue.reporter === id
      case 'assignee': return issue.assignee === id
    }
  })
}
export function knownLevels(state: State, projectId: string) {
  return securityOf(state, projectId)?.levels.filter(l =>
    seesIssue(state, { projectId, level: l.id, reporter: '', assignee: null }) ||
    state.issues.some(i => i.projectId === projectId && i.level === l.id && seesIssue(state, i))) ?? []
}
