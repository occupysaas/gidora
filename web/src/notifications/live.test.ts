import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { hearNews } from './live'

class Source extends EventTarget {
  static readonly CLOSED = 2
  static all: Source[] = []
  readyState = 1
  onerror = () => {}
  constructor() {
    super()
    Source.all.push(this)
  }
  close = () => { this.readyState = 2 }
  send = (name: string, data?: string) => this.dispatchEvent(Object.assign(new Event(name), { data }))
  fail(refused: boolean) {
    this.readyState = refused ? 2 : 0
    this.onerror()
  }
}

class Channel {
  static open = new Set<Channel>()
  onmessage?: (event: { data: unknown }) => void
  constructor(readonly name: string) { Channel.open.add(this) }
  postMessage(data: unknown) {
    for (const other of Channel.open) if (other !== this && other.name === this.name) other.onmessage?.({ data })
  }
  close() { Channel.open.delete(this) }
}

/** One holder for each name. The next one follows when it lets go. */
function locks() {
  const last = new Map<string, Promise<unknown>>()
  return {
    request(name: string, { signal }: { signal: AbortSignal }, work: () => Promise<void>) {
      const mine = (last.get(name) ?? Promise.resolve()).then(() => signal.aborted ? undefined : work())
      last.set(name, mine)
      return mine
    },
  }
}

function tab(account = 'ada') {
  const seen = { news: 0, live: false, boards: [] as string[], stop: () => {} }
  seen.stop = hearNews(account, () => seen.news++, (live) => { seen.live = live }, (changes) => seen.boards.push(JSON.stringify(changes)))
  return seen
}

const open = () => Source.all.filter((s) => s.readyState !== 2)
const settle = () => vi.advanceTimersByTimeAsync(0)

beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(Math, 'random').mockReturnValue(1)
  Source.all = []
  Channel.open.clear()
  vi.stubGlobal('EventSource', Source)
  vi.stubGlobal('BroadcastChannel', Channel)
  Object.defineProperty(navigator, 'locks', { configurable: true, value: locks() })
})

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  Reflect.deleteProperty(navigator, 'locks')
})

it('shares one connection, and another tab takes over', async () => {
  const [first, second, other] = [tab(), tab(), tab('mei')]
  await settle()
  expect(open()).toHaveLength(2) // one for each account
  open()[0]!.send('news')
  expect([first, second, other].map((t) => [t.news, t.live])).toEqual([[1, true], [1, true], [0, false]])
  first.stop()
  await settle()
  expect(open()).toHaveLength(2)
  open()[1]!.send('news')
  expect([first.news, second.news]).toEqual([1, 2])
  second.stop()
  other.stop()
  await settle()
  expect(open()).toHaveLength(0)
})

it('waits longer after each failure until a beat arrives', async () => {
  const one = tab()
  await settle()
  for (const wait of [2, 4, 8]) {
    open()[0]!.send('news')
    open()[0]!.fail(false)
    expect(one.live).toBe(false)
    await vi.advanceTimersByTimeAsync(wait * 1000 - 1)
    expect(open()).toHaveLength(0)
    await vi.advanceTimersByTimeAsync(1)
    expect(open()).toHaveLength(1)
  }
  open()[0]!.send('beat')
  open()[0]!.fail(false)
  await vi.advanceTimersByTimeAsync(2000)
  expect(open()).toHaveLength(1)
  one.stop()
})

it('reads once after a refusal and tries again after minutes', async () => {
  const [first, second] = [tab(), tab()]
  await settle()
  open()[0]!.fail(true)
  expect([first, second].map((t) => [t.news, t.live])).toEqual([[1, false], [1, false]])
  await vi.advanceTimersByTimeAsync(299_999)
  expect(open()).toHaveLength(0)
  await vi.advanceTimersByTimeAsync(1)
  expect(open()).toHaveLength(1)
})

it('notices silence', async () => {
  const [first, second] = [tab(), tab()]
  await settle()
  open()[0]!.send('beat')
  await vi.advanceTimersByTimeAsync(59_999)
  expect([first.live, second.live]).toEqual([true, true])
  await vi.advanceTimersByTimeAsync(1)
  expect([first.live, second.live]).toEqual([false, false])
  await vi.advanceTimersByTimeAsync(2000)
  expect(open()).toHaveLength(1)
})

it('does nothing in a browser without the features', () => {
  Reflect.deleteProperty(navigator, 'locks')
  tab().stop()
  expect(Source.all).toHaveLength(0)
})

it('tells every tab about boards, and that some changes may be missed', async () => {
  const [first, second] = [tab(), tab()]
  await settle()
  open()[0]!.send('news')
  const change = [{ project: '1', issues: ['5'] }]
  open()[0]!.send('changed', JSON.stringify(change))
  expect([first.boards, second.boards]).toEqual([[JSON.stringify(change)], [JSON.stringify(change)]])
  open()[0]!.fail(false)
  await vi.advanceTimersByTimeAsync(2000)
  expect(first.boards).toHaveLength(1) // not connected yet
  open()[0]!.send('news')
  expect([first.boards.at(-1), second.boards.at(-1)]).toEqual(['[]', '[]'])
  expect([first.boards, second.boards].map((b) => b.length)).toEqual([2, 2])
  first.stop()
  second.stop()
})
