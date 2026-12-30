import { inject, onScopeDispose, provide, type InjectionKey } from 'vue'
import type { Change } from '../notifications/live'

// Pages that show what others change. They hear that something changed, and
// read it themselves, but never while that could get in someone's way.

const listeners = new Set<(changes: Change[]) => void>()
/** Tells the pages about changes. An empty list means that there may be any. */
export function announce(changes: Change[]) {
  for (const listener of listeners) listener(changes)
}

const second = 1000
/** Everyone who has the same board open hears of a change at once, and reads it within this time. */
const spread = 2 * second
/** How long a page rests after reading, or ten times as long as that took. */
const rest = 10 * second
const longest = 300 * second

/**
 * Reads again when someone changed what this page shows. While `busy`, or in a
 * hidden tab, that waits. `read` changes nothing on the page if it got busy in
 * the meantime, and returns false. An error keeps the page as it is too.
 */
export function useChanges(concerns: (change: Change) => boolean, busy: () => boolean, read: () => Promise<boolean>) {
  let due = false
  let reading = false
  let ended = false
  let failures = 0
  let next = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  function plan(wait: number) {
    if (!due || reading || ended || timer || document.hidden) return
    timer = setTimeout(attempt, Math.max(wait, next - Date.now()))
  }
  async function attempt() {
    timer = undefined
    if (document.hidden) return
    if (busy()) return plan(second)
    due = false
    reading = true
    const began = Date.now()
    let wait = 0
    try {
      if (!await read()) {
        due = true
        wait = 2 * second
      } else {
        failures = 0
        wait = Math.max(rest, 10 * (Date.now() - began))
      }
    } catch {
      due = true
      wait = Math.min(longest, rest * 2 ** failures++)
    }
    next = Date.now() + wait
    reading = false
    plan(0)
  }
  function hear(changes: Change[]) {
    if (changes.length && !changes.some(concerns)) return
    due = true
    plan(Math.random() * spread)
  }
  const visibility = () => plan(Math.random() * second)

  listeners.add(hear)
  document.addEventListener('visibilitychange', visibility)
  onScopeDispose(() => {
    ended = true
    clearTimeout(timer)
    listeners.delete(hear)
    document.removeEventListener('visibilitychange', visibility)
  })
}

type Part = () => Promise<unknown>
const partsKey: InjectionKey<Set<Part>> = Symbol('parts')
/** For a page whose parts load for themselves. Returns how to have them all read again. */
export function useParts() {
  const parts = new Set<Part>()
  provide(partsKey, parts)
  return () => Promise.all([...parts].map((part) => part()))
}
/** Reads this part again, without a trace if nothing changed, when its page does. */
export function usePart(read: Part) {
  const parts = inject(partsKey, undefined)
  parts?.add(read)
  onScopeDispose(() => parts?.delete(read))
}
