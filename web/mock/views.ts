// Turns the mock's plain records into the shapes the API contract describes.
import { tracking } from './worklogs.ts'
import { markOf } from './automation.ts'
import { renderCustom } from './fields.ts'
import type { components } from '../src/api/schema'
import { componentsOf, shortComponent } from './components.ts'
import { presentVersions } from './versions.ts'
import type { MockBoard, MockChange, MockComment, MockFile, MockIssue, MockLinkType, MockProject, MockSprint, MockUser, State } from './data.ts'
import { presentLinks } from './links.ts'
import { parentOf, subtasksOf } from './parents.ts'
import { levelInfo } from './security.ts'
import { presentResolution, resolutionOf } from './resolutions.ts'
import { pictureTypes } from '../src/richtext/pictures.ts'
import { securityOf, serverDefault, voterIds, watcherIds, projectGroups, typesOf, statusCategories } from './data.ts'
import { notFound } from './errors.ts'
import { boardName } from './boards.ts'
import { boardType, presentSprint } from './sprints.ts'
import { avatarLinks, categoryReply, ownerLinks } from './projectDetails.ts'

type S = components['schemas']

/** The role or group that a comment is for, in the API's words. */
export function readers(state: State, { type, value }: NonNullable<MockComment['limit']>): S['Visibility'] {
  const role = type === 'role' && state.roles.find((r) => String(r.id) === value)
  const group = type === 'group' && state.groups.find((g) => g.groupId === value)
  if (role) return { type, value: role.name, identifier: role.name }
  return group ? { type, value: group.name, identifier: group.groupId } : { type, value: '', identifier: null }
}

