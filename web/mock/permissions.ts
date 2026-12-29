import type { Handlers } from './handlers.ts'
import type { MockIssue, State } from './data.ts'
import { seesIssue, holds, isArchived } from './data.ts'
import { ApiError, notFound } from './errors.ts'

const names = {
  ADMINISTER: 'Manage the server',
  CREATE_PROJECT: 'Create projects',
  USER_PICKER: 'Search visible people',
  BROWSE_PROJECTS: 'Browse projects',
  CREATE_ISSUES: 'Create issues',
  EDIT_ISSUES: 'Edit issues',
  WORK_ON_ISSUES: 'Work on issues',
  EDIT_OWN_WORKLOGS: 'Edit own worklogs',
  EDIT_ALL_WORKLOGS: 'Edit all worklogs',
  DELETE_OWN_WORKLOGS: 'Delete own worklogs',
  DELETE_ALL_WORKLOGS: 'Delete all worklogs',
  LINK_ISSUES: 'Link issues',
  TRANSITION_ISSUES: 'Change issue status',
  SCHEDULE_ISSUES: 'Order issues and move them to or from the backlog',
  MANAGE_SPRINTS_PERMISSION: 'Manage sprints',
  ASSIGN_ISSUES: 'Assign issues',
  ASSIGNABLE_USER: 'Be assigned issues',
  MODIFY_REPORTER: 'Change the reporter',
  DELETE_ISSUES: 'Delete issues',
  MOVE_ISSUES: 'Move issues to another project',
  ADD_COMMENTS: 'Add comments',
  EDIT_OWN_COMMENTS: 'Edit own comments',
  DELETE_ALL_COMMENTS: 'Delete any comment',
  DELETE_OWN_COMMENTS: 'Delete own comments',
  CREATE_ATTACHMENTS: 'Add files',
  DELETE_ALL_ATTACHMENTS: 'Delete any file',
  DELETE_OWN_ATTACHMENTS: 'Delete own files',
  SET_ISSUE_SECURITY: 'Set issue security',
  MANAGE_WATCHERS: 'Manage other people’s watches',
  ADMINISTER_PROJECTS: 'Manage projects',
}
type Permission = keyof typeof names
const global = (key: string) => ['ADMINISTER', 'CREATE_PROJECT', 'USER_PICKER'].includes(key)
const invalid = () => new ApiError(400, 'Choose known permissions and a valid context.')
/** What someone can have in a project, by any means. */
export const projectPermissionKeys = Object.keys(names).filter((key) => !global(key))
function permission(key: string) {
  if (!Object.hasOwn(names, key)) throw invalid()
  return key as Permission
}

export function can(state: State, key: Permission, project = '', id = state.me, issue?: MockIssue, evenArchived = false) {
  const admin = state.admins.has(id)
  if (global(key)) return admin || key === 'USER_PICKER'
  if (!evenArchived && key !== 'BROWSE_PROJECTS' && (state.projects.some((p) => p.id === project && p.archived) || issue && isArchived(state, issue))) return false
  if (admin && key !== 'ASSIGNABLE_USER') return true
  // Nothing counts for someone who can't see the project.
  return holds(state, key, project, id, issue) && (admin || holds(state, 'BROWSE_PROJECTS', project, id))
}

export function findProject(state: State, idOrKey: unknown) {
  const p = state.projects.find((x) => x.id === String(idOrKey) || x.key === String(idOrKey) || x.formerKeys?.includes(String(idOrKey)))
  if (!p || !can(state, 'BROWSE_PROJECTS', p.id)) throw notFound('The project')
  return p
}

export function requireAccess(state: State, project: string, key: Permission = 'ADMINISTER_PROJECTS', issue?: MockIssue) {
  if (!can(state, 'BROWSE_PROJECTS', project)) throw notFound('The project')
  if (!can(state, key, project, state.me, issue, true)) throw new ApiError(403, 'You don’t have permission to make this change.')
  refuseArchived(state, project, issue)
}
export function refuseArchived(state: State, project: string, issue?: MockIssue) {
  if (!state.reading && (state.projects.some((p) => p.id === project && p.archived) || issue?.archived)) throw new ApiError(409, 'This is archived and can’t be changed. Bring it back first.')
}

