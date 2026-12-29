import { randomUUID } from 'node:crypto'
import type { Schemas } from '../src/api/client'
import { cloudSite } from '../src/people/jira.ts'
import type { State } from './data'
import { ApiError } from './errors.ts'

type Run = Schemas['JiraRun']
const imports = new WeakMap<State, number>()
export const importingWith = (state: State) => imports.get(state)
const runs = new WeakMap<State, Run>()
const idle = (): Run => ({ id: '', step: 'idle', site: '', email: '', problem: '', projects: [], people: [] })

export function jira(state: State, body?: Schemas['JiraAction']): Run {
  const run = runs.get(state) ?? idle()
  if (!body) {
    if (run.step === 'checking') {
      run.step = 'checked'
      run.people = [{ id: 'mei', name: 'Mei Tanaka', email: '', match: '' }]
      for (const p of run.projects) {
        p.estimate = p.issues = 2
        p.findings = [{ group: 'comes', code: 'keys', count: 2, args: [p.key + '-1', p.key + '-3'] }]
      }
    } else if (run.step === 'importing') {
      const scheme = imports.get(state)
      if (!scheme) throw new ApiError(409)
      imports.delete(state)
      run.step = 'done'
      for (const p of run.projects) {
        p.done = true
        p.issues = p.complete = 2
        p.files = 1
        const id = String(state.nextId++)
        state.projectSchemes.set(id, scheme)
        state.projects.push({ id, key: p.key, name: p.name, description: '', leadAccountId: state.me })
        state.roleMembers.add(`${id}/1/${state.me}`)
      }
    }
    return run
  }
  const conflict = new ApiError(409, 'conflict')
  const { action, site = '', keys = [] } = body
  const email = body.email?.toLowerCase() ?? ''
  if ((body.id ?? '') !== run.id) throw conflict
  if (['list', 'check', 'start', 'resume'].includes(action) && !body.token?.trim()) throw new ApiError(400, '', { token: 'token' })
  if (action === 'list' || action === 'check') {
    if (run.step !== 'idle') throw conflict
    if (!cloudSite(site) || !email.includes('@')) throw new ApiError(400)
    const projects = ['SHOP', 'DEMO', 'A_B'].map((key) => ({
      key, name: key, estimate: 0, issues: 0, complete: 0, accounts: 0, files: 0, done: false, findings: [],
      reason: key === 'A_B' ? 'invalidKey' : state.projects.some((p) => p.key === key || p.formerKeys?.includes(key)) ? 'taken' : '',
    }))
    if (action === 'list') return { ...idle(), site, email, step: 'choose', projects }
    const chosen = projects.filter((p) => !p.reason && keys.includes(p.key))
    if (!chosen.length || chosen.length !== keys.length) throw new ApiError(400, '', { keys: 'taken' })
    Object.assign(run, { id: randomUUID(), site, email, projects: chosen, step: 'checking' })
    runs.set(state, run)
  } else if (action === 'discard' && ['checked', 'paused', 'done'].includes(run.step)) {
    imports.delete(state)
    runs.delete(state)
    return idle()
  } else if (action === 'stop' && ['checking', 'importing'].includes(run.step)) run.step = 'paused'
  else if (action === 'resume' && run.step === 'paused') {
    run.id = randomUUID()
    run.step = run.projects[0]?.estimate ? 'importing' : 'checking'
  } else if (run.step === 'checked' && ['match', 'start'].includes(action)) {
    const address = body.addresses?.mei?.trim().toLowerCase() ?? ''
    if (address && !address.includes('@')) throw new ApiError(400, '', { 'address.mei': 'email' })
    const match = state.users.find((u) => u.emailAddress === address)
    if (action === 'match') return { ...run, people: [{ ...run.people[0]!, email: address, match: match?.displayName ?? '' }] }
    run.id = randomUUID()
    run.people = []
    imports.set(state, state.defaultScheme)
    run.step = 'importing'
    for (const p of run.projects) p.issues = p.complete = 0
  } else throw conflict
  return run
}
