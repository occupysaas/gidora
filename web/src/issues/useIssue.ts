import { ref, watch } from 'vue'
import { api, type Schemas } from '../api/client'
import type { Archived } from '../archive/archive'

const PATH = '/rest/api/3/issue/{issueIdOrKey}'
export async function transition(issueIdOrKey: string, id: string) {
  const { response } = await api.POST('/rest/api/3/issue/{issueIdOrKey}/transitions', {
    params: { path: { issueIdOrKey } }, body: { transition: { id } },
  })
  return response.status
}

export type PageField = Schemas['IssueScreenField'] & { name?: string; kind?: string; tab?: string }
export type Fields = Schemas['IssueFields']
/** What the server refused, by field. Empty when it failed as a whole. */
export type Errors = Record<string, string>

// Only top-level issue fields are decimals. Leave matching keys inside rich text alone.
export function readIssue(body: string): Schemas['IssueBean'] {
  const decimals = new Map<object, Record<string, string>>()
  const issue: Schemas['IssueBean'] = JSON.parse(body, function (key, value, context?: { source?: string }) {
    if (key.startsWith('customfield_') && typeof value === 'number' && context?.source) {
      if (!decimals.has(this)) decimals.set(this, {})
      decimals.get(this)![key] = context.source
    }
    return value
  })
  if (issue.fields) Object.assign(issue.fields, decimals.get(issue.fields))
  return issue
}

/** Loads the issue with this key, again whenever the key changes. */
export function useIssue(key: () => string) {
  const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
  const id = ref('')
  /** Its ID, which stays when the key changes. */
  const number = ref('')
  const screen = ref<PageField[]>([])
  const inBacklog = ref(false)
  /** Whether the board or the backlog page can show it. */
  const hasPlace = ref(true)
  const archive = ref<Archived>()
  const fields = ref<Fields>({})
  let latest = 0

  /** Fetches the issue. Returns false if that didn't work, or if `held` says afterwards
   * that the page has to stay as it is. */
  async function refresh(held?: () => boolean): Promise<boolean> {
    const mine = ++latest
    let result: typeof status.value = 'failed'
    try {
      const { data: body, response } = await api.GET(PATH, { parseAs: 'text', params: { path: { issueIdOrKey: key() } } })
      if (mine !== latest) return true // a newer request answers instead
      if (held?.()) return false
      const data = body ? readIssue(body) : undefined
      if (data?.fields) {
        id.value = data.key ?? key()
        number.value = data.id ?? ''
        fields.value = data.fields
        screen.value = (data.properties?.screen as PageField[] | undefined) ?? []
        inBacklog.value = data.properties?.inBacklog === true
        archive.value = data.properties?.archive as Archived | undefined
        hasPlace.value = data.properties?.listed !== false
        result = 'ready'
      } else if (response.status === 404) result = 'missing'
    } catch {
      if (mine !== latest) return true
    }
    // A failed update keeps what is on the page.
    if (result !== 'failed' || status.value === 'loading') status.value = result
    return result === 'ready'
  }

  function load() {
    status.value = 'loading'
    return refresh()
  }
  // The address may only be catching up with the issue's current key.
  watch(key, () => {
    if (status.value !== 'ready' || key() !== id.value) void load()
  }, { immediate: true })

  /** Saves some fields. Returns what went wrong, or nothing if it worked. */
  async function save(changed: Partial<Fields>): Promise<Errors | undefined> {
    try {
      const { response, error } = await api.PUT(PATH, { params: { path: { issueIdOrKey: id.value } }, body: { fields: changed } })
      if (!response.ok) return (error as { errors?: Errors } | undefined)?.errors ?? {}
    } catch {
      return {}
    }
    // It is saved. If the result can't be fetched, don't show the old values.
    if (!(await refresh())) status.value = status.value === 'missing' ? 'missing' : 'failed'
    return
  }

  /** Makes one of the moves that the server offers. An empty one changes nothing. */
  async function saveStatus(target: string) {
    if (!target) return true
    try {
      if (await transition(id.value, target) !== 204) return false
    } catch {
      return false
    }
    if (!(await refresh()) && status.value !== 'missing') status.value = 'failed'
    return true
  }

  return { status, id, number, fields, screen, inBacklog, hasPlace, archive, load, refresh, save, saveStatus }
}
