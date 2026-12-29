import { operationList, type OperationId } from './contract.ts'
import { seed } from './data.ts'
import { ApiError } from './errors.ts'
import { handlers, type Context } from './handlers.ts'
import { followParents } from './parents.ts'
import { views } from './views.ts'

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const failure = (status: number, message: string, errors: Record<string, string> = {}) => json(status, { errorMessages: message ? [message] : [], errors })

/** A mock of the whole API contract, with its own copy of the made-up data. One
 * sign-in provider can be given by its name alone. A provider that manages
 * accounts isn't part of the mock, so what it did is given here. */
export function createMockServer(providers: string | { id: string; name: string; signOut?: boolean }[] = [], managed: { accountId: string; provider: string; active: boolean }[] = []) {
  const state = seed()
  const list = typeof providers !== 'string' ? providers : providers ? [{ id: 'main', name: providers }] : []
  state.providers = list.map(({ id, name }) => ({ id, name }))
  state.signsOutThere = new Set(list.filter((p) => 'signOut' in p && p.signOut).map((p) => p.id))
  for (const { accountId, ...m } of managed) {
    state.managed.set(accountId, m)
    if (!m.active) state.users.find((u) => u.accountId === accountId)!.active = false
  }
  return async function handle(request: Request): Promise<Response> {
    const url = new URL(request.url)
    const matching = operationList.filter((o) => o.pattern.test(url.pathname))
    const operation = matching.find((o) => o.method === request.method)
    if (!operation) return matching.length > 0 ? failure(405, 'This method is not allowed here.') : failure(404, 'There is nothing at this address.')
    if (!state.signedIn && url.pathname.startsWith('/rest/api/3/filter')) return failure(401, 'Sign in first.')

    if (!state.signedIn && !['getAnnouncement', 'getServerInfo', 'getOidc', 'startOidc', 'finishOidc', 'finishOidcAt', 'finishSignOut', 'getSession', 'signIn', 'signOut', 'resetPassword', 'forgottenPassword', 'stopEmails', 'getAllSystemAvatars', 'getAvatarImageByType', 'getAvatarImageByID', 'getAvatarImageByOwner', 'getAllProjectTypes', 'getProjectTypeByKey'].includes(operation.id)) return failure(401, 'Sign in first.')

    if (/^\/rest\/(devinfo|builds|deployments)\//.test(url.pathname) && request.headers.get('Authorization') !== 'Bearer mock-development') return failure(403, 'program')
    if (url.pathname.endsWith('/cards') && request.headers.has('Authorization')) return failure(403, 'program')
    if (url.pathname.endsWith('/card') && request.headers.get('Authorization') !== 'Bearer mock-program') return failure(403, 'program')
    if (url.pathname.startsWith('/rest/gidora/1/oauth/') && request.headers.has('Authorization')) return failure(403, 'session')
    if (url.pathname === '/rest/gidora/1/jira-import' && request.headers.has('Authorization')) return failure(403, 'administrator')
    const values = operation.pattern.exec(url.pathname)!.slice(1).map(decodeURIComponent)
    const files: Context<OperationId>['files'] = []
    if (operation.id === 'addAttachment') {
      const form = await request.formData().catch(() => new FormData())
      for (const f of form.getAll('file')) {
        if (f instanceof File) files.push({ name: f.name, type: f.type || 'application/octet-stream', data: new Uint8Array(await f.arrayBuffer()) })
      }
    }
    const upload = ['createProjectAvatar', 'createIssueTypeAvatar', 'storeAvatar'].includes(operation.id)
    if (upload) files.push({ name: '', type: request.headers.get('Content-Type') ?? '', data: new Uint8Array(await request.arrayBuffer()) })
    const text = operation.id === 'addAttachment' || upload ? '' : await request.text()
    let body: unknown
    try {
      body = operation.id === 'setPreference' && request.headers.get('Content-Type')?.startsWith('text/plain') && !text.startsWith('"')
        ? text : text ? JSON.parse(text) : {}
    } catch {
      return failure(400, 'The request body is not valid JSON.')
    }
    const context = {
      state,
      view: views(state, url.origin),
      params: Object.fromEntries(operation.names.map((name, i) => [name, values[i]!])),
      query: url.searchParams,
      body,
      files,
    }
    try {
      state.reading = request.method === 'GET'
      const handler = handlers[operation.id] as (c: Context<OperationId>) => unknown
      const reply = handler(context as Context<OperationId>)
      followParents(state)
      if (reply instanceof Response) return reply
      return operation.status === 204 ? new Response(null, { status: 204 }) : json(operation.status, reply)
    } catch (error) {
      if (error instanceof ApiError) return failure(error.status, error.message, error.fields)
      throw error
    }
  }
}