export function views(state: State, origin: string) {
  const api = `${origin}/rest/api/3`

  const user = (u: MockUser): S['User'] => ({
    self: `${api}/user?accountId=${u.accountId}`,
    accountId: u.accountId,
    accountType: u.emailAddress ? 'atlassian' : 'app',
    displayName: u.displayName,
    emailAddress: state.admins.has(state.me) || state.me === u.accountId ? u.emailAddress || undefined : undefined,
    active: u.active,
    timeZone: (state.admins.has(state.me) || state.me === u.accountId) && state.schedules.get(u.accountId)?.timeZone || 'UTC',
    avatarUrls: ownerLinks(api, 'user', u.accountId),
  })
  const userDetails = (u: MockUser): S['UserDetails'] => ({
    self: `${api}/user?accountId=${u.accountId}`,
    accountId: u.accountId,
    accountType: u.emailAddress ? 'atlassian' : 'app',
    displayName: u.displayName,
    emailAddress: state.admins.has(state.me) || state.me === u.accountId ? u.emailAddress || undefined : undefined,
    active: u.active,
    timeZone: (state.admins.has(state.me) || state.me === u.accountId) && state.schedules.get(u.accountId)?.timeZone || 'UTC',
    avatarUrls: ownerLinks(api, 'user', u.accountId),
  })
  const findUser = (id: string | null) => state.users.find((u) => u.accountId === id)
  const person = (id: string | null) => {
    const found = findUser(id)
    return found ? user(found) : null
  }
  const author = (id: string) => userDetails(findUser(id)!)

  const project = (p: MockProject): S['Project'] => ({
    self: `${api}/project/${p.id}`,
    id: p.id,
    key: p.key,
    name: p.name,
    description: p.description,
    lead: person(p.leadAccountId) ?? undefined,
    projectTypeKey: 'software',
    simplified: false,
    style: 'classic',
    isPrivate: false,
    issueTypes: typesOf(state, p.id).map((t) => issueType(t.id)),
    avatarUrls: avatarLinks(api, 'project', p.avatarId ?? 1),
    ...(p.categoryId && state.categories.some((c) => c.id === p.categoryId) && { projectCategory: categoryReply(api, state.categories.find((c) => c.id === p.categoryId)!) }),
    ...(p.archived && { archived: true, archivedDate: p.archived.date, archivedBy: person(p.archived.by) ?? undefined }),
  })
  const category = (id: number): S['StatusCategory'] => ({
    self: `${api}/statuscategory/${id}`,
    ...statusCategories.find((c) => c.id === id)!,
  })
  const status = (id: string): S['StatusDetails'] => {
    const s = state.statuses.find((x) => x.id === id)!
    return { self: `${api}/status/${id}`, id, name: s.name, description: s.description, iconUrl: `${origin}/`, statusCategory: category(s.category) }
  }
  const issueType = (id: string): S['IssueTypeDetails'] => {
    const { name, description, icon, level } = state.types.find((x) => x.id === id)!
    return { self: `${api}/issuetype/${id}`, id, name, description, avatarId: icon, subtask: level === -1, hierarchyLevel: level }
  }
  const priority = (id: string, isDefault?: boolean): S['Priority'] => {
    const p = state.priorities.find((x) => x.id === id)
    if (!p) throw notFound('The priority')
    return {
      self: `${api}/priority/${id}`, id, name: p.name, description: p.description, statusColor: p.colour, avatarId: p.icon,
      isDefault: isDefault ?? serverDefault(state) === id,
    }
  }
  const file = (f: MockFile): S['Attachment'] => ({
    self: `${api}/attachment/${f.id}`, id: f.id, filename: f.name, author: author(f.author), created: f.created,
    size: f.data.length, mimeType: f.type, content: `${api}/attachment/content/${f.id}`,
    ...(pictureTypes.includes(f.type) && { thumbnail: `${api}/attachment/thumbnail/${f.id}` }),
  })
  const votes = (i: MockIssue): S['Votes'] => {
    const ids = voterIds(state, i)
    return { self: `${api}/issue/${i.id}/votes`, votes: ids.length, hasVoted: ids.includes(state.me) }
  }
  const watches = (i: MockIssue): S['Watchers'] => {
    const ids = watcherIds(state, i)
    return { self: `${api}/issue/${i.id}/watchers`, watchCount: ids.length, isWatching: ids.includes(state.me) }
  }
  const linkType = (t: MockLinkType): S['IssueLinkType'] => ({ ...t, self: `${api}/issueLinkType/${t.id}` })
  /** What a link says about the issue at one of its ends. */
  const linked = (i: MockIssue): S['LinkedIssue'] => ({
    id: i.id, key: i.key, self: `${api}/issue/${i.id}`,
    fields: { summary: i.summary, status: status(i.statusId), priority: priority(i.priorityId), issuetype: issueType(i.typeId) },
  })
  const sprint = (s: MockSprint) => presentSprint(state, s, origin)
  const fields = (i: MockIssue): S['IssueFields'] => ({
    security: securityOf(state, i.projectId)?.levels.filter(l => l.id === i.level).map(l => levelInfo(api, l))[0] ?? null,
    ...tracking(state, i),
    votes: votes(i),
    watches: watches(i),
    summary: i.summary,
    description: i.description,
    project: project(state.projects.find((p) => p.id === i.projectId)!),
    issuetype: issueType(i.typeId),
    status: status(i.statusId),
    priority: priority(i.priorityId),
    resolution: presentResolution(api, resolutionOf(state, i)),
    assignee: person(i.assignee),
    reporter: person(i.reporter),
    labels: i.labels,
    components: componentsOf(state, i.projectId).filter((c) => i.components.includes(c.id)).map((c) => shortComponent(api, c)),
    versions: presentVersions(state, i, 'versions', api),
    fixVersions: presentVersions(state, i, 'fixVersions', api),
    created: i.created,
    updated: i.updated,
    duedate: i.duedate,
    sprint: state.sprints.filter((s) => s.id === i.sprintId).map(sprint)[0] ?? null,
    closedSprints: state.sprints.filter((s) => s.issues.has(i.id)).map(sprint),
    attachment: i.files.map(file),
    ...(parentOf(state, i) && { parent: linked(parentOf(state, i)!) }),
    subtasks: subtasksOf(state, i).map(linked),
    issuelinks: presentLinks(state, i, { api, linkType, linked }),
    ...renderCustom(state, i, api, person),
  })
  /** An issue with only the wanted fields. '*all' or nothing wanted gives every field. */
  const issue = (i: MockIssue, wanted: string[] = []) => {
    const all = fields(i)
    const names = wanted.flatMap((v) => v.split(',')).map((v) => v.trim()).filter(Boolean)
    const every = names.every((v) => v.startsWith('-')) || names.some((v) => v.startsWith('*'))
    const some = Object.fromEntries(Object.entries(all).filter(([k]) => (every || names.includes(k)) && !names.includes('-' + k)))
    return { id: i.id, key: i.key, self: `${api}/issue/${i.id}`, fields: some }
  }
  const comment = (i: MockIssue, c: MockComment): S['Comment'] => ({
    self: `${api}/issue/${i.id}/comment/${c.id}`,
    id: c.id,
    author: author(c.author),
    updateAuthor: author(c.author),
    body: c.body,
    created: c.created,
    updated: c.updated,
    jsdPublic: true,
    ...(c.limit && { visibility: readers(state, c.limit) }),
    ...(c.rule && { automation: markOf(state, c.rule) }),
  })
  const change = (c: MockChange): S['Changelog'] => ({
    id: c.id,
    author: author(c.author),
    created: c.created,
    ...(c.rule && { historyMetadata: markOf(state, c.rule) }),
    items: c.items.map((x) => ({
      field: x.name ?? x.field, fieldId: x.field, fieldtype: x.field.startsWith('customfield_') ? 'custom' : 'jira',
      ...(x.fromId && { from: x.fromId }), ...(x.toId && { to: x.toId }),
      ...(x.from && { fromString: x.from }), ...(x.to && { toString: x.to }),
    })),
  })
  const board = (b: MockBoard) => {
    const p = state.projects.find((x) => x.id === b.projectId)!
    return {
      id: b.id,
      self: `${origin}/rest/agile/1.0/board/${b.id}`,
      name: boardName(state, b),
      type: boardType(state, b),
      location: { projectTypeKey: 'software', projectId: Number(p.id), projectKey: p.key, projectName: p.name, displayName: `${p.name} (${p.key})`, name: p.name },
    }
  }
  const role = (projectId: string, id: number): S['ProjectRole'] => {
    const r = state.roles.find((x) => x.id === id)
    if (!r) throw notFound('The role')
    const members = state.users.filter((u) => state.roleMembers.has(`${projectId}/${id}/${u.accountId}`))
    return {
      self: `${api}/project/${projectId}/role/${id}`,
      id, name: r.name, description: r.description, admin: r.admin, default: r.default,
      actors: [
        ...members.map((u) => ({ displayName: u.displayName, type: 'atlassian-user-role-actor' as const, actorUser: { accountId: u.accountId } })),
        ...projectGroups(state, projectId).filter((x) => x.role === r).map(({ group: { groupId, name } }) => ({
          displayName: name, name, type: 'atlassian-group-role-actor' as const, actorGroup: { groupId, name, displayName: name },
        })),
      ],
    }
  }
  const group = (g: State['groups'][number]) => ({ groupId: g.groupId, name: g.name })

  return { api, file, votes, watches, user, userDetails, project, category, status, issueType, priority, issue, linkType, linked, sprint, comment, change, board, role, group }
}
export type Views = ReturnType<typeof views>
