import type { Schemas } from '../src/api/client'
import type { MockIssue, State } from './data.ts'
import { placeOf } from './sprints.ts'
import { inGroup, knownLevels, seesIssue, isFound, canWatch, visibleUsers, visibleVoters, voterIds, watcherIds, categoryOf, visibleTypes, visiblePriorities } from './data.ts'
import { seconds } from '../src/issues/duration.ts'
import { tracking, visibleWork } from './worklogs.ts'
import { componentIds } from './components.ts'
import { functionVersions, versionFunctions, versionIds } from './versions.ts'
import { existsFor, knowsOption } from './contexts.ts'
import { activeFields, type MockField } from './fields.ts'
import { ApiError } from './errors.ts'
import { linkedTo } from './links.ts'
import { parentOf } from './parents.ts'

type Clause = Schemas['JqlQueryClause']
type Operand = Schemas['JqlQueryUnitaryOperand']

const durations = ['originalEstimate', 'remainingEstimate', 'timeSpent']
const versions = ['fixVersion', 'affectedVersion']
const isVersion = (field: string) => versions.includes(field)
const people = ['worklogAuthor', 'assignee', 'reporter', 'voter', 'watcher']
function personId(state: State, value: string) {
  const visible = new Set(visibleUsers(state).map((u) => u.accountId))
  for (const i of state.issues) {
    if (!seesIssue(state, i)) continue
    visible.add(i.reporter)
    if (i.assignee) visible.add(i.assignee)
  }
  const users = state.users.filter((u) => visible.has(u.accountId)).sort((a, b) => a.accountId.localeCompare(b.accountId))
  const same = (s: string) => s.toLowerCase() === value.toLowerCase()
  return users.find((u) => u.accountId === value)?.accountId ?? users.find((u) => same(u.displayName))?.accountId ??
    users.find((u) => (state.me === u.accountId || state.admins.has(state.me)) && same(u.emailAddress))?.accountId
}

function issueKeys(state: State, issue: MockIssue) {
  const former = state.projects.find(p => p.id === issue.projectId)?.formerKeys ?? []
  const moved = (issue.former ?? []).map(f => state.projects.find(p => p.id === f.project)?.key + '-' + f.number)
  return [issue.key, issue.id, ...moved, ...former.map(k => k + '-' + issue.key.split('-')[1])]
}

function levelIds(state: State, value: string) {
  const levels = state.projects.flatMap(p => knownLevels(state, p.id))
  return levels.some(l => l.id === value) ? [value] : levels.filter(l => l.name.toLowerCase() === value.toLowerCase()).map(l => l.id)
}
const sprintStates: Record<string, string> = { opensprints: 'active', closedsprints: 'closed', futuresprints: 'future' }
/** Several sprints can have the same name. An ID wins over names. */
function sprintIds(state: State, value: string, isFunction = false) {
  const visible = state.sprints.filter((s) => canWatch(state, s.projectId, state.me))
  const found = isFunction ? visible.filter((s) => s.state === sprintStates[value.toLowerCase()])
    : visible.filter((s) => String(s.id) === value)
  return (found.length || isFunction ? found : visible.filter((s) => s.name.toLowerCase() === value.toLowerCase())).map((s) => String(s.id))
}

const reference = (f: MockField) => 'cf[' + f.context + ']'
export const catalog = (state: State) => new Map(activeFields(state).map(f => [reference(f), f]))
/** An ID, or a name in every context that the person knows. */
function choiceIds(state: State, f: MockField, value: string) {
  const known = f.options.filter(o => knowsOption(state, f, o))
  const exact = known.filter(o => o.id === value)
  return (exact.length ? exact : known.filter(o => o.value.toLowerCase() === value.toLowerCase())).map(o => o.id)
}
const person = (name: string, f?: MockField) => people.includes(name) || f?.kind.endsWith('userpicker')

// A query can have more significant digits than a stored issue number.
function decimal(value: string) {
  const [mantissa, exponent] = value.toLowerCase().split('e')
  const [whole, fraction = ''] = mantissa!.split('.')
  return { digits: BigInt(whole! + fraction), scale: fraction.length - Number(exponent ?? 0) }
}

