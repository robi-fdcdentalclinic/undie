import { onBeforeUnmount, watch, type WatchSource } from 'vue'

/** Runs a debounced callback whenever a reactive source changes, cleaning up on unmount. */
export function useDebouncedWatch<T>(source: WatchSource<T>, fn: () => void, delayMs = 250) {
  let timer: ReturnType<typeof setTimeout> | null = null

  watch(source, () => {
    if (timer) clearTimeout(timer)
    timer = setTimeout(fn, delayMs)
  })

  onBeforeUnmount(() => {
    if (timer) clearTimeout(timer)
  })
}
