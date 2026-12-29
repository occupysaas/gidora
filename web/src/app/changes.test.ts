import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { effectScope } from 'vue'
import type { Change } from '../notifications/live'
import { announce, useChanges } from './changes'

let hidden = false
beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(Math, 'random').mockReturnValue(1)
  hidden = false
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden)
})
afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

function page(read: () => Promise<boolean> = () => Promise.resolve(true)) {
  const seen = { reads: 0, busy: false, stop: () => {} }
  const scope = effectScope()
  scope.run(() => useChanges((change: Change) => change.project === '1', () => seen.busy, () => {
    seen.reads++
    return read()
  }))
  seen.stop = () => scope.stop()
  return seen
}
const wait = (seconds: number) => vi.advanceTimersByTimeAsync(seconds * 1000)

it('reads once for many changes, and then rests', async () => {
  const one = page()
  announce([{ project: '2' }])
  await wait(20)
  expect(one.reads).toBe(0)
  for (let i = 0; i < 5; i++) announce([{ project: '1', issues: ['5'] }])
  await wait(2)
  expect(one.reads).toBe(1)
  announce([{ project: '1' }])
  await wait(9)
  expect(one.reads).toBe(1)
  await wait(1)
  expect(one.reads).toBe(2)
  announce([]) // anything may have changed
  await wait(10)
  expect(one.reads).toBe(3)
  one.stop()
  announce([{ project: '1' }])
  await wait(60)
  expect(one.reads).toBe(3)
})

it('rests ten times as long as reading took', async () => {
  const one = page(() => new Promise((resolve) => setTimeout(() => resolve(true), 3000)))
  announce([{ project: '1' }])
  await wait(4)
  announce([{ project: '1' }]) // while it reads
  await wait(30)
  expect(one.reads).toBe(1)
  await wait(2)
  expect(one.reads).toBe(2)
  one.stop()
})

it('waits while the page is busy or hidden', async () => {
  const one = page()
  one.busy = true
  announce([{ project: '1' }])
  await wait(60)
  expect(one.reads).toBe(0)
  one.busy = false
  await wait(1)
  expect(one.reads).toBe(1)

  hidden = true
  announce([{ project: '1' }])
  await wait(60)
  expect(one.reads).toBe(1)
  hidden = false
  document.dispatchEvent(new Event('visibilitychange'))
  await wait(1)
  expect(one.reads).toBe(2)
  one.stop()
})

it('tries again after a change of its own, and later and later after errors', async () => {
  const answers = [() => Promise.resolve(false), () => Promise.reject(new Error()), () => Promise.reject(new Error()), () => Promise.resolve(true)]
  const one = page(() => answers.shift()!())
  announce([{ project: '1' }])
  await wait(2)
  expect(one.reads).toBe(1)
  await wait(2)
  expect(one.reads).toBe(2)
  await wait(10)
  expect(one.reads).toBe(3)
  await wait(19)
  expect(one.reads).toBe(3)
  await wait(1)
  expect(one.reads).toBe(4)
  await wait(600)
  expect(one.reads).toBe(4)
  one.stop()
})
