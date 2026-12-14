import { onBeforeUnmount, onMounted, type Ref } from 'vue'

/** Enables j/k and ArrowDown/ArrowUp list navigation across issues without hijacking form inputs. */
export function useIssueKeyNav<T extends { id: string }>(
  items: Ref<T[]>,
  selected: Ref<T | null>,
  onSelect: (item: T) => void,
) {
  function isEditableTarget(target: EventTarget | null): boolean {
    if (!(target instanceof HTMLElement)) return false
    const tag = target.tagName
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
  }

  function onKeyDown(ev: KeyboardEvent) {
    if (ev.metaKey || ev.ctrlKey || ev.altKey || isEditableTarget(ev.target)) return
    if (items.value.length === 0) return

    const step = ev.key === 'j' || ev.key === 'ArrowDown' ? 1 : ev.key === 'k' || ev.key === 'ArrowUp' ? -1 : 0
    if (step === 0) return

    ev.preventDefault()
    const currentIdx = selected.value ? items.value.findIndex((item) => item.id === selected.value?.id) : -1
    const nextIdx =
      currentIdx === -1
        ? step > 0
          ? 0
          : items.value.length - 1
        : Math.max(0, Math.min(items.value.length - 1, currentIdx + step))

    if (items.value[nextIdx] && items.value[nextIdx].id !== selected.value?.id) {
      onSelect(items.value[nextIdx])
    }
  }

  onMounted(() => window.addEventListener('keydown', onKeyDown))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKeyDown))
}
