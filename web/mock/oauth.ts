import type { Schemas } from '../src/api/client'
import { permissions, registeredReturn, validReturn } from '../src/account/programs.ts'
import type { MockUser, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'

export function initialPrograms() {
  const programs: Schemas['Program'][] = [{ id: 'reports', name: 'Reports', description: '', active: true, confidential: false, redirects: ['https://reports.example.org/back'], scopes: ['read:jira-work', 'manage:jira-webhook'] }]
  const grants: (Schemas['ProgramGrant'] & { owner: string })[] = [{ id: 'reports', name: 'Reports', scopes: ['read:jira-work', 'manage:jira-webhook'], webhookCount: 2, owner: 'user-ada' }]
  return { programs, grants, revision: 1 }
}
function admin(state: State) {
  if (!state.admins.has(state.me)) throw new ApiError(403)
  return state.oauth.programs
}
function find(state: State, id?: string) {
  const program = state.oauth.programs.find((p) => p.id === id)
  if (!program) throw notFound('Program')
  return program
}
function validate(body: Schemas['ProgramDetails'], own = false) {
  if (own && !body.confidential) throw new ApiError(400, '', { ownAccount: 'Only a confidential program can have an account.' })
  if (body.name?.includes('\0') || body.description?.includes('\0') || !body.name?.trim() || body.name.length > 100 || body.description.length > 1000 || !body.scopes?.length || new Set(body.scopes).size !== body.scopes.length || body.scopes.some((s) => !Object.keys(permissions).includes(s))) throw new ApiError(400)
  const redirects = body.redirects ?? []
  if ((!redirects.length && !own) || redirects.length > 10 || new Set(redirects).size !== redirects.length || redirects.some((a) => !validReturn(a))) throw new ApiError(400, '', { redirects: 'Invalid address' })
}
function end(state: State, id: string) {
  state.oauth.grants = state.oauth.grants.filter((g) => g.id !== id)
  state.oauth.revision++
}
/** Gives the program's own account its name and state. */
function follow(state: State, p: Schemas['Program'], active: boolean) {
  if (!p.accountId) return
  let user = state.users.find((u) => u.accountId === p.accountId)
  if (!user) state.users.push(user = { accountId: p.accountId, displayName: '', emailAddress: '', active } satisfies MockUser)
  Object.assign(user, { displayName: p.name, active })
}
// The browser mock never issues program access tokens.
function programOnly(): never {
  throw new ApiError(403)
}
export const programHandlers = {
  getDynamicWebhooksForApp: programOnly,
  registerDynamicWebhooks: programOnly,
  deleteWebhookById: programOnly,
  refreshWebhooks: programOnly,
  getFailedWebhooks: programOnly,
  listPrograms: ({ state }) => admin(state).map((p) => ({
    ...p, webhookCount: state.oauth.grants.reduce((sum, g) => g.id === p.id ? sum + (g.webhookCount ?? 0) : sum, 0),
  })),
  registerProgram({ state, body }) {
    const list = admin(state)
    const { ownAccount, ...details } = body
    validate(body, ownAccount)
    if (list.length >= 100) throw new ApiError(400)
    const id = String(state.nextId++)
    const program = { ...details, id, ...(ownAccount && { accountId: 'program-' + id }) }
    list.push(program)
    follow(state, program, program.active)
    return program.confidential ? { ...program, secret: crypto.randomUUID() } : program
  },
  editProgram({ state, params, body }) {
    admin(state)
    const p = find(state, params.clientId)
    const { ownAccount, ...details } = body
    if (p.accountId && ownAccount === false) throw new ApiError(400, '', { ownAccount: 'The account stays. Turn the program off instead.' })
    validate(body, !!p.accountId || ownAccount)
    if (body.confidential !== p.confidential) throw notFound('Program')
    end(state, p.id)
    if (ownAccount) p.accountId ??= 'program-' + p.id
    Object.assign(p, details)
    follow(state, p, p.active)
    return p
  },
  renewProgramSecret({ state, params, query }) {
    admin(state)
    const p = find(state, params.clientId)
    if (!p.confidential) throw notFound('Program')
    p.oldSecretUntil = query.get('keepOld') === 'true' ? new Date(Date.now() + 86400000).toISOString() : undefined
    return { ...p, secret: crypto.randomUUID() }
  },
  deleteProgram({ state, params }) {
    const list = admin(state)
    const p = find(state, params.clientId)
    end(state, p.id)
    follow(state, p, false)
    list.splice(list.indexOf(p), 1)
    return undefined
  },
  listGrants: ({ state }) => state.oauth.grants.filter((g) => g.owner === state.me).map(({ id, name, scopes, webhookCount = 0 }) => ({ id, name, scopes, webhookCount })),
  withdrawGrant({ state, params }) {
    const list = state.oauth.grants
    const i = list.findIndex((g) => g.owner === state.me && g.id === params.clientId)
    if (i < 0) throw notFound('Grant')
    list.splice(i, 1)
    return undefined
  },
  programConsent({ state, body }) {
    const q = new URLSearchParams(body.query)
    const p = find(state, q.get('client_id') ?? '')
    const redirect = q.get('redirect_uri') ?? ''
    const scopes = (q.get('scope') ?? '').split(' ')
    if (!p.active) throw notFound('Program')
    if (!registeredReturn(redirect, p.redirects) || [...q.keys()].some((k) => q.getAll(k).length > 1)) throw new ApiError(400)
    const back = new URL(redirect)
    back.searchParams.set('iss', globalThis.location?.origin ?? 'http://localhost')
    if (q.has('state')) back.searchParams.set('state', q.get('state')!)
    const revision = JSON.stringify([state.oauth.revision, state.me, body.query])
    const old = state.oauth.grants.find((g) => g.owner === state.me && g.id === p.id)
    const covered = scopes.every((s) => old?.scopes.includes(s))
    if (q.get('response_type') !== 'code') back.searchParams.set('error', 'unsupported_response_type')
    else if (q.get('code_challenge_method') !== 'S256' || !/^[\w-]{43}$/.test(q.get('code_challenge') ?? '')) back.searchParams.set('error', 'invalid_request')
    else if (!scopes.every((s) => p.scopes.includes(s))) back.searchParams.set('error', 'invalid_scope')
    else if (!body.decision && !(p.confidential && covered)) return { name: p.name, description: p.description, scopes, redirect, revision }
    else if (body.decision && (!['allow', 'deny'].includes(body.decision) || body.revision !== revision)) throw new ApiError(400)
    else if (body.decision === 'deny') back.searchParams.set('error', 'access_denied')
    else {
      if (!old && state.oauth.grants.filter((g) => g.owner === state.me).length >= 50) throw new ApiError(400)
      if (!old) state.oauth.grants.push({ owner: state.me, id: p.id, name: p.name, scopes })
      else if (!covered) Object.assign(old, { scopes, webhookCount: 0 })
      back.searchParams.set('code', crypto.randomUUID())
    }
    return { location: back.href }
  },
} satisfies Partial<Handlers>
