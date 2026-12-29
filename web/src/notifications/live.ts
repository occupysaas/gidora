/** Something changed in this project: in these issues, or without them anywhere. */
export type Change = { project: string; issues?: string[] }

/** What one tab tells the others: "news", "beat" and changes from the server, and that
 * the connection is gone for a moment ("lost") or isn't allowed ("refused"). */
type Message = 'news' | 'beat' | 'lost' | 'refused' | Change[]

const second = 1000
/** The server sends something every 25 seconds. */
const silence = 60 * second
const longest = 300 * second

/**
 * Hears when something changes for an account. The tabs of a browser share one
 * connection, since browsers allow few to one server. One tab holds a lock and
 * listens. When it closes, the lock and the work go to another one.
 * Without the features for this nothing is heard. `boards` gets the changes on
 * boards and issues, and an empty list when any may have been missed.
 * Returns how to stop.
 */
export function hearNews(account: string, changed: () => void, connected: (live: boolean) => void, boards: (changes: Change[]) => void = () => {}): () => void {
  if (!navigator.locks || !window.BroadcastChannel || !window.EventSource) return () => {}
  const name = `gidora-news-${account}`
  const channel = new BroadcastChannel(name)
  const ended = new AbortController()
  let source: EventSource | undefined
  let quiet: ReturnType<typeof setTimeout> | undefined
  let again: ReturnType<typeof setTimeout> | undefined
  let failures = 0
  let missed = false

  function hear(message: Message) {
    clearTimeout(quiet)
    const live = message !== 'lost' && message !== 'refused'
    if (live) quiet = setTimeout(() => {
      missed = true
      if (source) reconnect(false)
      else connected(false)
    }, silence)
    connected(live)
    if (!live) missed = true
    else if (missed) {
      missed = false
      boards([])
    } else if (Array.isArray(message)) boards(message)
    // A refusal may mean that the session is over, which reading shows.
    if (message === 'news' || message === 'refused') changed()
  }
  channel.onmessage = (event: MessageEvent<Message>) => hear(event.data)

  function tell(message: Message) {
    channel.postMessage(message)
    hear(message)
  }

  function connect() {
    source = new EventSource('/rest/gidora/1/news')
    source.addEventListener('news', () => tell('news'))
    source.addEventListener('changed', (event) => tell(JSON.parse((event as MessageEvent<string>).data) as Change[]))
    source.addEventListener('beat', () => {
      // Only now it's clear that nothing on the way ends streams at once.
      failures = 0
      tell('beat')
    })
    source.onerror = () => reconnect(source?.readyState === EventSource.CLOSED)
  }

  /** Browsers would try again too, but all at the same time and for ever. */
  function reconnect(refused: boolean) {
    source?.close()
    source = undefined
    const wait = refused ? longest : Math.min(longest, 2 * second * 2 ** failures++)
    again = setTimeout(connect, wait * (0.5 + Math.random() / 2))
    tell(refused ? 'refused' : 'lost')
  }

  navigator.locks.request(name, { signal: ended.signal }, () => new Promise<void>((resolve) => {
    if (ended.signal.aborted) return resolve()
    ended.signal.addEventListener('abort', () => resolve())
    connect()
  })).catch(() => {}) // stopped while it waited

  return () => {
    ended.abort()
    channel.close()
    source?.close()
    source = undefined
    clearTimeout(quiet)
    clearTimeout(again)
  }
}
