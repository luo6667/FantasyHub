import { onScopeDispose } from 'vue'
import type { RealtimeEvent } from '../types/events'
import { useWorkbenchStore } from './workbench'

export function useWorkbenchEvents(listener: (event: RealtimeEvent) => void) {
  const unsubscribe = useWorkbenchStore().subscribe(listener)
  onScopeDispose(unsubscribe)
}
