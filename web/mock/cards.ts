import type { Schemas } from '../src/api/client'
import { webHost } from '../src/issues/webLinks.ts'
import { isArchived, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'

// The mock knows one program that shows cards. server.ts asks for its token.
const program = 'Books'
const all = new WeakMap<State, Map<string, Schemas['IssueCard']>>()

const text = (value: unknown, length: number) => typeof value === 'string' && !!value.trim() && !/\p{Cc}/u.test(value) && [...value].length <= length
function check({ title, state, url, lines = [] }: Schemas['CardDetails']) {
  const errors: Record<string, string> = {}
  if (!text(title, 255)) errors.title = 'Enter a title of one line with at most 255 characters.'
  if (state !== undefined && !['good', 'inProgress', 'attention', 'problem'].includes(state)) errors.state = 'Use good, inProgress, attention or problem.'
  if (url !== undefined && !webHost(url)) errors.url = 'Enter a complete address that starts with https:// or http://.'
  if (!Array.isArray(lines) || lines.length > 10 || !lines.every((line) => line && text(line.name, 100) && text(line.value, 255))) errors.lines = 'Use at most 10 lines, each with a name and a value.'
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
}

export function cardHandlers(find: (s: State, key: string) => MockIssue | undefined) {
  function issueCards(state: State, key: string) {
    const issue = find(state, key)
    if (!issue) throw notFound('Issue')
    if (!all.has(state)) all.set(state, new Map())
    return { id: issue.id, cards: all.get(state)! }
  }
  function toChange(state: State, key: string) {
    const found = issueCards(state, key)
    if (isArchived(state, find(state, key)!)) throw new ApiError(409, 'The issue is archived.')
    return found
  }
  return {
    getIssueCards({ state, params }) {
      const { id, cards } = issueCards(state, params.issueIdOrKey!)
      const card = cards.get(id)
      return { cards: card ? [card] : [] }
    },
    getIssueCard({ state, params }) {
      const { id, cards } = issueCards(state, params.issueIdOrKey!)
      const card = cards.get(id)
      if (!card) throw notFound('Card')
      return card
    },
    setIssueCard({ state, params, body }): undefined {
      const { id, cards } = toChange(state, params.issueIdOrKey!)
      check(body)
      const { title, state: condition, url, lines = [] } = body
      cards.set(id, { programId: 'books', program, title: title.trim(), ...(condition && { state: condition }), ...(url && { url }), lines, updated: new Date().toISOString() })
    },
    deleteIssueCard({ state, params }): undefined {
      const { id, cards } = toChange(state, params.issueIdOrKey!)
      if (!cards.delete(id)) throw notFound('Card')
    },
  } satisfies Partial<Handlers>
}
