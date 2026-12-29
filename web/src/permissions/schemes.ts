import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useRoleName } from '../issues/names'

/** What Gidora adds to the documented scheme. */
export type Scheme = Schemas['PermissionScheme'] & { id: number; version: number; projects: number; default: boolean }
export type Grant = Schemas['PermissionGrant']

export const schemePath = '/rest/api/3/permissionscheme/{schemeId}'
/** The role that every scheme grants everything. */
export const leadRole = '1'

/** Every permission that a scheme can grant, as pages show them. A new one needs
 * its key here and the messages roles.KEY and roles.KEY.hint. */
export const permissionGroups = [
  { title: 'issue.project', keys: ['BROWSE_PROJECTS', 'ADMINISTER_PROJECTS'] },
  { title: 'roles.issues', keys: ['CREATE_ISSUES', 'EDIT_ISSUES', 'LINK_ISSUES', 'DELETE_ISSUES', 'MOVE_ISSUES', 'TRANSITION_ISSUES', 'SCHEDULE_ISSUES', 'MANAGE_SPRINTS_PERMISSION', 'ASSIGN_ISSUES', 'ASSIGNABLE_USER', 'MANAGE_WATCHERS', 'SET_ISSUE_SECURITY'] },
  { title: 'work.title', keys: ['WORK_ON_ISSUES', 'EDIT_OWN_WORKLOGS', 'EDIT_ALL_WORKLOGS', 'DELETE_OWN_WORKLOGS', 'DELETE_ALL_WORKLOGS'] },
  { title: 'activity.comments', keys: ['ADD_COMMENTS', 'EDIT_OWN_COMMENTS', 'DELETE_OWN_COMMENTS', 'DELETE_ALL_COMMENTS'] },
  { title: 'attachment.title', keys: ['CREATE_ATTACHMENTS', 'DELETE_OWN_ATTACHMENTS', 'DELETE_ALL_ATTACHMENTS'] },
]
/** Permissions that apply without an existing issue. */
const general = ['BROWSE_PROJECTS', 'ADMINISTER_PROJECTS', 'CREATE_ISSUES', 'SCHEDULE_ISSUES', 'MANAGE_SPRINTS_PERMISSION', 'ASSIGNABLE_USER']
export const holderKinds = ['projectRole', 'group', 'user', 'projectLead', 'reporter', 'assignee'] as const
export const grantKinds = [...holderKinds, 'userCustomField'] as const
export const canHold = (kind: string, key: string) => !['reporter', 'assignee', 'userCustomField'].includes(kind) || !general.includes(key)

export function usePermissionNames() {
  const { t, te } = useI18n()
  return (key: string, hint = false) => {
    const message = `roles.${key}${hint ? '.hint' : ''}`
    return te(message) || te(message, 'en') ? t(message) : hint ? '' : key
  }
}

/** Keeps a name that someone wrote apart from the direction of the text around it. */
export const isolate = (name = '') => `\u2068${name}\u2069`

/** Names the holders of grants. Call loadHolders before showing them. */
export function useHolders() {
  const { t } = useI18n()
  const roleName = useRoleName()
  const roles = ref<Schemas['ProjectRole'][]>([])
  const people = ref<Record<string, string>>({})

  const fields = ref<{ value: string; label: string }[]>([])
  async function loadHolders(grants: Grant[], editing = false) {
    if (editing || grants.some(g => g.holder?.type === 'userCustomField')) {
      const { data } = await api.GET('/rest/api/3/field')
      if (!data) throw new Error('The fields could not be read.')
      fields.value = data.flatMap(f => f.id && f.custom && (f.schema?.type === 'user' || f.schema?.items === 'user')
        ? [{ value: f.id, label: isolate(f.name) + ' (' + f.id + ')' }] : [])
    }
    const ids = [...new Set(grants.flatMap((g) => g.holder?.type === 'user' && g.holder.value ? [g.holder.value] : []))]
    const { data } = await api.GET('/rest/api/3/role')
    if (!data) throw new Error('The roles could not be read.')
    roles.value = data
    const names: Record<string, string> = {}
    for (let n = 0; n < ids.length; n += 50) {
      const { data } = await api.GET('/rest/api/3/user/bulk', { params: { query: { accountId: ids.slice(n, n + 50), maxResults: 50 } } })
      if (!data) throw new Error('The people could not be read.')
      for (const u of data.values ?? []) names[u.accountId ?? ''] = u.displayName ?? ''
    }
    people.value = names
  }

  function holderName({ holder }: Grant) {
    const value = holder?.value ?? ''
    switch (holder?.type) {
      case 'projectRole': return t('access.role', { role: isolate(roleName(roles.value.find((r) => String(r.id) === value) ?? { name: value })) })
      case 'group': return t('access.group', { group: isolate(holder.parameter) })
      // The ID of someone that the reader can't see.
      case 'user': return isolate(people.value[value] || value)
      case 'userCustomField': {
        const field = fields.value.find(f => f.value === value)
        return field ? t('access.field', { field: field.label }) : t('schemes.suspended', { field: isolate(value) })
      }
      case 'projectLead': return t('access.lead')
      case 'reporter': return t('workflow.reporter')
      case 'assignee': return t('workflow.assignee')
    }
    return holder?.type ?? ''
  }
  return { roles, fields, loadHolders, holderName }
}
