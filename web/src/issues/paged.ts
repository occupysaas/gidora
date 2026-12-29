import { ref, type Ref } from 'vue'

/** A list that is fetched in pages, from its start. `items` is undefined until
 * the first page is there. */
export function usePaged<T>(fetchPage: (startAt: number) => Promise<{ values?: T[]; total?: number } | undefined>) {
  const items: Ref<T[] | undefined> = ref()
  const total = ref(0)
  const failed = ref(false)
  let latest = 0

  /** Fetches the next page, or all that are left. */
  async function load(toEnd = false) {
    const mine = ++latest
    failed.value = false
    do {
      let page
      try {
        page = await fetchPage(items.value?.length ?? 0)
      } catch {
        // Handled below, like an answer without data.
      }
      if (mine !== latest) return
      if (!page?.values) {
        failed.value = true
        return
      }
      items.value = [...(items.value ?? []), ...page.values]
      total.value = page.total ?? 0
      if (page.values.length === 0) return
    } while (toEnd && items.value.length < total.value)
  }

  /** Reads everything that is shown again, and new ones after it if the end is. Until
   * then nothing changes, and neither if something else did or `held` says so. */
  async function renew(held = () => false) {
    const shown = items.value
    if (!shown || failed.value) return
    const mine = latest
    const whole = shown.length >= total.value
    let fresh: T[] = []
    let count: number
    do {
      const page = await fetchPage(fresh.length).catch(() => undefined)
      if (!page?.values) return
      fresh = [...fresh, ...page.values]
      count = page.total ?? 0
      if (!page.values.length) break
    } while (fresh.length < (whole ? count : Math.min(count, shown.length)))
    if (mine !== latest || items.value !== shown || held()) return
    items.value = fresh
    total.value = count
  }

  /** Takes out one that was deleted. Pages on their way would skip one now. */
  function drop(item: T) {
    latest++
    items.value = items.value?.filter((x) => x !== item)
    total.value--
  }

  return { items, total, failed, load, renew, drop }
}
