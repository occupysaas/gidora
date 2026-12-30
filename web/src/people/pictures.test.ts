import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, expect, test, vi } from 'vitest'
import { usePicturesStore } from './pictures'

const get = vi.hoisted(() => vi.fn())
vi.mock('../api/client', () => ({ api: { GET: get, PUT: vi.fn(), use: vi.fn() } }))
const asked = () => get.mock.calls.map((c) => c[1].params.query.accountId as string[])

beforeEach(() => {
  setActivePinia(createPinia())
  get.mockReset()
  vi.useFakeTimers()
})

test('asks once for everyone who appears together, in parts of 100', async () => {
  get.mockResolvedValue({ data: [{ accountId: 'p1', avatarId: 5 }] })
  const store = usePicturesStore()
  for (let n = 0; n < 150; n++) store.want('p' + n)
  store.want('p1')
  store.want(undefined)
  await vi.runAllTimersAsync()
  expect(asked().map((ids) => ids.length)).toEqual([100, 50])
  expect([store.drawings.get('p1'), store.drawings.get('p2')]).toEqual([5, 1])
  store.want('p1')
  await vi.runAllTimersAsync()
  expect(get).toHaveBeenCalledTimes(2)
  vi.advanceTimersByTime(5 * 60 * 1000)
  store.want('p1')
  await vi.runAllTimersAsync()
  expect(get).toHaveBeenCalledTimes(3)
})

test('asks again after a failure', async () => {
  get.mockRejectedValueOnce(new Error()).mockResolvedValue({ data: [] })
  const store = usePicturesStore()
  store.want('ada')
  await vi.runAllTimersAsync()
  expect(store.drawings.has('ada')).toBe(false)
  store.want('ada')
  await vi.runAllTimersAsync()
  expect(get).toHaveBeenCalledTimes(2)
})

test('a new choice wins over an answer that was on its way', async () => {
  let answer!: (x: unknown) => void
  get.mockReturnValue(new Promise((done) => { answer = done }))
  const store = usePicturesStore()
  store.want('ada')
  await vi.runAllTimersAsync()
  store.set('ada', 7)
  answer({ data: [{ accountId: 'ada', avatarId: 2 }] })
  await vi.runAllTimersAsync()
  expect(store.drawings.get('ada')).toBe(7)
})