function compareNumbers(a: string, b: string) {
  const x = decimal(a), y = decimal(b)
  const scale = Math.max(x.scale, y.scale)
  const difference = x.digits * 10n ** BigInt(scale - x.scale) - y.digits * 10n ** BigInt(scale - y.scale)
  return difference === 0n ? 0 : difference > 0n ? 1 : -1
}

const units: Record<string, number> = { w: 604800000, d: 86400000, h: 3600000, m: 60000 }
const dated = (f?: MockField) => f?.kind === 'datepicker' || f?.kind === 'datetime'
/** Written like the values of a field with a date and a time. */
function instant(value: string, now: number) {
  const unit = units[value.slice(-1)]
  if (!unit) {
    const [date, time = '00:00'] = value.replaceAll('/', '-').split(' ')
    return `${date}T${time}:00.000+0000`
  }
  const delta = Number(value.slice(0, -1)) * unit
  if (Math.abs(delta) > 9223372036854) return undefined
  return new Date(now + delta).toISOString().replace('Z', '+0000')
}

// Use token positions so a quoted phrase that looks like a clause stays intact.
export function sanitize(state: State, query: string, recipient: string) {
  const custom = catalog(state)
  const target = { ...state, me: recipient }
  let result = query
  const edits: { start: number; end: number; id: string }[] = []
  parse(query, state, true, custom, (field, value, token) => {
    const same = (v: string) => v.toLowerCase() === value.toLowerCase()
    function ids(s: State) {
      const f = custom.get(field)
      if (field === 'project') return s.projects.filter(p => canWatch(s, p.id, s.me) && [p.id, p.name, p.key, ...(p.formerKeys ?? [])].some(same)).map(p => p.id)
      if (field === 'key' || field === 'parent') return s.issues.filter(i => seesIssue(s, i) && issueKeys(s, i).some(same)).map(i => i.id)
      if (field === 'group') return s.admins.has(s.me) ? s.groups.filter(g => g.name === value).map(g => g.groupId) : []
      if (person(field, f)) return [personId(s, value)].filter(Boolean)
      if (field === 'level') return levelIds(s, value)
      if (field === 'component') return componentIds(s, value)
      if (field === 'sprint') return sprintIds(s, value)
      if (isVersion(field)) return versionIds(s, value)
      if (f?.kind.endsWith('select')) return choiceIds(s, f, value)
      if (field === 'type' || field === 'priority') return (field === 'type' ? visibleTypes(s) : visiblePriorities(s)).filter(x => same(x.id) || same(x.name)).map(x => x.id)
      return []
    }
    const own = ids(state)
    if (!own.length || (recipient && own.join() === ids(target).join())) return
    if (own.length !== 1) throw new ApiError(400, 'Ambiguous reference.')
    edits.push({ start: token.index!, end: token.index! + token[0].length, id: own[0]! })
  })
  for (const { start, end, id } of edits.reverse()) result = result.slice(0, start) + JSON.stringify(id) + result.slice(end)
  return result
}

