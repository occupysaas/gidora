import { defineStore } from 'pinia'
import { onScopeDispose, ref, watch } from 'vue'
import { api } from '../api/client'
import { announce } from '../app/changes'
import { useSessionStore } from '../stores/session'
import { hearNews } from './live'

export const useNotificationCount = defineStore('notificationCount', () => {
  const session = useSessionStore()
  const count = ref<number>()
  const checked = ref(false)
  const minute = 60_000
  let delay = minute
  let timer: ReturnType<typeof setTimeout> | undefined
  let request: AbortController | undefined
  let again = false
  let live = false
  let endNews = () => {}

  function wait() {
    clearTimeout(timer)
    // Some ways to lose access make no news, so ask now and then anyway.
    timer = setTimeout(refresh, live && checked.value ? 10 * minute : delay)
  }

  function stop() {
    clearTimeout(timer)
    timer = undefined
    checked.value = false
    request?.abort()
    request = undefined
    again = false
  }

  async function refresh() {
    clearTimeout(timer)
    timer = undefined
    if (document.hidden || session.status !== 'signedIn') return
    if (request) {
      // A write may have finished since this request started.
      again = true
      return
    }
    checked.value = false
    const current = new AbortController()
    request = current
    let result
    try {
      result = (await api.GET('/rest/gidora/1/notifications/count', { signal: current.signal })).data
    } catch {
      // Network failures back off like server failures.
    }
    if (current.signal.aborted) return
    request = undefined
    if (again) {
      again = false
      return void refresh()
    }
    count.value = result?.count
    checked.value = !!result
    delay = result ? minute : Math.min(8 * minute, delay * 2)
    wait()
  }

  function visibility() {
    if (document.hidden) stop()
    else void refresh()
  }
  watch([() => session.status, () => session.user?.accountId], () => {
    stop()
    count.value = undefined
    delay = minute
    endNews()
    live = false
    const account = session.status === 'signedIn' && session.user?.accountId
    endNews = account ? hearNews(account, refresh, (now) => {
      if (live === now) return
      live = now
      if (timer) wait()
    }, announce) : () => {}
    void refresh()
  }, { immediate: true })
  document.addEventListener('visibilitychange', visibility)
  onScopeDispose(() => {
    stop()
    endNews()
    document.removeEventListener('visibilitychange', visibility)
  })
  return { count, checked, refresh }
})
