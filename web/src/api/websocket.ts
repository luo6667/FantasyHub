import type { RealtimeEvent } from '../types/events'
import { apiUrl, useMock } from './config'
import { ApiError } from './errors'
import { parseRealtimeEvent } from './event-payloads'

interface EventOptions {
  signal?: AbortSignal
  onError?: (error: unknown) => void
  onClose?: (event: CloseEvent) => void
}

export async function connectRealtime(
  onEvent: (event: RealtimeEvent) => void,
  { signal, onError, onClose }: EventOptions = {},
): Promise<() => void> {
  signal?.throwIfAborted()

  if (useMock) {
    const { subscribeMockEvents } = await import('../mocks/events')
    signal?.throwIfAborted()
    const unsubscribe = subscribeMockEvents(onEvent)
    const close = () => {
      signal?.removeEventListener('abort', close)
      unsubscribe()
    }
    signal?.addEventListener('abort', close, { once: true })
    return close
  }

  const url = new URL(apiUrl('/ws'), globalThis.location.href)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  const socket = new WebSocket(url)

  return new Promise((resolve, reject) => {
    const close = () => {
      signal?.removeEventListener('abort', close)
      socket.close()
    }

    socket.addEventListener('message', ({ data }) => {
      if (typeof data !== 'string') return
      let event: RealtimeEvent | undefined
      try {
        event = parseRealtimeEvent(data)
      } catch (error) {
        onError?.(error)
        return
      }
      if (event) onEvent(event)
    })
    socket.addEventListener('open', () => resolve(close), { once: true })
    socket.addEventListener('error', () => {
      if (signal?.aborted) {
        reject(signal.reason)
        return
      }
      const error = new ApiError('WebSocket 连接失败')
      reject(error)
      onError?.(error)
    })
    socket.addEventListener('close', (event) => {
      signal?.removeEventListener('abort', close)
      reject(signal?.aborted ? signal.reason : new ApiError('WebSocket 已关闭'))
      onClose?.(event)
    }, { once: true })
    signal?.addEventListener('abort', close, { once: true })
  })
}
