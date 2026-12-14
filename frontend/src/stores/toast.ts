import { reactive } from 'vue'

export interface ToastItem {
  id: number
  title: string
  variant: 'default' | 'success' | 'destructive'
}

export const toastState = reactive<{ items: ToastItem[] }>({
  items: [],
})

let nextID = 1

export function notify(title: string, variant: 'default' | 'success' | 'destructive' = 'success') {
  const id = nextID++
  toastState.items.push({ id, title, variant })
  setTimeout(() => {
    toastState.items = toastState.items.filter((t) => t.id !== id)
  }, 3200)
}