function describe(key: Permission) {
  return { key, name: names[key], type: global(key) ? 'GLOBAL' as const : 'PROJECT' as const }
}

export const getAllPermissions: Handlers['getAllPermissions'] = () => ({
  permissions: Object.fromEntries(Object.keys(names).map(key => [key, describe(permission(key))])),
})

export function mine(state: State, query: URLSearchParams, project?: string, issue?: MockIssue) {
  const keys = query.has('permissions') ? query.getAll('permissions').flatMap(v => v.split(',')) : Object.keys(names)
  return { permissions: Object.fromEntries(keys.map(value => {
    const key = permission(value.trim())
    const havePermission = global(key) ? can(state, key) : project ? can(state, key, project, state.me, issue)
      : state.projects.some(p => !p.archived && can(state, 'BROWSE_PROJECTS', p.id) && can(state, key, p.id))
    return [key, { ...describe(key), havePermission }]
  })) }
}

export const getBulkPermissions: Handlers['getBulkPermissions'] = ({ state, body }) => {
  if (!body || (body.projectPermissions && !Array.isArray(body.projectPermissions)) || (body.globalPermissions && !Array.isArray(body.globalPermissions))) throw invalid()
  const id = body.accountId ?? state.me
  if (id !== state.me && !can(state, 'ADMINISTER')) throw new ApiError(403, 'Only administrators can check another account.')
  if (!state.users.some(u => u.accountId === id && u.active)) throw notFound('The person')
  const globalPermissions = [...new Set(body.globalPermissions)].filter(key => {
    if (!global(key)) throw invalid()
    return can(state, permission(key), '', id)
  })
  let checks = body.globalPermissions?.length ?? 0
  const grants = new Map<string, { permission: string; projects: number[]; issues: number[] }>()
  for (const group of body.projectPermissions ?? []) {
    if (!group) throw invalid()
    const { permissions, projects = [], issues = [] } = group
    if (![permissions, projects, issues].every(Array.isArray)) throw invalid()
    checks += (projects.length + issues.length) * (permissions?.length ?? 0)
    if (!permissions?.length || !(projects.length + issues.length) || checks > 10000) throw invalid()
    for (const value of permissions) {
      const key = permission(value)
      if (global(key)) throw invalid()
      const grant = grants.get(key) ?? { permission: key, projects: [], issues: [] }
      function add(ids: number[], dest: number[], issue: boolean) {
        for (const n of ids) {
          if (!Number.isSafeInteger(n) || n <= 0) throw invalid()
          const at = issue ? state.issues.find(i => i.id === String(n)) : undefined
          const project = issue ? at?.projectId : state.projects.find(p => p.id === String(n))?.id
          if (at && (!seesIssue(state, at) || !seesIssue(state, at, id))) continue
          if (project && can(state, 'BROWSE_PROJECTS', project) && can(state, 'BROWSE_PROJECTS', project, id) && can(state, key, project, id, at) && !dest.includes(n)) dest.push(n)
        }
      }
      add(projects, grant.projects, false)
      add(issues, grant.issues, true)
      grants.set(key, grant)
    }
  }
  if (!checks || checks > 10000) throw invalid()
  return { globalPermissions, projectPermissions: [...grants.values()].filter(g => g.projects.length || g.issues.length) }
}

export function operationPage<T>(q: URLSearchParams, all: T[], limit = 100, size = 50) {
  const startAt = Number(q.get('startAt') ?? 0)
  const maxResults = Math.min(limit, Number(q.get('maxResults') ?? size))
  if (![startAt, maxResults].every(n => Number.isInteger(n) && n >= 0)) throw new ApiError(400, 'Check the page.')
  const values = all.slice(startAt, startAt + maxResults)
  return { startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length, values }
}