// The mock needs the same tree for the parse response and for matching issues.
export function parse(jql: string, state: State, validate = true, custom = catalog(state), visit?: (field: string, value: string, token: RegExpMatchArray) => void): Schemas['JqlQuery'] {
  if ([...jql].length > 10000) throw new ApiError(400, 'line 1, column 10001: Query too long.')
  const tokens = Array.from(jql.matchAll(/"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\s!~=><&|(),"'\\]+|&&|\|\||!=|!~|>=|<=|\S/gu))
  let at = 0
  function invalid(message = 'Invalid query.'): never {
    const before = jql.slice(0, tokens[at]?.index)
    const lines = before.split('\n')
    throw new ApiError(400, `line ${lines.length}, column ${[...lines.at(-1)!].length + 1}: ${message}`)
  }
  const peek = () => tokens[at]?.[0].toLowerCase()
  function accept(s: string) {
    if (peek() !== s) return false
    at++
    return true
  }
  function literal() {
    const token = tokens[at++]?.[0] ?? invalid()
    if (/^["']/.test(token) && token.length > 1) return token.slice(1, -1).replace(/\\(.)/gs, '$1')
    if (/^[!~=><&|(),"'\\]/.test(token)) invalid()
    return token
  }
  function field() {
    const raw = literal().toLowerCase()
    const key = ['issuekey', 'issue', 'id'].includes(raw) ? 'key' : raw === 'due' ? 'duedate' : raw === 'statuscategory' ? 'statusCategory' : versions.find((v) => v.toLowerCase() === raw) ?? raw
    const time = [...durations, 'worklogDate', 'worklogAuthor'].find(k => k.toLowerCase() === raw)
    if (time) return { name: time }
    if (Object.hasOwn(fields, key)) return { name: key === 'issuetype' ? 'type' : key }
    if (key === 'createddate' || key === 'updateddate') return { name: key.slice(0, -4) }
    if (custom.has(key)) return { name: key }
    const matches = /^(cf\[\d+\]|customfield_\d+)$/.test(key) ? [] :
      [...custom.values()].filter(f => f.name.toLowerCase() === key)
    if (matches.length === 1) return { name: reference(matches[0]!) }
    at--
    if (matches.length) invalid('Ambiguous field, choose from ' + matches.map(reference).join(', '))
    return invalid('Unknown field ' + raw)
  }
  function argument(field?: string) {
    if (/^(and|or|not|order|by|asc|desc|in|is|was|changed)$/i.test(peek() ?? '')) invalid()
    const raw = peek() ?? ''
    if (!/^["']/.test(raw) && /[;[\]{}?*%#$^]/.test(raw)) invalid()
    const value = literal()
    if (field) visit?.(field, value, tokens[at - 1]!)
    if (value.includes('\0')) invalid()
    return value
  }
  const versionCall = () => tokens[at + 1]?.[0] === '(' && Object.hasOwn(versionFunctions, peek() ?? '') ? versionFunctions[peek()!] : undefined
  function versionOperand(): Operand {
    const { name, list } = versionCall()!
    at += 2
    if (list && accept(')')) return { function: name, arguments: [] }
    const project = argument('project')
    if (!project || !accept(')') || (validate && !functionVersions(state, name, project))) invalid()
    return { function: name, arguments: [project] }
  }
  function operand(field: string): Operand {
    const f = custom.get(field)
    if (peek() === 'currentuser' && tokens[at + 1]?.[0] === '(') {
      at += 2
      if (!person(field, f) || !accept(')')) invalid()
      return { function: 'currentUser', arguments: [] }
    }
    const states = tokens[at + 1]?.[0] === '(' && field === 'sprint' && sprintStates[peek() ?? '']
    if (states) {
      const name = tokens[at]![0].toLowerCase()
      at += 2
      if (!accept(')')) invalid()
      return { function: name.replace('sprints', 'Sprints'), arguments: [] }
    }
    if (isVersion(field) && versionCall()) return versionOperand()
    if (peek() === 'empty' || peek() === 'null') invalid()
    const value = argument(field)
    if (durations.includes(field) && seconds(value) == null) invalid()
    if ((f?.kind === 'float' || field === 'votes') && !/^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d{1,3})?$/.test(value)) invalid('Expected a decimal number.')
    if ((dated(f) || ['created', 'updated', 'duedate', 'worklogDate'].includes(field)) && !/^[+-]?\d+[wdhm]$/.test(value)) {
      if (value.includes('/') && value.includes('-')) invalid()
      const date = value.replaceAll('/', '-')
      if (!/^\d{4}-\d\d-\d\d( [01]\d:[0-5]\d| 2[0-3]:[0-5]\d)?$/.test(date)) invalid()
      const day = date.slice(0, 10)
      if (!Number.isFinite(Date.parse(day)) || !new Date(day).toISOString().startsWith(day)) invalid()
    }
    if (validate) {
      if (dated(f) && (!instant(value, Date.now()) || value.startsWith('0000-') || value.startsWith('0000/'))) invalid()
      if (f?.kind.endsWith('select') && !choiceIds(state, f, value).length) invalid()
      const equal = (v: string) => v.toLowerCase() === value.toLowerCase()
      if (field === 'project' && !state.projects.some((p) => canWatch(state, p.id, state.me) && [p.id, p.name, p.key, ...(p.formerKeys ?? [])].some(equal))) invalid()
      if (['key', 'parent'].includes(field) && !state.issues.some((i) => seesIssue(state, i) && issueKeys(state, i).some(equal))) invalid()
      if (person(field, f) && !personId(state, value)) invalid()
      if (field === 'level' && !levelIds(state, value).length) invalid()
      if (field === 'component' && !componentIds(state, value).length) invalid()
      if (isVersion(field) && !versionIds(state, value).length) invalid()
      if (field === 'sprint' && !sprintIds(state, value).length) invalid()
      const choices = field === 'type' ? visibleTypes(state) : field === 'status' ? state.statuses : field === 'priority' ? visiblePriorities(state) : undefined
      if (choices && !choices.some((c) => equal(c.id) || equal(c.name))) invalid()
    }
    return { value }
  }
  function term(depth: number): Clause {
    if (depth > 50) invalid()
    if (accept('not') || accept('!')) return { operator: 'not', clauses: [term(depth + 1)] }
    if (accept('(')) {
      const child = expression(depth + 1)
      if (!accept(')')) invalid()
      return child
    }
    const f = field()
    const kind = custom.get(f.name)?.kind
    const nullable = !!kind || ['originalEstimate', 'remainingEstimate', 'worklogDate', 'worklogAuthor', 'priority', 'resolution', 'assignee', 'reporter', 'voter', 'watcher', 'labels', 'duedate', 'description', 'level', 'sprint', 'attachments', 'parent', 'component', ...versions].includes(f.name)
    const words = kind === 'textfield' || kind === 'textarea' || ['text', 'summary', 'description'].includes(f.name)
    if (accept('is')) {
      if (!nullable) invalid()
      const operator = accept('not') ? 'is not' : 'is'
      if (!accept('empty') && !accept('null')) invalid()
      return { field: f, operator, operand: { keyword: 'empty' } }
    }
    if (f.name === 'attachments') invalid('expected an operator for attachments (choose from IS, IS NOT)')
    const negative = accept('not')
    if (accept('in')) {
      if (words) invalid()
      if (peek() === 'membersof' && tokens[at + 1]?.[0] === '(') {
        if (!person(f.name, custom.get(f.name))) invalid()
        if (!state.admins.has(state.me)) invalid('only server administrators can use membersOf()')
        at += 2
        const name = argument('group')
        if (!name || !accept(')')) invalid()
        if (validate && !state.groups.some(g => g.name === name)) invalid('unknown group ' + JSON.stringify(name))
        return { field: f, operator: negative ? 'not in' : 'in', operand: { function: 'membersOf', arguments: [name] } }
      }
      if (peek() === 'linkedissues' && tokens[at + 1]?.[0] === '(') {
        if (f.name !== 'key') invalid('use linkedIssues() with issue')
        at += 2
        const values = [argument('key')]
        if (accept(',')) values.push(argument())
        if (values.includes('') || !accept(')')) invalid()
        const issue = state.issues.find((i) => seesIssue(state, i) && issueKeys(state, i).some((k) => k.toLowerCase() === values[0]!.toLowerCase()))
        if (validate && !(issue && linkedTo(state, issue, values[1]))) invalid()
        return { field: f, operator: negative ? 'not in' : 'in', operand: { function: 'linkedIssues', arguments: values } }
      }
      // A function can take the place of a list.
      if (f.name === 'sprint' && sprintStates[peek() ?? ''] && tokens[at + 1]?.[0] === '(') {
        return { field: f, operator: negative ? 'not in' : 'in', operand: { values: [operand(f.name)] } }
      }
      if (isVersion(f.name) && versionCall()?.list) return { field: f, operator: negative ? 'not in' : 'in', operand: { values: [operand(f.name)] } }
      if (!accept('(')) invalid()
      const values = [operand(f.name)]
      while (accept(',')) {
        if (values.length >= 1000) invalid()
        values.push(operand(f.name))
      }
      if (!accept(')')) invalid()
      return { field: f, operator: negative ? 'not in' : 'in', operand: { values } }
    }
    const op = peek()
    if (negative || !op || !['=', '!=', '~', '!~', '>', '<', '>=', '<='].includes(op)) invalid()
    if (words !== op.includes('~')) invalid()
    if (/[<>]/.test(op) && kind !== 'float' && !dated(custom.get(f.name)) && !['key', ...durations, 'worklogDate', 'votes', 'priority', 'created', 'updated', 'duedate'].includes(f.name)) invalid()
    at++
    const value = nullable && (op === '=' || op === '!=') && (accept('empty') || accept('null'))
      ? { keyword: 'empty' as const } : operand(f.name)
    if ('function' in value && (f.name === 'sprint' || versionFunctions[value.function.toLowerCase()]?.list)) invalid('Use this function with IN or NOT IN.')
    return { field: f, operator: (op === '!~' ? '~=' : op) as Schemas['FieldValueClause']['operator'], operand: value }
  }
  function expression(depth: number): Clause {
    const groups: Clause[] = []
    do {
      const clauses = [term(depth)]
      while (accept('and') || accept('&&')) clauses.push(term(depth))
      groups.push(clauses.length === 1 ? clauses[0]! : { operator: 'and', clauses })
    } while (accept('or') || accept('||'))
    return groups.length === 1 ? groups[0]! : { operator: 'or', clauses: groups }
  }
  const tree: Schemas['JqlQuery'] = {}
  if (peek() && peek() !== 'order') tree.where = expression(0)
  if (accept('order')) {
    if (!accept('by')) invalid()
    tree.orderBy = { fields: [] }
    do {
      const f = field()
      const kind = custom.get(f.name)?.kind
      if (f.name === 'worklogAuthor' || f.name === 'worklogDate' || f.name === 'text' || f.name === 'attachments' || f.name === 'parent' || f.name === 'component' || isVersion(f.name) || kind === 'textarea' || kind?.startsWith('multi')) invalid('Choose a sortable field.')
      const desc = accept('desc')
      if (!desc) accept('asc')
      tree.orderBy.fields.push({ field: f, direction: desc ? 'desc' : 'asc' })
    } while (accept(','))
  }
  if (peek()) invalid()
  return tree
}

export function mockSearch(state: State, jql: string, boardQueries?: string[]): MockIssue[] {
  const custom = catalog(state)
  const tree = parse(jql, state, true, custom)
  const extra = boardQueries?.map((query) => parse(query, state, true, custom))
  const now = Date.now()
  const ids = new Map<string, string>()
  function read(field: string, i: MockIssue) {
    const f = custom.get(field)
    if (!f) return fields[field as keyof typeof fields](state, i).map(v => v.toLowerCase())
    const list = existsFor(f, i) ? i.custom?.[f.id] ?? [] : []
    if (f.kind === 'textarea') return list.map(v => plain(v as Record<string, unknown>).replace(/^ +| +$/g, '')).filter(Boolean)
    return list.map(String)
  }
  function matches(i: MockIssue, node: Clause, negated = false): boolean {
    const op = node.operator
    if ('clauses' in node) {
      if (op === 'not') return matches(i, node.clauses[0]!, !negated)
      const check = (c: Clause) => matches(i, c, negated)
      return (op === 'or') !== negated ? node.clauses.some(check) : node.clauses.every(check)
    }
    if (!('operand' in node)) return false
    const f = custom.get(node.field.name)
    const actual = read(node.field.name, i)
    const empty = !actual.length || (!f && actual[0] === 'empty')
    if ('keyword' in node.operand) return (empty === (op === 'is' || op === '=')) !== negated
    if ('function' in node.operand && node.operand.function === 'membersOf') {
      if (empty) return false
      const [name] = node.operand.arguments
      const group = state.groups.find(g => g.name === name)!
      return actual.some(id => inGroup(state, group, id)) === ((op === 'in') !== negated)
    }
    if ('function' in node.operand && node.operand.function === 'linkedIssues') {
      const [key, description] = node.operand.arguments
      const issue = state.issues.find((x) => seesIssue(state, x) && issueKeys(state, x).some((k) => k.toLowerCase() === key!.toLowerCase()))!
      return linkedTo(state, issue, description)!.has(i) === ((op === 'in') !== negated)
    }
    if ((f || [...durations, 'worklogDate', 'worklogAuthor', 'voter', 'level', 'parent', 'component', ...versions].includes(node.field.name)) && empty) return false
    const values = 'values' in node.operand ? node.operand.values : [node.operand]
    const wanted = values.flatMap((v) => {
      if ('function' in v && isVersion(node.field.name)) return functionVersions(state, v.function, v.arguments[0]) ?? []
      if ('function' in v) return sprintStates[v.function.toLowerCase()] ? sprintIds(state, v.function, true) : state.me
      if (node.field.name === 'level' && 'value' in v) return levelIds(state, v.value)
      if (node.field.name === 'component' && 'value' in v) return componentIds(state, v.value)
      if (isVersion(node.field.name) && 'value' in v) return versionIds(state, v.value)
      if (node.field.name === 'sprint' && 'value' in v) return sprintIds(state, v.value)
      if (!('value' in v)) return 'empty'
      if (f?.kind.endsWith('select')) return choiceIds(state, f, v.value)
      if (durations.includes(node.field.name)) return String(seconds(v.value))
      if (node.field.name === 'worklogDate' || f?.kind === 'datepicker') return instant(v.value, now)!.slice(0, 10)
      if (f?.kind === 'datetime') return instant(v.value, now)!
      if (!person(node.field.name, f)) return v.value.toLowerCase()
      if (!ids.has(v.value)) ids.set(v.value, personId(state, v.value)!)
      return ids.get(v.value)!
    })
    if (op === '~' || op === '~=') {
      const split = (text: string) => text.split(/[\s,.!?():;/"]+/).filter(Boolean)
      const words = split(actual.join(' ').toLowerCase())
      const search = split(wanted[0]!)
      return !!search.length && search.every(word => words.includes(word)) === ((op === '~') !== negated)
    }
    const numeric = durations.includes(node.field.name) || f?.kind === 'float' || node.field.name === 'votes'
    if (op === '>' || op === '>=' || op === '<' || op === '<=') {
      if (node.field.name === 'worklogDate') return actual.some(v => v === wanted[0] ? op.endsWith('=') : op.startsWith('>') === (v > wanted[0]!)) !== negated
      const cmp = numeric ? compareNumbers(actual[0]!, wanted[0]!) :
        (actual[0] ?? '').localeCompare(wanted[0]!, undefined, { numeric: true })
      return (cmp === 0 ? op.endsWith('=') : op.startsWith('>') === (cmp > 0)) !== negated
    }
    const hit = numeric ? wanted.some(v => compareNumbers(v, actual[0]!) === 0) : actual.some(a => wanted.includes(a))
    if (op === '!=' || op === 'not in') return (!hit && !empty) !== negated
    return hit !== negated
  }
  if (extra) return state.issues.filter((i) => !i.archived && seesIssue(state, i) && (!tree.where || matches(i, tree.where)) && extra.every((q) => !q.where || matches(i, q.where)))
  const found = state.issues.filter((i) => isFound(state, i) && (!tree.where || matches(i, tree.where)))
  return found.sort((a, b) => {
    for (const { field, direction } of tree.orderBy?.fields ?? [{ field: { name: 'created' }, direction: 'desc' }]) {
      const sortValue = (i: MockIssue) => ['watcher', 'voter'].includes(field.name) ? read(field.name, i).join(',') : field.name === 'sprint' ? firstSprint(state, i)
        : field.name === 'priority' ? String(state.priorities.find((p) => p.id === i.priorityId)?.position ?? 0)
          : field.name === 'resolution' ? place(state, i) : read(field.name, i)[0]
      const x = sortValue(a), y = sortValue(b)
      if (x === y) continue
      const f = custom.get(field.name)
      if (x == null || y == null) return x == null ? 1 : -1
      if (!f && (!x || !y || x === 'empty' || y === 'empty')) return !x || x === 'empty' ? 1 : -1
      const sign = (field.name === 'priority') === (direction === 'desc') ? 1 : -1
      if (f?.kind === 'float') return sign * (Number(x) - Number(y))
      if (f?.kind === 'select') return sign * (f.options.findIndex(o => o.id === x) - f.options.findIndex(o => o.id === y))
      const cmp = x.localeCompare(y, undefined, { numeric: !f })
      if (cmp) return sign * cmp
    }
    return Number(b.id) - Number(a.id)
  })
}

/** The place of the issue's resolution in the list. */
function place(state: State, i: MockIssue) {
  return i.resolutionId && String(state.resolutions.findIndex((r) => r.id === i.resolutionId) + 1)
}

/** The place of the first of the issue's sprints. */
function firstSprint(state: State, i: MockIssue) {
  const places = state.sprints.filter((s) => s.id === i.sprintId || s.issues.has(i.id)).map(placeOf)
  return places.length ? String(Math.min(...places)) : undefined
}
const named = (list: { id: string; name: string }[], id: string) => [id, ...list.filter((x) => x.id === id).map((x) => x.name)]
type Values = (state: State, issue: MockIssue) => string[]
const project: Values = (state, i) => state.projects.filter((p) => p.id === i.projectId).flatMap((p) => [p.id, p.key, p.name, ...(p.formerKeys ?? [])])
const type: Values = (state, i) => named(state.types, i.typeId)
function plain(node: Record<string, unknown>): string {
  if (node.type === 'text') return String(node.text)
  return Array.isArray(node.content) ? node.content.map(plain).join('') + ' ' : ''
}
const text: Values = (_, i) => [i.summary, ...(i.description?.content.map(plain) ?? [])]
const fields = {
  project,
  type,
  issuetype: type,
  status: ((s, i) => named(s.statuses, i.statusId)) as Values,
  priority: ((s, i) => named(s.priorities, i.priorityId)) as Values,
  statusCategory: ((s, i) => {
    const c = categoryOf(s, i.statusId)
    return [String(c.id), c.key, c.name]
  }) as Values,
  resolution: ((s, i) => i.resolutionId ? named(s.resolutions, i.resolutionId) : []) as Values,
  description: ((_, i) => i.description ? [i.description.content.map(plain).join('')] : []) as Values,
  assignee: ((_, i) => [i.assignee ?? 'empty']) as Values,
  reporter: ((_, i) => [i.reporter]) as Values,
  voter: ((state, i) => visibleVoters(state, i).map((u) => u.accountId).sort()) as Values,
  timeSpent: ((s, i) => [String(tracking(s, i).timespent ?? 0)]) as Values,
  originalEstimate: ((_, i) => i.original == null ? [] : [String(i.original)]) as Values,
  remainingEstimate: ((_, i) => i.remaining == null ? [] : [String(i.remaining)]) as Values,
  worklogDate: ((s, i) => visibleWork(s, i).map(w => new Date(w.started).toISOString().slice(0, 10))) as Values,
  worklogAuthor: ((s, i) => visibleWork(s, i).map(w => w.author)) as Values,
  votes: ((state, i) => [String(voterIds(state, i).length)]) as Values,
  watcher: watcherIds,
  attachments: ((_, i) => i.files.map(file => file.id)) as Values,
  level: ((_, i) => i.level ? [i.level] : []) as Values,
  labels: ((_, i) => i.labels) as Values,
  component: ((_, i) => i.components) as Values,
  fixVersion: ((_, i) => i.fixVersions) as Values,
  affectedVersion: ((_, i) => i.versions) as Values,
  sprint: ((s, i) => s.sprints.filter((x) => x.id === i.sprintId || x.issues.has(i.id)).map((x) => String(x.id))) as Values,
  key: ((state, i) => issueKeys(state, i)) as Values,
  parent: ((state, i) => {
    const parent = parentOf(state, i)
    return parent ? issueKeys(state, parent) : []
  }) as Values,
  created: ((_, i) => [i.created]) as Values,
  updated: ((_, i) => [i.updated]) as Values,
  duedate: ((_, i) => (i.duedate ? [i.duedate] : [])) as Values,
  summary: ((_, i) => [i.summary]) as Values,
  text,
}
