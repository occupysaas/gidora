import { defineStore } from 'pinia'
import { reactive, watch } from 'vue'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'

/** How many people the server answers about at once. */
const most = 100
/** How long an answer is used before asking again, in milliseconds. */
const fresh = 5 * 60 * 1000

/** The drawings that people chose. It asks once for everyone who appears at the same
 * time, and only decorates names: when it fails, their first letters stay. */
export const usePicturesStore = defineStore('pictures', () => {
  const session = useSessionStore()
  /** The number of each person's drawing; 1 means that they haven't chosen one. */
  const drawings = reactive(new Map<string, number>())
  const asked = new Map<string, number>()
  let waiting = new Set<string>()

  function want(accountId?: string) {
    if (!accountId || Date.now() - (asked.get(accountId) ?? -Infinity) < fresh) return
    asked.set(accountId, Date.now())
    waiting.add(accountId)
    if (waiting.size === 1) setTimeout(ask)
  }

  async function ask() {
    const all = [...waiting]
    waiting = new Set()
    for (let n = 0; n < all.length; n += most) await load(all.slice(n, n + most))
  }

  async function load(accountId: string[]) {
    const viewer = session.user?.accountId
    const at = new Map(accountId.map((id) => [id, asked.get(id)]))
    try {
      const { data } = await api.GET('/rest/gidora/1/avatars', { params: { query: { accountId } } })
      if (!data) throw new Error()
      if (session.user?.accountId !== viewer) return
      const found = new Map(data.map((a) => [a.accountId, a.avatarId]))
      // Someone's own choice may have been saved while this was on its way.
      for (const id of accountId) if (asked.get(id) === at.get(id)) drawings.set(id, found.get(id) ?? 1)
    } catch {
      for (const id of accountId) if (asked.get(id) === at.get(id)) asked.delete(id)
    }
  }

  function set(accountId: string, drawing: number) {
    // A new time each time, so that an older answer can't win.
    asked.set(accountId, Math.max(Date.now(), (asked.get(accountId) ?? 0) + 1))
    drawings.set(accountId, drawing)
  }

  watch(() => session.user?.accountId, () => {
    drawings.clear()
    asked.clear()
    waiting.clear()
  })
  return { drawings, want, set }
})
