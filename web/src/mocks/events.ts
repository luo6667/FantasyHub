import type { RealtimeEvent, RealtimeEvents } from '../types/events'
import { timestamp } from './utils'

const listeners = new Set<(event: RealtimeEvent) => void>()

export function subscribeMockEvents(listener: (event: RealtimeEvent) => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export function emitMockEvent<Name extends keyof RealtimeEvents>(type: Name, data: RealtimeEvents[Name]) {
  const event = { type, ts: timestamp(), data } as RealtimeEvent
  for (const listener of listeners) {
    queueMicrotask(() => {
      if (listeners.has(listener)) listener(structuredClone(event))
    })
  }
}
